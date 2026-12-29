package posts

import (
	"errors"
	"strings"
	"testing"
)

func pollInput(p *Poll) Input {
	return Input{Category: "todo", Title: "회식 날짜", BodyFormat: "html", DueAt: ptr(4000000000000), TargetType: "all", Poll: p}
}

func TestPollNormalize(t *testing.T) {
	e := newEnv(t)
	cases := []struct {
		in   Input
		want string
	}{
		{Input{Category: "notice", Title: "공지", BodyFormat: "html", TargetType: "all", Poll: &Poll{Options: []PollOption{{Label: "a"}, {Label: "b"}}}}, "Todo에서만"},
		{pollInput(&Poll{Options: []PollOption{{Label: "a"}, {Label: "  "}}}), "두 개 이상"},
		{pollInput(&Poll{Options: []PollOption{{Label: "금요일"}, {Label: " 금요일 "}}}), "두 번"},
		{pollInput(&Poll{Options: []PollOption{{Label: "a"}, {Label: strings.Repeat("가", 101)}}}), "100자"},
	}
	for _, c := range cases {
		err := e.s.Normalize(e.ctx, &c.in)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("Normalize = %v, want %q", err, c.want)
		}
	}
	in := pollInput(&Poll{Options: []PollOption{{Label: " 3/5(목) "}, {Label: ""}, {Label: "3/6  (금)"}}})
	if err := e.s.Normalize(e.ctx, &in); err != nil {
		t.Fatal(err)
	}
	if len(in.Poll.Options) != 2 || in.Poll.Options[0].Label != "3/5(목)" || in.Poll.Options[1].Label != "3/6 (금)" {
		t.Errorf("다듬은 선택지 = %+v", in.Poll.Options)
	}
}

