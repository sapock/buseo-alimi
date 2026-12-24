package httpapi

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/sapock/buseo-alimi/internal/audit"
	"github.com/sapock/buseo-alimi/internal/auth"
	"github.com/sapock/buseo-alimi/internal/events"
	"github.com/sapock/buseo-alimi/internal/members"
)

// memberView는 화면에 보내는 부서원이다. IP는 관리자에게만 보낸다.
type memberView struct {
	members.Member
	// ConfigAdmin은 설정 파일(alimi.toml)의 admins에 있어 화면에서 해제할 수 없는 관리자인지다.
	ConfigAdmin bool `json:"configAdmin"`
}

func (h *handlers) view(m members.Member, showIP bool) memberView {
	if !showIP {
		m.IP = ""
	}
	return memberView{Member: m, ConfigAdmin: h.Auth.IsConfigAdmin(m.ID)}
}

func (h *handlers) listMembers(w http.ResponseWriter, r *http.Request) {
	id := auth.From(r.Context())
	all, err := h.Members.List(r.Context(), r.URL.Query().Get("inactive") == "1")
	if err != nil {
		internalError(w, err)
		return
	}
	out := make([]memberView, len(all))
	for i, m := range all {
		out[i] = h.view(m, id.Admin)
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *handlers) createMember(w http.ResponseWriter, r *http.Request) {
	var in members.Input
	if !readJSON(w, r, &in) {
		return
	}
	in.Active = nil // 새로 넣는 사람은 언제나 활성
	m, err := h.Members.Create(r.Context(), in)
	if err != nil {
		memberError(w, err)
		return
	}
	id := auth.From(r.Context())
	audit.Log(r.Context(), h.DB, audit.Entry{ActorID: id.ActorID(), IP: id.IP, Action: "member.create",
		TargetType: "member", TargetID: m.ID, Detail: map[string]any{"after": m}})
	h.Hub.Publish(events.Event{Type: "members.changed"})
	writeJSON(w, http.StatusCreated, h.view(m, true))
}

func (h *handlers) updateMember(w http.ResponseWriter, r *http.Request) {
	var in members.Input
	if !readJSON(w, r, &in) {
		return
	}
	if in.ID != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "ID는 바꿀 수 없어요(글·응답이 ID로 이어져 있어요). 새로 추가하고 예전 ID는 비활성으로 바꿔 주세요")
		return
	}
	before, after, err := h.Members.Update(r.Context(), chi.URLParam(r, "id"), in)
	if err != nil {
		memberError(w, err)
		return
	}
	id := auth.From(r.Context())
	audit.Log(r.Context(), h.DB, audit.Entry{ActorID: id.ActorID(), IP: id.IP, Action: "member.update",
		TargetType: "member", TargetID: after.ID, Detail: map[string]any{"before": before, "after": after}})
	h.Hub.Publish(events.Event{Type: "members.changed"})
	writeJSON(w, http.StatusOK, h.view(after, true))
}

