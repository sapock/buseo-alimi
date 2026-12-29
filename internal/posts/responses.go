package posts

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"unicode/utf8"
)

// MaxMemo는 완료 메모 길이 제한(글자)이다.
const MaxMemo = 500

// Response는 한 사람의 Todo 완료 응답이다.
type Response struct {
	Memo        string `json:"memo"`
	RespondedAt int64  `json:"respondedAt"`
}

// Progress는 Todo의 완료 현황(숫자만)이다.
type Progress struct {
	Done  int `json:"done"`
	Total int `json:"total"`
}

// Progress는 글 id의 대상자 수와 완료한 대상자 수다.
func (s *Store) Progress(ctx context.Context, id int64) (Progress, error) {
	var p Progress
	err := s.DB.QueryRowContext(ctx, `SELECT `+sqlDoneCount+`, `+sqlTargetCount+` FROM posts p WHERE p.id = ?`, id).Scan(&p.Done, &p.Total)
	if errors.Is(err, sql.ErrNoRows) {
		return p, ErrNotFound
	}
	return p, err
}

// MyResponse는 member의 응답이다(없으면 nil).
func (s *Store) MyResponse(ctx context.Context, id int64, member string) (*Response, error) {
	if member == "" {
		return nil, nil
	}
	var r Response
	err := s.DB.QueryRowContext(ctx, `SELECT memo, responded_at FROM responses WHERE post_id = ? AND member_id = ? COLLATE NOCASE`, id, member).
		Scan(&r.Memo, &r.RespondedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &r, nil
}

// canRespond는 member가 지금 이 글에 응답(또는 취소)할 수 있는지 본다.
func canRespond(p Post, member string) error {
	switch {
	case p.Category != CategoryTodo:
		return invalid("공지는 '완료했어요' 응답을 받지 않아요")
	case p.Status != StatusOpen:
		return invalid("이미 끝난 Todo라 응답을 바꿀 수 없어요")
	case member == "" || !IsTarget(p, Viewer{MemberID: member}):
		return ErrForbidden
	}
	return nil
}

// Respond는 member의 '완료했어요'를 저장한다(이미 있으면 메모만 바꾼다).
// 대상자가 모두 완료하면 글을 완료(done)로 바꾸고 completed=true를 돌려준다.
func (s *Store) Respond(ctx context.Context, p Post, member, memo string) (completed bool, err error) {
	if err := canRespond(p, member); err != nil {
		return false, err
	}
	if p.Poll != nil {
		return false, invalid("투표 Todo예요. 선택지를 골라 투표해 주세요")
	}
	memo = strings.TrimSpace(memo)
	if utf8.RuneCountInString(memo) > MaxMemo {
		return false, invalid("메모는 %d자까지 쓸 수 있어요", MaxMemo)
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	now := s.now()
	// 명단의 ID 표기(대소문자)로 저장한다.
	res, err := tx.ExecContext(ctx, `INSERT INTO responses (post_id, member_id, memo, by, responded_at)
		SELECT ?, id, ?, 'self', ? FROM members WHERE id = ? COLLATE NOCASE AND active = 1
		ON CONFLICT (post_id, member_id) DO UPDATE SET memo = excluded.memo`, p.ID, memo, now, member)
	if err != nil {
		return false, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return false, ErrForbidden // 명단에 없거나 비활성
	}
	if completed, err = completeIfAll(ctx, tx, p, now); err != nil {
		return false, err
	}
	return completed, tx.Commit()
}

// Unrespond는 member의 완료(투표면 투표)를 취소한다(글이 진행 중일 때만).
func (s *Store) Unrespond(ctx context.Context, p Post, member string) error {
	if err := canRespond(p, member); err != nil {
		return err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM poll_votes WHERE post_id = ? AND member_id = ? COLLATE NOCASE`, p.ID, member); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM responses WHERE post_id = ? AND member_id = ? COLLATE NOCASE`, p.ID, member); err != nil {
		return err
	}
	return tx.Commit()
}
