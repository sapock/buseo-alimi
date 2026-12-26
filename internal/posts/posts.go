// Package posts는 공지·Todo 글을 저장하고 권한을 판단한다.
//
// 권한(구현계획 3장):
//   - 보기: 관리자, 글쓴이, 공동 담당자, 대상자('부서 전체'면 활성 부서원 모두). 휴지통 글은 고칠 수 있는 사람만.
//   - 고치기·지우기: 글쓴이 ∨ 공동 담당자 ∨ 관리자.
package posts

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// 글 종류·상태·대상 방식.
const (
	CategoryNotice = "notice"
	CategoryTodo   = "todo"

	StatusOpen     = "open"
	StatusDone     = "done"
	StatusArchived = "archived"
	StatusTrashed  = "trashed"

	TargetAll      = "all"
	TargetSelected = "selected"

	FormatHTML = "html"
	FormatMD   = "md"
)

// 크기 제한.
const (
	MaxTitle   = 200
	MaxSource  = 2 << 20
	MaxLinks   = 20
	MaxTargets = 2000
)

var (
	ErrNotFound  = errors.New("글이 없어요")
	ErrForbidden = errors.New("이 글을 고칠 권한이 없어요")
)

// ValidationError는 입력이 잘못됐을 때다(400).
type ValidationError struct{ Msg string }

func (e *ValidationError) Error() string { return e.Msg }

func invalid(format string, a ...any) error { return &ValidationError{Msg: fmt.Sprintf(format, a...)} }

// Link는 글에 붙인 링크다.
type Link struct {
	Label string `json:"label"`
	URL   string `json:"url"`
}

// Person은 화면에 보여 줄 이름이 붙은 부서원이다.
type Person struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Active bool   `json:"active"`
}

// Post는 글 하나다.
type Post struct {
	ID         int64    `json:"id"`
	Category   string   `json:"category"`
	Title      string   `json:"title"`
	BodyFormat string   `json:"bodyFormat"`
	BodySource string   `json:"bodySource"`
	BodyHTML   string   `json:"bodyHtml"`
	Author     *Person  `json:"author"` // 없으면 null('시스템')
	DueAt      *int64   `json:"dueAt"`
	TargetType string   `json:"targetType"`
	Targets    []Person `json:"targets"` // selected(또는 완료 때 고정한 전체 대상)
	Editors    []Person `json:"editors"`
	Links      []Link   `json:"links"`
	Status     string   `json:"status"`
	Source     string   `json:"source"`
	CreatedAt  int64    `json:"createdAt"`
	UpdatedAt  int64    `json:"updatedAt"`
	DoneAt     *int64   `json:"doneAt"`
	TrashedAt  *int64   `json:"trashedAt"`
}

// Summary는 목록 한 줄이다.
type Summary struct {
	ID         int64   `json:"id"`
	Category   string  `json:"category"`
	Title      string  `json:"title"`
	Author     *Person `json:"author"`
	DueAt      *int64  `json:"dueAt"`
	TargetType string  `json:"targetType"`
	Status     string  `json:"status"`
	CreatedAt  int64   `json:"createdAt"`
	UpdatedAt  int64   `json:"updatedAt"`
	TrashedAt  *int64  `json:"trashedAt"`
	Mine       bool    `json:"mine"` // 내가 대상자(또는 전체 대상)인지
}

// Viewer는 요청한 사람이다.
type Viewer struct {
	MemberID string // 모르면 ""(첫 설정 중인 관리자)
	Admin    bool
}

// Input은 쓰기·고치기 입력이다(본문은 Prepare를 거친 것).
type Input struct {
	Category   string   `json:"category"`
	Title      string   `json:"title"`
	BodyFormat string   `json:"bodyFormat"`
	BodySource string   `json:"bodySource"`
	DueAt      *int64   `json:"dueAt"`
	TargetType string   `json:"targetType"`
	Targets    []string `json:"targets"`
	Editors    []string `json:"editors"`
	Links      []Link   `json:"links"`
}

// Body는 저장할 본문(소독·이미지 정리를 마친 것)이다.
type Body struct {
	Source  string
	HTML    string
	Text    string
	Uploads []string
}

// Store는 글 저장소다.
type Store struct {
	DB  *sql.DB
	Now func() time.Time
}

