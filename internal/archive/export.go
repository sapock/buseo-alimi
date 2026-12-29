package archive

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/sapock/buseo-alimi/internal/content"
	"github.com/sapock/buseo-alimi/internal/posts"
	"github.com/sapock/buseo-alimi/internal/uploads"
)

// 파일 형식(설계안 5.6).
const (
	FormatName    = "buseo-alimi/post"
	FormatVersion = 1
	JSONName      = "post.json"
)

var seoul = func() *time.Location {
	if l, err := time.LoadLocation("Asia/Seoul"); err == nil {
		return l
	}
	return time.FixedZone("KST", 9*3600)
}()

// PersonRef는 파일에 적는 사람이다.
type PersonRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// File은 post.json 내용이다.
type File struct {
	Format       string         `json:"format"`
	Version      int            `json:"version"`
	ExportedAt   string         `json:"exportedAt"`
	ID           int64          `json:"id"`
	Category     string         `json:"category"`
	Title        string         `json:"title"`
	Status       string         `json:"status"`
	Source       string         `json:"source"`
	Author       *PersonRef     `json:"author"`
	CreatedAt    string         `json:"createdAt"`
	UpdatedAt    string         `json:"updatedAt"`
	DueAt        *string        `json:"dueAt"`
	DoneAt       *string        `json:"doneAt"`
	ArchivedAt   *string        `json:"archivedAt"`
	Target       string         `json:"target"`
	Targets      []PersonRef    `json:"targets"` // 개인 선택, 또는 완료 때 고정한 '부서 전체' 대상
	Editors      []PersonRef    `json:"editors"`
	Body         FileBody       `json:"body"`
	Links        []posts.Link   `json:"links"`
	Images       []FileImage    `json:"images"`
	Poll         *FilePoll      `json:"poll,omitempty"` // 투표 Todo만
	Responses    []FileResponse `json:"responses"`
	NotResponded []PersonRef    `json:"notResponded"`
	History      []FileHistory  `json:"history"`
}

// FileBody는 본문이다. 이미지 주소는 같은 폴더의 파일 이름(img_01.png)으로 바꿔 둔다.
type FileBody struct {
	Format string `json:"format"`
	Source string `json:"source"`
	HTML   string `json:"html"`
}

// FileImage는 본문 이미지 파일 하나다.
type FileImage struct {
	File   string `json:"file"`
	Upload string `json:"upload"` // 알리미 안의 원래 이름
}

// FileResponse는 완료 응답 하나다.
type FileResponse struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Done bool   `json:"done"`
	At   string `json:"at"`
	Memo string `json:"memo"`
	By   string `json:"by,omitempty"`
	// 투표(익명이 아닐 때)만: 고른 선택지 이름과 '기타' 답.
	Choices []string `json:"choices,omitempty"`
	Other   string   `json:"other,omitempty"`
}

// FilePoll은 투표 설정과 결과다. 익명 투표는 누가 무엇을 골랐는지 남기지 않고 숫자만 남긴다.
type FilePoll struct {
	Multi     bool             `json:"multi"`
	Anonymous bool             `json:"anonymous"`
	Other     bool             `json:"other"`
	Options   []string         `json:"options"`
	Voters    int              `json:"voters"`
	Results   []FilePollResult `json:"results"`
	Others    []string         `json:"others"` // '기타' 답(익명이면 이름 없이)
}

// FilePollResult는 선택지 하나의 표 수다.
type FilePollResult struct {
	Label string `json:"label"`
	Count int    `json:"count"`
}

// FileHistory는 변경 기록 한 줄이다.
type FileHistory struct {
	At     string          `json:"at"`
	By     string          `json:"by"`
	Action string          `json:"action"`
	Detail json.RawMessage `json:"detail,omitempty"`
}

// tsFormat은 파일에 적는 시각 형식이다(ms까지 — 되살릴 때 같은 글인지 비교하려고).
const tsFormat = "2006-01-02T15:04:05.000Z07:00"

func ts(ms int64) string { return time.UnixMilli(ms).In(seoul).Format(tsFormat) }

func tsp(ms *int64) *string {
	if ms == nil {
		return nil
	}
	s := ts(*ms)
	return &s
}

func parseTS(s string) (int64, error) {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return 0, err
	}
	return t.UnixMilli(), nil
}

// Writer는 글을 백업 폴더에 쓴다.
type Writer struct {
	DB         *sql.DB
	Posts      *posts.Store
	Dirs       *Dirs
	UploadsDir string
	Now        func() time.Time
}

func (w *Writer) now() time.Time {
	if w.Now != nil {
		return w.Now()
	}
	return time.Now()
}

