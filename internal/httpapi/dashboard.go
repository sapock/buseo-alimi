package httpapi

import (
	"fmt"
	"net/http"
	"time"

	"github.com/sapock/buseo-alimi/internal/posts"
)

// dashboard는 GET /api/dashboard?status=open|done&all=1 — 내 카드, 이번 주 마감, Todo별 응답 현황.
func (h *handlers) dashboard(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	d, err := h.Posts.Dashboard(r.Context(), viewerOf(r), posts.DashboardOptions{Status: q.Get("status"), All: q.Get("all") == "1"})
	if err != nil {
		internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, d)
}

// dashboardExport는 GET /api/dashboard/export.xlsx — 대시보드 표의 Todo들을 엑셀로.
func (h *handlers) dashboardExport(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	d, err := h.Posts.Dashboard(r.Context(), viewerOf(r), posts.DashboardOptions{Status: q.Get("status"), All: q.Get("all") == "1"})
	if err != nil {
		internalError(w, err)
		return
	}
	b, err := h.Posts.ResponsesXLSX(r.Context(), d.Managed)
	if err != nil {
		internalError(w, err)
		return
	}
	day := time.Now().Format("20060102")
	writeXLSX(w, "responses-"+day+".xlsx", "응답현황_"+day+".xlsx", b)
}

// responses는 GET /api/posts/{id}/responses — 완료자·미응답자(글쓴이·담당자·관리자만).
func (h *handlers) responses(w http.ResponseWriter, r *http.Request) {
	p, ok := h.loadTodoForResponses(w, r)
	if !ok {
		return
	}
	rs, err := h.Posts.Responses(r.Context(), p.ID)
	if err != nil {
		postError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, rs)
}

// responsesExport는 GET /api/posts/{id}/responses.xlsx.
func (h *handlers) responsesExport(w http.ResponseWriter, r *http.Request) {
	p, ok := h.loadTodoForResponses(w, r)
	if !ok {
		return
	}
	s := posts.Summary{ID: p.ID, Title: p.Title, Author: p.Author, DueAt: p.DueAt, Status: p.Status, Category: p.Category}
	b, err := h.Posts.ResponsesXLSX(r.Context(), []posts.Summary{s})
	if err != nil {
		internalError(w, err)
		return
	}
	writeXLSX(w, fmt.Sprintf("responses-%d.xlsx", p.ID), fmt.Sprintf("응답현황_%d_%s.xlsx", p.ID, safeFileName(p.Title)), b)
}

func (h *handlers) loadTodoForResponses(w http.ResponseWriter, r *http.Request) (posts.Post, bool) {
	p, ok := h.loadPost(w, r, false)
	if !ok {
		return p, false
	}
	if !posts.CanEdit(p, viewerOf(r)) {
		writeError(w, http.StatusForbidden, "forbidden", "응답 현황은 글쓴이와 공동 담당자, 관리자만 볼 수 있어요")
		return p, false
	}
	if p.Category != posts.CategoryTodo {
		writeError(w, http.StatusBadRequest, "invalid", "공지는 응답을 받지 않아요")
		return p, false
	}
	return p, true
}

// safeFileName은 파일 이름에 쓸 수 없는 글자를 빼고 40자로 줄인다.
func safeFileName(s string) string {
	out := []rune{}
	for _, c := range s {
		switch c {
		case '\\', '/', ':', '*', '?', '"', '<', '>', '|':
			c = '_'
		}
		if c < 32 {
			continue
		}
		out = append(out, c)
		if len(out) >= 40 {
			break
		}
	}
	return string(out)
}
