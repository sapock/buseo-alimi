package archive

import (
	"archive/zip"
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"
	"time"

	"github.com/sapock/buseo-alimi/internal/content"
	"github.com/sapock/buseo-alimi/internal/posts"
	"github.com/sapock/buseo-alimi/internal/uploads"
)

// 되살리기 크기 제한.
const (
	MaxRestoreBytes = 60 << 20
	MaxRestoreFiles = 200
)

// InFile은 올린 파일 하나다.
type InFile struct {
	Name string
	Data []byte
}

// Restored는 되살린 결과다.
type Restored struct {
	ID         int64    `json:"id"`
	OriginalID int64    `json:"originalId"`
	Title      string   `json:"title"`
	Status     string   `json:"status"`
	Images     int      `json:"images"`
	Notes      []string `json:"notes"` // 빠진 사람·이미지 같은 알림
}

// Restorer는 post.json(+이미지)로 글을 다시 만든다.
type Restorer struct {
	DB      *sql.DB
	Uploads *uploads.Store
	Now     func() time.Time
}

// Restore는 올린 파일들에서 post.json을 찾아 글을 만든다. zip이면 풀어서 본다.
// by는 되살린 관리자 ID(이미지 업로드 기록용).
func (r *Restorer) Restore(ctx context.Context, in []InFile, by string) (Restored, error) {
	files, err := expand(in)
	if err != nil {
		return Restored{}, err
	}
	var jsonPath string
	var raw []byte
	for name, b := range files {
		if path.Base(name) == JSONName {
			if raw != nil {
				return Restored{}, invalid("post.json이 여러 개예요. 글 하나씩 올려 주세요")
			}
			jsonPath, raw = name, b
		}
	}
	if raw == nil {
		return Restored{}, invalid("post.json을 찾지 못했어요. 백업 폴더의 post.json(과 이미지)을 골라 주세요")
	}
	var f File
	if err := json.Unmarshal(raw, &f); err != nil {
		return Restored{}, invalid("post.json을 읽을 수 없어요: %v", err)
	}
	if f.Format != FormatName {
		return Restored{}, invalid("부서 알리미 백업 파일이 아니에요")
	}
	if f.Version > FormatVersion {
		return Restored{}, invalid("더 새 버전의 알리미가 만든 파일이에요(%d). 알리미를 업데이트해 주세요", f.Version)
	}
	if f.Category != posts.CategoryNotice && f.Category != posts.CategoryTodo {
		return Restored{}, invalid("글 종류가 올바르지 않아요")
	}
	if strings.TrimSpace(f.Title) == "" {
		return Restored{}, invalid("제목이 없어요")
	}
	created, err := parseTS(f.CreatedAt)
	if err != nil {
		return Restored{}, invalid("등록 시각을 읽을 수 없어요")
	}
	updated, err := parseTS(f.UpdatedAt)
	if err != nil {
		updated = created
	}
	optTS := func(s *string) *int64 {
		if s == nil {
			return nil
		}
		v, err := parseTS(*s)
		if err != nil {
			return nil
		}
		return &v
	}
	due, done, archived := optTS(f.DueAt), optTS(f.DoneAt), optTS(f.ArchivedAt)
	status := f.Status
	switch status {
	case posts.StatusOpen, posts.StatusDone, posts.StatusArchived:
	default:
		status = posts.StatusDone
	}
	if status != posts.StatusOpen && done == nil {
		done = &updated
	}
	target := f.Target
	if target != posts.TargetAll && target != posts.TargetSelected {
		target = posts.TargetAll
	}
	format := f.Body.Format
	if format != posts.FormatHTML && format != posts.FormatMD {
		format = posts.FormatHTML
	}
	res := Restored{OriginalID: f.ID, Title: f.Title, Status: status, Notes: []string{}}

	// 같은 글이 이미 있으면 막는다(번호·제목·등록 시각이 같음).
	var dupID int64
	err = r.DB.QueryRowContext(ctx, `SELECT id FROM posts WHERE title = ? AND created_at = ?`, f.Title, created).Scan(&dupID)
	if err == nil {
		return res, invalid("이미 있는 글이에요(%d번). 되살릴 필요가 없어요", dupID)
	} else if !errors.Is(err, sql.ErrNoRows) {
		return res, err
	}

	// 이미지: 본문의 img_01.png → 올린 파일 → /uploads/<해시>
	dir := path.Dir(jsonPath)
	repl := map[string]string{}
	for _, src := range content.ImageSrcs(f.Body.HTML) {
		if strings.Contains(src, "/") || strings.Contains(src, ":") {
			continue // 바깥 주소는 그대로
		}
		b, ok := files[path.Join(dir, src)]
		if !ok {
			b, ok = byBase(files, src)
		}
		if !ok {
			res.Notes = append(res.Notes, "이미지 "+src+"가 없어 빠졌어요. 같은 폴더의 이미지도 함께 골라 주세요")
			continue
		}
		u, err := r.Uploads.SaveBytes(ctx, b, by)
		if err != nil {
			res.Notes = append(res.Notes, fmt.Sprintf("이미지 %s를 넣지 못했어요: %v", src, err))
			continue
		}
		repl[src] = u.URL
		res.Images++
	}
	var html, source string
	if format == posts.FormatMD {
		source = f.Body.Source
		for from, to := range repl {
			source = strings.ReplaceAll(source, "("+from+")", "("+to+")")
		}
		html = content.Markdown(source)
	} else {
		html = content.Sanitize(content.ReplaceImageSrcs(f.Body.HTML, repl))
		source = html
	}
	text := content.Text(html)

	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return res, err
	}
	defer tx.Rollback()

	exists := func(id string) (string, bool) {
		var canon string
		err := tx.QueryRowContext(ctx, `SELECT id FROM members WHERE id = ? COLLATE NOCASE`, id).Scan(&canon)
		return canon, err == nil
	}
	var author any
	if f.Author != nil {
		if id, ok := exists(f.Author.ID); ok {
			author = id
		} else {
			res.Notes = append(res.Notes, fmt.Sprintf("글쓴이 %s(%s)가 명단에 없어 '시스템'으로 넣었어요", f.Author.Name, f.Author.ID))
		}
	}
	// 원래 번호가 비어 있으면 그 번호를 쓴다.
	var idArg any
	var taken int
	_ = tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM posts WHERE id = ?`, f.ID).Scan(&taken)
	if f.ID > 0 && taken == 0 {
		idArg = f.ID
	} else if f.ID > 0 {
		res.Notes = append(res.Notes, fmt.Sprintf("%d번은 다른 글이 쓰고 있어 새 번호로 넣었어요", f.ID))
	}
	targetsFixed := target == posts.TargetAll && status != posts.StatusOpen && len(f.Targets) > 0
	src := f.Source
	if src != "merge_master" {
		src = "manual"
	}
	now := time.Now().UnixMilli()
	if r.Now != nil {
		now = r.Now().UnixMilli()
	}
	ins, err := tx.ExecContext(ctx, `INSERT INTO posts (id, category, title, body_format, body_source, body_html, body_text,
		author_id, due_at, target_type, targets_fixed, status, source, created_at, updated_at, done_at, archived_at, backup_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		idArg, f.Category, f.Title, format, source, html, text, author, due, target, targetsFixed, status, src,
		created, updated, done, archived, now)
	if err != nil {
		return res, err
	}
	if res.ID, err = ins.LastInsertId(); err != nil {
		return res, err
	}
	id := res.ID

	var missing []string
	addPeople := func(table string, people []PersonRef) error {
		for _, p := range people {
			canon, ok := exists(p.ID)
			if !ok {
				missing = append(missing, p.Name)
				continue
			}
			if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO `+table+` (post_id, member_id) VALUES (?, ?)`, id, canon); err != nil {
				return err
			}
		}
		return nil
	}
	if target == posts.TargetSelected || targetsFixed {
		if err := addPeople("post_targets", f.Targets); err != nil {
			return res, err
		}
	}
	if err := addPeople("post_editors", f.Editors); err != nil {
		return res, err
	}
	for i, l := range f.Links {
		if _, err := tx.ExecContext(ctx, `INSERT INTO post_links (post_id, position, label, url) VALUES (?, ?, ?, ?)`, id, i, l.Label, l.URL); err != nil {
			return res, err
		}
	}
	for _, name := range content.UploadNames(html) {
		if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO post_uploads (post_id, upload_name) SELECT ?, name FROM uploads WHERE name = ?`, id, name); err != nil {
			return res, err
		}
	}
	// 투표: 선택지를 넣고, 이름 → 새 선택지 번호.
	optionID := map[string]int64{}
	poll := f.Poll != nil && f.Category == posts.CategoryTodo && len(f.Poll.Options) >= 2
	if poll {
		if _, err := tx.ExecContext(ctx, `UPDATE posts SET poll = 1, poll_multi = ?, poll_anonymous = ?, poll_other = ? WHERE id = ?`,
			f.Poll.Multi, f.Poll.Anonymous, f.Poll.Other, id); err != nil {
			return res, err
		}
		for i, label := range f.Poll.Options {
			if _, dup := optionID[label]; dup {
				continue
			}
			ins, err := tx.ExecContext(ctx, `INSERT INTO poll_options (post_id, position, label) VALUES (?, ?, ?)`, id, i, label)
			if err != nil {
				return res, err
			}
			if optionID[label], err = ins.LastInsertId(); err != nil {
				return res, err
			}
		}
		if f.Poll.Anonymous && f.Poll.Voters > 0 {
			res.Notes = append(res.Notes, "익명 투표는 누가 무엇을 골랐는지 파일에 없어서 투표 결과 숫자는 되살리지 못했어요(파일의 poll.results에 남아 있어요)")
		}
	}
	for _, rsp := range f.Responses {
		if !rsp.Done {
			continue
		}
		canon, ok := exists(rsp.ID)
		if !ok {
			missing = append(missing, rsp.Name)
			continue
		}
		at, err := parseTS(rsp.At)
		if err != nil {
			at = updated
		}
		rby := "self"
		if rsp.By == "merge_master" {
			rby = "merge_master"
		}
		other := ""
		if poll {
			other = rsp.Other
		}
		if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO responses (post_id, member_id, memo, other, by, responded_at) VALUES (?, ?, ?, ?, ?, ?)`,
			id, canon, rsp.Memo, other, rby, at); err != nil {
			return res, err
		}
		if poll {
			for _, c := range rsp.Choices {
				if oid, ok := optionID[c]; ok {
					if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO poll_votes (post_id, member_id, option_id) VALUES (?, ?, ?)`, id, canon, oid); err != nil {
						return res, err
					}
				}
			}
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM posts_fts WHERE rowid = ?`, id); err != nil { // 남은 검색 색인
		return res, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO posts_fts (rowid, title, body_text) VALUES (?, ?, ?)`, id, f.Title, text); err != nil {
		return res, err
	}
	if len(missing) > 0 {
		res.Notes = append(res.Notes, "명단에 없는 사람은 빠졌어요: "+strings.Join(uniq(missing), ", "))
	}
	if err := tx.Commit(); err != nil {
		return res, err
	}
	return res, nil
}