func memberError(w http.ResponseWriter, err error) {
	var ve *members.ValidationError
	switch {
	case errors.As(err, &ve):
		writeError(w, http.StatusBadRequest, "invalid", ve.Msg)
	case errors.Is(err, members.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", err.Error())
	case errors.Is(err, members.ErrDuplicateID):
		writeError(w, http.StatusConflict, "duplicate_id", err.Error())
	case errors.Is(err, members.ErrDuplicateIP):
		writeError(w, http.StatusConflict, "duplicate_ip", err.Error())
	default:
		internalError(w, err)
	}
}

const xlsxType = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"

// writeXLSX는 엑셀 파일을 내려보낸다. asciiName은 영문 파일 이름, filename은 한글 이름이다.
// 한글 이름(filename*)을 무시하는 브라우저가 있어 화면의 링크에도 download 속성으로 한글 이름을 붙인다.
func writeXLSX(w http.ResponseWriter, asciiName, filename string, b []byte) {
	w.Header().Set("Content-Type", xlsxType)
	w.Header().Set("Content-Disposition", `attachment; filename="`+asciiName+`"; filename*=UTF-8''`+urlPathEscape(filename))
	w.Header().Set("Cache-Control", "no-store")
	w.Write(b)
}

func urlPathEscape(s string) string {
	var b strings.Builder
	for _, c := range []byte(s) {
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.IndexByte("-._~", c) >= 0 {
			b.WriteByte(c)
		} else {
			b.WriteString("%" + strings.ToUpper(hex.EncodeToString([]byte{c})))
		}
	}
	return b.String()
}

func (h *handlers) memberTemplate(w http.ResponseWriter, r *http.Request) {
	b, err := members.WriteXLSX(nil)
	if err != nil {
		internalError(w, err)
		return
	}
	writeXLSX(w, "members-template.xlsx", "부서원_명단_양식.xlsx", b)
}

func (h *handlers) memberExport(w http.ResponseWriter, r *http.Request) {
	all, err := h.Members.List(r.Context(), false)
	if err != nil {
		internalError(w, err)
		return
	}
	b, err := members.WriteXLSX(all)
	if err != nil {
		internalError(w, err)
		return
	}
	day := time.Now().Format("20060102")
	writeXLSX(w, "members-"+day+".xlsx", "부서원_명단_"+day+".xlsx", b)
}

// MaxImportSize는 명단 엑셀 파일의 최대 크기다.
const MaxImportSize = 5 << 20

// importPreview는 명단을 읽어 지금 명단과 비교한 결과를 돌려준다. 아직 반영하지 않는다.
//   - multipart의 file: .xlsx 파일
//   - JSON {"text": "..."}: 엑셀에서 복사해 붙여넣은 표(사내 DRM 파일은 서버가 열 수 없어서)
func (h *handlers) importPreview(w http.ResponseWriter, r *http.Request) {
	var (
		sheet    members.Sheet
		fileName string
		err      error
	)
	if strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		var body struct {
			Text string `json:"text"`
		}
		r.Body = http.MaxBytesReader(w, r.Body, 2<<20)
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || strings.TrimSpace(body.Text) == "" {
			writeError(w, http.StatusBadRequest, "bad_request", "붙여넣은 내용이 없어요")
			return
		}
		fileName = members.PastedSheetName
		sheet, err = members.ReadText(body.Text)
	} else {
		r.Body = http.MaxBytesReader(w, r.Body, MaxImportSize+64<<10)
		file, hdr, ferr := r.FormFile("file")
		if ferr != nil {
			writeError(w, http.StatusBadRequest, "bad_request", "엑셀 파일을 골라 주세요(5MB까지)")
			return
		}
		defer file.Close()
		if ext := strings.ToLower(path.Ext(hdr.Filename)); ext == ".xls" || ext == ".csv" {
			writeError(w, http.StatusBadRequest, "unsupported_file", "엑셀에서 '다른 이름으로 저장' → 'Excel 통합 문서(*.xlsx)'로 저장하거나, 표를 복사해 '붙여넣기'로 넣어 주세요")
			return
		}
		fileName = hdr.Filename
		sheet, err = members.ReadXLSX(file)
	}
	if err != nil {
		code := "bad_file"
		if errors.Is(err, members.ErrEncrypted) {
			code = "encrypted_file"
		}
		writeError(w, http.StatusBadRequest, code, err.Error())
		return
	}
	plan, err := h.Members.PlanFromDB(r.Context(), sheet)
	if err != nil {
		internalError(w, err)
		return
	}
	token := h.imports.put(sheet, plan.Fingerprint(), fileName)
	writeJSON(w, http.StatusOK, map[string]any{"token": token, "fileName": fileName, "plan": plan})
}

// importStage는 이 PC의 엑셀에서 읽은 명단(alimi.exe excel)을 받아 둔다. 반영하지 않고,
// 관리자가 브라우저에서 미리보기(importPreviewToken)를 확인한 뒤 반영(importApply)해야 바뀐다.
// 엑셀 도우미는 쿠키가 없어 관리자로 확인되지 않을 수 있으므로 로그인을 요구하지 않는다
// (받아 두기만 하고, 들고 있는 수와 크기를 제한한다).
func (h *handlers) importStage(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Text   string `json:"text"`
		Source string `json:"source"` // 예: 명단.xlsx › Sheet1
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || strings.TrimSpace(body.Text) == "" {
		writeError(w, http.StatusBadRequest, "bad_request", "보낸 명단이 비어 있어요")
		return
	}
	sheet, err := members.ReadText(body.Text)
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad_file", err.Error())
		return
	}
	name := strings.TrimSpace(body.Source)
	if name == "" {
		name = "엑셀"
	}
	sheet.SheetName = truncate(name, 200)
	token := h.imports.put(sheet, "", sheet.SheetName)
	writeJSON(w, http.StatusOK, map[string]any{
		"token": token, "rows": len(sheet.Rows), "errors": len(sheet.Errors),
		"path": "/admin/members?import=" + token,
	})
}