func (s *Store) now() int64 {
	if s.Now == nil {
		return time.Now().UnixMilli()
	}
	return s.Now().UnixMilli()
}

// Normalize는 입력을 다듬고 검사한다(부서원 ID는 DB의 표기로 바꾼다).
func (s *Store) Normalize(ctx context.Context, in *Input) error {
	in.Title = strings.TrimSpace(strings.ReplaceAll(in.Title, "\n", " "))
	switch {
	case in.Category != CategoryNotice && in.Category != CategoryTodo:
		return invalid("종류는 공지나 Todo여야 해요")
	case in.Title == "":
		return invalid("제목을 넣어 주세요")
	case utf8.RuneCountInString(in.Title) > MaxTitle:
		return invalid("제목은 %d자까지예요", MaxTitle)
	case in.BodyFormat != FormatHTML && in.BodyFormat != FormatMD:
		return invalid("본문 형식이 올바르지 않아요")
	case len(in.BodySource) > MaxSource:
		return invalid("본문이 너무 길어요(2MB까지)")
	case in.Category == CategoryTodo && in.DueAt == nil:
		return invalid("Todo는 마감을 정해 주세요")
	}
	if in.DueAt != nil && (*in.DueAt < 946684800000 || *in.DueAt > 4102444800000) {
		return invalid("마감 날짜가 올바르지 않아요")
	}
	var err error
	switch in.TargetType {
	case TargetAll:
		in.Targets = nil
	case TargetSelected:
		if in.Targets, err = s.canonicalIDs(ctx, in.Targets, "대상자"); err != nil {
			return err
		}
		if len(in.Targets) == 0 {
			return invalid("대상자를 한 명 이상 골라 주세요")
		}
	default:
		return invalid("대상은 '부서 전체'나 '개인 선택'이어야 해요")
	}
	if in.Editors, err = s.canonicalIDs(ctx, in.Editors, "공동 담당자"); err != nil {
		return err
	}
	links := in.Links[:0:0]
	for _, l := range in.Links {
		l.URL, l.Label = strings.TrimSpace(l.URL), strings.TrimSpace(l.Label)
		if l.URL == "" {
			continue
		}
		u, err := url.Parse(l.URL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return invalid("링크는 http:// 나 https:// 로 시작해야 해요: %s", l.URL)
		}
		if utf8.RuneCountInString(l.Label) > 200 || len(l.URL) > 2000 {
			return invalid("링크가 너무 길어요")
		}
		links = append(links, l)
	}
	if len(links) > MaxLinks {
		return invalid("링크는 %d개까지예요", MaxLinks)
	}
	in.Links = links
	return nil
}

// canonicalIDs는 ID 목록을 DB의 표기로 바꾸고 겹친 것을 뺀다. 없는 ID면 오류.
func (s *Store) canonicalIDs(ctx context.Context, ids []string, what string) ([]string, error) {
	if len(ids) > MaxTargets {
		return nil, invalid("%s가 너무 많아요", what)
	}
	var out []string
	seen := map[string]bool{}
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		var canon string
		err := s.DB.QueryRowContext(ctx, `SELECT id FROM members WHERE id = ? COLLATE NOCASE`, id).Scan(&canon)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, invalid("명단에 없는 %s예요: %s", what, id)
		}
		if err != nil {
			return nil, err
		}
		if !seen[canon] {
			seen[canon] = true
			out = append(out, canon)
		}
	}
	return out, nil
}

