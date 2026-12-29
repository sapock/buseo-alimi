package posts

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"
	"unicode/utf8"
)

// 투표 크기 제한.
const (
	MaxPollOptions = 20
	MaxOptionLabel = 100
	MaxOtherAnswer = 200
)

// Poll은 투표 Todo의 설정이다(완료 체크 Todo·공지는 nil).
type Poll struct {
	Multi     bool         `json:"multi"`     // 여러 개 고르기
	Anonymous bool         `json:"anonymous"` // 누가 무엇을 골랐는지 숨김(누가 투표했는지는 미응답자 독촉 때문에 보임)
	Other     bool         `json:"other"`     // '기타(직접 쓰기)' 허용
	Options   []PollOption `json:"options"`
}

// PollOption은 선택지 하나다. 고칠 때 id가 0이면 새 선택지다.
type PollOption struct {
	ID    int64  `json:"id"`
	Label string `json:"label"`
}

// PollResult는 투표 결과다(글을 볼 수 있는 사람 모두에게 늘 보인다).
type PollResult struct {
	Voters  int            `json:"voters"` // 투표한 사람 수
	Options []OptionResult `json:"options"`
	Others  []OtherAnswer  `json:"others"`  // '기타'로 쓴 답
	Mine    []int64        `json:"mine"`    // 내가 고른 선택지
	MyOther string         `json:"myOther"` // 내가 '기타'에 쓴 답
}

// OptionResult는 선택지 하나의 결과다. 익명이면 Voters는 null.
type OptionResult struct {
	ID     int64    `json:"id"`
	Label  string   `json:"label"`
	Count  int      `json:"count"`
	Voters []Person `json:"voters"`
}

// OtherAnswer는 '기타' 답 하나다. 익명이면 Person은 null.
type OtherAnswer struct {
	Text   string  `json:"text"`
	Person *Person `json:"person"`
}

// normalizePoll은 투표 입력을 다듬고 검사한다.
func normalizePoll(in *Input) error {
	if in.Poll == nil {
		return nil
	}
	if in.Category != CategoryTodo {
		return invalid("투표는 Todo에서만 받을 수 있어요")
	}
	opts := []PollOption{}
	seen := map[string]bool{}
	for _, o := range in.Poll.Options {
		o.Label = strings.TrimSpace(strings.Join(strings.Fields(o.Label), " "))
		if o.Label == "" {
			continue
		}
		if utf8.RuneCountInString(o.Label) > MaxOptionLabel {
			return invalid("선택지는 %d자까지예요: %s", MaxOptionLabel, o.Label)
		}
		key := strings.ToLower(o.Label)
		if seen[key] {
			return invalid("같은 선택지가 두 번 있어요: %s", o.Label)
		}
		seen[key] = true
		opts = append(opts, o)
	}
	if len(opts) < 2 {
		return invalid("투표 선택지를 두 개 이상 넣어 주세요")
	}
	if len(opts) > MaxPollOptions {
		return invalid("투표 선택지는 %d개까지예요", MaxPollOptions)
	}
	in.Poll.Options = opts
	return nil
}

