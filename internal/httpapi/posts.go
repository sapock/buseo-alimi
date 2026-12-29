package httpapi

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"strconv"

	"github.com/go-chi/chi/v5"

	"github.com/sapock/buseo-alimi/internal/audit"
	"github.com/sapock/buseo-alimi/internal/auth"
	"github.com/sapock/buseo-alimi/internal/content"
	"github.com/sapock/buseo-alimi/internal/events"
	"github.com/sapock/buseo-alimi/internal/posts"
	"github.com/sapock/buseo-alimi/internal/uploads"
)

func viewerOf(r *http.Request) posts.Viewer {
	id := auth.From(r.Context())
	return posts.Viewer{MemberID: id.ActorID(), Admin: id.Admin}
}

// readJSONLimit는 readJSON과 같지만 크기 제한을 정한다(글 본문은 크다).
func readJSONLimit(w http.ResponseWriter, r *http.Request, v any, limit int64) bool {
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			writeError(w, http.StatusRequestEntityTooLarge, "too_large", "본문이 너무 커요. 이미지는 붙여넣어 올리고 본문에는 넣지 말아 주세요")
			return false
		}
		writeError(w, http.StatusBadRequest, "bad_request", "요청 형식이 잘못됐어요: "+err.Error())
		return false
	}
	return true
}

func postError(w http.ResponseWriter, err error) {
	var ve *posts.ValidationError
	switch {
	case errors.As(err, &ve):
		writeError(w, http.StatusBadRequest, "invalid", ve.Msg)
	case errors.Is(err, posts.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", "글이 없어요")
	case errors.Is(err, posts.ErrForbidden):
		writeError(w, http.StatusForbidden, "forbidden", err.Error())
	default:
		internalError(w, err)
	}
}

// loadPost는 {id} 글을 읽고, 볼 수 있는지(edit이면 고칠 수 있는지) 본다.
// 볼 수 없는 글은 있는지도 알리지 않는다(404).
func (h *handlers) loadPost(w http.ResponseWriter, r *http.Request, edit bool) (posts.Post, bool) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", "글이 없어요")
		return posts.Post{}, false
	}
	p, err := h.Posts.Get(r.Context(), id)
	if err != nil {
		postError(w, err)
		return p, false
	}
	v := viewerOf(r)
	if !posts.CanView(p, v) {
		writeError(w, http.StatusNotFound, "not_found", "글이 없거나 볼 수 없는 글이에요")
		return p, false
	}
	if edit && !posts.CanEdit(p, v) {
		writeError(w, http.StatusForbidden, "forbidden", "글쓴이와 공동 담당자, 관리자만 고칠 수 있어요")
		return p, false
	}
	return p, true
}

type postView struct {
	Post     posts.Post `json:"post"`
	CanEdit  bool       `json:"canEdit"`
	IsTarget bool       `json:"isTarget"`
	// Todo만: 완료 현황(숫자)과 내 응답(안 했으면 null).
	Progress   *posts.Progress `json:"progress"`
	MyResponse *posts.Response `json:"myResponse"`
	// 투표 Todo만: 결과(글을 볼 수 있는 사람 모두에게).
	PollResult *posts.PollResult `json:"pollResult,omitempty"`
	// 고칠 수 있는 사람에게만: 백업 파일 폴더와 쓴 시각(아직이면 null).
	Backup *backupInfo `json:"backup,omitempty"`
}

type backupInfo struct {
	Path string `json:"path"`
	At   *int64 `json:"at"`
}

type saveResult struct {
	postView
	FailedImages []posts.FailedImage `json:"failedImages"`
}

func (h *handlers) postView(p posts.Post, r *http.Request) postView {
	v := viewerOf(r)
	out := postView{Post: p, CanEdit: posts.CanEdit(p, v), IsTarget: posts.IsTarget(p, v)}
	if out.CanEdit && (p.Status == posts.StatusDone || p.Status == posts.StatusArchived) {
		var b backupInfo
		if err := h.DB.QueryRowContext(r.Context(), `SELECT backup_path, backup_at FROM posts WHERE id = ?`, p.ID).Scan(&b.Path, &b.At); err == nil {
			out.Backup = &b
		}
	}
	if p.Category == posts.CategoryTodo {
		if pr, err := h.Posts.Progress(r.Context(), p.ID); err == nil {
			out.Progress = &pr
		} else {
			slog.Warn("완료 현황 읽기 실패", "post", p.ID, "err", err)
		}
		if mr, err := h.Posts.MyResponse(r.Context(), p.ID, v.MemberID); err == nil {
			out.MyResponse = mr
		} else {
			slog.Warn("내 응답 읽기 실패", "post", p.ID, "err", err)
		}
		if pr, err := h.Posts.PollResult(r.Context(), p, v.MemberID); err == nil {
			out.PollResult = pr
		} else {
			slog.Warn("투표 결과 읽기 실패", "post", p.ID, "err", err)
		}
	}
	return out
}

