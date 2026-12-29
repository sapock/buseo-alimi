package archive

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sapock/buseo-alimi/internal/db"
	"github.com/sapock/buseo-alimi/internal/posts"
	"github.com/sapock/buseo-alimi/internal/uploads"
)

type env struct {
	ctx  context.Context
	dir  string
	ps   *posts.Store
	up   *uploads.Store
	w    *Writer
	dirs *Dirs
}

func newEnv(t *testing.T, root string) env {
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
	for _, m := range [][2]string{{"kim", "김철수"}, {"lee", "이영희"}, {"park", "박민수"}} {
		if _, err := conn.Exec(`INSERT INTO members (id, name, active, created_at, updated_at) VALUES (?, ?, 1, 0, 0)`, m[0], m[1]); err != nil {
			t.Fatal(err)
		}
	}
	ps := &posts.Store{DB: conn}
	up := &uploads.Store{Dir: filepath.Join(dir, "up"), DB: conn}
	dirs := &Dirs{DB: conn, DefaultArchive: filepath.Join(root, "archive"), DefaultBackup: filepath.Join(root, "backups")}
	return env{ctx: ctx, dir: dir, ps: ps, up: up, dirs: dirs,
		w: &Writer{DB: conn, Posts: ps, Dirs: dirs, UploadsDir: up.Dir}}
}

func pngData(c uint8) []byte {
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	img.Pix[0] = c
	var b bytes.Buffer
	png.Encode(&b, img)
	return b.Bytes()
}

