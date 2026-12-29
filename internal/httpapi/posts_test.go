package httpapi

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"mime/multipart"
	"net/http"
	"strings"
	"testing"
)

type postResp struct {
	Post struct {
		ID       int64  `json:"id"`
		Title    string `json:"title"`
		BodyHTML string `json:"bodyHtml"`
		Status   string `json:"status"`
		DueAt    *int64 `json:"dueAt"`
		Targets  []struct {
			ID string `json:"id"`
		} `json:"targets"`
	} `json:"post"`
	CanEdit      bool `json:"canEdit"`
	IsTarget     bool `json:"isTarget"`
	FailedImages []struct {
		Src string `json:"src"`
	} `json:"failedImages"`
}

// 2단계 완료 기준: 대상자만 볼 수 있고, 다른 사람은 고칠 수 없다(403).
func TestPostsPermissions(t *testing.T) {
	env := newTestEnv(t, true)
	admin := newClient(t, env)
	for _, m := range []string{
		`{"id":"boss","name":"부장","isAdmin":true}`, `{"id":"kim","name":"김철수"}`,
		`{"id":"lee","name":"이영희"}`, `{"id":"park","name":"박민수"}`} {
		if s := admin.send("POST", "/api/members", m, nil); s != 201 {
			t.Fatalf("member %s = %d", m, s)
		}
		admin.as = "boss" // 관리자가 생기면 첫 설정이 끝난다
	}
	as := func(id string) *client { c := newClient(t, env); c.as = id; return c }
	kim, lee, park, boss := as("kim"), as("lee"), as("park"), as("boss")

	var created postResp
	body := `{"category":"todo","title":"예산 조사","bodyFormat":"html",
		"bodySource":"<p onclick=\"x\">표 <b>굵게</b><script>alert(1)</script></p><img src=\"cid:a@b\">",
		"dueAt":2000000000000,"targetType":"selected","targets":["lee"],"editors":[],"links":[{"label":"자료","url":"https://example.com"}]}`
	if s := kim.send("POST", "/api/posts", body, &created); s != 201 {
		t.Fatalf("create = %d", s)
	}
	p := created.Post
	if strings.Contains(p.BodyHTML, "script") || strings.Contains(p.BodyHTML, "onclick") || !strings.Contains(p.BodyHTML, "<b>굵게</b>") {
		t.Errorf("소독 = %s", p.BodyHTML)
	}
	if len(created.FailedImages) != 1 || !created.CanEdit {
		t.Errorf("create resp = %+v", created)
	}
	path := fmt.Sprintf("/api/posts/%d", p.ID)

	var got postResp
	if s := lee.get(path, &got); s != 200 || !got.IsTarget || got.CanEdit {
		t.Errorf("대상자 보기 = %d %+v", s, got)
	}
	if s := park.get(path, nil); s != 404 {
		t.Errorf("대상 아닌 사람 보기 = %d, want 404", s)
	}
	var list struct{ Items []map[string]any }
	park.get("/api/posts", &list)
	if len(list.Items) != 0 {
		t.Errorf("대상 아닌 사람 목록 = %v", list)
	}
	edit := strings.Replace(body, "예산 조사", "바꾼 제목", 1)
	if s := lee.send("PUT", path, edit, nil); s != 403 {
		t.Errorf("대상자가 고치기 = %d, want 403", s)
	}
	if s := lee.send("DELETE", path, "", nil); s != 403 {
		t.Errorf("대상자가 지우기 = %d, want 403", s)
	}
	if s := lee.send("PATCH", path+"/due", `{"dueAt":2000000100000}`, nil); s != 403 {
		t.Errorf("대상자가 마감 바꾸기 = %d, want 403", s)
	}
	// 담당자로 넣으면 고칠 수 있다.
	withEditor := strings.Replace(body, `"editors":[]`, `"editors":["park"]`, 1)
	if s := kim.send("PUT", path, withEditor, &got); s != 200 {
		t.Fatalf("글쓴이 고치기 = %d", s)
	}
	if s := park.send("PUT", path, edit, &got); s != 200 || got.Post.Title != "바꾼 제목" {
		t.Errorf("담당자 고치기 = %d %s", s, got.Post.Title)
	}
	if s := boss.send("POST", path+"/status", `{"status":"done"}`, &got); s != 200 || got.Post.Status != "done" {
		t.Errorf("관리자 완료 처리 = %d %s", s, got.Post.Status)
	}
	if s := kim.send("PATCH", path+"/due", `{"dueAt":null}`, nil); s != 400 {
		t.Errorf("Todo 마감 지우기 = %d, want 400", s)
	}
	if s := kim.send("DELETE", path, "", nil); s != 204 {
		t.Errorf("지우기 = %d", s)
	}
	if s := lee.get(path, nil); s != 404 {
		t.Errorf("휴지통 글을 대상자가 보기 = %d", s)
	}
	kim.get("/api/posts?trash=1", &list)
	if len(list.Items) != 1 {
		t.Errorf("휴지통 = %v", list)
	}
	if s := kim.send("POST", path+"/restore", "", &got); s != 200 || got.Post.Status != "done" {
		t.Errorf("되살리기 = %d %s", s, got.Post.Status)
	}

	// 명단 밖 사람은 글을 쓸 수 없다.
	if s := newClient(t, env).send("POST", "/api/posts", body, nil); s != 401 {
		t.Errorf("명단 밖 글쓰기 = %d", s)
	}
}