// Create는 글을 저장한다. author는 글쓴이 ID다.
func (s *Store) Create(ctx context.Context, author string, in Input, body Body) (int64, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	now := s.now()
	var a any
	if author != "" {
		a = author
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO posts
		(category, title, body_format, body_source, body_html, body_text, author_id, due_at, target_type, status, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, 'open', ?, ?)`,
		in.Category, in.Title, in.BodyFormat, body.Source, body.HTML, body.Text, a, in.DueAt, in.TargetType, now, now)
	if err != nil {
		return 0, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	if err := writeChildren(ctx, tx, id, in, body); err != nil {
		return 0, err
	}
	return id, tx.Commit()
}

// Update는 글 내용을 통째로 바꾼다(상태는 그대로).
func (s *Store) Update(ctx context.Context, id int64, in Input, body Body) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var fixed bool
	var status string
	if err := tx.QueryRowContext(ctx, `SELECT targets_fixed, status FROM posts WHERE id = ?`, id).Scan(&fixed, &status); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	if status == StatusTrashed {
		return invalid("휴지통에 있는 글은 되살린 뒤 고쳐 주세요")
	}
	_, err = tx.ExecContext(ctx, `UPDATE posts SET category = ?, title = ?, body_format = ?, body_source = ?, body_html = ?, body_text = ?,
		due_at = ?, target_type = ?, updated_at = ? WHERE id = ?`,
		in.Category, in.Title, in.BodyFormat, body.Source, body.HTML, body.Text, in.DueAt, in.TargetType, s.now(), id)
	if err != nil {
		return err
	}
	// 완료된 '부서 전체' 글은 고정한 대상을 지키고, 대상을 바꾸면 고정을 다시 한다.
	if fixed && in.TargetType == TargetAll {
		in.TargetType = "keep"
	} else if fixed {
		if _, err := tx.ExecContext(ctx, `UPDATE posts SET targets_fixed = 0 WHERE id = ?`, id); err != nil {
			return err
		}
	}
	if err := writeChildren(ctx, tx, id, in, body); err != nil {
		return err
	}
	return tx.Commit()
}

type execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

func writeChildren(ctx context.Context, tx execer, id int64, in Input, body Body) error {
	if in.TargetType != "keep" {
		if _, err := tx.ExecContext(ctx, `DELETE FROM post_targets WHERE post_id = ?`, id); err != nil {
			return err
		}
		for _, m := range in.Targets {
			if _, err := tx.ExecContext(ctx, `INSERT INTO post_targets (post_id, member_id) VALUES (?, ?)`, id, m); err != nil {
				return err
			}
		}
	}
	stmts := []struct {
		del string
		ins string
		n   int
		arg func(i int) []any
	}{
		{`DELETE FROM post_editors WHERE post_id = ?`, `INSERT INTO post_editors (post_id, member_id) VALUES (?, ?)`,
			len(in.Editors), func(i int) []any { return []any{id, in.Editors[i]} }},
		{`DELETE FROM post_links WHERE post_id = ?`, `INSERT INTO post_links (post_id, position, label, url) VALUES (?, ?, ?, ?)`,
			len(in.Links), func(i int) []any { return []any{id, i, in.Links[i].Label, in.Links[i].URL} }},
		{`DELETE FROM post_uploads WHERE post_id = ?`, `INSERT OR IGNORE INTO post_uploads (post_id, upload_name) SELECT ?, name FROM uploads WHERE name = ?`,
			len(body.Uploads), func(i int) []any { return []any{id, body.Uploads[i]} }},
	}
	for _, st := range stmts {
		if _, err := tx.ExecContext(ctx, st.del, id); err != nil {
			return err
		}
		for i := range st.n {
			if _, err := tx.ExecContext(ctx, st.ins, st.arg(i)...); err != nil {
				return err
			}
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM posts_fts WHERE rowid = ?`, id); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO posts_fts (rowid, title, body_text) VALUES (?, ?, ?)`, id, in.Title, body.Text)
	return err
}

// Get은 글 하나를 읽는다(권한은 보지 않는다 — CanView로 따로 본다).
func (s *Store) Get(ctx context.Context, id int64) (Post, error) {
	var p Post
	var authorID, authorName sql.NullString
	var authorActive sql.NullBool
	err := s.DB.QueryRowContext(ctx, `SELECT p.id, p.category, p.title, p.body_format, p.body_source, p.body_html,
		p.author_id, m.name, m.active, p.due_at, p.target_type, p.status, p.source, p.created_at, p.updated_at, p.done_at, p.trashed_at
		FROM posts p LEFT JOIN members m ON m.id = p.author_id WHERE p.id = ?`, id).Scan(
		&p.ID, &p.Category, &p.Title, &p.BodyFormat, &p.BodySource, &p.BodyHTML,
		&authorID, &authorName, &authorActive, &p.DueAt, &p.TargetType, &p.Status, &p.Source,
		&p.CreatedAt, &p.UpdatedAt, &p.DoneAt, &p.TrashedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return p, ErrNotFound
	}
	if err != nil {
		return p, err
	}
	if authorID.Valid {
		p.Author = &Person{ID: authorID.String, Name: authorName.String, Active: authorActive.Bool}
	}
	if p.Targets, err = s.people(ctx, `post_targets`, id); err != nil {
		return p, err
	}
	if p.Editors, err = s.people(ctx, `post_editors`, id); err != nil {
		return p, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT label, url FROM post_links WHERE post_id = ? ORDER BY position`, id)
	if err != nil {
		return p, err
	}
	defer rows.Close()
	p.Links = []Link{}
	for rows.Next() {
		var l Link
		if err := rows.Scan(&l.Label, &l.URL); err != nil {
			return p, err
		}
		p.Links = append(p.Links, l)
	}
	return p, rows.Err()
}

