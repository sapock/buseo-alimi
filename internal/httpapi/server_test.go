package httpapi

import (
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/sapock/buseo-alimi/internal/archive"
	"github.com/sapock/buseo-alimi/internal/auth"
	"github.com/sapock/buseo-alimi/internal/db"
	"github.com/sapock/buseo-alimi/internal/events"
	"github.com/sapock/buseo-alimi/internal/members"
	"github.com/sapock/buseo-alimi/internal/posts"
	"github.com/sapock/buseo-alimi/internal/uploads"
)

var testWeb = fstest.MapFS{
	"index.html":       {Data: []byte("<!doctype html><title>app</title>")},
	"assets/app-1a.js": {Data: []byte("console.log(1)")},
	"favicon.svg":      {Data: []byte("<svg/>")},
}

type testEnv struct {
	*httptest.Server
	DB      *sql.DB
	Members *members.Store
}

func newTestEnv(t *testing.T, dev bool, admins ...string) *testEnv {
	t.Helper()
	conn, err := db.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	ctx := context.Background()
	if _, err := db.Migrate(ctx, conn, t.TempDir()); err != nil {
		t.Fatal(err)
	}
	store := members.NewStore(conn)
	a, err := auth.New(ctx, conn, store, admins, dev)
	if err != nil {
		t.Fatal(err)
	}
	ps := &posts.Store{DB: conn}
	up := &uploads.Store{Dir: filepath.Join(t.TempDir(), "up"), DB: conn}
	root := t.TempDir()
	dirs := &archive.Dirs{DB: conn, DefaultArchive: filepath.Join(root, "archive"), DefaultBackup: filepath.Join(root, "backups")}
	srv := httptest.NewServer(New(Deps{
		DB: conn, Hub: events.NewHub(), Web: testWeb, Version: "test", Started: time.Now(), Dev: dev,
		Auth: a, Members: store,
		Posts: ps, Uploads: up,
		Backup:   &archive.Service{DB: conn, Dirs: dirs, Writer: &archive.Writer{DB: conn, Posts: ps, Dirs: dirs, UploadsDir: up.Dir}},
		Restorer: &archive.Restorer{DB: conn, Uploads: up},
	}))
	t.Cleanup(srv.Close)
	return &testEnv{Server: srv, DB: conn, Members: store}
}

func newTestServer(t *testing.T, dev bool) *httptest.Server { return newTestEnv(t, dev).Server }

func get(t *testing.T, url string) (*http.Response, string) {
	t.Helper()
	resp, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp, string(b)
}

func TestHealth(t *testing.T) {
	srv := newTestServer(t, false)
	resp, body := get(t, srv.URL+"/api/health")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", resp.StatusCode)
	}
	var h map[string]any
	if err := json.Unmarshal([]byte(body), &h); err != nil {
		t.Fatal(err)
	}
	if h["status"] != "ok" || h["db"] != "ok" || h["version"] != "test" {
		t.Errorf("health = %v", h)
	}
	if !strings.HasPrefix(resp.Header.Get("Content-Type"), "application/json") {
		t.Errorf("Content-Type = %q", resp.Header.Get("Content-Type"))
	}
}

func TestWhoami(t *testing.T) {
	srv := newTestServer(t, false)
	_, body := get(t, srv.URL+"/api/whoami")
	if !strings.Contains(body, `"ip":"127.0.0.1"`) {
		t.Errorf("whoami = %s", body)
	}
}

func TestSecurityHeaders(t *testing.T) {
	srv := newTestServer(t, false)
	for _, p := range []string{"/", "/api/health", "/api/nope"} {
		resp, _ := get(t, srv.URL+p)
		for _, h := range []string{"X-Content-Type-Options", "X-Frame-Options", "Referrer-Policy", "Content-Security-Policy"} {
			if resp.Header.Get(h) == "" {
				t.Errorf("%s: %s 헤더가 없다", p, h)
			}
		}
	}
}

func TestUnknownAPIIsJSON404(t *testing.T) {
	srv := newTestServer(t, false)
	resp, body := get(t, srv.URL+"/api/nope")
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("status = %d", resp.StatusCode)
	}
	var e ErrorBody
	if err := json.Unmarshal([]byte(body), &e); err != nil || e.Error.Code != "not_found" {
		t.Errorf("오류 본문 = %s (%v)", body, err)
	}
}

