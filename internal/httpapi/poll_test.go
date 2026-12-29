package httpapi

import (
	"fmt"
	"strings"
	"testing"
)

type pollView struct {
	Post struct {
		ID     int64  `json:"id"`
		Status string `json:"status"`
		Poll   *struct {
			Anonymous bool `json:"anonymous"`
			Options   []struct {
				ID    int64  `json:"id"`
				Label string `json:"label"`
			} `json:"options"`
		} `json:"poll"`
	} `json:"post"`
	PollResult *struct {
		Voters  int `json:"voters"`
		Options []struct {
			Count  int `json:"count"`
			Voters []struct {
				ID string `json:"id"`
			} `json:"voters"`
		} `json:"options"`
		Mine []int64 `json:"mine"`
	} `json:"pollResult"`
}

func TestPollAPI(t *testing.T) {
	env := newTestEnv(t, true)
	admin := newClient(t, env)
	for _, m := range []string{`{"id":"boss","name":"부장","isAdmin":true}`, `{"id":"kim","name":"김철수"}`, `{"id":"lee","name":"이영희"}`} {
		if s := admin.send("POST", "/api/members", m, nil); s != 201 {
			t.Fatalf("member = %d", s)
		}
		admin.as = "boss"
	}
	as := func(id string) *client { c := newClient(t, env); c.as = id; return c }
	kim, lee := as("kim"), as("lee")

	for _, anon := range []bool{false, true} {
		var created pollView
		body := fmt.Sprintf(`{"category":"todo","title":"회식","bodyFormat":"html","bodySource":"","dueAt":4000000000000,
			"targetType":"selected","targets":["kim","lee"],"editors":[],"links":[],
			"poll":{"multi":false,"anonymous":%v,"other":false,"options":[{"id":0,"label":"목"},{"id":0,"label":"금"}]}}`, anon)
		if s := kim.send("POST", "/api/posts", body, &created); s != 201 || created.Post.Poll == nil {
			t.Fatalf("create = %d %+v", s, created)
		}
		path := fmt.Sprintf("/api/posts/%d", created.Post.ID)
		fri := created.Post.Poll.Options[1].ID
		if s := lee.send("PUT", path+"/response", `{"memo":""}`, nil); s != 400 {
			t.Errorf("선택 없이 = %d", s)
		}
		var v pollView
		if s := lee.send("PUT", path+"/response", fmt.Sprintf(`{"choices":[%d]}`, fri), &v); s != 200 {
			t.Fatalf("투표 = %d", s)
		}
		if v.PollResult == nil || v.PollResult.Voters != 1 || v.PollResult.Options[1].Count != 1 || len(v.PollResult.Mine) != 1 {
			t.Errorf("투표 뒤 결과 = %+v", v.PollResult)
		}
		// 결과는 아직 투표하지 않은 사람에게도 보인다.
		var kv pollView
		kim.get(path, &kv)
		if kv.PollResult == nil || kv.PollResult.Options[1].Count != 1 || len(kv.PollResult.Mine) != 0 {
			t.Errorf("다른 사람이 보는 결과 = %+v", kv.PollResult)
		}
		if anon == (kv.PollResult.Options[1].Voters != nil) {
			t.Errorf("익명=%v인데 고른 사람 = %+v", anon, kv.PollResult.Options[1].Voters)
		}
		var rs struct {
			Done []struct {
				ID      string   `json:"id"`
				Choices []string `json:"choices"`
			} `json:"done"`
			Pending []struct{} `json:"pending"`
		}
		kim.get(path+"/responses", &rs)
		if len(rs.Done) != 1 || len(rs.Pending) != 1 || (anon != (rs.Done[0].Choices == nil)) {
			t.Errorf("응답 명단 = %+v", rs)
		}
		if s := kim.send("PUT", path+"/response", fmt.Sprintf(`{"choices":[%d]}`, fri), &v); s != 200 || v.Post.Status != "done" {
			t.Errorf("마지막 투표 = %d %s", s, v.Post.Status)
		}
	}
	// 공지에는 투표를 붙일 수 없다.
	notice := `{"category":"notice","title":"공지","bodyFormat":"html","bodySource":"","targetType":"all","targets":[],"editors":[],"links":[],
		"poll":{"options":[{"label":"a"},{"label":"b"}]}}`
	var e struct {
		Error struct{ Message string } `json:"error"`
	}
	if s := kim.send("POST", "/api/posts", notice, &e); s != 400 || !strings.Contains(e.Error.Message, "Todo") {
		t.Errorf("공지 투표 = %d %+v", s, e)
	}
}
