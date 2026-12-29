package httpapi

import (
	"bytes"
	"fmt"
	"mime/multipart"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 5단계: 완료 → 백업 파일, 폴더 바꾸기(관리자만), 되살리기.
func TestBackupFlow(t *testing.T) {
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

	if s := kim.get("/api/admin/backup", nil); s != 403 {
		t.Errorf("일반 부서원 백업 설정 = %d, want 403", s)
	}
	if s := kim.get("/api/admin/fs", nil); s != 403 {
		t.Errorf("일반 부서원 폴더 찾아보기 = %d, want 403", s)
	}

	// 관리자가 폴더를 고른다: 상대 경로는 거절, 전체 경로는 시험한 뒤 저장
	if s := boss.send("PUT", "/api/admin/backup", `{"archiveDir":"상대"}`, nil); s != 400 {
		t.Errorf("상대 경로 = %d, want 400", s)
	}
	chosen := filepath.Join(t.TempDir(), "고른 폴더")
	var st struct {
		Archive struct {
			Path   string
			Custom bool
		}
		Pending int
	}
	if s := boss.send("PUT", "/api/admin/backup", fmt.Sprintf(`{"archiveDir":%q}`, chosen), &st); s != 200 || st.Archive.Path != chosen || !st.Archive.Custom {
		t.Fatalf("폴더 고르기 = %d %+v", s, st)
	}
	var l struct {
		Path string
		Dirs []struct{ Name string }
	}
	if s := boss.get("/api/admin/fs?path="+filepath.Dir(chosen), &l); s != 200 || len(l.Dirs) != 1 || l.Dirs[0].Name != "고른 폴더" {
		t.Errorf("찾아보기 = %d %+v", s, l)
	}

	var p postResp
	body := `{"category":"todo","title":"제출","bodyFormat":"html","bodySource":"<p>본문</p>","dueAt":4000000000000,
		"targetType":"selected","targets":["lee"],"editors":[],"links":[]}`
	if s := kim.send("POST", "/api/posts", body, &p); s != 201 {
		t.Fatal(s)
	}
	path := fmt.Sprintf("/api/posts/%d", p.Post.ID)
	if s := kim.send("POST", path+"/backup", "", nil); s != 400 {
		t.Errorf("진행 중 글 백업 = %d, want 400", s)
	}
	if s := kim.send("POST", path+"/status", `{"status":"done"}`, nil); s != 200 {
		t.Fatal(s)
	}
	if s := lee.send("POST", path+"/backup", "", nil); s != 403 {
		t.Errorf("대상자가 백업 = %d, want 403", s)
	}
	var w struct{ Path string }
	if s := kim.send("POST", path+"/backup", "", &w); s != 200 || !strings.HasPrefix(w.Path, chosen) {
		t.Fatalf("백업 다시 쓰기 = %d %+v", s, w)
	}
	raw, err := os.ReadFile(filepath.Join(w.Path, "post.json"))
	if err != nil {
		t.Fatal(err)
	}
	if s := kim.send("POST", path+"/status", `{"status":"archived"}`, nil); s != 200 {
		t.Errorf("보관 = %d", s)
	}

	// 같은 글은 되살리지 않는다. 지운 뒤에는 되살린다.
	upload := func(c *client) (int, map[string]any) {
		var b bytes.Buffer
		mw := multipart.NewWriter(&b)
		fw, _ := mw.CreateFormFile("files", "post.json")
		fw.Write(raw)
		mw.Close()
		var out map[string]any
		return c.do("POST", "/api/admin/restore", &b, mw.FormDataContentType(), &out), out
	}
	if s, _ := upload(kim); s != 403 {
		t.Errorf("일반 부서원 되살리기 = %d, want 403", s)
	}
	if s, out := upload(boss); s != 400 {
		t.Errorf("중복 되살리기 = %d %v", s, out)
	}
	if _, err := env.DB.Exec(`DELETE FROM posts WHERE id = ?`, p.Post.ID); err != nil {
		t.Fatal(err)
	}
	s, out := upload(boss)
	if s != 200 || out["id"] != float64(p.Post.ID) {
		t.Fatalf("되살리기 = %d %v", s, out)
	}
	var got postResp
	if s := lee.get(path, &got); s != 200 || got.Post.Title != "제출" || got.Post.Status != "done" {
		t.Errorf("되살린 글 = %d %+v", s, got)
	}

	if s := boss.send("POST", "/api/admin/backup/db", "", &w); s != 200 || w.Path == "" {
		t.Errorf("DB 사본 = %d %+v", s, w)
	}
}
