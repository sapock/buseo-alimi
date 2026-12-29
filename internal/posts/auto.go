package posts

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

// Rules는 자동 상태 전이 기준(일)이다. 0이면 기본값을 쓴다(구현계획 3장).
type Rules struct {
	TodoDoneAfterDueDays     int // Todo: 마감 + N일 → 완료 (기본 7)
	NoticeDoneWithoutDueDays int // 마감 없는 공지: 등록 + N일 → 완료 (기본 30)
	ArchiveAfterDoneDays     int // 완료 + N일 → 보관 (기본 30)
}

const day = int64(24 * time.Hour / time.Millisecond)

func orDefault(v, d int) int64 {
	if v <= 0 {
		return int64(d) * day
	}
	return int64(v) * day
}

func (r Rules) todoAfterDue() int64     { return orDefault(r.TodoDoneAfterDueDays, 7) }
func (r Rules) noticeWithoutDue() int64 { return orDefault(r.NoticeDoneWithoutDueDays, 30) }
func (r Rules) archiveAfterDone() int64 { return orDefault(r.ArchiveAfterDoneDays, 30) }

// reopenBlocked는 다시 열자마자 자동으로 다시 완료될 글이면 그 까닭을 돌려준다.
func (r Rules) reopenBlocked(category string, due sql.NullInt64, created, now int64) string {
	switch {
	case category == CategoryTodo && due.Valid && due.Int64+r.todoAfterDue() < now:
		return fmt.Sprintf("마감 뒤 %d일이 지난 Todo는 다시 열 수 없어요. 마감을 먼저 바꿔 주세요", r.todoAfterDue()/day)
	case category == CategoryNotice && due.Valid && due.Int64 < now:
		return "마감이 지난 공지는 다시 열 수 없어요. 마감을 먼저 바꿔 주세요"
	case category == CategoryNotice && !due.Valid && created+r.noticeWithoutDue() < now:
		return fmt.Sprintf("등록한 지 %d일이 지난 공지는 마감을 정한 뒤 다시 열어 주세요", r.noticeWithoutDue()/day)
	}
	return ""
}

// AutoChange는 자동으로 바뀐 글 하나다.
type AutoChange struct {
	ID     int64
	Title  string
	To     string // done | archived
	Reason string // all_responded | todo_overdue | notice_due | notice_age | archive
}

// AutoTransition은 기준에 맞는 글의 상태를 바꾼다(스케줄러가 1분마다 부른다).
//   - Todo: 대상자 모두 완료 → done / 마감 + N일 → done
//   - 공지: 마감 있으면 마감 지남 → done, 없으면 등록 + N일 → done
//   - done + N일 → archived
func (s *Store) AutoTransition(ctx context.Context) ([]AutoChange, error) {
	now := s.now()
	r := s.Rules
	rows, err := s.DB.QueryContext(ctx, `SELECT p.id, p.title, p.target_type, p.targets_fixed, CASE
			WHEN p.category = 'todo' AND `+sqlTargetCount+` > 0 AND `+sqlDoneCount+` >= `+sqlTargetCount+` THEN 'all_responded'
			WHEN p.category = 'todo' AND p.due_at + ? < ? THEN 'todo_overdue'
			WHEN p.category = 'notice' AND p.due_at < ? THEN 'notice_due'
			WHEN p.category = 'notice' AND p.due_at IS NULL AND p.created_at + ? < ? THEN 'notice_age'
		END AS reason
		FROM posts p WHERE p.status = 'open' AND reason IS NOT NULL`,
		r.todoAfterDue(), now, now, r.noticeWithoutDue(), now)
	if err != nil {
		return nil, err
	}
	type cand struct {
		AutoChange
		tt    string
		fixed bool
	}
	var cands []cand
	for rows.Next() {
		var c cand
		if err := rows.Scan(&c.ID, &c.Title, &c.tt, &c.fixed, &c.Reason); err != nil {
			rows.Close()
			return nil, err
		}
		c.To = StatusDone
		cands = append(cands, c)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var out []AutoChange
	for _, c := range cands {
		if err := complete(ctx, tx, c.ID, c.tt, c.fixed, now); err != nil {
			return nil, err
		}
		out = append(out, c.AutoChange)
	}

	arch, err := tx.QueryContext(ctx, `SELECT id, title FROM posts WHERE status = 'done' AND done_at + ? < ?`, r.archiveAfterDone(), now)
	if err != nil {
		return nil, err
	}
	var archived []AutoChange
	for arch.Next() {
		c := AutoChange{To: StatusArchived, Reason: "archive"}
		if err := arch.Scan(&c.ID, &c.Title); err != nil {
			arch.Close()
			return nil, err
		}
		archived = append(archived, c)
	}
	arch.Close()
	for _, c := range archived {
		if _, err := tx.ExecContext(ctx, `UPDATE posts SET status = 'archived', archived_at = ?, updated_at = ? WHERE id = ?`, now, now, c.ID); err != nil {
			return nil, err
		}
	}
	out = append(out, archived...)
	return out, tx.Commit()
}