// listPosts는 GET /api/posts — 목록. 조건은 쿼리로 받는다(posts.ListOptions).
func (h *handlers) listPosts(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	num := func(k string) int {
		n, _ := strconv.Atoi(q.Get(k))
		return n
	}
	opt := posts.ListOptions{
		Trash:    q.Get("trash") == "1",
		View:     q.Get("view"),
		Category: q.Get("category"),
		Status:   q.Get("status"),
		Pending:  q.Get("pending") == "1",
		Overdue:  q.Get("overdue") == "1",
		Author:   q.Get("author"),
		Q:        q.Get("q"),
		Sort:     q.Get("sort"),
		Limit:    num("limit"),
		Offset:   num("offset"),
	}
	list, err := h.Posts.List(r.Context(), viewerOf(r), opt)
	if err != nil {
		internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (h *handlers) getPost(w http.ResponseWriter, r *http.Request) {
	p, ok := h.loadPost(w, r, false)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, h.postView(p, r))
}

func (h *handlers) prepare(r *http.Request, in posts.Input) (posts.Body, []posts.FailedImage) {
	return posts.Prepare(r.Context(), in.BodyFormat, in.BodySource, h.Uploads, auth.From(r.Context()).ActorID(), []string{r.Host})
}

func (h *handlers) createPost(w http.ResponseWriter, r *http.Request) {
	id := auth.From(r.Context())
	if !id.Known() {
		writeError(w, http.StatusForbidden, "forbidden", "명단에 있는 부서원만 글을 쓸 수 있어요. 위쪽 'ID로 들어가기'로 들어와 주세요")
		return
	}
	var in posts.Input
	if !readJSONLimit(w, r, &in, posts.MaxSource+64<<10) {
		return
	}
	if err := h.Posts.Normalize(r.Context(), &in); err != nil {
		postError(w, err)
		return
	}
	body, failed := h.prepare(r, in)
	pid, err := h.Posts.Create(r.Context(), id.ActorID(), in, body)
	if err != nil {
		postError(w, err)
		return
	}
	p, err := h.Posts.Get(r.Context(), pid)
	if err != nil {
		internalError(w, err)
		return
	}
	audit.Log(r.Context(), h.DB, audit.Entry{ActorID: id.ActorID(), IP: id.IP, Action: "post.create", TargetType: "post",
		TargetID: strconv.FormatInt(pid, 10), Detail: map[string]any{"title": p.Title, "category": p.Category, "dueAt": p.DueAt,
			"targetType": p.TargetType, "targets": in.Targets, "editors": in.Editors, "failedImages": len(failed)}})
	h.Hub.Publish(events.Event{Type: "post.changed", Data: map[string]any{"id": pid}})
	writeJSON(w, http.StatusCreated, saveResult{postView: h.postView(p, r), FailedImages: failed})
}

func (h *handlers) updatePost(w http.ResponseWriter, r *http.Request) {
	before, ok := h.loadPost(w, r, true)
	if !ok {
		return
	}
	var in posts.Input
	if !readJSONLimit(w, r, &in, posts.MaxSource+64<<10) {
		return
	}
	if err := h.Posts.Normalize(r.Context(), &in); err != nil {
		postError(w, err)
		return
	}
	body, failed := h.prepare(r, in)
	if err := h.Posts.Update(r.Context(), before.ID, in, body); err != nil {
		postError(w, err)
		return
	}
	p, err := h.Posts.Get(r.Context(), before.ID)
	if err != nil {
		internalError(w, err)
		return
	}
	id := auth.From(r.Context())
	audit.Log(r.Context(), h.DB, audit.Entry{ActorID: id.ActorID(), IP: id.IP, Action: "post.update", TargetType: "post",
		TargetID: strconv.FormatInt(p.ID, 10), Detail: map[string]any{
			"before": brief(before), "after": brief(p), "bodyChanged": before.BodyHTML != p.BodyHTML}})
	h.Hub.Publish(events.Event{Type: "post.changed", Data: map[string]any{"id": p.ID}})
	h.kickBackup()
	writeJSON(w, http.StatusOK, saveResult{postView: h.postView(p, r), FailedImages: failed})
}

// brief는 변경 기록에 남길 요약이다(본문 제외).
func brief(p posts.Post) map[string]any {
	ids := func(ps []posts.Person) []string {
		out := []string{}
		for _, x := range ps {
			out = append(out, x.ID)
		}
		return out
	}
	return map[string]any{"title": p.Title, "category": p.Category, "dueAt": p.DueAt, "targetType": p.TargetType,
		"targets": ids(p.Targets), "editors": ids(p.Editors), "links": len(p.Links), "status": p.Status, "poll": p.Poll}
}

func (h *handlers) setDue(w http.ResponseWriter, r *http.Request) {
	p, ok := h.loadPost(w, r, true)
	if !ok {
		return
	}
	var body struct {
		DueAt *int64 `json:"dueAt"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if err := h.Posts.SetDue(r.Context(), p.ID, body.DueAt); err != nil {
		postError(w, err)
		return
	}
	h.afterChange(w, r, p, "post.due", map[string]any{"before": p.DueAt, "after": body.DueAt})
}

func (h *handlers) setStatus(w http.ResponseWriter, r *http.Request) {
	p, ok := h.loadPost(w, r, true)
	if !ok {
		return
	}
	var body struct {
		Status string `json:"status"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if err := h.Posts.SetStatus(r.Context(), p.ID, body.Status); err != nil {
		postError(w, err)
		return
	}
	h.afterChange(w, r, p, "post.status", map[string]any{"before": p.Status, "after": body.Status})
}

func (h *handlers) trashPost(w http.ResponseWriter, r *http.Request) {
	p, ok := h.loadPost(w, r, true)
	if !ok {
		return
	}
	if err := h.Posts.Trash(r.Context(), p.ID); err != nil {
		postError(w, err)
		return
	}
	id := auth.From(r.Context())
	audit.Log(r.Context(), h.DB, audit.Entry{ActorID: id.ActorID(), IP: id.IP, Action: "post.trash", TargetType: "post",
		TargetID: strconv.FormatInt(p.ID, 10), Detail: map[string]any{"title": p.Title, "status": p.Status}})
	h.Hub.Publish(events.Event{Type: "post.deleted", Data: map[string]any{"id": p.ID}})
	w.WriteHeader(http.StatusNoContent)
}

func (h *handlers) restorePost(w http.ResponseWriter, r *http.Request) {
	p, ok := h.loadPost(w, r, true)
	if !ok {
		return
	}
	if err := h.Posts.Restore(r.Context(), p.ID); err != nil {
		postError(w, err)
		return
	}
	h.afterChange(w, r, p, "post.restore", map[string]any{"title": p.Title})
}

// afterChange는 기록을 남기고 알린 뒤 바뀐 글을 돌려준다.
func (h *handlers) afterChange(w http.ResponseWriter, r *http.Request, before posts.Post, action string, detail any) {
	id := auth.From(r.Context())
	audit.Log(r.Context(), h.DB, audit.Entry{ActorID: id.ActorID(), IP: id.IP, Action: action, TargetType: "post",
		TargetID: strconv.FormatInt(before.ID, 10), Detail: detail})
	h.Hub.Publish(events.Event{Type: "post.changed", Data: map[string]any{"id": before.ID}})
	h.kickBackup()
	p, err := h.Posts.Get(r.Context(), before.ID)
	if err != nil {
		internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, h.postView(p, r))
}

// respond는 PUT /api/posts/{id}/response — 대상자의 '완료했어요' {memo}, 투표 Todo면 투표 {choices, other}.
func (h *handlers) respond(w http.ResponseWriter, r *http.Request) {
	p, ok := h.loadPost(w, r, false)
	if !ok {
		return
	}
	var body struct {
		Memo    string  `json:"memo"`
		Choices []int64 `json:"choices"`
		Other   string  `json:"other"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	id := auth.From(r.Context())
	before, _ := h.Posts.MyResponse(r.Context(), p.ID, id.ActorID())
	var completed bool
	var err error
	detail := map[string]any{"memo": body.Memo}
	if p.Poll != nil {
		completed, err = h.Posts.Vote(r.Context(), p, id.ActorID(), body.Choices, body.Other)
		// 익명 투표는 변경 기록(백업 파일에도 들어감)에 무엇을 골랐는지 남기지 않는다.
		if p.Poll.Anonymous {
			detail = map[string]any{"vote": "익명"}
		} else {
			detail = map[string]any{"choices": optionLabels(p.Poll, body.Choices), "other": body.Other}
		}
	} else {
		completed, err = h.Posts.Respond(r.Context(), p, id.ActorID(), body.Memo)
	}
	if errors.Is(err, posts.ErrForbidden) {
		writeError(w, http.StatusForbidden, "forbidden", "이 Todo의 대상자만 응답할 수 있어요")
		return
	}
	if err != nil {
		postError(w, err)
		return
	}
	action := "response.create"
	if before != nil {
		action = "response.update"
	}
	audit.Log(r.Context(), h.DB, audit.Entry{ActorID: id.ActorID(), IP: id.IP, Action: action, TargetType: "post",
		TargetID: strconv.FormatInt(p.ID, 10), Detail: mergeDetail(detail, "completedPost", completed)})
	if completed {
		audit.Log(r.Context(), h.DB, audit.Entry{IP: id.IP, Action: "post.auto_done", TargetType: "post",
			TargetID: strconv.FormatInt(p.ID, 10), Detail: map[string]any{"reason": "all_responded"}})
	}
	h.Hub.Publish(events.Event{Type: "response.changed", Data: map[string]any{"postId": p.ID}})
	h.Hub.Publish(events.Event{Type: "post.changed", Data: map[string]any{"id": p.ID}})
	h.kickBackup()
	h.writePost(w, r, p.ID)
}

// unrespond는 DELETE /api/posts/{id}/response — 완료 취소(글이 진행 중일 때만).
func (h *handlers) unrespond(w http.ResponseWriter, r *http.Request) {
	p, ok := h.loadPost(w, r, false)
	if !ok {
		return
	}
	id := auth.From(r.Context())
	if err := h.Posts.Unrespond(r.Context(), p, id.ActorID()); err != nil {
		if errors.Is(err, posts.ErrForbidden) {
			writeError(w, http.StatusForbidden, "forbidden", "이 Todo의 대상자만 완료를 취소할 수 있어요")
			return
		}
		postError(w, err)
		return
	}
	audit.Log(r.Context(), h.DB, audit.Entry{ActorID: id.ActorID(), IP: id.IP, Action: "response.delete", TargetType: "post",
		TargetID: strconv.FormatInt(p.ID, 10)})
	h.Hub.Publish(events.Event{Type: "response.changed", Data: map[string]any{"postId": p.ID}})
	h.Hub.Publish(events.Event{Type: "post.changed", Data: map[string]any{"id": p.ID}})
	h.kickBackup()
	h.writePost(w, r, p.ID)
}

func optionLabels(p *posts.Poll, ids []int64) []string {
	out := []string{}
	for _, o := range p.Options {
		if slices.Contains(ids, o.ID) {
			out = append(out, o.Label)
		}
	}
	return out
}

func mergeDetail(m map[string]any, k string, v any) map[string]any {
	m[k] = v
	return m
}

func (h *handlers) writePost(w http.ResponseWriter, r *http.Request, id int64) {
	p, err := h.Posts.Get(r.Context(), id)
	if err != nil {
		internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, h.postView(p, r))
}

// upload는 POST /api/uploads (multipart file) — 붙여넣은 이미지를 올린다.
func (h *handlers) upload(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, uploads.MaxBytes+1<<20)
	f, _, err := r.FormFile("file")
	if err != nil {
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			writeError(w, http.StatusRequestEntityTooLarge, "too_large", uploads.ErrTooLarge.Error())
			return
		}
		writeError(w, http.StatusBadRequest, "bad_request", "이미지 파일(file)을 보내 주세요")
		return
	}
	defer f.Close()
	u, err := h.Uploads.Save(r.Context(), f, auth.From(r.Context()).ActorID())
	switch {
	case errors.Is(err, uploads.ErrNotImage):
		writeError(w, http.StatusBadRequest, "not_image", err.Error())
	case errors.Is(err, uploads.ErrTooLarge):
		writeError(w, http.StatusRequestEntityTooLarge, "too_large", err.Error())
	case err != nil:
		writeError(w, http.StatusBadRequest, "bad_image", err.Error())
	default:
		writeJSON(w, http.StatusCreated, u)
	}
}

// preview는 마크다운 미리보기다(저장하지 않는다).
func (h *handlers) preview(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Format string `json:"format"`
		Source string `json:"source"`
	}
	if !readJSONLimit(w, r, &body, posts.MaxSource+4<<10) {
		return
	}
	out := content.Sanitize(body.Source)
	if body.Format == posts.FormatMD {
		out = content.Markdown(body.Source)
	}
	writeJSON(w, http.StatusOK, map[string]string{"html": out})
}