func byBase(files map[string][]byte, name string) ([]byte, bool) {
	for k, v := range files {
		if path.Base(k) == name {
			return v, true
		}
	}
	return nil, false
}

func uniq(s []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, x := range s {
		if !seen[x] {
			seen[x] = true
			out = append(out, x)
		}
	}
	return out
}

// expand는 올린 파일을 이름 → 내용으로 모은다. zip은 풀어서 넣는다.
func expand(in []InFile) (map[string][]byte, error) {
	out := map[string][]byte{}
	total := 0
	add := func(name string, b []byte) error {
		total += len(b)
		if total > MaxRestoreBytes {
			return invalid("파일이 너무 커요(%dMB까지)", MaxRestoreBytes>>20)
		}
		if len(out) >= MaxRestoreFiles {
			return invalid("파일이 너무 많아요(%d개까지)", MaxRestoreFiles)
		}
		out[name] = b
		return nil
	}
	for _, f := range in {
		name := path.Base(strings.ReplaceAll(f.Name, `\`, "/"))
		if !strings.HasSuffix(strings.ToLower(name), ".zip") {
			if err := add(name, f.Data); err != nil {
				return nil, err
			}
			continue
		}
		zr, err := zip.NewReader(bytes.NewReader(f.Data), int64(len(f.Data)))
		if err != nil {
			return nil, invalid("zip 파일을 열 수 없어요: %v", err)
		}
		for _, zf := range zr.File {
			if zf.FileInfo().IsDir() {
				continue
			}
			if zf.UncompressedSize64 > MaxRestoreBytes {
				return nil, invalid("zip 안의 파일이 너무 커요")
			}
			rc, err := zf.Open()
			if err != nil {
				return nil, invalid("zip 안의 %s를 열 수 없어요", zf.Name)
			}
			b, err := io.ReadAll(io.LimitReader(rc, MaxRestoreBytes+1))
			rc.Close()
			if err != nil {
				return nil, err
			}
			if err := add(path.Clean("/" + strings.ReplaceAll(zf.Name, `\`, "/"))[1:], b); err != nil {
				return nil, err
			}
		}
	}
	return out, nil
}