func TestSPA(t *testing.T) {
	srv := newTestServer(t, false)

	cases := []struct {
		path, wantBody, wantCache string
		wantStatus                int
	}{
		{"/", "<title>app</title>", "no-cache", 200},
		{"/posts/42", "<title>app</title>", "no-cache", 200}, // 화면 라우터 경로 → index.html
		{"/assets/app-1a.js", "console.log(1)", "immutable", 200},
		{"/favicon.svg", "<svg/>", "no-cache", 200},
		{"/assets/missing.js", "", "", 404},                          // 없는 파일은 index.html로 돌리지 않는다
		{"/../../etc/passwd", "<title>app</title>", "no-cache", 200}, // 경로 탈출 없음
	}
	for _, c := range cases {
		resp, body := get(t, srv.URL+c.path)
		if resp.StatusCode != c.wantStatus {
			t.Errorf("%s: status = %d, want %d", c.path, resp.StatusCode, c.wantStatus)
			continue
		}
		if c.wantBody != "" && !strings.Contains(body, c.wantBody) {
			t.Errorf("%s: body = %q", c.path, body)
		}
		if c.wantCache != "" && !strings.Contains(resp.Header.Get("Cache-Control"), c.wantCache) {
			t.Errorf("%s: Cache-Control = %q", c.path, resp.Header.Get("Cache-Control"))
		}
	}
}

func TestNoWebBuilt(t *testing.T) {
	conn, err := db.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	srv := httptest.NewServer(New(Deps{DB: conn, Hub: events.NewHub(), Web: fstest.MapFS{}, Started: time.Now(),
		Members: members.NewStore(conn)}))
	defer srv.Close()

	resp, body := get(t, srv.URL+"/")
	if resp.StatusCode != http.StatusServiceUnavailable || !strings.Contains(body, "웹 화면이") {
		t.Errorf("화면이 없을 때 안내 = %d %q", resp.StatusCode, body)
	}
}

func TestDevRoutesOnlyInDevMode(t *testing.T) {
	prod := newTestServer(t, false)
	resp, err := postJSON(prod.URL+"/api/dev/broadcast", `{"message":"hi"}`)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("배포 모드에서 dev API = %d, want 404", resp.StatusCode)
	}

	dev := newTestServer(t, true)
	resp, err = postJSON(dev.URL+"/api/dev/broadcast", `{"message":"hi"}`)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Errorf("개발 모드에서 dev API = %d, want 200", resp.StatusCode)
	}
}

func TestDevBroadcastReachesSSE(t *testing.T) {
	// 설치한 서비스(개발 모드 아님)에서도 실시간 시험을 할 수 있어야 한다.
	srv := newTestServer(t, false)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/api/events", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	lines := make(chan string, 16)
	go func() {
		buf := make([]byte, 4096)
		for {
			n, err := resp.Body.Read(buf)
			if n > 0 {
				lines <- string(buf[:n])
			}
			if err != nil {
				close(lines)
				return
			}
		}
	}()
	waitFor(t, lines, `"hello"`)

	r2, err := postJSON(srv.URL+"/api/test/broadcast", `{"message":"안녕"}`)
	if err != nil {
		t.Fatal(err)
	}
	r2.Body.Close()
	waitFor(t, lines, `"message":"안녕"`)
}

func waitFor(t *testing.T, ch <-chan string, substr string) {
	t.Helper()
	var seen strings.Builder
	timeout := time.After(3 * time.Second)
	for {
		select {
		case s, ok := <-ch:
			if !ok {
				t.Fatalf("스트림이 닫혔다. 받은 내용: %q", seen.String())
			}
			seen.WriteString(s)
			if strings.Contains(seen.String(), substr) {
				return
			}
		case <-timeout:
			t.Fatalf("%q가 오지 않았다. 받은 내용: %q", substr, seen.String())
		}
	}
}

func postJSON(url, body string) (*http.Response, error) {
	req, _ := http.NewRequest(http.MethodPost, url, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(WriteHeader, "1")
	return http.DefaultClient.Do(req)
}
