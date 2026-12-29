// Package httpapi는 HTTP 라우터와 핸들러를 모은다: /api/* JSON API, /api/events SSE,
// 그리고 실행 파일에 넣은 웹 화면(SPA).
package httpapi

import (
	"context"
	"database/sql"
	"encoding/json"
	"io/fs"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/sapock/buseo-alimi/internal/archive"
	"github.com/sapock/buseo-alimi/internal/auth"
	"github.com/sapock/buseo-alimi/internal/events"
	"github.com/sapock/buseo-alimi/internal/members"
	"github.com/sapock/buseo-alimi/internal/posts"
	"github.com/sapock/buseo-alimi/internal/uploads"
)

// Deps는 핸들러가 쓰는 것들이다.
type Deps struct {
	DB      *sql.DB
	Hub     *events.Hub
	Web     fs.FS // 빌드된 화면(index.html이 없으면 '화면 없음' 안내)
	Version string
	Started time.Time
	// Dev는 개발·시험용 API(/api/dev/*)와 X-Dev-As 헤더를 켠다. 배포 운영에서는 끈다.
	Dev bool

	Auth    *auth.Service
	Members *members.Store
	Posts   *posts.Store
	Uploads *uploads.Store
	// 5단계: 글 백업·되살리기·DB 사본(없으면 그 API는 503).
	Backup   *archive.Service
	Restorer *archive.Restorer
}

// New는 전체 라우터를 만든다.
func New(d Deps) http.Handler {
	h := &handlers{Deps: d, imports: newImportCache()}
	r := chi.NewRouter()
	r.Use(middleware.Recoverer)
	r.Use(securityHeaders)
	r.Use(requestLog)

	r.Route("/api", func(api chi.Router) {
		api.Get("/health", d.health)
		api.Get("/whoami", whoami)
		api.Handle("/events", d.Hub)

		api.Group(func(g chi.Router) {
			g.Use(sameOriginWrites)
			g.Use(h.identify)

			g.Get("/me", h.me)
			g.Post("/login", h.login)
			g.Post("/logout", h.logout)
			// 엑셀 도우미가 읽은 명단을 받아 두기만 한다(반영은 관리자가 미리보기 뒤에).
			g.Post("/members/import/stage", h.importStage)

			// 부서원(또는 첫 설정 중인 관리자)만
			g.Group(func(m chi.Router) {
				m.Use(requireKnown)
				m.Get("/members", h.listMembers)
				// 실시간 알림 시험(관리 › 실시간 시험). 설치한 서비스에서도 시험할 수 있게 부서원이면 쓸 수 있다.
				m.Post("/test/broadcast", d.testBroadcast)

				m.Get("/posts", h.listPosts)
				m.Post("/posts", h.createPost)
				m.Get("/posts/{id}", h.getPost)
				m.Put("/posts/{id}", h.updatePost)
				m.Delete("/posts/{id}", h.trashPost)
				m.Patch("/posts/{id}/due", h.setDue)
				m.Post("/posts/{id}/status", h.setStatus)
				m.Post("/posts/{id}/restore", h.restorePost)
				m.Put("/posts/{id}/response", h.respond)
				m.Get("/posts/{id}/responses", h.responses)
				m.Get("/posts/{id}/responses.xlsx", h.responsesExport)
				m.Get("/dashboard", h.dashboard)
				m.Get("/dashboard/export.xlsx", h.dashboardExport)
				m.Delete("/posts/{id}/response", h.unrespond)
				m.Post("/posts/{id}/backup", h.writePostBackup)
				m.Post("/uploads", h.upload)
				m.Post("/content/preview", h.preview)
				m.Post("/feedback", h.sendFeedback)
			})

			// 관리자만
			g.Group(func(a chi.Router) {
				a.Use(requireAdmin)
				a.Post("/members", h.createMember)
				a.Patch("/members/{id}", h.updateMember)
				a.Get("/members/template.xlsx", h.memberTemplate)
				a.Get("/members/export.xlsx", h.memberExport)
				a.Post("/members/import/preview", h.importPreview)
				a.Post("/members/import/apply", h.importApply)
				a.Get("/members/import/preview/{token}", h.importPreviewToken)
				a.Get("/admin/id-logins", h.idLogins)
				a.Get("/admin/backup", h.backupStatus)
				a.Put("/admin/backup", h.backupSettings)
				a.Post("/admin/backup/db", h.backupDBNow)
				a.Post("/admin/backup/run", h.backupRunNow)
				a.Get("/admin/fs", h.browseFolders)
				a.Post("/admin/fs/mkdir", h.makeFolder)
				a.Post("/admin/restore", h.restorePostFile)
				a.Get("/admin/feedback", h.listFeedback)
				a.Get("/admin/feedback.xlsx", h.exportFeedback)
				a.Patch("/admin/feedback/{id}", h.updateFeedback)
			})

			if d.Dev {
				g.Route("/dev", func(dev chi.Router) {
					dev.Post("/broadcast", d.testBroadcast) // 예전 주소(개발용)
				})
			}
		})

		api.NotFound(func(w http.ResponseWriter, r *http.Request) {
			writeError(w, http.StatusNotFound, "not_found", "없는 API예요: "+r.URL.Path)
		})
		api.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) {
			writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", r.Method+" 요청은 받지 않아요")
		})
	})

	if d.Uploads != nil {
		r.Get("/uploads/*", d.Uploads.ServeHTTP)
	}
	r.Handle("/*", spaHandler(d.Web))
	return r
}

