// Package auth는 접속한 사람이 누구인지 알아낸다.
//
// 순서: ① 서명한 쿠키(ID를 입력해 들어온 사람) → ② 접속 IP가 명단에 있음 → ③ 모름(ID 입력 화면).
// 비밀번호는 없다(부서 안에서 쓰는 알림판이라 IP와 ID를 믿는다 — 설계안 결정).
//
// 관리자 = 설정 파일 admins ∪ 명단에서 관리자로 지정한 사람.
// 관리자가 한 명도 없으면, 공유PC 자신(localhost)에서 접속한 사람을 관리자로 본다(첫 설정).
package auth

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"github.com/sapock/buseo-alimi/internal/members"
)

// CookieName은 로그인 쿠키 이름이다.
const CookieName = "alimi_session"

// SessionTTL은 ID로 들어온 뒤 다시 묻지 않는 기간이다.
const SessionTTL = 30 * 24 * time.Hour

// DevHeader는 --dev 실행에서만 받는 '다른 사람인 척' 헤더다(시험용).
const DevHeader = "X-Dev-As"

// Identity는 요청을 보낸 사람이다.
type Identity struct {
	Member *members.Member `json:"member"` // 모르면 nil
	Via    string          `json:"via"`    // cookie | ip | dev | "" (모름)
	Admin  bool            `json:"admin"`
	// Setup은 관리자가 아직 없어서 localhost 접속을 관리자로 보는 상태다.
	Setup bool   `json:"setup"`
	IP    string `json:"ip"`
}

// Known은 부서원으로 확인됐는지다.
func (id Identity) Known() bool { return id.Member != nil }

// ActorID는 변경 기록에 남길 ID다.
func (id Identity) ActorID() string {
	if id.Member == nil {
		return ""
	}
	return id.Member.ID
}

// Service는 사람 확인과 로그인 쿠키를 맡는다.
type Service struct {
	Store  *members.Store
	admins []string
	key    []byte
	dev    bool
	now    func() time.Time
}

// New는 서명 키를 settings 테이블에서 읽고, 없으면 새로 만든다.
func New(ctx context.Context, db *sql.DB, store *members.Store, admins []string, dev bool) (*Service, error) {
	key, err := loadKey(ctx, db)
	if err != nil {
		return nil, err
	}
	clean := make([]string, 0, len(admins))
	for _, a := range admins {
		if a = strings.TrimSpace(a); a != "" {
			clean = append(clean, a)
		}
	}
	return &Service{Store: store, admins: clean, key: key, dev: dev, now: time.Now}, nil
}

func loadKey(ctx context.Context, db *sql.DB) ([]byte, error) {
	var hexKey string
	err := db.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = 'session_key'`).Scan(&hexKey)
	if errors.Is(err, sql.ErrNoRows) {
		b := make([]byte, 32)
		if _, err := rand.Read(b); err != nil {
			return nil, err
		}
		hexKey = hex.EncodeToString(b)
		// 동시에 두 번 만들어도 먼저 넣은 값을 쓰도록 무시하고 다시 읽는다.
		if _, err := db.ExecContext(ctx, `INSERT OR IGNORE INTO settings (key, value) VALUES ('session_key', ?)`, hexKey); err != nil {
			return nil, err
		}
		err = db.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = 'session_key'`).Scan(&hexKey)
	}
	if err != nil {
		return nil, fmt.Errorf("세션 키 읽기: %w", err)
	}
	key, err := hex.DecodeString(hexKey)
	if err != nil || len(key) < 16 {
		return nil, fmt.Errorf("세션 키 형식이 잘못됐어요")
	}
	return key, nil
}

// ConfigAdmins는 설정 파일의 관리자 ID 목록이다.
func (s *Service) ConfigAdmins() []string { return s.admins }

// IsConfigAdmin은 설정 파일에 관리자로 적힌 ID인지다(대소문자 무시).
func (s *Service) IsConfigAdmin(id string) bool {
	for _, a := range s.admins {
		if strings.EqualFold(a, id) {
			return true
		}
	}
	return false
}

// IsAdmin은 그 부서원이 관리자인지다.
func (s *Service) IsAdmin(m members.Member) bool {
	return m.Active && (m.IsAdmin || s.IsConfigAdmin(m.ID))
}

