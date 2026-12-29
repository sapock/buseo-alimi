package posts

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/xuri/excelize/v2"
)

// Respondent는 대상자 한 명의 응답 상태다.
type Respondent struct {
	Person
	Group       string `json:"group"`
	Memo        string `json:"memo"`
	RespondedAt *int64 `json:"respondedAt"` // 아직이면 null
	By          string `json:"by,omitempty"`
	// 투표 Todo(익명이 아닐 때)만: 고른 선택지와 '기타' 답.
	Choices []string `json:"choices,omitempty"`
	Other   string   `json:"other,omitempty"`
}

// Responses는 Todo 하나의 완료자·미응답자다(글쓴이·담당자·관리자만 본다).
type Responses struct {
	Done      []Respondent `json:"done"`    // 완료 시각 순
	Pending   []Respondent `json:"pending"` // 이름 순
	Poll      bool         `json:"poll"`
	Anonymous bool         `json:"anonymous"` // 익명 투표면 Choices·Other를 비운다
}

// Responses는 글 id의 대상자를 완료자와 미응답자로 나눈다.
// 대상 범위는 완료 현황 숫자(Progress)와 같다.
func (s *Store) Responses(ctx context.Context, id int64) (Responses, error) {
	var tt string
	var fixed, poll, anon bool
	if err := s.DB.QueryRowContext(ctx, `SELECT target_type, targets_fixed, poll, poll_anonymous FROM posts WHERE id = ?`, id).
		Scan(&tt, &fixed, &poll, &anon); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Responses{}, ErrNotFound
		}
		return Responses{}, err
	}
	cond := `m.active = 1`
	args := []any{id}
	if tt != TargetAll || fixed {
		cond = `EXISTS (SELECT 1 FROM post_targets t WHERE t.post_id = ? AND t.member_id = m.id) AND (? OR m.active = 1)`
		args = append(args, id, fixed)
	}
	var choices map[string][]string
	if poll && !anon {
		var err error
		if choices, err = s.memberChoices(ctx, id); err != nil {
			return Responses{}, err
		}
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT m.id, m.name, m.active, COALESCE(m.group_name, ''), COALESCE(r.memo, ''), r.responded_at, COALESCE(r.by, ''),
		COALESCE(r.other, '')
		FROM members m LEFT JOIN responses r ON r.post_id = ? AND r.member_id = m.id
		WHERE `+cond+` ORDER BY r.responded_at IS NULL, r.responded_at, m.name`, args...)
	if err != nil {
		return Responses{}, err
	}
	defer rows.Close()
	out := Responses{Done: []Respondent{}, Pending: []Respondent{}, Poll: poll, Anonymous: poll && anon}
	for rows.Next() {
		var x Respondent
		if err := rows.Scan(&x.ID, &x.Name, &x.Active, &x.Group, &x.Memo, &x.RespondedAt, &x.By, &x.Other); err != nil {
			return Responses{}, err
		}
		if out.Anonymous {
			x.Other = ""
		} else {
			x.Choices = choices[x.ID]
		}
		if x.RespondedAt != nil {
			out.Done = append(out.Done, x)
		} else {
			out.Pending = append(out.Pending, x)
		}
	}
	return out, rows.Err()
}

// Cards는 대시보드 숫자 카드다(나를 대상으로 한 진행 중 글 기준).
type Cards struct {
	Pending     int `json:"pending"`     // 내가 아직 완료하지 않은 Todo
	Overdue     int `json:"overdue"`     // 그중 마감 지남
	DueThisWeek int `json:"dueThisWeek"` // 그중 이번 주(일요일까지) 마감
	OpenNotices int `json:"openNotices"` // 진행 중 공지
	OpenTodos   int `json:"openTodos"`   // 진행 중 Todo(완료 여부 상관없이)
}

// Dashboard는 대시보드 한 화면이다.
type Dashboard struct {
	Cards       Cards     `json:"cards"`
	DueThisWeek []Summary `json:"dueThisWeek"` // 내 미완료 Todo 중 이번 주 마감(지난 것 포함), 마감순
	Managed     []Summary `json:"managed"`     // 응답 현황을 볼 수 있는 Todo(마감순)
	ManagedAll  bool      `json:"managedAll"`  // Managed가 모든 글인지(관리자)
	WeekEnd     int64     `json:"weekEnd"`
}

var seoul = func() *time.Location {
	if l, err := time.LoadLocation("Asia/Seoul"); err == nil {
		return l
	}
	return time.FixedZone("KST", 9*3600)
}()

// weekEnd는 t가 속한 주(월~일)가 끝나는 시각(다음 월요일 0시, 서울)이다.
func weekEnd(t time.Time) time.Time {
	t = t.In(seoul)
	d := (8 - int(t.Weekday())) % 7
	if d == 0 {
		d = 7
	}
	y, m, day := t.Date()
	return time.Date(y, m, day+d, 0, 0, 0, 0, seoul)
}

// DashboardOptions는 대시보드 조건이다.
type DashboardOptions struct {
	Status string // 응답 현황 표: open(기본) | done
	All    bool   // 관리자가 모든 Todo를 볼지(관리자가 아니면 무시)
}

// Dashboard는 v의 대시보드다.
func (s *Store) Dashboard(ctx context.Context, v Viewer, opt DashboardOptions) (Dashboard, error) {
	now := s.now()
	end := weekEnd(time.UnixMilli(now)).UnixMilli()
	out := Dashboard{DueThisWeek: []Summary{}, WeekEnd: end}

	mine, err := s.List(ctx, v, ListOptions{View: ViewMine, Status: StatusOpen, Limit: 200})
	if err != nil {
		return out, err
	}
	for _, p := range mine.Items {
		if p.Category == CategoryNotice {
			out.Cards.OpenNotices++
			continue
		}
		out.Cards.OpenTodos++
		if p.MyRespondedAt != nil {
			continue
		}
		out.Cards.Pending++
		if p.DueAt != nil && *p.DueAt < now {
			out.Cards.Overdue++
		}
		if p.DueAt != nil && *p.DueAt < end {
			if *p.DueAt >= now {
				out.Cards.DueThisWeek++
			}
			out.DueThisWeek = append(out.DueThisWeek, p)
		}
	}

	status := opt.Status
	if status != StatusDone {
		status = StatusOpen
	}
	view := ViewAuthored
	if v.Admin && opt.All {
		view, out.ManagedAll = ViewAll, true
	}
	sort := SortDue
	if status == StatusDone {
		sort = SortUpdated
	}
	managed, err := s.List(ctx, v, ListOptions{View: view, Category: CategoryTodo, Status: status, Sort: sort, Limit: 200})
	if err != nil {
		return out, err
	}
	out.Managed = managed.Items
	return out, nil
}

// ResponsesXLSX는 Todo들의 응답 현황 엑셀이다.
// 첫 시트 '요약'은 Todo마다 한 줄, 둘째 시트 '응답'은 대상자마다 한 줄.
func (s *Store) ResponsesXLSX(ctx context.Context, todos []Summary) ([]byte, error) {
	f := excelize.NewFile()
	defer f.Close()
	head, err := f.NewStyle(&excelize.Style{
		Font: &excelize.Font{Bold: true},
		Fill: excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"DCE6F1"}},
	})
	if err != nil {
		return nil, err
	}
	pct, _ := f.NewStyle(&excelize.Style{NumFmt: 9})
	fmtTime := func(ms *int64) string {
		if ms == nil {
			return ""
		}
		return time.UnixMilli(*ms).In(seoul).Format("2006-01-02 15:04")
	}
	sheet := func(name string, cols []string, widths []float64) error {
		if name == "요약" {
			if err := f.SetSheetName("Sheet1", name); err != nil {
				return err
			}
		} else if _, err := f.NewSheet(name); err != nil {
			return err
		}
		row := make([]any, len(cols))
		for i, c := range cols {
			row[i] = c
			col, _ := excelize.ColumnNumberToName(i + 1)
			f.SetColWidth(name, col, col, widths[i])
		}
		if err := f.SetSheetRow(name, "A1", &row); err != nil {
			return err
		}
		last, _ := excelize.ColumnNumberToName(len(cols))
		f.SetCellStyle(name, "A1", last+"1", head)
		return f.SetPanes(name, &excelize.Panes{Freeze: true, YSplit: 1, TopLeftCell: "A2", ActivePane: "bottomLeft"})
	}
	if err := sheet("요약", []string{"번호", "제목", "글쓴이", "마감", "상태", "대상", "완료", "미응답", "응답률", "미응답자"},
		[]float64{7, 40, 10, 17, 8, 7, 7, 8, 9, 60}); err != nil {
		return nil, err
	}
	if err := sheet("응답", []string{"번호", "제목", "이름", "ID", "그룹", "상태", "완료 시각", "메모", "투표"},
		[]float64{7, 40, 10, 14, 10, 8, 17, 40, 40}); err != nil {
		return nil, err
	}
	pollSheet := false
	r3 := 2
	status := map[string]string{StatusOpen: "진행 중", StatusDone: "완료", StatusArchived: "보관"}
	r2 := 2
	for i, t := range todos {
		rs, err := s.Responses(ctx, t.ID)
		if err != nil {
			return nil, err
		}
		var names []string
		for _, p := range rs.Pending {
			names = append(names, p.Name)
		}
		total := len(rs.Done) + len(rs.Pending)
		rate := 0.0
		if total > 0 {
			rate = float64(len(rs.Done)) / float64(total)
		}
		author := "시스템"
		if t.Author != nil {
			author = t.Author.Name
		}
		cell, _ := excelize.CoordinatesToCellName(1, i+2)
		if err := f.SetSheetRow("요약", cell, &[]any{t.ID, t.Title, author, fmtTime(t.DueAt), status[t.Status], total,
			len(rs.Done), len(rs.Pending), rate, joinNames(names)}); err != nil {
			return nil, err
		}
		pc, _ := excelize.CoordinatesToCellName(9, i+2)
		f.SetCellStyle("요약", pc, pc, pct)
		for _, list := range [][]Respondent{rs.Done, rs.Pending} {
			for _, p := range list {
				st := "미응답"
				if p.RespondedAt != nil {
					st = "완료"
					if rs.Poll {
						st = "투표함"
					}
				}
				vote := ""
				if rs.Poll && p.RespondedAt != nil {
					if rs.Anonymous {
						vote = "(익명)"
					} else {
						parts := append([]string{}, p.Choices...)
						if p.Other != "" {
							parts = append(parts, "기타: "+p.Other)
						}
						vote = joinNames(parts)
					}
				}
				cell, _ := excelize.CoordinatesToCellName(1, r2)
				if err := f.SetSheetRow("응답", cell, &[]any{t.ID, t.Title, p.Name, p.ID, p.Group, st, fmtTime(p.RespondedAt), p.Memo, vote}); err != nil {
					return nil, err
				}
				r2++
			}
		}
		if rs.Poll {
			post, err := s.Get(ctx, t.ID)
			if err != nil {
				return nil, err
			}
			res, err := s.PollResult(ctx, post, "")
			if err != nil {
				return nil, err
			}
			if !pollSheet {
				if err := sheet("투표 결과", []string{"번호", "제목", "선택지", "표", "투표한 사람 중 비율", "고른 사람"},
					[]float64{7, 40, 30, 7, 12, 60}); err != nil {
					return nil, err
				}
				pollSheet = true
			}
			row := func(label string, n int, who string) error {
				ratio := 0.0
				if res.Voters > 0 {
					ratio = float64(n) / float64(res.Voters)
				}
				cell, _ := excelize.CoordinatesToCellName(1, r3)
				if err := f.SetSheetRow("투표 결과", cell, &[]any{t.ID, t.Title, label, n, ratio, who}); err != nil {
					return err
				}
				pc, _ := excelize.CoordinatesToCellName(5, r3)
				f.SetCellStyle("투표 결과", pc, pc, pct)
				r3++
				return nil
			}
			for _, o := range res.Options {
				var names []string
				for _, v := range o.Voters {
					names = append(names, v.Name)
				}
				if err := row(o.Label, o.Count, joinNames(names)); err != nil {
					return nil, err
				}
			}
			for _, a := range res.Others {
				who := ""
				if a.Person != nil {
					who = a.Person.Name
				}
				if err := row("기타: "+a.Text, 1, who); err != nil {
					return nil, err
				}
			}
		}
	}
	var buf bytes.Buffer
	if _, err := f.WriteTo(&buf); err != nil {
		return nil, fmt.Errorf("엑셀 만들기: %w", err)
	}
	return buf.Bytes(), nil
}

func joinNames(n []string) string {
	out := ""
	for i, s := range n {
		if i > 0 {
			out += ", "
		}
		out += s
	}
	return out
}
