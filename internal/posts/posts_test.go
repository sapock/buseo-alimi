package posts

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sapock/buseo-alimi/internal/db"
	"github.com/sapock/buseo-alimi/internal/uploads"
)

type env struct {
	s   *Store
	up  *uploads.Store
	ctx context.Context
}

func newEnv(t *testing.T) env {
	t.Helper()
	dir := t.TempDir()
	conn, err := db.Open(filepath.Join(dir, "a.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	ctx := context.Background()
	if _, err := db.Migrate(ctx, conn, ""); err != nil {
		t.Fatal(err)
	}
	for _, m := range [][3]string{{"kim", "김철수", "1"}, {"lee", "이영희", "1"}, {"park", "박민수", "1"}, {"old", "퇴사자", "0"}} {
		if _, err := conn.Exec(`INSERT INTO members (id, name, active, created_at, updated_at) VALUES (?, ?, ?, 0, 0)`, m[0], m[1], m[2]); err != nil {
			t.Fatal(err)
		}
	}
	return env{s: &Store{DB: conn}, up: &uploads.Store{Dir: filepath.Join(dir, "up"), DB: conn}, ctx: ctx}
}

func ptr(v int64) *int64 { return &v }

func (e env) create(t *testing.T, author string, in Input) int64 {
	t.Helper()
	if err := e.s.Normalize(e.ctx, &in); err != nil {
		t.Fatal(err)
	}
	b, _ := Prepare(e.ctx, in.BodyFormat, in.BodySource, e.up, author, nil)
	id, err := e.s.Create(e.ctx, author, in, b)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestNormalize(t *testing.T) {
	e := newEnv(t)
	bad := []Input{
		{Category: "x", Title: "a", BodyFormat: "html", TargetType: "all"},
		{Category: "notice", Title: " ", BodyFormat: "html", TargetType: "all"},
		{Category: "todo", Title: "a", BodyFormat: "html", TargetType: "all"},
		{Category: "notice", Title: "a", BodyFormat: "html", TargetType: "selected"},
		{Category: "notice", Title: "a", BodyFormat: "html", TargetType: "selected", Targets: []string{"nobody"}},
		{Category: "notice", Title: "a", BodyFormat: "html", TargetType: "all", Links: []Link{{URL: "javascript:alert(1)"}}},
	}
	for i, in := range bad {
		var ve *ValidationError
		if err := e.s.Normalize(e.ctx, &in); !errors.As(err, &ve) {
			t.Errorf("%d: %v", i, err)
		}
	}
	in := Input{Category: "todo", Title: " 제목 ", BodyFormat: "md", DueAt: ptr(time.Now().UnixMilli()), TargetType: "selected",
		Targets: []string{"KIM", "kim", " lee"}, Editors: []string{"Park"}, Links: []Link{{URL: " https://a.b/c ", Label: "자료"}, {URL: ""}}}
	if err := e.s.Normalize(e.ctx, &in); err != nil {
		t.Fatal(err)
	}
	if in.Title != "제목" || strings.Join(in.Targets, ",") != "kim,lee" || in.Editors[0] != "park" || len(in.Links) != 1 || in.Links[0].URL != "https://a.b/c" {
		t.Errorf("Normalize = %+v", in)
	}
}

func TestPermissionsAndList(t *testing.T) {
	e := newEnv(t)
	all := e.create(t, "kim", Input{Category: "notice", Title: "전체 공지", BodyFormat: "html", BodySource: "<p>안녕</p>", TargetType: "all"})
	sel := e.create(t, "kim", Input{Category: "todo", Title: "이영희만", BodyFormat: "html", BodySource: "<p>x</p>", DueAt: ptr(2000000000000),
		TargetType: "selected", Targets: []string{"lee"}, Editors: []string{"park"}})

	p, err := e.s.Get(e.ctx, sel)
	if err != nil {
		t.Fatal(err)
	}
	kim, lee, park := Viewer{MemberID: "kim"}, Viewer{MemberID: "lee"}, Viewer{MemberID: "park"}
	outsider, admin := Viewer{MemberID: "old"}, Viewer{Admin: true}
	checks := []struct {
		v          Viewer
		view, edit bool
	}{{kim, true, true}, {lee, true, false}, {park, true, true}, {outsider, false, false}, {admin, true, true}}
	for _, c := range checks {
		if CanView(p, c.v) != c.view || CanEdit(p, c.v) != c.edit {
			t.Errorf("%+v: view=%v edit=%v", c.v, CanView(p, c.v), CanEdit(p, c.v))
		}
	}
	ids := func(v Viewer, o ListOptions) string {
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
	if got := ids(outsider, ListOptions{}); got != "전체 공지" {
		t.Errorf("대상 아닌 사람 목록 = %q", got)
	}
	if got := ids(lee, ListOptions{}); got != "이영희만,전체 공지" {
		t.Errorf("이영희 목록 = %q (마감 있는 글이 먼저)", got)
	}

	// 휴지통: 고칠 수 있는 사람만 본다.
	if err := e.s.Trash(e.ctx, sel); err != nil {
		t.Fatal(err)
	}
	p, _ = e.s.Get(e.ctx, sel)
	if CanView(p, lee) || !CanView(p, park) {
		t.Error("휴지통 글은 대상자에게 안 보이고 담당자에게는 보여야 한다")
	}
	if got := ids(park, ListOptions{Trash: true}); got != "이영희만" {
		t.Errorf("휴지통 = %q", got)
	}
	if got := ids(lee, ListOptions{Trash: true}); got != "" {
		t.Errorf("대상자 휴지통 = %q", got)
	}
	if err := e.s.Restore(e.ctx, sel); err != nil {
		t.Fatal(err)
	}
	if p, _ := e.s.Get(e.ctx, sel); p.Status != StatusOpen {
		t.Errorf("되살린 상태 = %s", p.Status)
	}
	if err := e.s.Restore(e.ctx, sel); !errors.Is(err, ErrNotFound) {
		t.Errorf("두 번 되살리기 = %v", err)
	}
	_ = all
}

func TestDoneFixesTargets(t *testing.T) {
	e := newEnv(t)
	id := e.create(t, "kim", Input{Category: "notice", Title: "전체", BodyFormat: "html", BodySource: "", TargetType: "all"})
	if err := e.s.SetStatus(e.ctx, id, StatusDone); err != nil {
		t.Fatal(err)
	}
	p, _ := e.s.Get(e.ctx, id)
	if p.Status != StatusDone || len(p.Targets) != 3 || p.DoneAt == nil {
		t.Errorf("완료 = %s targets=%d", p.Status, len(p.Targets))
	}
	// 완료 뒤 새로 들어온 사람은 대상이 아니다.
	e.s.DB.Exec(`INSERT INTO members (id, name, active, created_at, updated_at) VALUES ('new', '신입', 1, 0, 0)`)
	p, _ = e.s.Get(e.ctx, id)
	if len(p.Targets) != 3 {
		t.Errorf("고정한 대상이 바뀌었다: %d", len(p.Targets))
	}
	if err := e.s.SetStatus(e.ctx, id, StatusOpen); err != nil {
		t.Fatal(err)
	}
	p, _ = e.s.Get(e.ctx, id)
	if p.Status != StatusOpen || len(p.Targets) != 0 {
		t.Errorf("다시 열기 = %s targets=%d", p.Status, len(p.Targets))
	}
	if err := e.s.SetDue(e.ctx, id, ptr(2000000000000)); err != nil {
		t.Fatal(err)
	}
	if err := e.s.SetStatus(e.ctx, id, "archived"); err == nil {
		t.Error("archived는 직접 못 바꾼다")
	}
}

func TestPrepareImagesAndSearch(t *testing.T) {
	e := newEnv(t)
	img := testPNG()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/ok.png" {
			w.Write(img)
			return
		}
		http.Error(w, "로그인", 401)
	}))
	defer srv.Close()
	src := `<p>표 <img src="` + srv.URL + `/ok.png"> <img src="` + srv.URL + `/login.png"> <img src="cid:image001.png"></p>` +
		`<img src="http://10.1.2.3:8070/uploads/0123456789abcdef0123456789abcdef.png">`
	b, failed := Prepare(e.ctx, FormatHTML, src, e.up, "kim", []string{"10.1.2.3:8070"})
	if len(failed) != 2 || !strings.Contains(failed[0].Src, "login.png") || !strings.HasPrefix(failed[1].Src, "cid:") {
		t.Errorf("failed = %+v", failed)
	}
	if strings.Contains(b.HTML, "ok.png") || !strings.Contains(b.HTML, `src="/uploads/`) || strings.Contains(b.HTML, "cid:") {
		t.Errorf("HTML = %s", b.HTML)
	}
	if !strings.Contains(b.HTML, `src="/uploads/0123456789abcdef0123456789abcdef.png"`) {
		t.Errorf("이 서버 주소의 이미지는 상대 주소로: %s", b.HTML)
	}
	if len(b.Uploads) != 2 {
		t.Errorf("uploads = %v", b.Uploads)
	}

	md, failed := Prepare(e.ctx, FormatMD, "# 예산 조사\n\n![그림]("+srv.URL+"/ok.png)\n", e.up, "kim", nil)
	if len(failed) != 0 || !strings.Contains(md.Source, "](/uploads/") || !strings.Contains(md.HTML, "<h1") {
		t.Errorf("md = %+v %+v", md, failed)
	}
	in := Input{Category: "notice", Title: "4분기 예산 조사", BodyFormat: "md", BodySource: "", TargetType: "all"}
	e.s.Normalize(e.ctx, &in)
	id, err := e.s.Create(e.ctx, "kim", in, md)
	if err != nil {
		t.Fatal(err)
	}
	var n int64
	e.s.DB.QueryRow(`SELECT rowid FROM posts_fts WHERE posts_fts MATCH '"예산 조"'`).Scan(&n)
	if n != id {
		t.Errorf("검색 = %d, want %d", n, id)
	}
	var used int
	e.s.DB.QueryRow(`SELECT COUNT(*) FROM post_uploads WHERE post_id = ?`, id).Scan(&used)
	if used != 1 {
		t.Errorf("post_uploads = %d", used)
	}
	if n, err := e.s.PurgeTrash(e.ctx, 0); err != nil || n != 0 {
		t.Errorf("purge = %d %v", n, err)
	}
	e.s.Trash(e.ctx, id)
	e.s.Now = func() time.Time { return time.Now().Add(31 * 24 * time.Hour) }
	if n, err := e.s.PurgeTrash(e.ctx, 30*24*time.Hour); err != nil || n != 1 {
		t.Errorf("purge = %d %v", n, err)
	}
}