// savePoll은 글 id의 투표 설정을 저장한다. 이미 응답한 사람이 있으면 그 응답을 망가뜨리는 변경은 막는다.
func savePoll(ctx context.Context, tx *sql.Tx, id int64, poll *Poll) error {
	var was, multi, anon, other bool
	var responded int
	if err := tx.QueryRowContext(ctx, `SELECT poll, poll_multi, poll_anonymous, poll_other,
		(SELECT COUNT(*) FROM responses WHERE post_id = posts.id) FROM posts WHERE id = ?`, id).
		Scan(&was, &multi, &anon, &other, &responded); err != nil {
		return err
	}
	if was != (poll != nil) && responded > 0 {
		return invalid("이미 응답한 사람이 있어서 응답 방식(완료 체크/투표)을 바꿀 수 없어요")
	}
	if poll == nil {
		if _, err := tx.ExecContext(ctx, `DELETE FROM poll_options WHERE post_id = ?`, id); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `UPDATE posts SET poll = 0, poll_multi = 0, poll_anonymous = 0, poll_other = 0 WHERE id = ?`, id)
		return err
	}
	if was && responded > 0 {
		var n int
		if anon && !poll.Anonymous {
			return invalid("이미 익명으로 투표한 사람이 있어서 익명을 풀 수 없어요")
		}
		if multi && !poll.Multi {
			if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM (SELECT member_id FROM poll_votes WHERE post_id = ?
				GROUP BY member_id HAVING COUNT(*) + (SELECT COUNT(*) FROM responses r WHERE r.post_id = ? AND r.member_id = poll_votes.member_id AND r.other <> '') > 1)`,
				id, id).Scan(&n); err != nil {
				return err
			}
			if n > 0 {
				return invalid("여러 개를 고른 사람이 있어서 '여러 개 고르기'를 끌 수 없어요")
			}
		}
		if other && !poll.Other {
			if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM responses WHERE post_id = ? AND other <> ''`, id).Scan(&n); err != nil {
				return err
			}
			if n > 0 {
				return invalid("'기타'로 답한 사람이 있어서 '기타'를 끌 수 없어요")
			}
		}
	}
	// 선택지: 있던 것(id)은 이름·순서를 고치고, 빠진 것은 지우고(표가 있으면 막음), 새 것은 넣는다.
	existing := map[int64]string{}
	rows, err := tx.QueryContext(ctx, `SELECT id, label FROM poll_options WHERE post_id = ?`, id)
	if err != nil {
		return err
	}
	for rows.Next() {
		var oid int64
		var label string
		if err := rows.Scan(&oid, &label); err != nil {
			rows.Close()
			return err
		}
		existing[oid] = label
	}
	rows.Close()
	keep := map[int64]bool{}
	for _, o := range poll.Options {
		if _, ok := existing[o.ID]; ok {
			keep[o.ID] = true
		}
	}
	for oid, label := range existing {
		if keep[oid] {
			continue
		}
		var votes int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM poll_votes WHERE option_id = ?`, oid).Scan(&votes); err != nil {
			return err
		}
		if votes > 0 {
			return invalid("표가 있는 선택지는 지울 수 없어요: %s", label)
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM poll_options WHERE id = ?`, oid); err != nil {
			return err
		}
	}
	for i, o := range poll.Options {
		if keep[o.ID] {
			if _, err := tx.ExecContext(ctx, `UPDATE poll_options SET position = ?, label = ? WHERE id = ?`, i, o.Label, o.ID); err != nil {
				return err
			}
		} else if _, err := tx.ExecContext(ctx, `INSERT INTO poll_options (post_id, position, label) VALUES (?, ?, ?)`, id, i, o.Label); err != nil {
			return err
		}
	}
	_, err = tx.ExecContext(ctx, `UPDATE posts SET poll = 1, poll_multi = ?, poll_anonymous = ?, poll_other = ? WHERE id = ?`,
		poll.Multi, poll.Anonymous, poll.Other, id)
	return err
}