func (s *Store) people(ctx context.Context, table string, id int64) ([]Person, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT m.id, m.name, m.active FROM `+table+` t JOIN members m ON m.id = t.member_id
		WHERE t.post_id = ? ORDER BY m.name, m.id`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Person{}
	for rows.Next() {
		var p Person
		if err := rows.Scan(&p.ID, &p.Name, &p.Active); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// CanEdit은 v가 이 글을 고칠 수 있는지다.
func CanEdit(p Post, v Viewer) bool {
	if v.Admin {
		return true
	}
	if v.MemberID == "" {
		return false
	}
	if p.Author != nil && strings.EqualFold(p.Author.ID, v.MemberID) {
		return true
	}
	return slices.ContainsFunc(p.Editors, func(e Person) bool { return strings.EqualFold(e.ID, v.MemberID) })
}

// IsTarget은 v가 이 글의 대상자인지다('부서 전체'면 부서원 모두).
func IsTarget(p Post, v Viewer) bool {
	if v.MemberID == "" {
		return false
	}
	if p.TargetType == TargetAll {
		return true
	}
	return slices.ContainsFunc(p.Targets, func(e Person) bool { return strings.EqualFold(e.ID, v.MemberID) })
}

// CanView는 v가 이 글을 볼 수 있는지다.
func CanView(p Post, v Viewer) bool {
	if CanEdit(p, v) {
		return true
	}
	return p.Status != StatusTrashed && IsTarget(p, v)
}

// SetDue는 마감만 바꾼다.
func (s *Store) SetDue(ctx context.Context, id int64, due *int64) error {
	if due != nil && (*due < 946684800000 || *due > 4102444800000) {
		return invalid("마감 날짜가 올바르지 않아요")
	}
	var cat string
	if err := s.DB.QueryRowContext(ctx, `SELECT category FROM posts WHERE id = ?`, id).Scan(&cat); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	if cat == CategoryTodo && due == nil {
		return invalid("Todo는 마감을 지울 수 없어요")
	}
	_, err := s.DB.ExecContext(ctx, `UPDATE posts SET due_at = ?, updated_at = ? WHERE id = ?`, due, s.now(), id)
	return err
}

// SetStatus는 완료 처리(done)나 다시 열기(open)를 한다.
// '부서 전체' 글이 완료되면 그때의 활성 부서원을 대상으로 고정하고, 다시 열면 고정을 푼다.
func (s *Store) SetStatus(ctx context.Context, id int64, status string) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var cur, tt string
	var fixed bool
	if err := tx.QueryRowContext(ctx, `SELECT status, target_type, targets_fixed FROM posts WHERE id = ?`, id).Scan(&cur, &tt, &fixed); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	if cur == StatusTrashed {
		return invalid("휴지통에 있는 글이에요")
	}
	now := s.now()
	switch status {
	case StatusDone:
		if cur == StatusDone {
			return nil
		}
		if tt == TargetAll && !fixed {
			if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO post_targets (post_id, member_id) SELECT ?, id FROM members WHERE active = 1`, id); err != nil {
				return err
			}
			fixed = true
		}
		_, err = tx.ExecContext(ctx, `UPDATE posts SET status = 'done', targets_fixed = ?, done_at = ?, archived_at = NULL, updated_at = ? WHERE id = ?`, fixed, now, now, id)
	case StatusOpen:
		if cur == StatusOpen {
			return nil
		}
		if tt == TargetAll && fixed {
			if _, err := tx.ExecContext(ctx, `DELETE FROM post_targets WHERE post_id = ?`, id); err != nil {
				return err
			}
		}
		_, err = tx.ExecContext(ctx, `UPDATE posts SET status = 'open', targets_fixed = 0, done_at = NULL, archived_at = NULL, updated_at = ? WHERE id = ?`, now, id)
	default:
		return invalid("바꿀 수 없는 상태예요: %s", status)
	}
	if err != nil {
		return err
	}
	return tx.Commit()
}

