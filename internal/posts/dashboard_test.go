package posts

import (
	"bytes"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"
)

func TestResponsesAndDashboard(t *testing.T) {
	e := newEnv(t)
	now := time.Date(2027, 3, 3, 10, 0, 0, 0, seoul) // 수요일
	e.s.Now = func() time.Time { return now }
	at := func(d time.Duration) *int64 { return ptr(now.Add(d).UnixMilli()) }

	a := e.create(t, "kim", Input{Category: "todo", Title: "전체 Todo", BodyFormat: "html", DueAt: at(48 * time.Hour), TargetType: "all"})
	b := e.create(t, "lee", Input{Category: "todo", Title: "지난 Todo", BodyFormat: "html", DueAt: at(-time.Hour), TargetType: "selected", Targets: []string{"kim", "park"}})
	e.create(t, "lee", Input{Category: "todo", Title: "다음 주", BodyFormat: "html", DueAt: at(7 * 24 * time.Hour), TargetType: "all"})
	e.create(t, "lee", Input{Category: "notice", Title: "공지", BodyFormat: "html", TargetType: "all"})
	e.s.Respond(e.ctx, e.get(t, a), "lee", "올렸어요")

	rs, err := e.s.Responses(e.ctx, a)
	if err != nil {
		t.Fatal(err)
	}
	if len(rs.Done) != 1 || rs.Done[0].ID != "lee" || rs.Done[0].Memo != "올렸어요" || len(rs.Pending) != 2 {
		t.Errorf("응답 = %+v", rs)
	}
	for _, p := range rs.Pending {
		if p.ID == "old" {
			t.Error("비활성 부서원이 미응답자에 있어요")
		}
	}

	d, err := e.s.Dashboard(e.ctx, Viewer{MemberID: "kim"}, DashboardOptions{})
	if err != nil {
		t.Fatal(err)
	}
	// kim: 미완료 Todo 3개(전체, 지난, 다음 주), 마감 지남 1, 이번 주(일요일까지) 남은 마감 1, 공지 1
	if d.Cards != (Cards{Pending: 3, Overdue: 1, DueThisWeek: 1, OpenNotices: 1, OpenTodos: 3}) {
		t.Errorf("카드 = %+v", d.Cards)
	}
	if len(d.DueThisWeek) != 2 || d.DueThisWeek[0].ID != b {
		t.Errorf("이번 주 마감 = %+v", d.DueThisWeek)
	}
	if len(d.Managed) != 1 || d.Managed[0].ID != a || d.ManagedAll {
		t.Errorf("김철수가 관리하는 Todo = %+v", d.Managed)
	}
	// 관리자가 아니면 all=1이어도 자기 글만.
	if d, _ := e.s.Dashboard(e.ctx, Viewer{MemberID: "kim"}, DashboardOptions{All: true}); len(d.Managed) != 1 {
		t.Errorf("관리자 아닌 all = %d", len(d.Managed))
	}
	if d, _ := e.s.Dashboard(e.ctx, Viewer{Admin: true}, DashboardOptions{All: true}); len(d.Managed) != 3 || !d.ManagedAll {
		t.Errorf("관리자 all = %d", len(d.Managed))
	}
	if got := time.UnixMilli(d.WeekEnd).In(seoul); got.Weekday() != time.Monday || got.Day() != 8 || got.Hour() != 0 {
		t.Errorf("주 끝 = %v", got)
	}

	x, err := e.s.ResponsesXLSX(e.ctx, d.Managed)
	if err != nil {
		t.Fatal(err)
	}
	f, err := excelize.OpenReader(bytes.NewReader(x))
	if err != nil {
		t.Fatal(err)
	}
	rows, _ := f.GetRows("요약")
	if len(rows) != 2 || rows[1][1] != "전체 Todo" || rows[1][9] != "김철수, 박민수" {
		t.Errorf("요약 시트 = %v", rows)
	}
	resp, _ := f.GetRows("응답")
	if len(resp) != 4 || resp[1][2] != "이영희" || resp[1][5] != "완료" {
		t.Errorf("응답 시트 = %v", resp)
	}
}

func TestWeekEnd(t *testing.T) {
	for in, want := range map[string]string{
		"2027-03-01 09:00": "2027-03-08", // 월
		"2027-03-07 23:59": "2027-03-08", // 일
		"2027-03-03 00:00": "2027-03-08",
	} {
		tm, _ := time.ParseInLocation("2006-01-02 15:04", in, seoul)
		if got := weekEnd(tm).Format("2006-01-02"); got != want {
			t.Errorf("%s → %s, want %s", in, got, want)
		}
	}
}