func TestUploadAndPreview(t *testing.T) {
	env := newTestEnv(t, true)
	admin := newClient(t, env)
	admin.send("POST", "/api/members", `{"id":"kim","name":"김철수","isAdmin":true}`, nil)
	kim := newClient(t, env)
	kim.as = "kim"

	var img bytes.Buffer
	png.Encode(&img, image.NewRGBA(image.Rect(0, 0, 5, 5)))
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, _ := mw.CreateFormFile("file", "clip.png")
	fw.Write(img.Bytes())
	mw.Close()
	var u struct {
		URL   string `json:"url"`
		Width int    `json:"width"`
	}
	if s := kim.do("POST", "/api/uploads", &buf, mw.FormDataContentType(), &u); s != 201 || u.Width != 5 {
		t.Fatalf("upload = %d %+v", s, u)
	}
	resp, err := http.Get(env.URL + u.URL)
	if err != nil || resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "image/png" {
		t.Errorf("GET %s = %v %v", u.URL, resp.StatusCode, err)
	}
	var pv struct{ HTML string }
	if s := kim.send("POST", "/api/content/preview", `{"format":"md","source":"**굵게**"}`, &pv); s != 200 || !strings.Contains(pv.HTML, "<strong>굵게</strong>") {
		t.Errorf("preview = %d %q", s, pv.HTML)
	}
	// 모르는 사람은 올릴 수 없다.
	stranger := newClient(t, env)
	if s := stranger.do("POST", "/api/uploads", strings.NewReader(""), "multipart/form-data; boundary=x", nil); s != 401 {
		t.Errorf("모르는 사람 업로드 = %d", s)
	}
}

