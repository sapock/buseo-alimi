package members

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// Change는 명단에 이미 있는 사람의 바뀌는 값이다.
type Change struct {
	Before Member   `json:"before"`
	After  Member   `json:"after"`
	Fields []string `json:"fields"` // name, ip, group, active
}

// Plan은 엑셀을 지금 명단과 비교한 결과다. 미리보기로 보여 주고, 확인하면 그대로 반영한다.
type Plan struct {
	Add        []Member   `json:"add"`
	Change     []Change   `json:"change"`
	Deactivate []Member   `json:"deactivate"`
	Unchanged  int        `json:"unchanged"`
	Errors     []RowError `json:"errors"`
	// Sheet 정보(시트 이름, 그룹 열 여부, 읽지 않은 열)
	SheetName      string   `json:"sheetName"`
	HasGroup       bool     `json:"hasGroup"`
	IgnoredColumns []string `json:"ignoredColumns"`
	AssumedOrder   bool     `json:"assumedOrder"`
}

// Empty는 반영할 것이 하나도 없는지 알려 준다.
func (p Plan) Empty() bool { return len(p.Add)+len(p.Change)+len(p.Deactivate) == 0 }

// Fingerprint는 반영 내용을 요약한 값이다. 미리보기와 반영 사이에 명단이 바뀌었는지 볼 때 쓴다.
func (p Plan) Fingerprint() string {
	b, _ := json.Marshal(struct {
		A []Member
		C []Change
		D []Member
	}{p.Add, p.Change, p.Deactivate})
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:8])
}

// MakePlan은 엑셀 명단(sheet)과 지금 명단(current, 비활성 포함)을 비교한다.
//   - 엑셀에만 있음 → 추가
//   - 둘 다 있고 이름·IP·(그룹 열이 있으면)그룹이 다르거나 비활성이었음 → 변경
//   - 지금 명단에만 있는 활성 부서원 → 비활성 (단, 엑셀에서 오류가 난 줄의 ID는 그대로 둔다)
func MakePlan(current []Member, sheet Sheet) Plan {
	p := Plan{
		Add: []Member{}, Change: []Change{}, Deactivate: []Member{},
		Errors:    append([]RowError{}, sheet.Errors...),
		SheetName: sheet.SheetName, HasGroup: sheet.HasGroup, IgnoredColumns: sheet.IgnoredColumns,
		AssumedOrder: sheet.AssumedOrder,
	}
	byID := map[string]Member{}
	for _, m := range current {
		byID[strings.ToLower(m.ID)] = m
	}
	inSheet := map[string]bool{}
	for _, e := range sheet.Errors {
		if e.ID != "" {
			inSheet[strings.ToLower(e.ID)] = true // 오류 줄의 사람은 비활성으로 돌리지 않는다
		}
	}

	// 반영 뒤에도 IP를 그대로 쥐고 있을 사람(오류 줄 때문에 손대지 않는 사람)의 IP.
	held := map[string]string{} // ip → id
	for _, e := range sheet.Errors {
		if m, ok := byID[strings.ToLower(e.ID)]; ok && m.Active && m.IP != "" {
			held[m.IP] = m.ID
		}
	}

	for _, r := range sheet.Rows {
		key := strings.ToLower(r.ID)
		inSheet[key] = true
		if owner, ok := held[r.IP]; ok && r.IP != "" && !strings.EqualFold(owner, r.ID) {
			p.Errors = append(p.Errors, RowError{Line: r.Line, ID: r.ID, Name: r.Name, IP: r.IP,
				Message: fmt.Sprintf("이 IP는 %s가 쓰고 있어요(그 사람의 줄에 오류가 있어 바꾸지 않아요)", owner)})
			continue
		}
		old, exists := byID[key]
		if !exists {
			p.Add = append(p.Add, Member{ID: r.ID, Name: r.Name, IP: r.IP, Group: r.Group, Active: true})
			continue
		}
		after := old
		after.Name, after.IP, after.Active = r.Name, r.IP, true
		if sheet.HasGroup {
			after.Group = r.Group
		}
		var fields []string
		if after.Name != old.Name {
			fields = append(fields, "name")
		}
		if after.IP != old.IP {
			fields = append(fields, "ip")
		}
		if after.Group != old.Group {
			fields = append(fields, "group")
		}
		if !old.Active {
			fields = append(fields, "active")
		}
		if len(fields) == 0 {
			p.Unchanged++
			continue
		}
		p.Change = append(p.Change, Change{Before: old, After: after, Fields: fields})
	}

	for _, m := range current {
		if m.Active && !inSheet[strings.ToLower(m.ID)] {
			p.Deactivate = append(p.Deactivate, m)
		}
	}
	slices.SortFunc(p.Errors, func(a, b RowError) int { return a.Line - b.Line })
	return p
}

// PlanFromDB는 지금 DB 명단과 엑셀을 비교한다.
func (s *Store) PlanFromDB(ctx context.Context, sheet Sheet) (Plan, error) {
	current, err := s.List(ctx, true)
	if err != nil {
		return Plan{}, err
	}
	return MakePlan(current, sheet), nil
}

// ApplyPlan은 계획을 한 트랜잭션으로 반영한다. afterTx가 있으면 같은 트랜잭션 안에서 부른다(변경 기록용).
func (s *Store) ApplyPlan(ctx context.Context, p Plan, afterTx func(Queryer) error) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	now := s.now()

	// IP UNIQUE 제약 때문에, IP가 바뀌거나 비활성이 될 사람의 IP를 먼저 비운다.
	for _, c := range p.Change {
		if slices.Contains(c.Fields, "ip") && c.Before.IP != "" {
			if _, err := tx.ExecContext(ctx, `UPDATE members SET ip = NULL WHERE id = ?`, c.Before.ID); err != nil {
				return err
			}
		}
	}
	for _, m := range p.Deactivate {
		if _, err := tx.ExecContext(ctx, `UPDATE members SET active = 0, ip = NULL, updated_at = ? WHERE id = ?`, now, m.ID); err != nil {
			return err
		}
	}
	for _, c := range p.Change {
		a := c.After
		if _, err := tx.ExecContext(ctx,
			`UPDATE members SET name = ?, ip = ?, group_name = ?, active = 1, updated_at = ? WHERE id = ?`,
			a.Name, nullable(a.IP), nullable(a.Group), now, c.Before.ID); err != nil {
			return fmt.Errorf("%s 바꾸기: %w", a.ID, err)
		}
	}
	for _, m := range p.Add {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO members (id, name, ip, group_name, is_admin, active, created_at, updated_at) VALUES (?, ?, ?, ?, 0, 1, ?, ?)`,
			m.ID, m.Name, nullable(m.IP), nullable(m.Group), now, now); err != nil {
			return fmt.Errorf("%s 추가: %w", m.ID, err)
		}
	}
	if afterTx != nil {
		if err := afterTx(tx); err != nil {
			return err
		}
	}
	return tx.Commit()
}