func TestPollVote(t *testing.T) {
	e := newEnv(t)
	id := e.create(t, "kim", pollInput(&Poll{Other: true, Options: []PollOption{{Label: "목"}, {Label: "금"}, {Label: "토"}}}))
	p := e.get(t, id)
	if p.Poll == nil || len(p.Poll.Options) != 3 || p.Poll.Multi {
		t.Fatalf("투표 설정 = %+v", p.Poll)
	}
	thu, fri, sat := p.Poll.Options[0].ID, p.Poll.Options[1].ID, p.Poll.Options[2].ID

	if _, err := e.s.Respond(e.ctx, p, "kim", ""); err == nil {
		t.Error("투표 글에 완료 체크가 됐어요")
	}
	for _, c := range []struct {
		choices []int64
		other   string
		want    string
	}{
		{nil, "", "골라 주세요"},
		{[]int64{thu, fri}, "", "하나만"},
		{[]int64{thu}, "일요일", "하나만"},
		{[]int64{9999}, "", "없는 선택지"},
	} {
		if _, err := e.s.Vote(e.ctx, p, "kim", c.choices, c.other); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("Vote(%v, %q) = %v, want %q", c.choices, c.other, err, c.want)
		}
	}
	if _, err := e.s.Vote(e.ctx, p, "old", []int64{thu}, ""); !errors.Is(err, ErrForbidden) {
		t.Errorf("비활성 투표 = %v", err)
	}
	if _, err := e.s.Vote(e.ctx, p, "kim", []int64{thu}, ""); err != nil {
		t.Fatal(err)
	}
	// 바꾸기
	if _, err := e.s.Vote(e.ctx, p, "KIM", []int64{fri}, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := e.s.Vote(e.ctx, p, "lee", nil, "일요일 저녁"); err != nil {
		t.Fatal(err)
	}
	res, err := e.s.PollResult(e.ctx, e.get(t, id), "kim")
	if err != nil {
		t.Fatal(err)
	}
	if res.Voters != 2 || res.Options[0].Count != 0 || res.Options[1].Count != 1 || res.Options[1].Voters[0].ID != "kim" ||
		len(res.Others) != 1 || res.Others[0].Person.ID != "lee" || len(res.Mine) != 1 || res.Mine[0] != fri {
		t.Errorf("결과 = %+v", res)
	}
	if pr, _ := e.s.Progress(e.ctx, id); pr != (Progress{2, 3}) {
		t.Errorf("현황 = %+v", pr)
	}
	rs, _ := e.s.Responses(e.ctx, id)
	if !rs.Poll || rs.Anonymous || len(rs.Done) != 2 {
		t.Fatalf("응답 명단 = %+v", rs)
	}
	for _, r := range rs.Done {
		if (r.ID == "kim" && (len(r.Choices) != 1 || r.Choices[0] != "금")) || (r.ID == "lee" && r.Other != "일요일 저녁") {
			t.Errorf("응답 %s = %+v", r.ID, r)
		}
	}
	// 고치기: 표가 있는 선택지는 못 지우고, 없는 건 지울 수 있다.
	upd := pollInput(&Poll{Other: true, Options: []PollOption{{ID: thu, Label: "목"}, {ID: sat, Label: "토"}}})
	if err := e.s.Update(e.ctx, id, upd, Body{}); err == nil || !strings.Contains(err.Error(), "표가 있는") {
		t.Errorf("표 있는 선택지 지우기 = %v", err)
	}
	upd = pollInput(&Poll{Other: false, Options: []PollOption{{ID: thu, Label: "목"}, {ID: fri, Label: "금요일"}}})
	if err := e.s.Update(e.ctx, id, upd, Body{}); err == nil || !strings.Contains(err.Error(), "기타") {
		t.Errorf("기타 끄기 = %v", err)
	}
	if err := e.s.Update(e.ctx, id, pollInput(nil), Body{}); err == nil || !strings.Contains(err.Error(), "응답 방식") {
		t.Errorf("완료 체크로 바꾸기 = %v", err)
	}
	upd = pollInput(&Poll{Other: true, Multi: true, Options: []PollOption{{ID: fri, Label: "금요일"}, {ID: thu, Label: "목"}, {Label: "일"}}})
	if err := e.s.Update(e.ctx, id, upd, Body{}); err != nil {
		t.Fatal(err)
	}
	p = e.get(t, id)
	if !p.Poll.Multi || len(p.Poll.Options) != 3 || p.Poll.Options[0].ID != fri || p.Poll.Options[0].Label != "금요일" {
		t.Errorf("고친 투표 = %+v", p.Poll)
	}
	// 여러 개 고르기 + 기타
	if _, err := e.s.Vote(e.ctx, p, "lee", []int64{thu, fri}, "일요일"); err != nil {
		t.Fatal(err)
	}
	upd.Poll.Multi = false
	if err := e.s.Update(e.ctx, id, upd, Body{}); err == nil || !strings.Contains(err.Error(), "여러 개") {
		t.Errorf("여러 개 끄기 = %v", err)
	}
	// 취소하면 표도 빠진다.
	if err := e.s.Unrespond(e.ctx, p, "lee"); err != nil {
		t.Fatal(err)
	}
	res, _ = e.s.PollResult(e.ctx, e.get(t, id), "lee")
	if res.Voters != 1 || len(res.Others) != 0 || len(res.Mine) != 0 || res.Options[1].Count != 0 {
		t.Errorf("취소 뒤 결과 = %+v", res)
	}
	// 모두 투표하면 완료.
	e.s.Vote(e.ctx, p, "lee", []int64{thu}, "")
	done, err := e.s.Vote(e.ctx, p, "park", []int64{thu}, "")
	if err != nil || !done || e.get(t, id).Status != StatusDone {
		t.Errorf("마지막 투표 = %v %v", done, err)
	}
	if _, err := e.s.Vote(e.ctx, e.get(t, id), "park", []int64{fri}, ""); err == nil {
		t.Error("끝난 투표를 바꿨어요")
	}
	b, err := e.s.ResponsesXLSX(e.ctx, []Summary{{ID: id, Title: "회식 날짜", Status: StatusDone}})
	if err != nil || len(b) == 0 {
		t.Errorf("엑셀 = %v", err)
	}
	list, _ := e.s.List(e.ctx, Viewer{MemberID: "kim"}, ListOptions{Status: StatusDone})
	if len(list.Items) != 1 || !list.Items[0].Poll {
		t.Errorf("목록 = %+v", list.Items)
	}
}

func TestPollAnonymous(t *testing.T) {
	e := newEnv(t)
	id := e.create(t, "kim", pollInput(&Poll{Anonymous: true, Other: true, Options: []PollOption{{Label: "찬성"}, {Label: "반대"}}}))
	p := e.get(t, id)
	yes := p.Poll.Options[0].ID
	e.s.Vote(e.ctx, p, "lee", []int64{yes}, "")
	e.s.Vote(e.ctx, p, "park", nil, "잘 모르겠어요")
	res, _ := e.s.PollResult(e.ctx, p, "lee")
	if res.Options[0].Count != 1 || res.Options[0].Voters != nil || res.Others[0].Person != nil || res.Others[0].Text != "잘 모르겠어요" ||
		len(res.Mine) != 1 {
		t.Errorf("익명 결과 = %+v", res)
	}
	rs, _ := e.s.Responses(e.ctx, id)
	if !rs.Anonymous || len(rs.Done) != 2 {
		t.Fatalf("익명 응답 명단 = %+v", rs)
	}
	for _, r := range rs.Done {
		if r.Choices != nil || r.Other != "" {
			t.Errorf("익명인데 고른 것이 보여요: %+v", r)
		}
	}
	in := pollInput(&Poll{Anonymous: false, Other: true, Options: p.Poll.Options})
	if err := e.s.Update(e.ctx, id, in, Body{}); err == nil || !strings.Contains(err.Error(), "익명") {
		t.Errorf("익명 풀기 = %v", err)
	}
}