// loadPoll은 글 id의 투표 설정을 읽는다(투표가 아니면 nil).
func (s *Store) loadPoll(ctx context.Context, id int64) (*Poll, error) {
	var is bool
	var p Poll
	if err := s.DB.QueryRowContext(ctx, `SELECT poll, poll_multi, poll_anonymous, poll_other FROM posts WHERE id = ?`, id).
		Scan(&is, &p.Multi, &p.Anonymous, &p.Other); err != nil || !is {
		return nil, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT id, label FROM poll_options WHERE post_id = ? ORDER BY position, id`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	p.Options = []PollOption{}
	for rows.Next() {
		var o PollOption
		if err := rows.Scan(&o.ID, &o.Label); err != nil {
			return nil, err
		}
		p.Options = append(p.Options, o)
	}
	return &p, rows.Err()
}

// Vote는 member의 투표를 저장한다(다시 부르면 고른 것을 바꾼다).
// 대상자가 모두 응답하면 글을 완료(done)로 바꾸고 completed=true를 돌려준다.
func (s *Store) Vote(ctx context.Context, p Post, member string, choices []int64, other string) (completed bool, err error) {
	if err := canRespond(p, member); err != nil {
		return false, err
	}
	if p.Poll == nil {
		return false, invalid("투표가 아닌 Todo예요. '완료했어요'를 눌러 주세요")
	}
	other = strings.TrimSpace(other)
	if other != "" && !p.Poll.Other {
		return false, invalid("이 투표는 '기타' 답을 받지 않아요")
	}
	if utf8.RuneCountInString(other) > MaxOtherAnswer {
		return false, invalid("'기타' 답은 %d자까지 쓸 수 있어요", MaxOtherAnswer)
	}
	slices.Sort(choices)
	choices = slices.Compact(choices)
	for _, c := range choices {
		if !slices.ContainsFunc(p.Poll.Options, func(o PollOption) bool { return o.ID == c }) {
			return false, invalid("없는 선택지예요. 화면을 새로 고친 뒤 다시 골라 주세요")
		}
	}
	n := len(choices)
	if other != "" {
		n++
	}
	switch {
	case n == 0:
		return false, invalid("선택지를 골라 주세요")
	case n > 1 && !p.Poll.Multi:
		return false, invalid("하나만 골라 주세요")
	}

	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	now := s.now()
	var canon string
	if err := tx.QueryRowContext(ctx, `SELECT id FROM members WHERE id = ? COLLATE NOCASE AND active = 1`, member).Scan(&canon); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return false, ErrForbidden
		}
		return false, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO responses (post_id, member_id, memo, other, by, responded_at) VALUES (?, ?, '', ?, 'self', ?)
		ON CONFLICT (post_id, member_id) DO UPDATE SET other = excluded.other`, p.ID, canon, other, now); err != nil {
		return false, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM poll_votes WHERE post_id = ? AND member_id = ?`, p.ID, canon); err != nil {
		return false, err
	}
	for _, c := range choices {
		if _, err := tx.ExecContext(ctx, `INSERT INTO poll_votes (post_id, member_id, option_id) VALUES (?, ?, ?)`, p.ID, canon, c); err != nil {
			return false, err
		}
	}
	if completed, err = completeIfAll(ctx, tx, p, now); err != nil {
		return false, err
	}
	return completed, tx.Commit()
}

// completeIfAll은 대상자가 모두 응답했으면 글을 완료로 바꾼다.
func completeIfAll(ctx context.Context, tx *sql.Tx, p Post, now int64) (bool, error) {
	var done, total int
	var fixed bool
	if err := tx.QueryRowContext(ctx, `SELECT `+sqlDoneCount+`, `+sqlTargetCount+`, p.targets_fixed FROM posts p WHERE p.id = ?`, p.ID).
		Scan(&done, &total, &fixed); err != nil {
		return false, err
	}
	if total > 0 && done >= total {
		return true, complete(ctx, tx, p.ID, p.TargetType, fixed, now)
	}
	return false, nil
}

// PollResult는 글 p의 투표 결과다. me는 보는 사람(내가 고른 것 표시용, 없으면 "").
func (s *Store) PollResult(ctx context.Context, p Post, me string) (*PollResult, error) {
	if p.Poll == nil {
		return nil, nil
	}
	out := &PollResult{Options: []OptionResult{}, Others: []OtherAnswer{}, Mine: []int64{}}
	idx := map[int64]int{}
	for i, o := range p.Poll.Options {
		idx[o.ID] = i
		r := OptionResult{ID: o.ID, Label: o.Label}
		if !p.Poll.Anonymous {
			r.Voters = []Person{}
		}
		out.Options = append(out.Options, r)
	}
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM responses WHERE post_id = ?`, p.ID).Scan(&out.Voters); err != nil {
		return nil, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT v.option_id, m.id, m.name, m.active FROM poll_votes v JOIN members m ON m.id = v.member_id
		JOIN responses r ON r.post_id = v.post_id AND r.member_id = v.member_id
		WHERE v.post_id = ? ORDER BY r.responded_at, m.name`, p.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var oid int64
		var who Person
		if err := rows.Scan(&oid, &who.ID, &who.Name, &who.Active); err != nil {
			return nil, err
		}
		i, ok := idx[oid]
		if !ok {
			continue
		}
		out.Options[i].Count++
		if !p.Poll.Anonymous {
			out.Options[i].Voters = append(out.Options[i].Voters, who)
		}
		if me != "" && strings.EqualFold(who.ID, me) {
			out.Mine = append(out.Mine, oid)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	orows, err := s.DB.QueryContext(ctx, `SELECT r.other, m.id, m.name, m.active FROM responses r JOIN members m ON m.id = r.member_id
		WHERE r.post_id = ? AND r.other <> '' ORDER BY r.responded_at, m.name`, p.ID)
	if err != nil {
		return nil, err
	}
	defer orows.Close()
	for orows.Next() {
		var a OtherAnswer
		var who Person
		if err := orows.Scan(&a.Text, &who.ID, &who.Name, &who.Active); err != nil {
			return nil, err
		}
		if me != "" && strings.EqualFold(who.ID, me) {
			out.MyOther = a.Text
		}
		if !p.Poll.Anonymous {
			a.Person = &who
		}
		out.Others = append(out.Others, a)
	}
	return out, orows.Err()
}

// memberChoices는 투표 글 id에서 사람마다 고른 선택지 이름이다(선택지 순서대로).
func (s *Store) memberChoices(ctx context.Context, id int64) (map[string][]string, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT v.member_id, o.label FROM poll_votes v JOIN poll_options o ON o.id = v.option_id
		WHERE v.post_id = ? ORDER BY o.position, o.id`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]string{}
	for rows.Next() {
		var m, l string
		if err := rows.Scan(&m, &l); err != nil {
			return nil, err
		}
		out[m] = append(out[m], l)
	}
	return out, rows.Err()
}
