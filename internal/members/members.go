// Package members는 부서원 명단을 다룬다: 저장·조회, 값 검사, 엑셀 가져오기·내보내기.
//
// 부서원의 키는 명단의 ID(문자열)다. ID는 대소문자를 가리지 않고 찾는다.
// 명단에서 빠진 사람은 지우지 않고 비활성으로 바꾼다(지난 글·응답 기록을 남기기 위해).
package members

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/netip"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Member는 부서원 한 명이다.
type Member struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	IP        string `json:"ip"` // 없으면 "" (ID를 입력해 들어옴)
	Group     string `json:"group"`
	IsAdmin   bool   `json:"isAdmin"` // 명단에서 지정한 관리자(설정 파일의 admins는 따로)
	Active    bool   `json:"active"`
	CreatedAt int64  `json:"createdAt"`
	UpdatedAt int64  `json:"updatedAt"`
}

var (
	ErrNotFound    = errors.New("명단에 없는 ID예요")
	ErrDuplicateID = errors.New("이미 있는 ID예요")
	ErrDuplicateIP = errors.New("다른 부서원이 이미 쓰는 IP예요")
)

// ValidationError는 입력값이 잘못됐을 때 쓴다(화면에 그대로 보여 줄 문장).
type ValidationError struct{ Msg string }

func (e *ValidationError) Error() string { return e.Msg }

func invalid(format string, a ...any) error { return &ValidationError{fmt.Sprintf(format, a...)} }

// NormalizeID는 앞뒤 공백을 지운다. 비어 있거나, 공백·제어 문자가 있거나, 64자를 넘으면 오류.
func NormalizeID(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", invalid("ID가 비어 있어요")
	}
	if utf8.RuneCountInString(s) > 64 {
		return "", invalid("ID가 너무 길어요(64자까지)")
	}
	for _, r := range s {
		if unicode.IsSpace(r) || unicode.IsControl(r) {
			return "", invalid("ID에 띄어쓰기를 넣을 수 없어요: %q", s)
		}
	}
	return s, nil
}

// NormalizeName은 앞뒤 공백을 지우고 안쪽 연속 공백을 하나로 줄인다.
func NormalizeName(s string) (string, error) {
	s = strings.Join(strings.Fields(s), " ")
	if s == "" {
		return "", invalid("이름이 비어 있어요")
	}
	if utf8.RuneCountInString(s) > 50 {
		return "", invalid("이름이 너무 길어요(50자까지)")
	}
	return s, nil
}

// NormalizeIP는 IP를 표준 표기로 바꾼다. 빈 값은 ""(IP 없음)로 둔다.
func NormalizeIP(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", nil
	}
	a, err := netip.ParseAddr(s)
	if err != nil || a.Zone() != "" {
		return "", invalid("IP 형식이 아니에요: %q", s)
	}
	a = a.Unmap()
	if a.IsUnspecified() || a.IsMulticast() {
		return "", invalid("쓸 수 없는 IP예요: %q", s)
	}
	return a.String(), nil
}

// NormalizeGroup은 앞뒤 공백을 지운다(30자까지).
func NormalizeGroup(s string) (string, error) {
	s = strings.Join(strings.Fields(s), " ")
	if utf8.RuneCountInString(s) > 30 {
		return "", invalid("그룹 이름이 너무 길어요(30자까지)")
	}
	return s, nil
}

// Store는 members 테이블을 읽고 쓴다.
type Store struct {
	DB  *sql.DB
	Now func() time.Time
}

// NewStore는 지금 시각을 쓰는 Store를 만든다.
func NewStore(db *sql.DB) *Store { return &Store{DB: db, Now: time.Now} }

func (s *Store) now() int64 { return s.Now().UnixMilli() }

const selectCols = `SELECT id, name, COALESCE(ip, ''), COALESCE(group_name, ''), is_admin, active, created_at, updated_at FROM members`

type scanner interface{ Scan(...any) error }

func scanMember(r scanner) (Member, error) {
	var m Member
	err := r.Scan(&m.ID, &m.Name, &m.IP, &m.Group, &m.IsAdmin, &m.Active, &m.CreatedAt, &m.UpdatedAt)
	return m, err
}

// Queryer는 *sql.DB와 *sql.Tx 둘 다 받기 위한 것이다.
type Queryer interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// List는 명단을 이름 순으로 돌려준다. includeInactive가 false면 활성 부서원만.
func (s *Store) List(ctx context.Context, includeInactive bool) ([]Member, error) {
	return list(ctx, s.DB, includeInactive)
}

