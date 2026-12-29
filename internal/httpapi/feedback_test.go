package httpapi

import "testing"

func TestFeedback(t *testing.T) {
	env := newTestEnv(t, true)
	admin := newClient(t, env)
	for _, m := range []string{`{"id":"boss","name":"부장","isAdmin":true}`, `{"id":"kim","name":"김철수"}`} {
		if s := admin.send("POST", "/api/members", m, nil); s != 201 {
			t.Fatalf("member %s = %d", m, s)
		}
		admin.as = "boss"
	}
	kim := newClient(t, env)
	kim.as = "kim"
	boss := newClient(t, env)
	boss.as = "boss"

	if s := kim.send("POST", "/api/feedback", `{"message":"  ","page":"/"}`, nil); s != 400 {
		t.Errorf("빈 의견 = %d", s)
	}
	var created struct{ ID int64 }
	if s := kim.send("POST", "/api/feedback", `{"message":"마감 알림이 있으면 좋겠어요","page":"/posts/3"}`, &created); s != 201 || created.ID == 0 {
		t.Fatalf("의견 보내기 = %d", s)
	}
	if s := kim.get("/api/admin/feedback", nil); s != 403 {
		t.Errorf("일반 부서원 목록 = %d, want 403", s)
	}
	var list struct {
		Items []struct {
			ID      int64
			Name    *string
			Page    string
			Message string
			Status  string
		}
		Counts struct{ New, Done int }
	}
	if s := boss.get("/api/admin/feedback", &list); s != 200 || len(list.Items) != 1 || list.Counts.New != 1 ||
		list.Items[0].Name == nil || *list.Items[0].Name != "김철수" || list.Items[0].Page != "/posts/3" {
		t.Fatalf("목록 = %d %+v", s, list)
	}
	if s := boss.send("PATCH", "/api/admin/feedback/1", `{"status":"done","note":"8단계에서"}`, nil); s != 204 {
		t.Errorf("상태 바꾸기 = %d", s)
	}
	if s := boss.send("PATCH", "/api/admin/feedback/1", `{"status":"x"}`, nil); s != 400 {
		t.Errorf("잘못된 상태 = %d", s)
	}
	boss.get("/api/admin/feedback", &list)
	if list.Counts.Done != 1 || list.Items[0].Status != "done" {
		t.Errorf("바꾼 뒤 = %+v", list)
	}
	if s := boss.get("/api/admin/feedback.xlsx", nil); s != 200 {
		t.Errorf("엑셀 = %d", s)
	}
}
