package httpapi

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"

	"github.com/sapock/buseo-alimi/internal/auth"
)

// client는 쿠키를 들고 다니는 시험용 브라우저다. 시험 서버에는 언제나 127.0.0.1에서 접속한다.
type client struct {
	t    *testing.T
	base string
	hc   *http.Client
	as   string // X-Dev-As
}

func newClient(t *testing.T, env *testEnv) *client {
	jar, _ := cookiejar.New(nil)
	return &client{t: t, base: env.URL, hc: &http.Client{Jar: jar}}
}

func (c *client) do(method, path string, body io.Reader, contentType string, out any) int {
	c.t.Helper()
	req, _ := http.NewRequest(method, c.base+path, body)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	req.Header.Set(WriteHeader, "1")
	if c.as != "" {
		req.Header.Set(auth.DevHeader, c.as)
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	if out != nil && len(b) > 0 {
		if err := json.Unmarshal(b, out); err != nil {
			c.t.Fatalf("%s %s: JSON 아님 %q", method, path, b)
		}
	}
	return resp.StatusCode
}

func (c *client) get(path string, out any) int { return c.do(http.MethodGet, path, nil, "", out) }

func (c *client) send(method, path, body string, out any) int {
	return c.do(method, path, strings.NewReader(body), "application/json", out)
}

type me struct {
	Member *struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"member"`
	Via         string `json:"via"`
	Admin       bool   `json:"admin"`
	Setup       bool   `json:"setup"`
	IP          string `json:"ip"`
	CanLogout   bool   `json:"canLogout"`
	MemberCount int    `json:"memberCount"`
}

func (c *client) me() me {
	c.t.Helper()
	var m me
	if s := c.get("/api/me", &m); s != 200 {
		c.t.Fatalf("/api/me = %d", s)
	}
	return m
}

func TestFirstSetupFromLocalhost(t *testing.T) {
	env := newTestEnv(t, false)
	c := newClient(t, env)

	m := c.me()
	if m.Member != nil || !m.Setup || !m.Admin || m.IP != "127.0.0.1" || m.MemberCount != 0 {
		t.Fatalf("빈 명단에서 localhost = %+v", m)
	}
	var e ErrorBody
	if s := c.send("POST", "/api/login", `{"id":"boss"}`, &e); s != 404 || e.Error.Code != "no_members" {
		t.Errorf("빈 명단 로그인 = %d %+v", s, e)
	}
	if s := c.get("/api/members", nil); s != 200 {
		t.Errorf("설정 모드 명단 보기 = %d", s)
	}
	if s := c.send("POST", "/api/members", `{"id":"boss","name":"부장"}`, nil); s != 201 {
		t.Fatalf("부서원 추가 = %d", s)
	}
	// 아직 관리자로 지정한 사람이 없으니 계속 설정 모드
	if m := c.me(); !m.Setup {
		t.Errorf("관리자 지정 전 = %+v", m)
	}
	if s := c.send("PATCH", "/api/members/boss", `{"isAdmin":true}`, nil); s != 200 {
		t.Fatalf("관리자 지정 = %d", s)
	}
	m = c.me()
	if m.Setup || m.Admin || m.Member != nil {
		t.Fatalf("관리자가 생긴 뒤 localhost = %+v", m)
	}
	if s := c.get("/api/members", nil); s != 401 {
		t.Errorf("모르는 사람 명단 보기 = %d, want 401", s)
	}

	// ID로 들어가기
	var lm me
	if s := c.send("POST", "/api/login", `{"id":"BOSS"}`, &lm); s != 200 || lm.Member == nil || lm.Member.ID != "boss" || !lm.Admin {
		t.Fatalf("로그인 = %d %+v", s, lm)
	}
	if m := c.me(); m.Via != "cookie" || !m.Admin || !m.CanLogout {
		t.Errorf("로그인 뒤 = %+v", m)
	}
	var logins []map[string]any
	c.get("/api/admin/id-logins", &logins)
	if len(logins) != 1 || logins[0]["memberId"] != "boss" || logins[0]["ip"] != "127.0.0.1" {
		t.Errorf("ID 접속 기록 = %v", logins)
	}

	// 나가기
	var out me
	if s := c.send("POST", "/api/logout", `{}`, &out); s != 200 || out.Member != nil {
		t.Errorf("나가기 = %d %+v", s, out)
	}
	if m := c.me(); m.Member != nil {
		t.Errorf("나간 뒤 = %+v", m)
	}
	if m := c.me(); m.MemberCount != 1 {
		t.Errorf("부서원 수 = %d", m.MemberCount)
	}
	if s := c.send("POST", "/api/login", `{"id":"nobody"}`, &e); s != 404 || e.Error.Code != "unknown_id" {
		t.Errorf("없는 ID 로그인 = %d", s)
	}
}

func TestIdentifyByIPAndPermissions(t *testing.T) {
	env := newTestEnv(t, true, "boss")
	admin := newClient(t, env)
	admin.as = "boss"

	// 설정 파일 관리자(boss)가 아직 명단에 없으니 localhost는 설정 모드
	if m := admin.me(); !m.Setup {
		t.Fatalf("= %+v", m)
	}
	admin.send("POST", "/api/members", `{"id":"boss","name":"부장","ip":"10.9.9.9"}`, nil)
	admin.send("POST", "/api/members", `{"id":"me","name":"나","ip":"127.0.0.1"}`, nil)

	if m := admin.me(); m.Via != "dev" || !m.Admin || m.Setup {
		t.Fatalf("X-Dev-As 관리자 = %+v", m)
	}

	user := newClient(t, env) // 헤더 없음 → IP 127.0.0.1 → 'me'
	m := user.me()
	if m.Member == nil || m.Member.ID != "me" || m.Via != "ip" || m.Admin || m.CanLogout {
		t.Fatalf("IP로 알아보기 = %+v", m)
	}
	var list []map[string]any
	if s := user.get("/api/members", &list); s != 200 || len(list) != 2 {
		t.Fatalf("부서원 명단 = %d %v", s, list)
	}
	for _, it := range list {
		if it["ip"] != "" {
			t.Errorf("관리자가 아니면 IP를 보내지 않아야 함: %v", it)
		}
		if it["id"] == "boss" && it["configAdmin"] != true {
			t.Errorf("설정 파일 관리자 표시: %v", it)
		}
	}
	if s := user.send("POST", "/api/members", `{"id":"x","name":"x"}`, nil); s != 403 {
		t.Errorf("일반 부서원 추가 = %d, want 403", s)
	}
	if s := user.get("/api/members/template.xlsx", nil); s != 403 {
		t.Errorf("일반 부서원 양식 = %d, want 403", s)
	}

	// 잘못된 값
	var e ErrorBody
	if s := admin.send("POST", "/api/members", `{"id":"x","name":"x","ip":"10.9.9.9"}`, &e); s != 409 || e.Error.Code != "duplicate_ip" {
		t.Errorf("IP 중복 = %d %+v", s, e)
	}
	if s := admin.send("PATCH", "/api/members/me", `{"id":"other"}`, nil); s != 400 {
		t.Errorf("ID 바꾸기 = %d", s)
	}
	if s := admin.send("PATCH", "/api/members/me", `{"ip":"1.2.3"}`, &e); s != 400 || e.Error.Code != "invalid" {
		t.Errorf("IP 형식 = %d %+v", s, e)
	}

	// 비활성으로 바꾸면 그 IP로는 알아보지 못한다
	admin.send("PATCH", "/api/members/me", `{"active":false}`, nil)
	if m := user.me(); m.Member != nil {
		t.Errorf("비활성 부서원 = %+v", m)
	}
}

func TestForgedCookieIgnored(t *testing.T) {
	env := newTestEnv(t, false)
	c := newClient(t, env)
	c.send("POST", "/api/members", `{"id":"boss","name":"부장","isAdmin":true}`, nil)
	req, _ := http.NewRequest("GET", env.URL+"/api/me", nil)
	req.AddCookie(&http.Cookie{Name: auth.CookieName, Value: "v1.Ym9zcw.9999999999.AAAA"})
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var m me
	json.NewDecoder(resp.Body).Decode(&m)
	if m.Member != nil {
		t.Errorf("꾸민 쿠키를 믿음: %+v", m)
	}
}

func TestWritesNeedHeader(t *testing.T) {
	env := newTestEnv(t, false)
	for _, h := range []map[string]string{
		{}, // 헤더 없음 (다른 사이트의 form 전송)
		{WriteHeader: "1", "Origin": "http://evil.example"}, // 다른 사이트
	} {
		req, _ := http.NewRequest("POST", env.URL+"/api/members", strings.NewReader(`{"id":"a","name":"a"}`))
		req.Header.Set("Content-Type", "application/json")
		for k, v := range h {
			req.Header.Set(k, v)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != 403 {
			t.Errorf("%v: status = %d, want 403", h, resp.StatusCode)
		}
	}
	// 같은 주소의 Origin은 통과
	req, _ := http.NewRequest("POST", env.URL+"/api/members", strings.NewReader(`{"id":"a","name":"a"}`))
	req.Header.Set(WriteHeader, "1")
	req.Header.Set("Origin", env.URL)
	resp, _ := http.DefaultClient.Do(req)
	resp.Body.Close()
	if resp.StatusCode != 201 {
		t.Errorf("같은 주소 = %d", resp.StatusCode)
	}
}

func upload(t *testing.T, c *client, name string, rows [][]any, out any) int {
	t.Helper()
	f := excelize.NewFile()
	for i, r := range rows {
		cell, _ := excelize.CoordinatesToCellName(1, i+1)
		f.SetSheetRow("Sheet1", cell, &r)
	}
	var file bytes.Buffer
	f.WriteTo(&file)
	f.Close()

	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, _ := mw.CreateFormFile("file", name)
	fw.Write(file.Bytes())
	mw.Close()
	return c.do("POST", "/api/members/import/preview", &body, mw.FormDataContentType(), out)
}

func TestImportFlow(t *testing.T) {
	env := newTestEnv(t, false)
	c := newClient(t, env) // 빈 명단 → 설정 모드 관리자
	c.send("POST", "/api/members", `{"id":"gone","name":"떠난 사람"}`, nil)

	type preview struct {
		Token string `json:"token"`
		Plan  struct {
			Add        []map[string]any `json:"add"`
			Deactivate []map[string]any `json:"deactivate"`
			Errors     []map[string]any `json:"errors"`
		} `json:"plan"`
	}
	rows := [][]any{{"이름", "ID", "IP"}, {"홍길동", "hong", "10.0.0.1"}, {"김", "kim", "10.0.0.x"}}
	var p preview
	if s := upload(t, c, "명단.xlsx", rows, &p); s != 200 {
		t.Fatalf("미리보기 = %d", s)
	}
	if len(p.Plan.Add) != 1 || len(p.Plan.Deactivate) != 1 || len(p.Plan.Errors) != 1 || p.Token == "" {
		t.Fatalf("미리보기 내용 = %+v", p)
	}

	// 미리보기 뒤 명단이 바뀌면 409
	c.send("POST", "/api/members", `{"id":"late","name":"늦게 온 사람"}`, nil)
	if s := c.send("POST", "/api/members/import/apply", `{"token":"`+p.Token+`"}`, nil); s != 409 {
		t.Errorf("바뀐 뒤 반영 = %d, want 409", s)
	}
	// 토큰은 한 번만
	if s := c.send("POST", "/api/members/import/apply", `{"token":"`+p.Token+`"}`, nil); s != 410 {
		t.Errorf("쓴 토큰 = %d, want 410", s)
	}

	upload(t, c, "명단.xlsx", rows, &p)
	var sum map[string]any
	if s := c.send("POST", "/api/members/import/apply", `{"token":"`+p.Token+`"}`, &sum); s != 200 {
		t.Fatalf("반영 = %d", s)
	}
	if sum["added"] != 1.0 || sum["deactivated"] != 2.0 || sum["errors"] != 1.0 {
		t.Errorf("반영 결과 = %v", sum)
	}
	var n int
	env.DB.QueryRow(`SELECT COUNT(*) FROM audit_log WHERE action = 'members.import'`).Scan(&n)
	if n != 1 {
		t.Errorf("변경 기록 = %d", n)
	}

	var e ErrorBody
	if s := upload(t, c, "old.xls", rows, &e); s != 400 || e.Error.Code != "unsupported_file" {
		t.Errorf(".xls = %d %+v", s, e)
	}
	if s := upload(t, c, "x.xlsx", [][]any{{"a", "b"}}, &e); s != 400 || !strings.Contains(e.Error.Message, "머리글") {
		t.Errorf("머리글 없음 = %d %+v", s, e)
	}
}

func TestTemplateDownload(t *testing.T) {
	env := newTestEnv(t, false)
	resp, err := http.Get(env.URL + "/api/members/template.xlsx")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 || resp.Header.Get("Content-Type") != xlsxType || !bytes.HasPrefix(b, []byte("PK")) {
		t.Errorf("양식 = %d %s", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	if cd := resp.Header.Get("Content-Disposition"); !strings.Contains(cd, "filename*=UTF-8''%EB%B6%80") {
		t.Errorf("파일 이름 = %s", cd)
	}
}

func TestImportPaste(t *testing.T) {
	env := newTestEnv(t, false)
	c := newClient(t, env)
	var p struct {
		Token    string `json:"token"`
		FileName string `json:"fileName"`
		Plan     struct {
			Add          []map[string]any `json:"add"`
			AssumedOrder bool             `json:"assumedOrder"`
		} `json:"plan"`
	}
	if s := c.send("POST", "/api/members/import/preview", `{"text":"이름\tID\tIP\r\n홍길동\thong\t10.0.0.1\r\n"}`, &p); s != 200 {
		t.Fatalf("붙여넣기 미리보기 = %d", s)
	}
	if len(p.Plan.Add) != 1 || p.FileName != "붙여넣은 표" || p.Plan.AssumedOrder {
		t.Fatalf("= %+v", p)
	}
	var sum map[string]any
	if s := c.send("POST", "/api/members/import/apply", `{"token":"`+p.Token+`"}`, &sum); s != 200 || sum["added"] != 1.0 {
		t.Errorf("반영 = %d %v", s, sum)
	}

	var e ErrorBody
	if s := c.send("POST", "/api/members/import/preview", `{"text":"  "}`, &e); s != 400 {
		t.Errorf("빈 붙여넣기 = %d", s)
	}
	// DRM 파일을 올리면 붙여넣기를 안내
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, _ := mw.CreateFormFile("file", "명단.xlsx")
	fw.Write([]byte("<DRM>encrypted bytes"))
	mw.Close()
	if s := c.do("POST", "/api/members/import/preview", &body, mw.FormDataContentType(), &e); s != 400 || e.Error.Code != "encrypted_file" {
		t.Errorf("DRM 파일 = %d %+v", s, e)
	}
}

func TestImportStageFromExcelHelper(t *testing.T) {
	env := newTestEnv(t, true)
	admin := newClient(t, env) // 빈 명단 → 첫 설정 관리자
	admin.send("POST", "/api/members", `{"id":"boss","name":"부장","isAdmin":true}`, nil)
	admin.as = "boss"

	// 엑셀 도우미: 쿠키·관리자 확인 없이 보낸다(대신 X-Alimi 헤더는 붙인다).
	helper := newClient(t, env)
	var st struct {
		Token string `json:"token"`
		Rows  int    `json:"rows"`
		Path  string `json:"path"`
	}
	text := `{"text":"이름\tID\tIP\r\n부장\tboss\t\r\n홍길동\thong\t10.0.0.1\r\n","source":"명단.xlsx › Sheet1"}`
	if s := helper.send("POST", "/api/members/import/stage", text, &st); s != 200 || st.Rows != 2 || st.Path != "/admin/members?import="+st.Token {
		t.Fatalf("stage = %d %+v", s, st)
	}
	// 받아 두기만 했으니 미리보기 없이 반영하면 안 된다.
	if s := admin.send("POST", "/api/members/import/apply", `{"token":"`+st.Token+`"}`, nil); s != 409 {
		t.Errorf("미리보기 전 반영 = %d, want 409", s)
	}
	helper2 := newClient(t, env)
	helper2.send("POST", "/api/members/import/stage", text, &st)
	// 관리자가 아니면 미리보기를 볼 수 없다.
	if s := helper.get("/api/members/import/preview/"+st.Token, nil); s != 401 {
		t.Errorf("모르는 사람 미리보기 = %d, want 401", s)
	}
	var p struct {
		FileName string `json:"fileName"`
		Plan     struct {
			Add []map[string]any `json:"add"`
		} `json:"plan"`
	}
	if s := admin.get("/api/members/import/preview/"+st.Token, &p); s != 200 || len(p.Plan.Add) != 1 || p.FileName != "명단.xlsx › Sheet1" {
		t.Fatalf("미리보기 = %d %+v", s, p)
	}
	var sum map[string]any
	if s := admin.send("POST", "/api/members/import/apply", `{"token":"`+st.Token+`"}`, &sum); s != 200 || sum["added"] != 1.0 {
		t.Errorf("반영 = %d %v", s, sum)
	}
	if s := admin.get("/api/members/import/preview/"+st.Token, nil); s != 410 {
		t.Errorf("반영한 토큰 = %d, want 410", s)
	}
	var e ErrorBody
	if s := helper.send("POST", "/api/members/import/stage", `{"text":"아무거나"}`, &e); s != 400 {
		t.Errorf("잘못된 명단 = %d %+v", s, e)
	}
}
