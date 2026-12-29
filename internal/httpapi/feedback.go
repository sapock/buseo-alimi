package httpapi

import (
	"bytes"
	"database/sql"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/xuri/excelize/v2"

	"github.com/sapock/buseo-alimi/internal/auth"
	"github.com/sapock/buseo-alimi/internal/events"
)

// 의견 보내기(6단계 시범 운영): 부서원 누구나 보내고, 관리자가 모아 보며 처리 상태를 적는다.

const maxFeedback = 2000

var kst = func() *time.Location {
	if l, err := time.LoadLocation("Asia/Seoul"); err == nil {
		return l
	}
	return time.FixedZone("KST", 9*3600)
}()

type feedbackItem struct {
	ID        int64   `json:"id"`
	At        int64   `json:"at"`
	MemberID  *string `json:"memberId"`
	Name      *string `json:"name"`
	IP        string  `json:"ip"`
	Page      string  `json:"page"`
	UserAgent string  `json:"userAgent"`
	Message   string  `json:"message"`
	Status    string  `json:"status"`
	Note      string  `json:"note"`
	UpdatedAt int64   `json:"updatedAt"`
}

// sendFeedback은 POST /api/feedback {message, page}.
func (h *handlers) sendFeedback(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Message string `json:"message"`
		Page    string `json:"page"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	msg := strings.TrimSpace(body.Message)
	if msg == "" {
		writeError(w, http.StatusBadRequest, "invalid", "내용을 적어 주세요")
		return
	}
	if utf8.RuneCountInString(msg) > maxFeedback {
		writeError(w, http.StatusBadRequest, "invalid", fmt.Sprintf("%d자까지 보낼 수 있어요", maxFeedback))
		return
	}
	id := auth.From(r.Context())
	var member any
	if a := id.ActorID(); a != "" {
		member = a
	}
	now := time.Now().UnixMilli()
	res, err := h.DB.ExecContext(r.Context(), `INSERT INTO feedback (at, member_id, ip, page, user_agent, message, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`, now, member, id.IP, truncate(body.Page, 300), truncate(r.UserAgent(), 300), msg, now)
	if err != nil {
		internalError(w, err)
		return
	}
	fid, _ := res.LastInsertId()
	h.Hub.Publish(events.Event{Type: "feedback.changed", Data: map[string]any{"id": fid}})
	writeJSON(w, http.StatusCreated, map[string]int64{"id": fid})
}

func (h *handlers) queryFeedback(r *http.Request, status string) ([]feedbackItem, error) {
	q := `SELECT f.id, f.at, f.member_id, m.name, f.ip, f.page, f.user_agent, f.message, f.status, f.note, f.updated_at
		FROM feedback f LEFT JOIN members m ON m.id = f.member_id`
	var args []any
	if status != "" {
		q += ` WHERE f.status = ?`
		args = append(args, status)
	}
	q += ` ORDER BY f.status = 'done', f.at DESC LIMIT 500`
	rows, err := h.DB.QueryContext(r.Context(), q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []feedbackItem{}
	for rows.Next() {
		var f feedbackItem
		var mid, name sql.NullString
		if err := rows.Scan(&f.ID, &f.At, &mid, &name, &f.IP, &f.Page, &f.UserAgent, &f.Message, &f.Status, &f.Note, &f.UpdatedAt); err != nil {
			return nil, err
		}
		if mid.Valid {
			f.MemberID = &mid.String
		}
		if name.Valid {
			f.Name = &name.String
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// listFeedback은 GET /api/admin/feedback?status= — 관리자만.
func (h *handlers) listFeedback(w http.ResponseWriter, r *http.Request) {
	status := r.URL.Query().Get("status")
	items, err := h.queryFeedback(r, status)
	if err != nil {
		internalError(w, err)
		return
	}
	var counts struct {
		New  int `json:"new"`
		Seen int `json:"seen"`
		Done int `json:"done"`
	}
	_ = h.DB.QueryRowContext(r.Context(), `SELECT
		COUNT(*) FILTER (WHERE status = 'new'), COUNT(*) FILTER (WHERE status = 'seen'), COUNT(*) FILTER (WHERE status = 'done')
		FROM feedback`).Scan(&counts.New, &counts.Seen, &counts.Done)
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "counts": counts})
}

// updateFeedback은 PATCH /api/admin/feedback/{id} {status?, note?}.
func (h *handlers) updateFeedback(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", "없는 의견이에요")
		return
	}
	var body struct {
		Status *string `json:"status"`
		Note   *string `json:"note"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	if body.Status != nil && *body.Status != "new" && *body.Status != "seen" && *body.Status != "done" {
		writeError(w, http.StatusBadRequest, "invalid", "상태는 new·seen·done 중 하나예요")
		return
	}
	if body.Note != nil && utf8.RuneCountInString(*body.Note) > maxFeedback {
		writeError(w, http.StatusBadRequest, "invalid", "메모가 너무 길어요")
		return
	}
	res, err := h.DB.ExecContext(r.Context(), `UPDATE feedback SET status = COALESCE(?, status), note = COALESCE(?, note), updated_at = ?
		WHERE id = ?`, body.Status, body.Note, time.Now().UnixMilli(), id)
	if err != nil {
		internalError(w, err)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		writeError(w, http.StatusNotFound, "not_found", "없는 의견이에요")
		return
	}
	h.Hub.Publish(events.Event{Type: "feedback.changed", Data: map[string]any{"id": id}})
	w.WriteHeader(http.StatusNoContent)
}

// exportFeedback은 GET /api/admin/feedback.xlsx — 시범 운영 정리용.
func (h *handlers) exportFeedback(w http.ResponseWriter, r *http.Request) {
	items, err := h.queryFeedback(r, "")
	if err != nil {
		internalError(w, err)
		return
	}
	f := excelize.NewFile()
	defer f.Close()
	sh := "의견"
	f.SetSheetName("Sheet1", sh)
	head := []any{"번호", "보낸 시각", "이름", "ID", "IP", "화면", "내용", "상태", "메모"}
	_ = f.SetSheetRow(sh, "A1", &head)
	label := map[string]string{"new": "새 의견", "seen": "확인함", "done": "반영함"}
	for i, it := range items {
		name, mid := "", ""
		if it.Name != nil {
			name = *it.Name
		}
		if it.MemberID != nil {
			mid = *it.MemberID
		}
		row := []any{it.ID, time.UnixMilli(it.At).In(kst).Format("2006-01-02 15:04"), name, mid, it.IP, it.Page, it.Message, label[it.Status], it.Note}
		_ = f.SetSheetRow(sh, fmt.Sprintf("A%d", i+2), &row)
	}
	_ = f.SetColWidth(sh, "G", "G", 70)
	_ = f.SetColWidth(sh, "I", "I", 40)
	var b bytes.Buffer
	if err := f.Write(&b); err != nil {
		internalError(w, err)
		return
	}
	writeXLSX(w, "feedback.xlsx", "의견_"+time.Now().In(kst).Format("20060102")+".xlsx", b.Bytes())
}
