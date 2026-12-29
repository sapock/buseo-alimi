package posts

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func (e env) get(t *testing.T, id int64) Post {
	t.Helper()
	p, err := e.s.Get(e.ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestRespondCompletesWhenAllDone(t *testing.T) {
	e := newEnv(t)
	id := e.create(t, "kim", Input{Category: "todo", Title: "제출", BodyFormat: "html", DueAt: ptr(4000000000000), TargetType: "all"})
	// 활성 부서원 3명(kim, lee, park). old는 비활성이라 빠진다.
	if pr, _ := e.s.Progress(e.ctx, id); pr != (Progress{0, 3}) {
		t.Fatalf("처음 현황 = %+v", pr)
	}
	if _, err := e.s.Respond(e.ctx, e.get(t, id), "old", ""); !errors.Is(err, ErrForbidden) {
		t.Errorf("비활성 부서원 응답 = %v", err)
	}
	for i, m := range []string{"KIM", "lee"} {
		done, err := e.s.Respond(e.ctx, e.get(t, id), m, "메모"+m)
		if err != nil || done {
			t.Fatalf("%d 응답 = %v %v", i, done, err)
		}
	}
	// 다시 누르면 메모만 바뀐다.
	if _, err := e.s.Respond(e.ctx, e.get(t, id), "lee", "고친 메모"); err != nil {
		t.Fatal(err)
	}
	if r, _ := e.s.MyResponse(e.ctx, id, "LEE"); r == nil || r.Memo != "고친 메모" {
		t.Errorf("내 응답 = %+v", r)
	}
	if pr, _ := e.s.Progress(e.ctx, id); pr != (Progress{2, 3}) {
		t.Errorf("현황 = %+v", pr)
	}
	if err := e.s.Unrespond(e.ctx, e.get(t, id), "lee"); err != nil {
		t.Fatal(err)
	}
	if pr, _ := e.s.Progress(e.ctx, id); pr != (Progress{1, 3}) {
		t.Errorf("취소 뒤 현황 = %+v", pr)
	}
	e.s.Respond(e.ctx, e.get(t, id), "lee", "")
	done, err := e.s.Respond(e.ctx, e.get(t, id), "park", "")
	if err != nil || !done {
		t.Fatalf("마지막 응답 = %v %v", done, err)
	}
	p := e.get(t, id)
	if p.Status != StatusDone || len(p.Targets) != 3 {
		t.Errorf("모두 완료 뒤 = %s, 대상 %d명", p.Status, len(p.Targets))
	}
	// 완료된 글은 응답을 바꿀 수 없다.
	if err := e.s.Unrespond(e.ctx, p, "park"); err == nil {
		t.Error("완료된 글 응답 취소가 됐어요")
	}
	// 공지는 응답 없음.
	n := e.create(t, "kim", Input{Category: "notice", Title: "공지", BodyFormat: "html", TargetType: "all"})
	if _, err := e.s.Respond(e.ctx, e.get(t, n), "lee", ""); err == nil {
		t.Error("공지에 응답이 됐어요")
	}
	// 대상 아닌 사람.
	sel := e.create(t, "kim", Input{Category: "todo", Title: "이영희만", BodyFormat: "html", DueAt: ptr(4000000000000), TargetType: "selected", Targets: []string{"lee"}})
	if _, err := e.s.Respond(e.ctx, e.get(t, sel), "park", ""); !errors.Is(err, ErrForbidden) {
		t.Errorf("대상 아닌 사람 응답 = %v", err)
	}
	if _, err := e.s.Respond(e.ctx, e.get(t, sel), "lee", strings.Repeat("가", MaxMemo+1)); err == nil {
		t.Error("긴 메모가 저장됐어요")
	}
}

func TestAutoTransition(t *testing.T) {
	e := newEnv(t)
	now := time.Date(2027, 3, 1, 9, 0, 0, 0, time.UTC)
	e.s.Now = func() time.Time { return now }
	at := func(d time.Duration) *int64 { return ptr(now.Add(d).UnixMilli()) }

	todoOld := e.create(t, "kim", Input{Category: "todo", Title: "마감 8일 지남", BodyFormat: "html", DueAt: at(-8 * 24 * time.Hour), TargetType: "all"})
	todoNew := e.create(t, "kim", Input{Category: "todo", Title: "마감 6일 지남", BodyFormat: "html", DueAt: at(-6 * 24 * time.Hour), TargetType: "all"})
	noticeDue := e.create(t, "kim", Input{Category: "notice", Title: "마감 지난 공지", BodyFormat: "html", DueAt: at(-time.Hour), TargetType: "all"})
	noticeOpen := e.create(t, "kim", Input{Category: "notice", Title: "마감 남은 공지", BodyFormat: "html", DueAt: at(time.Hour), TargetType: "all"})
	e.s.Now = func() time.Time { return now.Add(-31 * 24 * time.Hour) }
	noticeAge := e.create(t, "kim", Input{Category: "notice", Title: "오래된 공지", BodyFormat: "html", TargetType: "all"})
	e.s.Now = func() time.Time { return now }

	ch, err := e.s.AutoTransition(e.ctx)
	if err != nil {
		t.Fatal(err)
	}
	got := map[int64]string{}
	for _, c := range ch {
		got[c.ID] = c.Reason
	}
	if got[todoOld] != "todo_overdue" || got[noticeDue] != "notice_due" || got[noticeAge] != "notice_age" || len(got) != 3 {
		t.Errorf("자동 완료 = %v", got)
	}
	for _, id := range []int64{todoNew, noticeOpen} {
		if p := e.get(t, id); p.Status != StatusOpen {
			t.Errorf("%s = %s, want open", p.Title, p.Status)
		}
	}
	if p := e.get(t, todoOld); len(p.Targets) != 3 {
		t.Errorf("자동 완료 때 대상 고정 = %d명", len(p.Targets))
	}
	// 다시 열면 곧바로 다시 닫히므로 막는다.
	if err := e.s.SetStatus(e.ctx, todoOld, StatusOpen); err == nil {
		t.Error("마감 지난 Todo를 다시 열었어요")
	}
	// 마감을 바꾸면 다시 열 수 있다.
	if err := e.s.SetDue(e.ctx, todoOld, at(24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := e.s.SetStatus(e.ctx, todoOld, StatusOpen); err != nil {
		t.Errorf("마감 바꾼 뒤 다시 열기 = %v", err)
	}

	// 완료 31일 뒤 → 보관.
	e.s.Now = func() time.Time { return now.Add(31 * 24 * time.Hour) }
	ch, err = e.s.AutoTransition(e.ctx)
	if err != nil {
		t.Fatal(err)
	}
	if p := e.get(t, noticeDue); p.Status != StatusArchived {
		t.Errorf("보관 = %s (%v)", p.Status, ch)
	}
	// 기본 목록에는 보관 글이 없고, status=archived로 본다.
	l, _ := e.s.List(e.ctx, Viewer{MemberID: "lee"}, ListOptions{Status: StatusArchived})
	if l.Total != 2 { // 마감 지난 공지, 오래된 공지(다시 연 Todo는 빠짐)
		t.Errorf("보관 목록 = %d", l.Total)
	}
}

func TestListFilters(t *testing.T) {
	e := newEnv(t)
	now := time.Now()
	past, future := ptr(now.Add(-time.Hour).UnixMilli()), ptr(now.Add(48*time.Hour).UnixMilli())
	a := e.create(t, "kim", Input{Category: "todo", Title: "예산 조사서 제출", BodyFormat: "html", BodySource: "<p>장비 금액</p>", DueAt: past, TargetType: "all"})
	e.create(t, "lee", Input{Category: "notice", Title: "대청소 안내", BodyFormat: "html", BodySource: "<p>회의실</p>", DueAt: future, TargetType: "all"})
	e.create(t, "park", Input{Category: "todo", Title: "박민수 혼자", BodyFormat: "html", DueAt: future, TargetType: "selected", Targets: []string{"park"}})
	e.s.Respond(e.ctx, e.get(t, a), "lee", "")

	titles := func(v Viewer, o ListOptions) string {
		t.Helper()
		l, err := e.s.List(e.ctx, v, o)
		if err != nil {
			t.Fatal(err)
		}
		var s []string
		for _, x := range l.Items {
			s = append(s, x.Title)
		}
		return strings.Join(s, ",")
	}
	lee, kim := Viewer{MemberID: "lee"}, Viewer{MemberID: "kim"}
	cases := []struct {
		name string
		v    Viewer
		o    ListOptions
		want string
	}{
		{"이영희 미완료", lee, ListOptions{Pending: true}, ""},
		{"김철수 미완료", kim, ListOptions{Pending: true}, "예산 조사서 제출"},
		{"마감 지남", kim, ListOptions{Overdue: true}, "예산 조사서 제출"},
		{"공지만", kim, ListOptions{Category: CategoryNotice}, "대청소 안내"},
		{"내가 쓴 글", lee, ListOptions{View: ViewAuthored}, "대청소 안내"},
		{"나에게(박민수 글 제외)", kim, ListOptions{View: ViewMine}, "예산 조사서 제출,대청소 안내"},
		{"글쓴이", kim, ListOptions{Author: "LEE"}, "대청소 안내"},
		{"검색 세 글자(본문)", kim, ListOptions{Q: "회의실"}, "대청소 안내"},
		{"검색 두 글자", kim, ListOptions{Q: "장비"}, "예산 조사서 제출"},
		{"등록 오래된 순", kim, ListOptions{Sort: SortCreatedAsc}, "예산 조사서 제출,대청소 안내"},
		{"등록 최신 순", kim, ListOptions{Sort: SortCreatedDesc}, "대청소 안내,예산 조사서 제출"},
		{"한 쪽 1개", kim, ListOptions{Limit: 1, Offset: 1}, "대청소 안내"},
	}
	for _, c := range cases {
		if got := titles(c.v, c.o); got != c.want {
			t.Errorf("%s = %q, want %q", c.name, got, c.want)
		}
	}
	l, _ := e.s.List(e.ctx, kim, ListOptions{Category: CategoryTodo})
	x := l.Items[0]
	if x.TargetCount != 3 || x.DoneCount != 1 || x.MyRespondedAt != nil || l.Total != 1 {
		t.Errorf("Todo 줄 = %+v total=%d", x, l.Total)
	}
	l, _ = e.s.List(e.ctx, lee, ListOptions{Category: CategoryTodo})
	if l.Items[0].MyRespondedAt == nil {
		t.Error("이영희 내 완료 시각이 없어요")
	}
}