// Build는 글 id의 post.json 내용과 넣을 이미지(파일 이름 → 업로드 이름)를 만든다.
func (w *Writer) Build(ctx context.Context, id int64) (File, map[string]string, error) {
	p, err := w.Posts.Get(ctx, id)
	if err != nil {
		return File{}, nil, err
	}
	var archived sql.NullInt64
	if err := w.DB.QueryRowContext(ctx, `SELECT archived_at FROM posts WHERE id = ?`, id).Scan(&archived); err != nil {
		return File{}, nil, err
	}
	f := File{
		Format: FormatName, Version: FormatVersion, ExportedAt: w.now().In(seoul).Format(time.RFC3339),
		ID: p.ID, Category: p.Category, Title: p.Title, Status: p.Status, Source: p.Source,
		CreatedAt: ts(p.CreatedAt), UpdatedAt: ts(p.UpdatedAt), DueAt: tsp(p.DueAt), DoneAt: tsp(p.DoneAt),
		Target: p.TargetType, Targets: refs(p.Targets), Editors: refs(p.Editors), Links: p.Links,
		Images: []FileImage{}, Responses: []FileResponse{}, NotResponded: []PersonRef{}, History: []FileHistory{},
	}
	if archived.Valid {
		f.ArchivedAt = tsp(&archived.Int64)
	}
	if p.Author != nil {
		f.Author = &PersonRef{ID: p.Author.ID, Name: p.Author.Name}
	}

	// 이미지: /uploads/<해시> → img_01.png
	repl := map[string]string{}
	files := map[string]string{}
	for i, name := range content.UploadNames(p.BodyHTML) {
		if !uploads.ValidName(name) {
			continue
		}
		file := fmt.Sprintf("img_%02d%s", i+1, filepath.Ext(name))
		repl["/uploads/"+name] = file
		files[file] = name
		f.Images = append(f.Images, FileImage{File: file, Upload: name})
	}
	f.Body = FileBody{Format: p.BodyFormat, HTML: content.ReplaceImageSrcs(p.BodyHTML, repl), Source: p.BodySource}
	if p.BodyFormat == posts.FormatHTML {
		f.Body.Source = f.Body.HTML
	} else {
		for from, to := range repl {
			f.Body.Source = strings.ReplaceAll(f.Body.Source, from, to)
		}
	}

	if p.Category == posts.CategoryTodo {
		rs, err := w.Posts.Responses(ctx, id)
		if err != nil {
			return File{}, nil, err
		}
		for _, r := range rs.Done {
			f.Responses = append(f.Responses, FileResponse{ID: r.ID, Name: r.Name, Done: true, At: ts(*r.RespondedAt), Memo: r.Memo, By: r.By,
				Choices: r.Choices, Other: r.Other})
		}
		if p.Poll != nil {
			res, err := w.Posts.PollResult(ctx, p, "")
			if err != nil {
				return File{}, nil, err
			}
			fp := &FilePoll{Multi: p.Poll.Multi, Anonymous: p.Poll.Anonymous, Other: p.Poll.Other, Options: []string{},
				Voters: res.Voters, Results: []FilePollResult{}, Others: []string{}}
			for _, o := range res.Options {
				fp.Options = append(fp.Options, o.Label)
				fp.Results = append(fp.Results, FilePollResult{Label: o.Label, Count: o.Count})
			}
			for _, a := range res.Others {
				fp.Others = append(fp.Others, a.Text)
			}
			f.Poll = fp
		}
		for _, r := range rs.Pending {
			f.NotResponded = append(f.NotResponded, PersonRef{ID: r.ID, Name: r.Name})
		}
	}

	rows, err := w.DB.QueryContext(ctx, `SELECT a.at, COALESCE(a.actor_id, ''), a.action, a.detail FROM audit_log a
		WHERE a.target_type = 'post' AND a.target_id = ? ORDER BY a.at, a.id`, fmt.Sprint(id))
	if err != nil {
		return File{}, nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var at int64
		var h FileHistory
		var detail string
		if err := rows.Scan(&at, &h.By, &h.Action, &detail); err != nil {
			return File{}, nil, err
		}
		h.At = ts(at)
		if detail != "" && detail != "{}" && json.Valid([]byte(detail)) {
			h.Detail = json.RawMessage(detail)
		}
		f.History = append(f.History, h)
	}
	return f, files, rows.Err()
}

func refs(ps []posts.Person) []PersonRef {
	out := make([]PersonRef, 0, len(ps))
	for _, p := range ps {
		out = append(out, PersonRef{ID: p.ID, Name: p.Name})
	}
	return out
}

