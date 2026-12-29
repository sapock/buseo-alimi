package posts

import (
	"context"
	"database/sql"
	"strings"
	"unicode/utf8"
)

// 대상자 수와 완료한 대상자 수를 세는 SQL 조각(p = posts).
//   - '부서 전체'이고 아직 고정 전: 지금의 활성 부서원
//   - 개인 선택: 고른 사람 중 활성 부서원
//   - 완료 때 고정: 고정한 사람 모두(뒤에 명단에서 빠져도 그때 대상이었음)
const (
	sqlTargetCount = `(CASE WHEN p.target_type = 'all' AND p.targets_fixed = 0
		THEN (SELECT COUNT(*) FROM members WHERE active = 1)
		ELSE (SELECT COUNT(*) FROM post_targets t JOIN members m ON m.id = t.member_id
			WHERE t.post_id = p.id AND (p.targets_fixed = 1 OR m.active = 1)) END)`
	sqlDoneCount = `(SELECT COUNT(*) FROM responses r JOIN members m ON m.id = r.member_id WHERE r.post_id = p.id AND
		(CASE WHEN p.target_type = 'all' AND p.targets_fixed = 0 THEN m.active = 1
		ELSE EXISTS (SELECT 1 FROM post_targets t WHERE t.post_id = p.id AND t.member_id = r.member_id)
			AND (p.targets_fixed = 1 OR m.active = 1) END))`
)

// 목록 보기 방식.
const (
	ViewAll      = "all"      // 볼 수 있는 글 모두
	ViewMine     = "mine"     // 나를 대상으로 한 글
	ViewAuthored = "authored" // 내가 쓰거나 담당한 글
)

// 정렬.
const (
	SortDue         = "due"
	SortCreatedDesc = "created_desc"
	SortCreatedAsc  = "created_asc"
	SortUpdated     = "updated"
)

// ListOptions는 목록 조건이다.
type ListOptions struct {
	Trash    bool   // 휴지통(고칠 수 있는 글만). 다른 조건은 무시한다
	View     string // all(기본) | mine | authored
	Category string // "" | notice | todo
	Status   string // ""(진행 중+완료) | open | done | archived
	Pending  bool   // 내가 아직 완료하지 않은 진행 중 Todo
	Overdue  bool   // 마감이 지난 진행 중 글
	Author   string
	Q        string // 제목·본문 검색
	Sort     string // due(기본) | created_desc | created_asc | updated
	Limit    int    // 기본 50, 최대 200
	Offset   int
}

// ListResult는 목록 한 쪽과 조건에 맞는 전체 개수다.
type ListResult struct {
	Items []Summary `json:"items"`
	Total int       `json:"total"`
}

