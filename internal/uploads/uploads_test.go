package uploads

import (
	"bytes"
	"context"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/sapock/buseo-alimi/internal/db"
)

func newStore(t *testing.T) *Store {
	t.Helper()
	dir := t.TempDir()
	conn, err := db.Open(filepath.Join(dir, "a.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	if _, err := db.Migrate(context.Background(), conn, ""); err != nil {
		t.Fatal(err)
	}
	return &Store{Dir: filepath.Join(dir, "uploads"), DB: conn}
}

func pngBytes(w, h int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for x := range w {
		img.Set(x, 0, color.RGBA{255, 0, 0, 255})
	}
	var b bytes.Buffer
	png.Encode(&b, img)
	return b.Bytes()
}

func TestSaveAndServe(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	u, err := s.SaveBytes(ctx, pngBytes(10, 5), "")
	if err != nil || !ValidName(u.Name) || u.Width != 10 || u.Height != 5 || u.URL != "/uploads/"+u.Name {
		t.Fatalf("Save = %+v, %v", u, err)
	}
	u2, err := s.SaveBytes(ctx, pngBytes(10, 5), "")
	if err != nil || u2.Name != u.Name {
		t.Errorf("같은 이미지는 같은 이름: %v %v", u2.Name, err)
	}
	big, err := s.SaveBytes(ctx, pngBytes(3200, 100), "")
	if err != nil || big.Width != 1600 || big.Height != 50 {
		t.Errorf("줄이기 = %+v %v", big, err)
	}
	if _, err := s.SaveBytes(ctx, []byte("<svg/>"), ""); err != ErrNotImage {
		t.Errorf("svg = %v", err)
	}
	d, err := s.SaveDataURL(ctx, "data:image/png;base64,"+base64.StdEncoding.EncodeToString(pngBytes(10, 5)), "")
	if err != nil || d.Name != u.Name {
		t.Errorf("data URL = %+v %v", d, err)
	}

	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, httptest.NewRequest("GET", "/uploads/"+u.Name, nil))
	if rec.Code != 200 || rec.Header().Get("Content-Type") != "image/png" || rec.Header().Get("Cache-Control") == "" {
		t.Errorf("serve = %d %v", rec.Code, rec.Header())
	}
	for _, bad := range []string{"/uploads/../a.db", "/uploads/x.png", "/uploads/" + u.Name[:10]} {
		rec := httptest.NewRecorder()
		s.ServeHTTP(rec, httptest.NewRequest("GET", bad, nil))
		if rec.Code != 404 {
			t.Errorf("%s = %d", bad, rec.Code)
		}
	}
	if _, err := os.Stat(filepath.Join(s.Dir, u.Name)); err != nil {
		t.Error(err)
	}
}

func TestFetch(t *testing.T) {
	s := newStore(t)
	img := pngBytes(4, 4)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/ok.png" {
			w.Write(img)
			return
		}
		http.Error(w, "login", http.StatusUnauthorized)
	}))
	defer srv.Close()
	if u, err := s.Fetch(context.Background(), srv.URL+"/ok.png", ""); err != nil || u.Width != 4 {
		t.Errorf("Fetch ok = %+v %v", u, err)
	}
	if _, err := s.Fetch(context.Background(), srv.URL+"/login.png", ""); err == nil {
		t.Error("로그인 필요한 주소는 실패해야 한다")
	}
	if _, err := s.Fetch(context.Background(), "file:///etc/passwd", ""); err == nil {
		t.Error("file: 은 안 된다")
	}
}

func TestCleanOrphans(t *testing.T) {
	s, ctx := newStore(t), context.Background()
	u, err := s.SaveBytes(ctx, pngBytes(10, 10), "")
	if err != nil {
		t.Fatal(err)
	}
	if n, err := s.CleanOrphans(ctx, time.Hour); err != nil || n != 0 {
		t.Fatalf("새 이미지는 남긴다: %d %v", n, err)
	}
	if n, err := s.CleanOrphans(ctx, -time.Second); err != nil || n != 1 {
		t.Fatalf("정리 = %d %v", n, err)
	}
	if _, err := os.Stat(filepath.Join(s.Dir, u.Name)); !os.IsNotExist(err) {
		t.Errorf("파일이 남았어요: %v", err)
	}
}