func (e env) todo(t *testing.T) int64 {
	t.Helper()
	due := time.Now().Add(48 * time.Hour).UnixMilli()
	in := posts.Input{Category: posts.CategoryTodo, Title: `4분기 예산: 조사서/제출?`, BodyFormat: posts.FormatHTML,
		BodySource: `<p>양식 <img src="data:image/png;base64,` + base64.StdEncoding.EncodeToString(pngData(1)) + `"></p>`,
		DueAt:      &due, TargetType: posts.TargetAll, Editors: []string{"park"},
		Links: []posts.Link{{Label: "양식", URL: "http://x/y"}}}
	if err := e.ps.Normalize(e.ctx, &in); err != nil {
		t.Fatal(err)
	}
	b, failed := posts.Prepare(e.ctx, in.BodyFormat, in.BodySource, e.up, "kim", nil)
	if len(failed) > 0 || len(b.Uploads) != 1 {
		t.Fatalf("prepare: %v %v", failed, b.Uploads)
	}
	id, err := e.ps.Create(e.ctx, "kim", in, b)
	if err != nil {
		t.Fatal(err)
	}
	p, _ := e.ps.Get(e.ctx, id)
	if _, err := e.ps.Respond(e.ctx, p, "lee", "올렸어요"); err != nil {
		t.Fatal(err)
	}
	if err := e.ps.SetStatus(e.ctx, id, posts.StatusDone); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestFolderName(t *testing.T) {
	cases := map[string]string{
		`4분기 예산: 조사서/제출?`:       "0042_4분기-예산-조사서-제출",
		"  ...  ":               "0042",
		strings.Repeat("가", 50): "0042_" + strings.Repeat("가", 40),
	}
	for in, want := range cases {
		if got := FolderName(42, in); got != want {
			t.Errorf("FolderName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestWriteAndRestoreRoundTrip(t *testing.T) {
	root := t.TempDir()
	e := newEnv(t, root)
	id := e.todo(t)

	ids, err := Pending(e.ctx, e.ps.DB, 10)
	if err != nil || len(ids) != 1 || ids[0] != id {
		t.Fatalf("pending = %v %v", ids, err)
	}
	dir, err := e.w.Write(e.ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(dir, filepath.Join(root, "archive", time.Now().Format("2006"))) ||
		!strings.HasSuffix(dir, "_4분기-예산-조사서-제출") {
		t.Fatalf("dir = %s", dir)
	}
	if ids, _ := Pending(e.ctx, e.ps.DB, 10); len(ids) != 0 {
		t.Fatalf("쓴 뒤에도 pending: %v", ids)
	}
	raw, err := os.ReadFile(filepath.Join(dir, JSONName))
	if err != nil {
		t.Fatal(err)
	}
	var f File
	if err := json.Unmarshal(raw, &f); err != nil {
		t.Fatal(err)
	}
	if f.Format != FormatName || f.Status != "done" || len(f.Images) != 1 || !strings.Contains(f.Body.HTML, `src="img_01.png"`) {
		t.Fatalf("file = %+v", f)
	}
	if len(f.Responses) != 1 || f.Responses[0].Memo != "올렸어요" || len(f.NotResponded) != 2 || len(f.Targets) != 3 {
		t.Fatalf("responses = %+v / %+v / %+v", f.Responses, f.NotResponded, f.Targets)
	}
	if _, err := os.Stat(filepath.Join(dir, "img_01.png")); err != nil {
		t.Fatal(err)
	}

	// 제목을 바꾸면 다시 쓰고 예전 폴더는 지운다.
	if _, err := e.ps.DB.Exec(`UPDATE posts SET title = '새 제목', updated_at = updated_at + 999999 WHERE id = ?`, id); err != nil {
		t.Fatal(err)
	}
	if n, err := (&Service{DB: e.ps.DB, Dirs: e.dirs, Writer: e.w}).WritePending(e.ctx); n != 1 || err != nil {
		t.Fatalf("WritePending = %d %v", n, err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("예전 폴더가 남았어요: %v", err)
	}
	var newDir string
	e.ps.DB.QueryRow(`SELECT backup_path FROM posts WHERE id = ?`, id).Scan(&newDir)
	if !strings.HasSuffix(newDir, "_새-제목") {
		t.Fatalf("new dir = %s", newDir)
	}

	// 새 설치(빈 DB)에 zip으로 되살리기
	e2 := newEnv(t, t.TempDir())
	var zb bytes.Buffer
	zw := zip.NewWriter(&zb)
	for _, n := range []string{JSONName, "img_01.png"} {
		b, _ := os.ReadFile(filepath.Join(newDir, n))
		fw, _ := zw.Create("0001_새-제목/" + n)
		fw.Write(b)
	}
	zw.Close()
	rs := &Restorer{DB: e2.ps.DB, Uploads: e2.up}
	got, err := rs.Restore(e2.ctx, []InFile{{Name: "backup.zip", Data: zb.Bytes()}}, "kim")
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != id || got.Images != 1 || got.Status != "done" {
		t.Fatalf("restored = %+v", got)
	}
	p, err := e2.ps.Get(e2.ctx, got.ID)
	if err != nil {
		t.Fatal(err)
	}
	if p.Title != "새 제목" || p.Author == nil || p.Author.ID != "kim" || len(p.Editors) != 1 || len(p.Links) != 1 ||
		!strings.Contains(p.BodyHTML, `src="/uploads/`) || len(p.Targets) != 3 {
		t.Fatalf("post = %+v", p)
	}
	prog, _ := e2.ps.Progress(e2.ctx, got.ID)
	if prog.Done != 1 || prog.Total != 3 {
		t.Fatalf("progress = %+v", prog)
	}
	// 같은 글을 또 올리면 막는다.
	if _, err := rs.Restore(e2.ctx, []InFile{{Name: "backup.zip", Data: zb.Bytes()}}, "kim"); err == nil || !strings.Contains(err.Error(), "이미 있는") {
		t.Fatalf("중복 되살리기 err = %v", err)
	}
	// 낱개 파일, 이미지 빠짐 → 알림
	e3 := newEnv(t, t.TempDir())
	raw2, _ := os.ReadFile(filepath.Join(newDir, JSONName))
	got3, err := (&Restorer{DB: e3.ps.DB, Uploads: e3.up}).Restore(e3.ctx, []InFile{{Name: "post.json", Data: raw2}}, "")
	if err != nil || got3.Images != 0 || len(got3.Notes) == 0 {
		t.Fatalf("restore without image = %+v %v", got3, err)
	}
}

func TestDirsAndPrune(t *testing.T) {
	root := t.TempDir()
	e := newEnv(t, root)
	if got := e.dirs.Archive(e.ctx); got != filepath.Join(root, "archive") {
		t.Fatal(got)
	}
	if _, err := e.dirs.Set(e.ctx, KeyArchiveDir, "상대경로"); err == nil {
		t.Fatal("상대 경로를 받았어요")
	}
	want := filepath.Join(root, "새 폴더", "알리미")
	if got, err := e.dirs.Set(e.ctx, KeyArchiveDir, want); err != nil || got != want {
		t.Fatal(got, err)
	}
	if got := e.dirs.Archive(e.ctx); got != want {
		t.Fatal(got)
	}
	if _, err := e.dirs.Set(e.ctx, KeyArchiveDir, ""); err != nil || e.dirs.Archive(e.ctx) != filepath.Join(root, "archive") {
		t.Fatal("기본값으로 돌리지 못했어요")
	}

	bd := filepath.Join(root, "b")
	os.MkdirAll(bd, 0o755)
	for _, n := range []string{"alimi-20260101.db", "alimi-20260102.db", "alimi-20260103.db", "alimi-manual-x.db", "other.txt"} {
		os.WriteFile(filepath.Join(bd, n), []byte("x"), 0o644)
	}
	if err := Prune(bd, 2); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(bd, "alimi-20260101.db")); !os.IsNotExist(err) {
		t.Fatal("가장 오래된 사본이 남았어요")
	}
	if len(ListDB(bd)) != 3 {
		t.Fatalf("ListDB = %v", ListDB(bd))
	}

	// 매일 사본: 3시 전에는 안 뜨고, 뒤에는 한 번만
	s := &Service{DB: e.ps.DB, Dirs: e.dirs, Writer: e.w, Now: func() time.Time {
		return time.Date(2026, 12, 30, 2, 0, 0, 0, seoul)
	}}
	s.Tick(e.ctx)
	if len(ListDB(e.dirs.Backup(e.ctx))) != 0 {
		t.Fatal("3시 전에 떴어요")
	}
	s.Now = func() time.Time { return time.Date(2026, 12, 30, 9, 0, 0, 0, seoul) }
	s.Tick(e.ctx)
	s.Tick(e.ctx)
	if l := ListDB(e.dirs.Backup(e.ctx)); len(l) != 1 || l[0].Name != "alimi-20261230.db" {
		t.Fatalf("daily = %v", l)
	}
}

func TestBrowse(t *testing.T) {
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, "b"), 0o755)
	os.MkdirAll(filepath.Join(root, "A"), 0o755)
	os.MkdirAll(filepath.Join(root, ".hidden"), 0o755)
	os.WriteFile(filepath.Join(root, "f.txt"), nil, 0o644)
	l := Browse(root)
	if l.Error != "" || len(l.Dirs) != 2 || l.Dirs[0].Name != "A" || l.Parent == "" {
		t.Fatalf("browse = %+v", l)
	}
	if _, err := Mkdir(root, "새/폴더"); err == nil {
		t.Fatal("잘못된 이름을 받았어요")
	}
	if p, err := Mkdir(root, "새 폴더"); err != nil || Browse(p).Error != "" {
		t.Fatal(p, err)
	}
	if l := Browse(filepath.Join(root, "없음")); l.Error == "" {
		t.Fatal("없는 폴더인데 오류가 없어요")
	}
}

func TestPollRoundTrip(t *testing.T) {
	e := newEnv(t, t.TempDir())
	for _, anon := range []bool{false, true} {
		due := time.Now().Add(48 * time.Hour).UnixMilli()
		in := posts.Input{Category: posts.CategoryTodo, Title: "회식 날짜", BodyFormat: posts.FormatHTML, DueAt: &due, TargetType: posts.TargetAll,
			Poll: &posts.Poll{Multi: true, Other: true, Anonymous: anon, Options: []posts.PollOption{{Label: "목"}, {Label: "금"}}}}
		if err := e.ps.Normalize(e.ctx, &in); err != nil {
			t.Fatal(err)
		}
		id, err := e.ps.Create(e.ctx, "kim", in, posts.Body{})
		if err != nil {
			t.Fatal(err)
		}
		p, _ := e.ps.Get(e.ctx, id)
		e.ps.Vote(e.ctx, p, "kim", []int64{p.Poll.Options[0].ID, p.Poll.Options[1].ID}, "")
		e.ps.Vote(e.ctx, p, "lee", nil, "다음 주")
		f, _, err := e.w.Build(e.ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		if f.Poll == nil || f.Poll.Voters != 2 || f.Poll.Results[0].Count != 1 || len(f.Poll.Others) != 1 {
			t.Fatalf("파일 투표 = %+v", f.Poll)
		}
		raw, _ := json.Marshal(f)
		if anon && (strings.Contains(string(raw), `"choices"`) || strings.Contains(string(raw), `"other":"다음`)) {
			t.Errorf("익명인데 파일에 누가 무엇을 골랐는지 있어요: %s", raw)
		}
		e2 := newEnv(t, t.TempDir())
		got, err := (&Restorer{DB: e2.ps.DB, Uploads: e2.up}).Restore(e2.ctx, []InFile{{Name: "post.json", Data: raw}}, "kim")
		if err != nil {
			t.Fatal(err)
		}
		p2, _ := e2.ps.Get(e2.ctx, got.ID)
		res, _ := e2.ps.PollResult(e2.ctx, p2, "kim")
		if p2.Poll == nil || !p2.Poll.Multi || p2.Poll.Anonymous != anon || res.Voters != 2 {
			t.Fatalf("되살린 투표 = %+v %+v", p2.Poll, res)
		}
		if !anon && (res.Options[0].Count != 1 || res.Options[1].Count != 1 || len(res.Others) != 1 || len(res.Mine) != 2) {
			t.Errorf("되살린 결과 = %+v", res)
		}
		if anon && len(got.Notes) == 0 {
			t.Errorf("익명 되살리기 안내가 없어요")
		}
	}
}