// 3단계: 대상자가 '완료했어요'를 누르면 현황 숫자가 바뀌고, 모두 누르면 글이 완료된다.
func TestResponses(t *testing.T) {
	env := newTestEnv(t, true)
	admin := newClient(t, env)
	for _, m := range []string{`{"id":"boss","name":"부장","isAdmin":true}`, `{"id":"kim","name":"김철수"}`, `{"id":"lee","name":"이영희"}`} {
		if s := admin.send("POST", "/api/members", m, nil); s != 201 {
			t.Fatalf("member %s = %d", m, s)
		}
		admin.as = "boss"
	}
	as := func(id string) *client { c := newClient(t, env); c.as = id; return c }
	kim, lee, boss := as("kim"), as("lee"), as("boss")

	var p struct {
		Post struct {
			ID     int64  `json:"id"`
			Status string `json:"status"`
		} `json:"post"`
		Progress   *struct{ Done, Total int } `json:"progress"`
		MyResponse *struct {
			Memo string `json:"memo"`
		} `json:"myResponse"`
	}
	body := `{"category":"todo","title":"제출","bodyFormat":"html","bodySource":"","dueAt":4000000000000,
		"targetType":"selected","targets":["kim","lee"],"editors":[],"links":[]}`
	if s := boss.send("POST", "/api/posts", body, &p); s != 201 || p.Progress == nil || p.Progress.Total != 2 {
		t.Fatalf("만들기 = %d %+v", s, p.Progress)
	}
	path := fmt.Sprintf("/api/posts/%d/response", p.Post.ID)
	if s := boss.send("PUT", path, `{"memo":""}`, nil); s != 403 {
		t.Errorf("대상 아닌 관리자 응답 = %d, want 403", s)
	}
	if s := kim.send("PUT", path, `{"memo":"제출했어요"}`, &p); s != 200 || p.Progress.Done != 1 || p.MyResponse == nil || p.MyResponse.Memo != "제출했어요" {
		t.Errorf("김철수 응답 = %d %+v %+v", s, p.Progress, p.MyResponse)
	}
	var list struct {
		Items []struct {
			DoneCount   int `json:"doneCount"`
			TargetCount int `json:"targetCount"`
		}
	}
	lee.get("/api/posts?view=mine&pending=1", &list)
	if len(list.Items) != 1 || list.Items[0].DoneCount != 1 || list.Items[0].TargetCount != 2 {
		t.Errorf("이영희 미완료 목록 = %+v", list.Items)
	}
	if s := lee.send("PUT", path, `{"memo":""}`, &p); s != 200 || p.Post.Status != "done" {
		t.Errorf("모두 완료 = %d %s", s, p.Post.Status)
	}
	if s := lee.send("DELETE", path, "", nil); s != 400 {
		t.Errorf("완료된 글 응답 취소 = %d, want 400", s)
	}
}

// 4단계: 응답 현황은 글쓴이·담당자·관리자만, 대상자는 403.
func TestResponsesListPermission(t *testing.T) {
	env := newTestEnv(t, true)
	admin := newClient(t, env)
	for _, m := range []string{`{"id":"boss","name":"부장","isAdmin":true}`, `{"id":"kim","name":"김철수"}`, `{"id":"lee","name":"이영희"}`} {
		if s := admin.send("POST", "/api/members", m, nil); s != 201 {
			t.Fatalf("member %s = %d", m, s)
		}
		admin.as = "boss"
	}
	as := func(id string) *client { c := newClient(t, env); c.as = id; return c }
	kim, lee, boss := as("kim"), as("lee"), as("boss")
	var p struct {
		Post struct{ ID int64 } `json:"post"`
	}
	body := `{"category":"todo","title":"제출","bodyFormat":"html","bodySource":"","dueAt":4000000000000,
		"targetType":"selected","targets":["lee"],"editors":[],"links":[]}`
	if s := kim.send("POST", "/api/posts", body, &p); s != 201 {
		t.Fatal(s)
	}
	path := fmt.Sprintf("/api/posts/%d/responses", p.Post.ID)
	var rs struct {
		Done, Pending []struct{ ID string }
	}
	if s := kim.get(path, &rs); s != 200 || len(rs.Pending) != 1 || rs.Pending[0].ID != "lee" {
		t.Errorf("글쓴이 = %d %+v", s, rs)
	}
	if s := lee.get(path, nil); s != 403 {
		t.Errorf("대상자 = %d, want 403", s)
	}
	if s := boss.get(path+".xlsx", nil); s != 200 {
		t.Errorf("관리자 엑셀 = %d", s)
	}
	var d struct {
		Cards   struct{ Pending int }
		Managed []struct{ ID int64 }
	}
	if s := lee.get("/api/dashboard", &d); s != 200 || d.Cards.Pending != 1 || len(d.Managed) != 0 {
		t.Errorf("이영희 대시보드 = %d %+v", s, d)
	}
	if s := kim.get("/api/dashboard/export.xlsx", nil); s != 200 {
		t.Errorf("대시보드 엑셀 = %d", s)
	}
}