// ClientIP는 요청을 보낸 PC의 IP다. 프록시 없이 직접 받으므로 RemoteAddr만 믿는다
// (X-Forwarded-For 같은 헤더는 누구나 꾸밀 수 있어 보지 않는다).
func ClientIP(r *http.Request) string {
	ap, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return ap.Addr().Unmap().WithZone("").String()
}

func isLoopback(ip string) bool {
	a, err := netip.ParseAddr(ip)
	return err == nil && a.IsLoopback()
}

// Identify는 요청을 보낸 사람을 알아낸다. 모르면 Member가 nil이다(오류 아님).
func (s *Service) Identify(r *http.Request) (Identity, error) {
	ctx := r.Context()
	id := Identity{IP: ClientIP(r)}

	found := func(m members.Member, via string) {
		id.Member, id.Via = &m, via
	}
	lookup := func(memberID string) (members.Member, bool, error) {
		m, err := s.Store.Get(ctx, memberID)
		if errors.Is(err, members.ErrNotFound) {
			return m, false, nil
		}
		if err != nil {
			return m, false, err
		}
		return m, m.Active, nil
	}

	if as := r.Header.Get(DevHeader); s.dev && as != "" {
		m, ok, err := lookup(as)
		if err != nil {
			return id, err
		}
		if ok {
			found(m, "dev")
		}
	}
	if id.Member == nil {
		if c, err := r.Cookie(CookieName); err == nil {
			if memberID, ok := s.verify(c.Value); ok {
				m, ok, err := lookup(memberID)
				if err != nil {
					return id, err
				}
				if ok {
					found(m, "cookie")
				}
			}
		}
	}
	if id.Member == nil {
		m, err := s.Store.ByIP(ctx, id.IP)
		switch {
		case err == nil:
			found(m, "ip")
		case !errors.Is(err, members.ErrNotFound):
			return id, err
		}
	}

	if id.Member != nil && s.IsAdmin(*id.Member) {
		id.Admin = true
		return id, nil
	}
	if isLoopback(id.IP) {
		has, err := s.Store.HasAdmin(ctx, s.admins)
		if err != nil {
			return id, err
		}
		if !has {
			id.Admin, id.Setup = true, true
		}
	}
	return id, nil
}

// SetCookie는 memberID로 들어왔다는 쿠키를 심는다(30일).
func (s *Service) SetCookie(w http.ResponseWriter, memberID string) {
	exp := s.now().Add(SessionTTL)
	http.SetCookie(w, &http.Cookie{
		Name:     CookieName,
		Value:    s.sign(memberID, exp),
		Path:     "/",
		Expires:  exp,
		MaxAge:   int(SessionTTL / time.Second),
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
}

// ClearCookie는 로그인 쿠키를 지운다.
func (s *Service) ClearCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{Name: CookieName, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteLaxMode})
}

// 쿠키 값: v1.<base64(id)>.<만료 유닉스초>.<base64(HMAC)>
func (s *Service) sign(memberID string, exp time.Time) string {
	payload := "v1." + base64.RawURLEncoding.EncodeToString([]byte(memberID)) + "." + strconv.FormatInt(exp.Unix(), 10)
	return payload + "." + base64.RawURLEncoding.EncodeToString(s.mac(payload))
}

func (s *Service) mac(payload string) []byte {
	h := hmac.New(sha256.New, s.key)
	h.Write([]byte(payload))
	return h.Sum(nil)
}

func (s *Service) verify(value string) (string, bool) {
	i := strings.LastIndexByte(value, '.')
	if i < 0 {
		return "", false
	}
	payload, sig := value[:i], value[i+1:]
	got, err := base64.RawURLEncoding.DecodeString(sig)
	if err != nil || !hmac.Equal(got, s.mac(payload)) {
		return "", false
	}
	parts := strings.Split(payload, ".")
	if len(parts) != 3 || parts[0] != "v1" {
		return "", false
	}
	exp, err := strconv.ParseInt(parts[2], 10, 64)
	if err != nil || s.now().Unix() > exp {
		return "", false
	}
	id, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return "", false
	}
	return string(id), true
}

type ctxKey struct{}

// WithIdentity는 ctx에 사람 정보를 넣는다.
func WithIdentity(ctx context.Context, id Identity) context.Context {
	return context.WithValue(ctx, ctxKey{}, id)
}

// From은 ctx에서 사람 정보를 꺼낸다(미들웨어를 거치지 않았으면 빈 값).
func From(ctx context.Context) Identity {
	id, _ := ctx.Value(ctxKey{}).(Identity)
	return id
}
