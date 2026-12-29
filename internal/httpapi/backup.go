package httpapi

import (
	"errors"
	"io"
	"net/http"
	"os"
	"os/user"
	"strconv"

	"github.com/sapock/buseo-alimi/internal/archive"
	"github.com/sapock/buseo-alimi/internal/audit"
	"github.com/sapock/buseo-alimi/internal/auth"
	"github.com/sapock/buseo-alimi/internal/events"
	"github.com/sapock/buseo-alimi/internal/posts"
)

func (h *handlers) kickBackup() {
	if h.Backup != nil {
		h.Backup.Kick()
	}
}

func (h *handlers) needBackup(w http.ResponseWriter) bool {
	if h.Backup == nil || h.Restorer == nil {
		writeError(w, http.StatusServiceUnavailable, "unavailable", "백업 기능이 꺼져 있어요")
		return false
	}
	return true
}

func archiveError(w http.ResponseWriter, err error) {
	var ve *archive.ValidationError
	if errors.As(err, &ve) {
		writeError(w, http.StatusBadRequest, "invalid", ve.Msg)
		return
	}
	postError(w, err)
}

type dirInfo struct {
	Path    string `json:"path"`    // 지금 쓰는 폴더
	Default string `json:"default"` // 설정 파일(alimi.toml) 값
	Custom  bool   `json:"custom"`  // 관리 화면에서 고른 값인지
}

// backupStatus는 GET /api/admin/backup — 폴더, 마지막 결과, 밀린 수, DB 사본 목록.
func (h *handlers) backupStatus(w http.ResponseWriter, r *http.Request) {
	if !h.needBackup(w) {
		return
	}
	ctx := r.Context()
	d := h.Backup.Dirs
	var written, pending int
	_ = h.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM posts WHERE status IN ('done','archived') AND backup_at IS NOT NULL`).Scan(&written)
	ids, _ := archive.Pending(ctx, h.DB, 1000)
	pending = len(ids)
	account := ""
	if u, err := user.Current(); err == nil {
		account = u.Username
	}
	host, _ := os.Hostname()
	backupDir := d.Backup(ctx)
	writeJSON(w, http.StatusOK, map[string]any{
		"archive":   dirInfo{Path: d.Archive(ctx), Default: d.DefaultArchive, Custom: d.Custom(ctx, archive.KeyArchiveDir) != ""},
		"backup":    dirInfo{Path: backupDir, Default: d.DefaultBackup, Custom: d.Custom(ctx, archive.KeyBackupDir) != ""},
		"keep":      h.Backup.Keep,
		"dailyHour": archive.DailyHour,
		"status":    h.Backup.Status(),
		"written":   written,
		"pending":   pending,
		"dbFiles":   archive.ListDB(backupDir),
		"account":   account,
		"computer":  host,
		"separator": string(os.PathSeparator),
	})
}

// backupSettings는 PUT /api/admin/backup {archiveDir, backupDir, rewriteAll} — 폴더를 바꾼다("" = 기본값).
func (h *handlers) backupSettings(w http.ResponseWriter, r *http.Request) {
	if !h.needBackup(w) {
		return
	}
	var body struct {
		ArchiveDir *string `json:"archiveDir"`
		BackupDir  *string `json:"backupDir"`
		RewriteAll bool    `json:"rewriteAll"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	ctx := r.Context()
	d := h.Backup.Dirs
	before := map[string]string{"archive": d.Archive(ctx), "backup": d.Backup(ctx)}
	if body.ArchiveDir != nil {
		if _, err := d.Set(ctx, archive.KeyArchiveDir, *body.ArchiveDir); err != nil {
			archiveError(w, err)
			return
		}
	}
	if body.BackupDir != nil {
		if _, err := d.Set(ctx, archive.KeyBackupDir, *body.BackupDir); err != nil {
			archiveError(w, err)
			return
		}
	}
	// 글 백업 폴더가 바뀌면 완료된 글을 새 폴더에 모두 다시 쓴다(고르면).
	if body.RewriteAll && d.Archive(ctx) != before["archive"] {
		if _, err := h.DB.ExecContext(ctx, `UPDATE posts SET backup_at = NULL, backup_path = '' WHERE status IN ('done','archived')`); err != nil {
			internalError(w, err)
			return
		}
	}
	id := auth.From(ctx)
	audit.Log(ctx, h.DB, audit.Entry{ActorID: id.ActorID(), IP: id.IP, Action: "backup.settings", TargetType: "settings",
		Detail: map[string]any{"before": before, "after": map[string]string{"archive": d.Archive(ctx), "backup": d.Backup(ctx)}}})
	h.kickBackup()
	h.backupStatus(w, r)
}