// health는 서버·DB 상태를 알려 준다(설치 확인, 감시용).
func (d Deps) health(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()

	status, dbState := http.StatusOK, "ok"
	if err := d.DB.PingContext(ctx); err != nil {
		status, dbState = http.StatusServiceUnavailable, err.Error()
	}
	writeJSON(w, status, map[string]any{
		"status":     map[bool]string{true: "ok", false: "error"}[status == http.StatusOK],
		"version":    d.Version,
		"startedAt":  d.Started.UnixMilli(),
		"now":        time.Now().UnixMilli(),
		"db":         dbState,
		"sseClients": d.Hub.Clients(),
		"dev":        d.Dev,
	})
}

// whoami는 서버가 본 접속 IP를 돌려준다. 부서원 식별이 IP 기준이라 설치할 때 이것부터 확인한다.
func whoami(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"ip": ClientIP(r)})
}

// testBroadcast는 접속한 모든 브라우저에 시험 메시지를 보낸다(실시간 알림 시험용).
func (d Deps) testBroadcast(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Message string `json:"message"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || strings.TrimSpace(body.Message) == "" {
		writeError(w, http.StatusBadRequest, "bad_request", `{"message": "..."} 형식으로 보내 주세요`)
		return
	}
	from := ClientIP(r)
	if m := auth.From(r.Context()).Member; m != nil {
		from = m.Name + " (" + from + ")"
	}
	d.Hub.Publish(events.Event{Type: "dev.broadcast", Data: map[string]any{
		"message": truncate(strings.TrimSpace(body.Message), 200),
		"from":    from,
		"at":      time.Now().UnixMilli(),
	}})
	writeJSON(w, http.StatusOK, map[string]int{"clients": d.Hub.Clients()})
}

// ClientIP는 요청을 보낸 PC의 IP다(auth.ClientIP).
func ClientIP(r *http.Request) string { return auth.ClientIP(r) }

// ErrorBody는 API 오류 응답 형식이다: {"error": {"code": "...", "message": "..."}}.
type ErrorBody struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	var b ErrorBody
	b.Error.Code, b.Error.Message = code, message
	writeJSON(w, status, b)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		slog.Warn("JSON 응답 쓰기 실패", "err", err)
	}
}

// securityHeaders는 모든 응답에 보안 헤더를 붙인다.
// 본문에는 붙여넣은 메일의 인라인 스타일과 외부 이미지가 있을 수 있어 style·img만 넓게 연다.
func securityHeaders(next http.Handler) http.Handler {
	const csp = "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; " +
		"img-src 'self' data: blob: http: https:; font-src 'self' data:; connect-src 'self'; " +
		"object-src 'none'; base-uri 'self'; form-action 'self'; frame-ancestors 'none'"
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Content-Security-Policy", csp)
		next.ServeHTTP(w, r)
	})
}

// requestLog는 API 요청을 남긴다(상태 확인·SSE·정적 파일은 너무 잦아 디버그 수준).
func requestLog(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
		next.ServeHTTP(ww, r)

		level := slog.LevelDebug
		p := r.URL.Path
		if len(p) >= 5 && p[:5] == "/api/" && p != "/api/health" && p != "/api/events" {
			level = slog.LevelInfo
		}
		if ww.Status() >= 500 {
			level = slog.LevelError
		}
		slog.Log(r.Context(), level, "요청", "method", r.Method, "path", p, "status", ww.Status(),
			"ms", time.Since(start).Milliseconds(), "ip", ClientIP(r))
	})
}
