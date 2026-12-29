// Package uploads는 글에 붙인 이미지를 저장하고 내준다.
//
// 규칙(구현계획 3장): png·jpg·gif·webp, 10MB 이하. 긴 변이 1600px를 넘으면 줄인다(gif 제외).
// 파일 이름은 내용의 sha256이라 같은 이미지는 한 번만 저장된다.
package uploads

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	_ "golang.org/x/image/webp"
	_ "image/gif" // 크기 읽기

	"golang.org/x/image/draw"
)

const (
	MaxBytes = 10 << 20
	MaxSide  = 1600
)

// ErrNotImage는 받지 않는 형식이다.
var ErrNotImage = errors.New("png·jpg·gif·webp 이미지만 올릴 수 있어요")

// ErrTooLarge는 10MB를 넘을 때다.
var ErrTooLarge = errors.New("이미지는 10MB까지 올릴 수 있어요")

// Upload는 저장한 이미지다.
type Upload struct {
	Name   string `json:"name"`
	URL    string `json:"url"`
	Mime   string `json:"mime"`
	Size   int    `json:"size"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

// Store는 이미지 폴더와 DB(uploads 표)다.
type Store struct {
	Dir    string
	DB     *sql.DB
	Client *http.Client // 바깥 이미지 가져오기(없으면 기본값)
}

var nameRe = regexp.MustCompile(`^[0-9a-f]{32}\.(png|jpg|gif|webp)$`)

// ValidName은 /uploads/ 아래 이름으로 쓸 수 있는지다.
func ValidName(n string) bool { return nameRe.MatchString(n) }

// Save는 이미지를 읽어 (필요하면 줄여) 저장한다.
func (s *Store) Save(ctx context.Context, r io.Reader, by string) (Upload, error) {
	b, err := io.ReadAll(io.LimitReader(r, MaxBytes+1))
	if err != nil {
		return Upload{}, err
	}
	return s.SaveBytes(ctx, b, by)
}

// SaveBytes는 Save와 같지만 바이트를 받는다.
func (s *Store) SaveBytes(ctx context.Context, b []byte, by string) (Upload, error) {
	if len(b) > MaxBytes {
		return Upload{}, ErrTooLarge
	}
	mime, ext := sniff(b)
	if ext == "" {
		return Upload{}, ErrNotImage
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(b))
	if err != nil {
		return Upload{}, fmt.Errorf("이미지를 읽지 못했어요: %w", err)
	}
	w, h := cfg.Width, cfg.Height
	if ext != "gif" && max(w, h) > MaxSide {
		if b, mime, ext, w, h, err = shrink(b, ext); err != nil {
			return Upload{}, err
		}
	}

	sum := sha256.Sum256(b)
	u := Upload{Name: hex.EncodeToString(sum[:16]) + "." + ext, Mime: mime, Size: len(b), Width: w, Height: h}
	u.URL = "/uploads/" + u.Name
	if err := os.MkdirAll(s.Dir, 0o755); err != nil {
		return Upload{}, err
	}
	path := filepath.Join(s.Dir, u.Name)
	if _, err := os.Stat(path); err != nil {
		tmp, err := os.CreateTemp(s.Dir, ".up-*")
		if err != nil {
			return Upload{}, err
		}
		_, werr := tmp.Write(b)
		serr := tmp.Sync()
		cerr := tmp.Close()
		if err := errors.Join(werr, serr, cerr); err != nil {
			os.Remove(tmp.Name())
			return Upload{}, err
		}
		if err := os.Rename(tmp.Name(), path); err != nil {
			os.Remove(tmp.Name())
			return Upload{}, err
		}
	}
	var creator any
	if by != "" {
		creator = by
	}
	_, err = s.DB.ExecContext(ctx,
		`INSERT OR IGNORE INTO uploads (name, mime, size, width, height, created_by, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		u.Name, u.Mime, u.Size, u.Width, u.Height, creator, time.Now().UnixMilli())
	return u, err
}

// SaveDataURL은 data:image/...;base64,... 주소의 이미지를 저장한다.
func (s *Store) SaveDataURL(ctx context.Context, src, by string) (Upload, error) {
	meta, data, ok := strings.Cut(strings.TrimPrefix(src, "data:"), ",")
	if !ok || !strings.HasSuffix(meta, ";base64") {
		return Upload{}, ErrNotImage
	}
	if len(data) > MaxBytes*4/3+4 {
		return Upload{}, ErrTooLarge
	}
	b, err := base64.StdEncoding.DecodeString(data)
	if err != nil {
		return Upload{}, ErrNotImage
	}
	return s.SaveBytes(ctx, b, by)
}