// backupDBNow는 POST /api/admin/backup/db — 지금 DB 사본을 뜬다.
func (h *handlers) backupDBNow(w http.ResponseWriter, r *http.Request) {
	if !h.needBackup(w) {
		return
	}
	dir := h.Backup.Dirs.Backup(r.Context())
	if _, err := archive.CheckWritable(dir); err != nil {
		archiveError(w, err)
		return
	}
	path, err := archive.BackupNow(r.Context(), h.DB, dir)
	if err != nil {
		internalError(w, err)
		return
	}
	id := auth.From(r.Context())
	audit.Log(r.Context(), h.DB, audit.Entry{ActorID: id.ActorID(), IP: id.IP, Action: "backup.db", TargetType: "settings",
		Detail: map[string]any{"file": path}})
	writeJSON(w, http.StatusOK, map[string]string{"path": path})
}

// backupRunNow는 POST /api/admin/backup/run — 밀린 글 백업을 지금 쓴다.
func (h *handlers) backupRunNow(w http.ResponseWriter, r *http.Request) {
	if !h.needBackup(w) {
		return
	}
	n, err := h.Backup.WritePending(r.Context())
	resp := map[string]any{"written": n}
	if err != nil {
		resp["error"] = err.Error()
	}
	writeJSON(w, http.StatusOK, resp)
}

// browseFolders는 GET /api/admin/fs?path= — 서버 PC의 폴더 찾아보기.
func (h *handlers) browseFolders(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, archive.Browse(r.URL.Query().Get("path")))
}

// makeFolder는 POST /api/admin/fs/mkdir {parent, name}.
func (h *handlers) makeFolder(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Parent string `json:"parent"`
		Name   string `json:"name"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	p, err := archive.Mkdir(body.Parent, body.Name)
	if err != nil {
		archiveError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"path": p})
}

// restorePostFile는 POST /api/admin/restore (multipart files) — post.json(+이미지, 또는 zip)으로 글을 되살린다.
func (h *handlers) restorePostFile(w http.ResponseWriter, r *http.Request) {
	if !h.needBackup(w) {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, archive.MaxRestoreBytes+(1<<20))
	if err := r.ParseMultipartForm(16 << 20); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "파일을 읽지 못했어요(너무 크면 60MB까지예요)")
		return
	}
	defer r.MultipartForm.RemoveAll()
	var files []archive.InFile
	for _, fh := range r.MultipartForm.File["files"] {
		f, err := fh.Open()
		if err != nil {
			internalError(w, err)
			return
		}
		b, err := io.ReadAll(f)
		f.Close()
		if err != nil {
			internalError(w, err)
			return
		}
		files = append(files, archive.InFile{Name: fh.Filename, Data: b})
	}
	if len(files) == 0 {
		writeError(w, http.StatusBadRequest, "invalid", "파일을 골라 주세요")
		return
	}
	id := auth.From(r.Context())
	res, err := h.Restorer.Restore(r.Context(), files, id.ActorID())
	if err != nil {
		archiveError(w, err)
		return
	}
	audit.Log(r.Context(), h.DB, audit.Entry{ActorID: id.ActorID(), IP: id.IP, Action: "post.restore_file", TargetType: "post",
		TargetID: strconv.FormatInt(res.ID, 10), Detail: map[string]any{"originalId": res.OriginalID, "title": res.Title}})
	h.Hub.Publish(events.Event{Type: "post.changed", Data: map[string]any{"id": res.ID}})
	writeJSON(w, http.StatusOK, res)
}

// writePostBackup은 POST /api/posts/{id}/backup — '백업 파일 다시 쓰기'(완료·보관 글, 고칠 수 있는 사람).
func (h *handlers) writePostBackup(w http.ResponseWriter, r *http.Request) {
	if !h.needBackup(w) {
		return
	}
	p, ok := h.loadPost(w, r, true)
	if !ok {
		return
	}
	if p.Status != posts.StatusDone && p.Status != posts.StatusArchived {
		writeError(w, http.StatusBadRequest, "invalid", "완료되거나 보관된 글만 백업 파일을 써요")
		return
	}
	path, err := h.Backup.Writer.Write(r.Context(), p.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "backup_failed", "백업 파일을 쓰지 못했어요: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"path": path})
}