// Trash는 글을 휴지통으로 옮긴다.
func (s *Store) Trash(ctx context.Context, id int64) error {
	now := s.now()
	res, err := s.DB.ExecContext(ctx, `UPDATE posts SET trashed_from = status, status = 'trashed', trashed_at = ?, updated_at = ?
		WHERE id = ? AND status <> 'trashed'`, now, now, id)
	return mustAffect(res, err)
}

// Restore는 휴지통에서 되살린다.
func (s *Store) Restore(ctx context.Context, id int64) error {
	res, err := s.DB.ExecContext(ctx, `UPDATE posts SET status = COALESCE(trashed_from, 'open'), trashed_from = NULL, trashed_at = NULL, updated_at = ?
		WHERE id = ? AND status = 'trashed'`, s.now(), id)
	return mustAffect(res, err)
}

// PurgeTrash는 휴지통에 olderThan보다 오래 있던 글을 지운다(스케줄러가 부른다).
func (s *Store) PurgeTrash(ctx context.Context, olderThan time.Duration) (int64, error) {
	cut := s.now() - olderThan.Milliseconds()
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM posts_fts WHERE rowid IN (SELECT id FROM posts WHERE status = 'trashed' AND trashed_at < ?)`, cut); err != nil {
		return 0, err
	}
	res, err := tx.ExecContext(ctx, `DELETE FROM posts WHERE status = 'trashed' AND trashed_at < ?`, cut)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	return n, tx.Commit()
}

func mustAffect(res sql.Result, err error) error {
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// ListOptions는 목록 조건이다(3단계에서 늘린다).
type ListOptions struct {
	Trash bool // 휴지통(고칠 수 있는 글만)
}

// List는 v가 볼 수 있는 글 목록이다. 진행 중인 글이 먼저, 마감이 가까운 순서.
func (s *Store) List(ctx context.Context, v Viewer, opt ListOptions) ([]Summary, error) {
	me := v.MemberID
	editable := `(? OR p.author_id = ? COLLATE NOCASE OR EXISTS (SELECT 1 FROM post_editors e WHERE e.post_id = p.id AND e.member_id = ? COLLATE NOCASE))`
	target := `(? <> '' AND (p.target_type = 'all' OR EXISTS (SELECT 1 FROM post_targets t WHERE t.post_id = p.id AND t.member_id = ? COLLATE NOCASE)))`
	var where string
	args := []any{me, me} // Mine 계산용 target
	if opt.Trash {
		where = `p.status = 'trashed' AND ` + editable
		args = append(args, v.Admin, me, me)
	} else {
		where = `p.status IN ('open', 'done') AND (` + editable + ` OR ` + target + `)`
		args = append(args, v.Admin, me, me, me, me)
	}
	order := `CASE p.status WHEN 'open' THEN 0 ELSE 1 END, p.due_at IS NULL, p.due_at, p.created_at DESC`
	if opt.Trash {
		order = `p.trashed_at DESC`
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT p.id, p.category, p.title, p.author_id, m.name, m.active, p.due_at, p.target_type, p.status,
		p.created_at, p.updated_at, p.trashed_at, `+target+`
		FROM posts p LEFT JOIN members m ON m.id = p.author_id WHERE `+where+` ORDER BY `+order+` LIMIT 500`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Summary{}
	for rows.Next() {
		var x Summary
		var aid, aname sql.NullString
		var aactive sql.NullBool
		if err := rows.Scan(&x.ID, &x.Category, &x.Title, &aid, &aname, &aactive, &x.DueAt, &x.TargetType, &x.Status,
			&x.CreatedAt, &x.UpdatedAt, &x.TrashedAt, &x.Mine); err != nil {
			return nil, err
		}
		if aid.Valid {
			x.Author = &Person{ID: aid.String, Name: aname.String, Active: aactive.Bool}
		}
		out = append(out, x)
	}
	return out, rows.Err()
}