// Write는 글 id를 <백업 폴더>/YYYY/MM/<번호>_<제목>/ 에 쓰고 그 폴더를 돌려준다.
// 다 쓴 임시 폴더를 이름만 바꿔 넣으므로, 쓰다 끊겨도 반쯤 쓴 폴더가 남지 않는다.
func (w *Writer) Write(ctx context.Context, id int64) (string, error) {
	f, files, err := w.Build(ctx, id)
	if err != nil {
		return "", err
	}
	root := w.Dirs.Archive(ctx)
	base := w.now()
	if f.DoneAt != nil {
		if t, err := time.Parse(time.RFC3339, *f.DoneAt); err == nil {
			base = t
		}
	}
	base = base.In(seoul)
	parent := filepath.Join(root, base.Format("2006"), base.Format("01"))
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return "", fmt.Errorf("백업 폴더를 만들 수 없어요(%s): %w", parent, err)
	}
	final := filepath.Join(parent, FolderName(f.ID, f.Title))

	tmp := filepath.Join(parent, fmt.Sprintf(".tmp-%d-%s", f.ID, randHex()))
	if err := os.Mkdir(tmp, 0o755); err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp) // 이름을 바꾼 뒤에는 없다.
	b, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return "", err
	}
	if err := writeFile(filepath.Join(tmp, JSONName), b); err != nil {
		return "", err
	}
	for file, upload := range files {
		if err := copyFile(filepath.Join(w.UploadsDir, upload), filepath.Join(tmp, file)); err != nil {
			return "", fmt.Errorf("이미지 %s 복사: %w", file, err)
		}
	}
	if err := os.RemoveAll(final); err != nil {
		return "", err
	}
	if err := os.Rename(tmp, final); err != nil {
		return "", err
	}

	// 예전 폴더(제목·완료 날짜가 바뀌었을 때)는 같은 백업 폴더 안에 있을 때만 지운다.
	var old string
	_ = w.DB.QueryRowContext(ctx, `SELECT backup_path FROM posts WHERE id = ?`, id).Scan(&old)
	if old != "" && old != final && isOwnFolder(root, old, id) {
		_ = os.RemoveAll(old)
	}
	if _, err := w.DB.ExecContext(ctx, `UPDATE posts SET backup_at = ?, backup_path = ? WHERE id = ?`,
		w.now().UnixMilli(), final, id); err != nil {
		return final, err
	}
	return final, nil
}

// isOwnFolder는 old가 root 아래에 있고 같은 글의 post.json을 담고 있는지다(엉뚱한 폴더를 지우지 않게).
func isOwnFolder(root, old string, id int64) bool {
	rel, err := filepath.Rel(root, old)
	if err != nil || rel == "." || strings.HasPrefix(rel, "..") {
		return false
	}
	b, err := os.ReadFile(filepath.Join(old, JSONName))
	if err != nil {
		return false
	}
	var f struct {
		Format string `json:"format"`
		ID     int64  `json:"id"`
	}
	return json.Unmarshal(b, &f) == nil && f.Format == FormatName && f.ID == id
}

var badName = regexp.MustCompile(`[<>:"/\\|?*\x00-\x1f]+`)
var spaces = regexp.MustCompile(`\s+`)

// FolderName은 "0042_4분기-예산-조사서" 꼴 폴더 이름이다(Windows에서 못 쓰는 글자는 뺀다).
func FolderName(id int64, title string) string {
	s := badName.ReplaceAllString(title, " ")
	s = strings.Trim(spaces.ReplaceAllString(strings.TrimSpace(s), "-"), ".-")
	if utf8.RuneCountInString(s) > 40 {
		s = strings.TrimRight(string([]rune(s)[:40]), ".-")
	}
	if s == "" {
		return fmt.Sprintf("%04d", id)
	}
	return fmt.Sprintf("%04d_%s", id, s)
}

func randHex() string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func writeFile(path string, b []byte) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if _, err := f.Write(b); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("원본 이미지가 없어요")
		}
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// Pending은 백업 파일을 (다시) 써야 하는 글 번호다: 완료·보관인데 아직 안 썼거나 그 뒤에 바뀐 글.
func Pending(ctx context.Context, db *sql.DB, limit int) ([]int64, error) {
	rows, err := db.QueryContext(ctx, `SELECT id FROM posts WHERE status IN ('done', 'archived')
		AND (backup_at IS NULL OR backup_at < updated_at
		     OR EXISTS (SELECT 1 FROM responses r WHERE r.post_id = posts.id AND r.responded_at > posts.backup_at))
		ORDER BY id LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}