// List는 v가 볼 수 있는 글 중 조건에 맞는 것이다.
func (s *Store) List(ctx context.Context, v Viewer, opt ListOptions) (ListResult, error) {
	me := v.MemberID
	editable := `(? OR p.author_id = ? COLLATE NOCASE OR EXISTS (SELECT 1 FROM post_editors e WHERE e.post_id = p.id AND e.member_id = ? COLLATE NOCASE))`
	editArgs := []any{v.Admin, me, me}
	authored := `(p.author_id = ? COLLATE NOCASE OR EXISTS (SELECT 1 FROM post_editors e WHERE e.post_id = p.id AND e.member_id = ? COLLATE NOCASE))`
	target := `(? <> '' AND (p.target_type = 'all' OR EXISTS (SELECT 1 FROM post_targets t WHERE t.post_id = p.id AND t.member_id = ? COLLATE NOCASE)))`
	responded := `EXISTS (SELECT 1 FROM responses r WHERE r.post_id = p.id AND r.member_id = ? COLLATE NOCASE)`

	var conds []string
	var args []any
	add := func(c string, a ...any) {
		conds = append(conds, c)
		args = append(args, a...)
	}
	if opt.Trash {
		add(`p.status = 'trashed'`)
		add(editable, editArgs...)
	} else {
		switch opt.Status {
		case StatusOpen, StatusDone, StatusArchived:
			add(`p.status = ?`, opt.Status)
		default:
			add(`p.status IN ('open', 'done')`)
		}
		switch opt.View {
		case ViewMine:
			add(target, me, me)
		case ViewAuthored:
			add(authored, me, me)
		default:
			add(`(`+editable+` OR `+target+`)`, append(append([]any{}, editArgs...), me, me)...)
		}
		if opt.Category == CategoryNotice || opt.Category == CategoryTodo {
			add(`p.category = ?`, opt.Category)
		}
		if opt.Pending {
			add(`p.category = 'todo' AND p.status = 'open' AND `+target+` AND NOT `+responded, me, me, me)
		}
		if opt.Overdue {
			add(`p.status = 'open' AND p.due_at < ?`, s.now())
		}
		if opt.Author != "" {
			add(`p.author_id = ? COLLATE NOCASE`, opt.Author)
		}
		if q := strings.TrimSpace(opt.Q); q != "" {
			if utf8.RuneCountInString(q) >= 3 {
				// trigram FTS: 세 글자 이상은 색인으로 찾는다.
				add(`p.id IN (SELECT rowid FROM posts_fts WHERE posts_fts MATCH ?)`, `"`+strings.ReplaceAll(q, `"`, `""`)+`"`)
			} else {
				like := "%" + strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(q) + "%"
				add(`(p.title LIKE ? ESCAPE '\' OR p.body_text LIKE ? ESCAPE '\')`, like, like)
			}
		}
	}
	where := strings.Join(conds, " AND ")

	var total int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM posts p WHERE `+where, args...).Scan(&total); err != nil {
		return ListResult{}, err
	}

	order := `CASE p.status WHEN 'open' THEN 0 ELSE 1 END, p.due_at IS NULL, p.due_at, p.created_at DESC, p.id DESC`
	switch {
	case opt.Trash:
		order = `p.trashed_at DESC`
	case opt.Sort == SortCreatedDesc:
		order = `p.created_at DESC, p.id DESC`
	case opt.Sort == SortCreatedAsc:
		order = `p.created_at, p.id`
	case opt.Sort == SortUpdated:
		order = `p.updated_at DESC, p.id DESC`
	}
	limit := opt.Limit
	if limit <= 0 {
		limit = 50
	}
	limit = min(limit, 200)
	offset := max(opt.Offset, 0)

	sel := `SELECT p.id, p.category, p.title, p.author_id, am.name, am.active, p.due_at, p.target_type, p.status, p.source,
		p.created_at, p.updated_at, p.trashed_at, p.poll, ` + target + `,
		CASE WHEN p.category = 'todo' THEN ` + sqlTargetCount + ` ELSE 0 END,
		CASE WHEN p.category = 'todo' THEN ` + sqlDoneCount + ` ELSE 0 END,
		(SELECT r.responded_at FROM responses r WHERE r.post_id = p.id AND r.member_id = ? COLLATE NOCASE)
		FROM posts p LEFT JOIN members am ON am.id = p.author_id WHERE ` + where + ` ORDER BY ` + order + ` LIMIT ? OFFSET ?`
	full := append([]any{me, me, me}, args...)
	full = append(full, limit, offset)
	rows, err := s.DB.QueryContext(ctx, sel, full...)
	if err != nil {
		return ListResult{}, err
	}
	defer rows.Close()
	out := ListResult{Items: []Summary{}, Total: total}
	for rows.Next() {
		var x Summary
		var aid, aname sql.NullString
		var aactive sql.NullBool
		if err := rows.Scan(&x.ID, &x.Category, &x.Title, &aid, &aname, &aactive, &x.DueAt, &x.TargetType, &x.Status, &x.Source,
			&x.CreatedAt, &x.UpdatedAt, &x.TrashedAt, &x.Poll, &x.Mine, &x.TargetCount, &x.DoneCount, &x.MyRespondedAt); err != nil {
			return ListResult{}, err
		}
		if aid.Valid {
			x.Author = &Person{ID: aid.String, Name: aname.String, Active: aactive.Bool}
		}
		out.Items = append(out.Items, x)
	}
	return out, rows.Err()
}