// Fetch는 바깥 주소의 이미지를 받아 저장한다(사내 메일 등에서 붙여넣은 이미지).
// 로그인이 필요한 주소는 실패한다.
func (s *Store) Fetch(ctx context.Context, url, by string) (Upload, error) {
	if !strings.HasPrefix(url, "http://") && !strings.HasPrefix(url, "https://") {
		return Upload{}, fmt.Errorf("가져올 수 없는 주소예요")
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return Upload{}, err
	}
	req.Header.Set("User-Agent", "buseo-alimi")
	req.Header.Set("Accept", "image/*")
	c := s.Client
	if c == nil {
		c = defaultClient
	}
	resp, err := c.Do(req)
	if err != nil {
		return Upload{}, fmt.Errorf("이미지를 받지 못했어요: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return Upload{}, fmt.Errorf("이미지를 받지 못했어요(%s)", resp.Status)
	}
	return s.Save(ctx, resp.Body, by)
}

// 사내 프록시를 거치지 않는다(사내 메일 서버 등 사내 주소).
var defaultClient = &http.Client{
	Timeout: 15 * time.Second,
	Transport: &http.Transport{
		Proxy:               nil,
		DialContext:         (&net.Dialer{Timeout: 5 * time.Second}).DialContext,
		TLSHandshakeTimeout: 5 * time.Second,
	},
	CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 3 {
			return errors.New("너무 많이 넘겨줌")
		}
		return nil
	},
}

// ServeHTTP는 GET /uploads/{name}을 내준다. 이름이 내용의 해시라 오래 캐시해도 된다.
func (s *Store) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(r.URL.Path, "/uploads/")
	if !ValidName(name) {
		http.NotFound(w, r)
		return
	}
	f, err := os.Open(filepath.Join(s.Dir, name))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", mimeOf(name))
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'")
	http.ServeContent(w, r, name, st.ModTime(), f)
}

func mimeOf(name string) string {
	switch filepath.Ext(name) {
	case ".png":
		return "image/png"
	case ".jpg":
		return "image/jpeg"
	case ".gif":
		return "image/gif"
	case ".webp":
		return "image/webp"
	}
	return "application/octet-stream"
}

func sniff(b []byte) (mime, ext string) {
	switch {
	case bytes.HasPrefix(b, []byte("\x89PNG\r\n\x1a\n")):
		return "image/png", "png"
	case bytes.HasPrefix(b, []byte("\xff\xd8\xff")):
		return "image/jpeg", "jpg"
	case bytes.HasPrefix(b, []byte("GIF87a")), bytes.HasPrefix(b, []byte("GIF89a")):
		return "image/gif", "gif"
	case len(b) > 12 && string(b[:4]) == "RIFF" && string(b[8:12]) == "WEBP":
		return "image/webp", "webp"
	}
	return "", ""
}

// shrink는 긴 변을 MaxSide로 줄인다. jpg는 jpg로, png·webp는 png로 저장한다.
func shrink(b []byte, ext string) ([]byte, string, string, int, int, error) {
	src, _, err := image.Decode(bytes.NewReader(b))
	if err != nil {
		return nil, "", "", 0, 0, fmt.Errorf("이미지를 읽지 못했어요: %w", err)
	}
	sb := src.Bounds()
	w, h := sb.Dx(), sb.Dy()
	if w >= h {
		h, w = max(1, h*MaxSide/w), MaxSide
	} else {
		w, h = max(1, w*MaxSide/h), MaxSide
	}
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, sb, draw.Over, nil)
	var out bytes.Buffer
	if ext == "jpg" {
		err = jpeg.Encode(&out, dst, &jpeg.Options{Quality: 85})
		return out.Bytes(), "image/jpeg", "jpg", w, h, err
	}
	err = png.Encode(&out, dst)
	return out.Bytes(), "image/png", "png", w, h, err
}

// CleanOrphans는 olderThan보다 오래됐는데 어떤 글에도 쓰이지 않는 이미지를 지운다(스케줄러가 부른다).
// 쓰는 중인 글(브라우저 임시 저장)에 붙은 이미지가 지워지지 않도록 넉넉히 기다린다.
func (s *Store) CleanOrphans(ctx context.Context, olderThan time.Duration) (int, error) {
	cut := time.Now().Add(-olderThan).UnixMilli()
	rows, err := s.DB.QueryContext(ctx, `SELECT name FROM uploads u WHERE created_at < ?
		AND NOT EXISTS (SELECT 1 FROM post_uploads pu WHERE pu.upload_name = u.name)`, cut)
	if err != nil {
		return 0, err
	}
	var names []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			rows.Close()
			return 0, err
		}
		names = append(names, n)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	n := 0
	for _, name := range names {
		if !ValidName(name) {
			continue
		}
		res, err := s.DB.ExecContext(ctx, `DELETE FROM uploads WHERE name = ?
			AND NOT EXISTS (SELECT 1 FROM post_uploads pu WHERE pu.upload_name = ?)`, name, name)
		if err != nil {
			return n, err
		}
		if k, _ := res.RowsAffected(); k == 0 {
			continue // 그 사이 글에 쓰였다
		}
		if err := os.Remove(filepath.Join(s.Dir, name)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return n, err
		}
		n++
	}
	return n, nil
}
