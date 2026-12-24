package members

import (
	"bytes"
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"

	"github.com/sapock/buseo-alimi/internal/db"
)

func newStore(t *testing.T) *Store {
	t.Helper()
	conn, err := db.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	if _, err := db.Migrate(context.Background(), conn, t.TempDir()); err != nil {
		t.Fatal(err)
	}
	s := NewStore(conn)
	s.Now = func() time.Time { return time.UnixMilli(1_000) }
	return s
}

func ptr[T any](v T) *T { return &v }

func TestNormalize(t *testing.T) {
	for in, want := range map[string]string{
		" 10.1.2.3 ":      "10.1.2.3",
		"::ffff:10.1.2.3": "10.1.2.3",
		"":                "",
		"fe80::1":         "fe80::1",
		"2001:DB8::1":     "2001:db8::1",
	} {
		got, err := NormalizeIP(in)
		if err != nil || got != want {
			t.Errorf("NormalizeIP(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"10.1.2", "300.1.1.1", "abc", "0.0.0.0", "fe80::1%eth0", "10.1.2.3/24"} {
		if _, err := NormalizeIP(bad); err == nil {
			t.Errorf("NormalizeIP(%q) 오류여야 함", bad)
		}
	}
	if _, err := NormalizeID("hong gil"); err == nil {
		t.Error("ID에 공백 허용 안 됨")
	}
	if n, _ := NormalizeName("  홍   길동 "); n != "홍 길동" {
		t.Errorf("이름 정리 = %q", n)
	}
}

func TestCreateUpdate(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	a, err := s.Create(ctx, Input{ID: ptr("Hong"), Name: ptr("홍길동"), IP: ptr("10.0.0.1")})
	if err != nil {
		t.Fatal(err)
	}
	if !a.Active || a.IP != "10.0.0.1" {
		t.Fatalf("만든 값 = %+v", a)
	}
	if _, err := s.Create(ctx, Input{ID: ptr("hong"), Name: ptr("다른 사람")}); !errors.Is(err, ErrDuplicateID) {
		t.Errorf("대소문자만 다른 ID = %v", err)
	}
	if _, err := s.Create(ctx, Input{ID: ptr("kim"), Name: ptr("김"), IP: ptr("10.0.0.1")}); !errors.Is(err, ErrDuplicateIP) {
		t.Errorf("IP 중복 = %v", err)
	}
	var ve *ValidationError
	if _, err := s.Create(ctx, Input{ID: ptr("kim"), Name: ptr(" ")}); !errors.As(err, &ve) {
		t.Errorf("빈 이름 = %v", err)
	}

	// ID 찾기는 대소문자 무시
	m, err := s.Get(ctx, "HONG")
	if err != nil || m.ID != "Hong" {
		t.Fatalf("Get = %+v, %v", m, err)
	}
	if m, err := s.ByIP(ctx, "10.0.0.1"); err != nil || m.ID != "Hong" {
		t.Fatalf("ByIP = %+v, %v", m, err)
	}

	// 비활성으로 바꾸면 IP가 비워져 다른 사람이 쓸 수 있다
	_, after, err := s.Update(ctx, "hong", Input{Active: ptr(false)})
	if err != nil || after.Active || after.IP != "" {
		t.Fatalf("비활성 = %+v, %v", after, err)
	}
	if _, err := s.ByIP(ctx, "10.0.0.1"); !errors.Is(err, ErrNotFound) {
		t.Errorf("비활성 IP 찾기 = %v", err)
	}
	if _, err := s.Create(ctx, Input{ID: ptr("kim"), Name: ptr("김"), IP: ptr("10.0.0.1")}); err != nil {
		t.Errorf("비운 IP 다시 쓰기 = %v", err)
	}
}

func TestHasAdmin(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	if ok, _ := s.HasAdmin(ctx, []string{"boss"}); ok {
		t.Error("빈 명단인데 관리자가 있다고 함")
	}
	s.Create(ctx, Input{ID: ptr("boss"), Name: ptr("부장")})
	if ok, _ := s.HasAdmin(ctx, []string{"BOSS"}); !ok {
		t.Error("설정 파일 관리자가 명단에 있으면 관리자 있음")
	}
	if ok, _ := s.HasAdmin(ctx, nil); ok {
		t.Error("지정된 관리자 없음")
	}
	s.Update(ctx, "boss", Input{IsAdmin: ptr(true)})
	if ok, _ := s.HasAdmin(ctx, nil); !ok {
		t.Error("명단 관리자 있음")
	}
}

// xlsx는 2차원 표로 엑셀 파일을 만든다.
func xlsx(t *testing.T, rows [][]any) *bytes.Reader {
	t.Helper()
	f := excelize.NewFile()
	defer f.Close()
	for i, r := range rows {
		cell, _ := excelize.CoordinatesToCellName(1, i+1)
		if err := f.SetSheetRow("Sheet1", cell, &r); err != nil {
			t.Fatal(err)
		}
	}
	var buf bytes.Buffer
	if _, err := f.WriteTo(&buf); err != nil {
		t.Fatal(err)
	}
	return bytes.NewReader(buf.Bytes())
}

func TestReadXLSX(t *testing.T) {
	sheet, err := ReadXLSX(xlsx(t, [][]any{
		{"부서원 명단 (2026년 12월)"}, // 제목 줄이 있어도 머리글을 찾는다
		{},
		{"비고", "IP", " 이 름 ", "id"}, // 열 순서·띄어쓰기·대소문자 상관없음
		{"", "10.0.0.1", "홍길동", "hong"},
		{"", "", "", ""}, // 빈 줄은 건너뜀
		{"", "10.0.0.2", "김철수", "kim"},
		{"", "10.0.0.3", "", "lee"},      // 이름 없음
		{"", "10.0.0.x", "박", "park"},    // IP 형식
		{"", "10.0.0.4", "홍 길동", "HONG"}, // ID 중복(대소문자 무시)
		{"", "10.0.0.2", "최", "choi"},    // IP 중복
		{"휴직", "", "정", "jung"},          // IP 없음은 괜찮음
		{"", 1234, "숫자", 7},              // 숫자 칸
	}))
	if err != nil {
		t.Fatal(err)
	}
	if sheet.HasGroup {
		t.Error("그룹 열 없음")
	}
	if strings.Join(sheet.IgnoredColumns, ",") != "비고" {
		t.Errorf("읽지 않은 열 = %v", sheet.IgnoredColumns)
	}
	var ids []string
	for _, r := range sheet.Rows {
		ids = append(ids, r.ID)
	}
	if got := strings.Join(ids, ","); got != "hong,kim,jung" {
		t.Errorf("읽은 ID = %s", got)
	}
	if sheet.Rows[0].Line != 4 {
		t.Errorf("행 번호 = %d, want 4", sheet.Rows[0].Line)
	}
	msgs := map[int]string{}
	for _, e := range sheet.Errors {
		msgs[e.Line] = e.Message
	}
	want := map[int]string{7: "이름", 8: "IP 형식", 9: "4행과 ID", 10: "6행과 IP", 12: "IP 형식"}
	for line, frag := range want {
		if !strings.Contains(msgs[line], frag) {
			t.Errorf("%d행 오류 = %q, want %q 포함", line, msgs[line], frag)
		}
	}
	if len(sheet.Errors) != len(want) {
		t.Errorf("오류 %d개: %v", len(sheet.Errors), sheet.Errors)
	}
}

func TestReadXLSXNoHeader(t *testing.T) {
	_, err := ReadXLSX(xlsx(t, [][]any{{"성명", "사번"}, {"홍", "1"}}))
	if !errors.Is(err, ErrNoHeader) {
		t.Errorf("err = %v", err)
	}
	// 사내 DRM·암호 파일은 zip(PK)이 아니다 → 붙여넣기 안내
	for _, data := range []string{"이름,ID,IP\n", "\xd0\xcf\x11\xe0\xa1\xb1\x1a\xe1", "<DRMONE>\x00\x01"} {
		if _, err := ReadXLSX(strings.NewReader(data)); !errors.Is(err, ErrEncrypted) {
			t.Errorf("%q = %v, want ErrEncrypted", data[:4], err)
		}
	}
}

func TestTemplateRoundTrip(t *testing.T) {
	empty, err := WriteXLSX(nil)
	if err != nil {
		t.Fatal(err)
	}
	sheet, err := ReadXLSX(bytes.NewReader(empty))
	if err != nil || len(sheet.Rows) != 0 || len(sheet.Errors) != 0 {
		t.Fatalf("빈 양식 = %+v, %v", sheet, err)
	}
	full, _ := WriteXLSX([]Member{{ID: "007", Name: "본드", IP: "10.0.0.7"}})
	sheet, err = ReadXLSX(bytes.NewReader(full))
	if err != nil || len(sheet.Rows) != 1 || sheet.Rows[0].ID != "007" || sheet.Rows[0].IP != "10.0.0.7" {
		t.Fatalf("내보낸 명단 다시 읽기 = %+v, %v", sheet, err)
	}
}

func TestPlanAndApply(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	s.Create(ctx, Input{ID: ptr("hong"), Name: ptr("홍길동"), IP: ptr("10.0.0.1"), Group: ptr("1파트"), IsAdmin: ptr(true)})
	s.Create(ctx, Input{ID: ptr("kim"), Name: ptr("김철수"), IP: ptr("10.0.0.2")})
	s.Create(ctx, Input{ID: ptr("lee"), Name: ptr("이영희"), IP: ptr("10.0.0.3")})
	s.Create(ctx, Input{ID: ptr("old"), Name: ptr("전출자"), IP: ptr("10.0.0.9")})
	s.Update(ctx, "old", Input{Active: ptr(false)})
	s.Create(ctx, Input{ID: ptr("bad"), Name: ptr("오류줄"), IP: ptr("10.0.0.8")})

	sheet, err := ReadXLSX(xlsx(t, [][]any{
		{"이름", "ID", "IP"},
		{"홍길동", "HONG", "10.0.0.1"},   // 그대로(대소문자만 다름)
		{"김철수", "kim", "10.0.0.3"},    // IP를 lee에게서 넘겨받음
		{"전출자", "old", "10.0.0.2"},    // 다시 활성 + kim의 예전 IP
		{"새사람", "new", "10.0.0.4"},    // 추가
		{"", "bad", "10.0.0.8"},       // 오류 줄 → bad는 비활성으로 돌리지 않음
		{"끼어들기", "sneak", "10.0.0.8"}, // bad가 쥐고 있는 IP → 오류
		// lee는 없음 → 비활성
	}))
	if err != nil {
		t.Fatal(err)
	}
	p, err := s.PlanFromDB(ctx, sheet)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Add) != 1 || p.Add[0].ID != "new" {
		t.Errorf("추가 = %+v", p.Add)
	}
	if len(p.Deactivate) != 1 || p.Deactivate[0].ID != "lee" {
		t.Errorf("비활성 = %+v", p.Deactivate)
	}
	if p.Unchanged != 1 {
		t.Errorf("그대로 = %d", p.Unchanged)
	}
	changes := map[string]string{}
	for _, c := range p.Change {
		changes[c.After.ID] = strings.Join(c.Fields, ",")
	}
	if changes["kim"] != "ip" || changes["old"] != "ip,active" || len(changes) != 2 {
		t.Errorf("변경 = %v", changes)
	}
	if len(p.Errors) != 2 || p.Errors[1].ID != "sneak" {
		t.Errorf("오류 = %+v", p.Errors)
	}

	called := false
	if err := s.ApplyPlan(ctx, p, func(Queryer) error { called = true; return nil }); err != nil {
		t.Fatal(err)
	}
	if !called {
		t.Error("afterTx를 부르지 않음")
	}

	got := map[string]Member{}
	all, _ := s.List(ctx, true)
	for _, m := range all {
		got[m.ID] = m
	}
	check := func(id, ip string, active bool) {
		t.Helper()
		if m := got[id]; m.IP != ip || m.Active != active {
			t.Errorf("%s = ip %q active %v; want %q %v", id, m.IP, m.Active, ip, active)
		}
	}
	check("hong", "10.0.0.1", true)
	check("kim", "10.0.0.3", true)
	check("old", "10.0.0.2", true)
	check("new", "10.0.0.4", true)
	check("lee", "", false)
	check("bad", "10.0.0.8", true)
	if !got["hong"].IsAdmin || got["hong"].Group != "1파트" {
		t.Errorf("그룹 열이 없으면 그룹·관리자 지정은 그대로여야 함: %+v", got["hong"])
	}

	// 같은 파일을 다시 비교하면 바뀔 것이 없다(오류 줄 빼고).
	p2, _ := s.PlanFromDB(ctx, sheet)
	if !p2.Empty() {
		t.Errorf("두 번째 비교 = %+v", p2)
	}
	if p.Fingerprint() == p2.Fingerprint() {
		t.Error("명단이 바뀌면 지문도 달라야 함")
	}
}

func TestReadText(t *testing.T) {
	// 엑셀에서 머리글까지 복사: 탭으로 나뉘고 줄 끝은 \r\n. 칸 안의 줄바꿈은 따옴표로 감싸져 온다.
	sheet, err := ReadText("\ufeffIP\t이름\tID\t비고\r\n10.0.0.1\t홍길동\thong\t\"두 줄\r\n메모\"\r\n\r\n10.0.0.2\t김철수\tkim\t\r\n")
	if err != nil {
		t.Fatal(err)
	}
	if len(sheet.Rows) != 2 || sheet.Rows[0].ID != "hong" || sheet.Rows[1].IP != "10.0.0.2" || sheet.AssumedOrder {
		t.Fatalf("머리글 있음 = %+v", sheet)
	}
	if sheet.SheetName != PastedSheetName || strings.Join(sheet.IgnoredColumns, ",") != "비고" {
		t.Errorf("시트 정보 = %+v", sheet)
	}

	// 머리글 없이 데이터만 복사 → 이름·ID·IP 순서로 봄
	sheet, err = ReadText("홍길동\thong\t10.0.0.1\n김\t\t10.0.0.2\n")
	if err != nil {
		t.Fatal(err)
	}
	if !sheet.AssumedOrder || len(sheet.Rows) != 1 || len(sheet.Errors) != 1 || sheet.Errors[0].Line != 2 {
		t.Fatalf("머리글 없음 = %+v", sheet)
	}

	if _, err := ReadText("홍길동\thong\n"); err == nil || !strings.Contains(err.Error(), "세 칸") {
		t.Errorf("두 칸만 = %v", err)
	}
}