func list(ctx context.Context, q Queryer, includeInactive bool) ([]Member, error) {
	query := selectCols
	if !includeInactive {
		query += ` WHERE active = 1`
	}
	query += ` ORDER BY active DESC, name, id`
	rows, err := q.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Member{}
	for rows.Next() {
		m, err := scanMember(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// Get은 ID로 찾는다(대소문자 무시, 비활성 포함).
func (s *Store) Get(ctx context.Context, id string) (Member, error) {
	m, err := scanMember(s.DB.QueryRowContext(ctx, selectCols+` WHERE id = ? COLLATE NOCASE`, strings.TrimSpace(id)))
	if errors.Is(err, sql.ErrNoRows) {
		return m, ErrNotFound
	}
	return m, err
}

// ByIP는 그 IP를 쓰는 활성 부서원을 찾는다.
func (s *Store) ByIP(ctx context.Context, ip string) (Member, error) {
	m, err := scanMember(s.DB.QueryRowContext(ctx, selectCols+` WHERE ip = ? AND active = 1`, ip))
	if errors.Is(err, sql.ErrNoRows) {
		return m, ErrNotFound
	}
	return m, err
}

// Input은 부서원을 추가하거나 고칠 때 받는 값이다. nil인 항목은 바꾸지 않는다.
type Input struct {
	ID      *string `json:"id"`
	Name    *string `json:"name"`
	IP      *string `json:"ip"`
	Group   *string `json:"group"`
	IsAdmin *bool   `json:"isAdmin"`
	Active  *bool   `json:"active"`
}

func (in Input) apply(m *Member) error {
	var err error
	if in.Name != nil {
		if m.Name, err = NormalizeName(*in.Name); err != nil {
			return err
		}
	}
	if in.IP != nil {
		if m.IP, err = NormalizeIP(*in.IP); err != nil {
			return err
		}
	}
	if in.Group != nil {
		if m.Group, err = NormalizeGroup(*in.Group); err != nil {
			return err
		}
	}
	if in.IsAdmin != nil {
		m.IsAdmin = *in.IsAdmin
	}
	if in.Active != nil {
		m.Active = *in.Active
	}
	if !m.Active {
		m.IP = "" // 비활성 부서원은 IP를 비워 다른 사람이 쓸 수 있게 한다.
	}
	return nil
}

// Create는 부서원 한 명을 추가한다.
func (s *Store) Create(ctx context.Context, in Input) (Member, error) {
	if in.ID == nil || in.Name == nil {
		return Member{}, invalid("이름과 ID를 넣어 주세요")
	}
	id, err := NormalizeID(*in.ID)
	if err != nil {
		return Member{}, err
	}
	m := Member{ID: id, Active: true}
	if err := in.apply(&m); err != nil {
		return Member{}, err
	}
	if _, err := s.Get(ctx, id); err == nil {
		return Member{}, ErrDuplicateID
	} else if !errors.Is(err, ErrNotFound) {
		return Member{}, err
	}
	if err := s.checkIP(ctx, s.DB, m.IP, id); err != nil {
		return Member{}, err
	}
	now := s.now()
	m.CreatedAt, m.UpdatedAt = now, now
	_, err = s.DB.ExecContext(ctx,
		`INSERT INTO members (id, name, ip, group_name, is_admin, active, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		m.ID, m.Name, nullable(m.IP), nullable(m.Group), m.IsAdmin, m.Active, m.CreatedAt, m.UpdatedAt)
	if err != nil {
		return Member{}, err
	}
	return m, nil
}

// Update는 한 사람의 값을 바꾼다. ID는 바꿀 수 없다(글·응답이 ID로 이어져 있어서).
// 돌려주는 값은 (바꾸기 전, 바꾼 뒤)다.
func (s *Store) Update(ctx context.Context, id string, in Input) (before, after Member, err error) {
	before, err = s.Get(ctx, id)
	if err != nil {
		return
	}
	after = before
	if err = in.apply(&after); err != nil {
		return
	}
	if err = s.checkIP(ctx, s.DB, after.IP, before.ID); err != nil {
		return
	}
	after.UpdatedAt = s.now()
	_, err = s.DB.ExecContext(ctx,
		`UPDATE members SET name = ?, ip = ?, group_name = ?, is_admin = ?, active = ?, updated_at = ? WHERE id = ?`,
		after.Name, nullable(after.IP), nullable(after.Group), after.IsAdmin, after.Active, after.UpdatedAt, before.ID)
	return
}

func (s *Store) checkIP(ctx context.Context, q Queryer, ip, exceptID string) error {
	if ip == "" {
		return nil
	}
	var owner string
	err := q.QueryRowContext(ctx, `SELECT id FROM members WHERE ip = ? AND id <> ?`, ip, exceptID).Scan(&owner)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return fmt.Errorf("%w (%s)", ErrDuplicateIP, owner)
}

// ActiveCount는 활성 부서원 수다.
func (s *Store) ActiveCount(ctx context.Context) (int, error) {
	var n int
	err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM members WHERE active = 1`).Scan(&n)
	return n, err
}

// HasAdmin은 명단에서 관리자로 지정된 활성 부서원이 있는지, 또는 ids 중 활성 부서원이 있는지 본다.
func (s *Store) HasAdmin(ctx context.Context, ids []string) (bool, error) {
	var n int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM members WHERE active = 1 AND is_admin = 1`).Scan(&n); err != nil {
		return false, err
	}
	if n > 0 {
		return true, nil
	}
	for _, id := range ids {
		m, err := s.Get(ctx, id)
		if err == nil && m.Active {
			return true, nil
		}
		if err != nil && !errors.Is(err, ErrNotFound) {
			return false, err
		}
	}
	return false, nil
}

func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}
