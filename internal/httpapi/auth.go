package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/sapock/buseo-alimi/internal/audit"
	"github.com/sapock/buseo-alimi/internal/auth"
	"github.com/sapock/buseo-alimi/internal/members"
)

// WriteHeader는 화면이 쓰기 요청에 붙이는 헤더다. 다른 사이트의 페이지는 이 헤더를 붙여 보낼 수 없어서
// (CORS 사전 요청을 허락하지 않으므로), IP만으로 사람을 알아보는 이 서비스에서 사이트 간 요청 위조를 막는다.
const WriteHeader = "X-Alimi"

type handlers struct {
	Deps
	imports *importCache
}

// sameOriginWrites는 GET·HEAD 말고 모든 요청에 X-Alimi 헤더를 요구하고,
// Origin 헤더가 있으면 이 서버 주소와 같은지 본다.
func sameOriginWrites(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead && r.Method != http.MethodOptions {
			if r.Header.Get(WriteHeader) == "" {
				writeError(w, http.StatusForbidden, "csrf", "화면에서 보낸 요청이 아니에요")
				return
			}
			if o := r.Header.Get("Origin"); o != "" {
				if u, err := url.Parse(o); err != nil || !strings.EqualFold(u.Host, r.Host) {
					writeError(w, http.StatusForbidden, "csrf", "다른 사이트에서 보낸 요청은 받지 않아요")
					return
				}
			}
		}
		next.ServeHTTP(w, r)
	})
}

func (h *handlers) identify(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, err := h.Auth.Identify(r)
		if err != nil {
			slog.Error("사람 확인 실패", "err", err)
			writeError(w, http.StatusInternalServerError, "internal", "사람을 확인하지 못했어요")
			return
		}
		next.ServeHTTP(w, r.WithContext(auth.WithIdentity(r.Context(), id)))
	})
}

func requireKnown(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := auth.From(r.Context())
		if !id.Known() && !id.Setup {
			writeError(w, http.StatusUnauthorized, "login_required", "ID를 입력해 들어와 주세요")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func requireAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := auth.From(r.Context())
		switch {
		case id.Admin:
			next.ServeHTTP(w, r)
		case !id.Known():
			writeError(w, http.StatusUnauthorized, "login_required", "ID를 입력해 들어와 주세요")
		default:
			writeError(w, http.StatusForbidden, "forbidden", "관리자만 할 수 있어요")
		}
	})
}

// meResponse는 /api/me의 응답이다.
type meResponse struct {
	auth.Identity
	// CanLogout은 ID를 입력해 들어온 상태(쿠키)라서 '나가기'가 의미 있는지다.
	CanLogout bool `json:"canLogout"`
	// MemberCount는 활성 부서원 수다. 0이면 로그인 화면이 "명단을 먼저 올려 주세요"라고 안내한다.
	MemberCount int `json:"memberCount"`
}

func (h *handlers) meOf(ctx context.Context, id auth.Identity) (meResponse, error) {
	n, err := h.Members.ActiveCount(ctx)
	return meResponse{Identity: id, CanLogout: id.Via == "cookie", MemberCount: n}, err
}

func (h *handlers) writeMe(w http.ResponseWriter, r *http.Request, id auth.Identity) {
	me, err := h.meOf(r.Context(), id)
	if err != nil {
		internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, me)
}

// me는 지금 접속한 사람을 알려 준다. 모르면 member가 null이다(401이 아님 — 화면이 로그인 화면을 띄운다).
func (h *handlers) me(w http.ResponseWriter, r *http.Request) {
	h.writeMe(w, r, auth.From(r.Context()))
}

func (h *handlers) login(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ID string `json:"id"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	ctx := r.Context()
	ip := auth.ClientIP(r)
	m, err := h.Members.Get(ctx, body.ID)
	if errors.Is(err, members.ErrNotFound) || (err == nil && !m.Active) {
		if n, cerr := h.Members.ActiveCount(ctx); cerr == nil && n == 0 {
			writeError(w, http.StatusNotFound, "no_members",
				"부서원 명단이 아직 비어 있어요. 공유PC에서 http://localhost 주소로 열어 관리 › 부서원에서 명단을 먼저 올려 주세요")
			return
		}
		writeError(w, http.StatusNotFound, "unknown_id", "명단에 없는 ID예요. 철자를 확인하거나 관리자에게 물어봐 주세요")
		return
	}
	if err != nil {
		internalError(w, err)
		return
	}
	h.Auth.SetCookie(w, m.ID)

	if m.IP != ip {
		if _, err := h.DB.ExecContext(ctx,
			`INSERT INTO id_logins (member_id, ip, user_agent, at) VALUES (?, ?, ?, ?)`,
			m.ID, ip, truncate(r.UserAgent(), 300), time.Now().UnixMilli()); err != nil {
			slog.Warn("ID 접속 기록 실패", "err", err)
		}
	}
	audit.Log(ctx, h.DB, audit.Entry{ActorID: m.ID, IP: ip, Action: "login", TargetType: "member", TargetID: m.ID})

	h.writeMe(w, r, auth.Identity{Member: &m, Via: "cookie", Admin: h.Auth.IsAdmin(m), IP: ip})
}

// logout은 쿠키를 지운다. IP가 명단에 있으면 그 사람으로 다시 확인된다.
func (h *handlers) logout(w http.ResponseWriter, r *http.Request) {
	h.Auth.ClearCookie(w)
	r2 := r.Clone(r.Context())
	r2.Header.Del("Cookie")
	r2.Header.Del(auth.DevHeader)
	id, err := h.Auth.Identify(r2)
	if err != nil {
		internalError(w, err)
		return
	}
	h.writeMe(w, r, id)
}

func (h *handlers) idLogins(w http.ResponseWriter, r *http.Request) {
	rows, err := h.DB.QueryContext(r.Context(), `
		SELECT l.at, l.member_id, m.name, COALESCE(m.ip, ''), l.ip, l.user_agent
		FROM id_logins l JOIN members m ON m.id = l.member_id
		ORDER BY l.at DESC, l.id DESC LIMIT 300`)
	if err != nil {
		internalError(w, err)
		return
	}
	defer rows.Close()
	type item struct {
		At        int64  `json:"at"`
		MemberID  string `json:"memberId"`
		Name      string `json:"name"`
		MemberIP  string `json:"memberIp"`
		IP        string `json:"ip"`
		UserAgent string `json:"userAgent"`
	}
	out := []item{}
	for rows.Next() {
		var it item
		if err := rows.Scan(&it.At, &it.MemberID, &it.Name, &it.MemberIP, &it.IP, &it.UserAgent); err != nil {
			internalError(w, err)
			return
		}
		out = append(out, it)
	}
	if err := rows.Err(); err != nil {
		internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// readJSON은 JSON 본문(64KB까지)을 읽는다. 실패하면 400을 쓰고 false.
func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		writeError(w, http.StatusBadRequest, "bad_request", "요청 형식이 잘못됐어요: "+err.Error())
		return false
	}
	return true
}

func internalError(w http.ResponseWriter, err error) {
	slog.Error("처리 중 오류", "err", err)
	writeError(w, http.StatusInternalServerError, "internal", "서버에서 오류가 났어요. 잠시 뒤 다시 해 주세요")
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}