// importPreviewToken은 받아 둔 명단(stage)을 지금 명단과 비교해 보여 준다.
func (h *handlers) importPreviewToken(w http.ResponseWriter, r *http.Request) {
	token := chi.URLParam(r, "token")
	entry, ok := h.imports.peek(token)
	if !ok {
		writeError(w, http.StatusGone, "preview_expired", "받아 둔 명단이 없거나 만료됐어요(15분). 엑셀에서 다시 보내 주세요")
		return
	}
	plan, err := h.Members.PlanFromDB(r.Context(), entry.sheet)
	if err != nil {
		internalError(w, err)
		return
	}
	h.imports.setFingerprint(token, plan.Fingerprint())
	writeJSON(w, http.StatusOK, map[string]any{"token": token, "fileName": entry.fileName, "plan": plan})
}

// importApply는 미리보기 토큰의 내용을 반영한다. 그 사이에 명단이 바뀌었으면 409.
func (h *handlers) importApply(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Token string `json:"token"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	entry, ok := h.imports.take(body.Token)
	if !ok {
		writeError(w, http.StatusGone, "preview_expired", "미리보기가 만료됐어요. 파일을 다시 올려 주세요")
		return
	}
	ctx := r.Context()
	plan, err := h.Members.PlanFromDB(ctx, entry.sheet)
	if err != nil {
		internalError(w, err)
		return
	}
	if entry.fingerprint == "" {
		writeError(w, http.StatusConflict, "not_previewed", "미리보기를 먼저 확인해 주세요")
		return
	}
	if plan.Fingerprint() != entry.fingerprint {
		writeError(w, http.StatusConflict, "changed", "미리보기 뒤에 명단이 바뀌었어요. 파일을 다시 올려 확인해 주세요")
		return
	}
	id := auth.From(ctx)
	summary := map[string]any{
		"file": entry.fileName, "added": len(plan.Add), "changed": len(plan.Change),
		"deactivated": len(plan.Deactivate), "unchanged": plan.Unchanged, "errors": len(plan.Errors),
	}
	err = h.Members.ApplyPlan(ctx, plan, func(q members.Queryer) error {
		return audit.Write(ctx, q, audit.Entry{ActorID: id.ActorID(), IP: id.IP, Action: "members.import",
			TargetType: "member", Detail: map[string]any{"summary": summary, "plan": plan}})
	})
	if err != nil {
		internalError(w, err)
		return
	}
	h.Hub.Publish(events.Event{Type: "members.changed"})
	writeJSON(w, http.StatusOK, summary)
}

// importCache는 미리보기한 엑셀을 잠시(15분) 들고 있는다. 서버를 다시 켜면 사라진다.
type importCache struct {
	mu sync.Mutex
	m  map[string]importEntry
}

type importEntry struct {
	sheet       members.Sheet
	fingerprint string
	fileName    string
	expires     time.Time
}

const importTTL = 15 * time.Minute

func newImportCache() *importCache { return &importCache{m: map[string]importEntry{}} }

func (c *importCache) put(sheet members.Sheet, fp, fileName string) string {
	b := make([]byte, 16)
	rand.Read(b)
	token := hex.EncodeToString(b)
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now()
	var oldest string
	for k, e := range c.m {
		if now.After(e.expires) {
			delete(c.m, k)
		} else if oldest == "" || e.expires.Before(c.m[oldest].expires) {
			oldest = k
		}
	}
	if len(c.m) >= maxImportEntries {
		delete(c.m, oldest)
	}
	c.m[token] = importEntry{sheet: sheet, fingerprint: fp, fileName: fileName, expires: now.Add(importTTL)}
	return token
}

// maxImportEntries는 한 번에 들고 있는 미리보기 수다(누구나 보낼 수 있는 stage 때문에 제한한다).
const maxImportEntries = 20

// peek은 토큰의 내용을 꺼내 보되 지우지 않는다.
func (c *importCache) peek(token string) (importEntry, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.m[token]
	if !ok || time.Now().After(e.expires) {
		return importEntry{}, false
	}
	return e, true
}

// setFingerprint는 관리자가 미리보기를 본 시점의 반영 내용 요약을 적어 둔다.
func (c *importCache) setFingerprint(token, fp string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if e, ok := c.m[token]; ok {
		e.fingerprint = fp
		c.m[token] = e
	}
}

func (c *importCache) take(token string) (importEntry, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.m[token]
	if !ok || time.Now().After(e.expires) {
		delete(c.m, token)
		return importEntry{}, false
	}
	delete(c.m, token)
	return e, true
}
