package members

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/xuri/excelize/v2"
)

// 머리글로 열을 찾는다. 띄어쓰기·대소문자는 무시한다.
var headerAliases = map[string]string{
	"이름": "name", "성명": "name", "name": "name",
	"id": "id", "아이디": "id",
	"ip": "ip", "ip주소": "ip", "ipaddress": "ip",
	"그룹": "group", "group": "group",
}

func headerKey(s string) string {
	k := strings.ToLower(strings.Join(strings.Fields(s), ""))
	return headerAliases[k]
}

// Row는 엑셀 한 줄(값 검사를 통과한 것)이다.
type Row struct {
	Line  int    `json:"line"` // 엑셀의 행 번호(1부터)
	ID    string `json:"id"`
	Name  string `json:"name"`
	IP    string `json:"ip"`
	Group string `json:"group"`
}

// RowError는 반영하지 않을 줄과 그 까닭이다.
type RowError struct {
	Line    int    `json:"line"`
	ID      string `json:"id"`
	Name    string `json:"name"`
	IP      string `json:"ip"`
	Message string `json:"message"`
}

// Sheet는 엑셀에서 읽은 명단이다.
type Sheet struct {
	SheetName      string     `json:"sheetName"`
	Rows           []Row      `json:"-"`
	Errors         []RowError `json:"errors"`
	HasGroup       bool       `json:"hasGroup"`       // '그룹' 열이 있으면 그룹도 반영한다
	IgnoredColumns []string   `json:"ignoredColumns"` // 알 수 없어 읽지 않은 열
	// AssumedOrder는 머리글 없이 붙여넣어 앞의 세 열을 이름·ID·IP로 본 경우다.
	AssumedOrder bool `json:"assumedOrder"`
}

// MaxRows는 한 번에 읽는 최대 줄 수다(부서 명단이라 넉넉하다).
const MaxRows = 2000

// ErrNoHeader는 머리글을 찾지 못했을 때다.
var ErrNoHeader = errors.New("'이름', 'ID', 'IP' 머리글이 있는 시트를 찾지 못했어요. 빈 양식을 내려받아 그 모양대로 채워 주세요")

// ErrEncrypted는 보안 프로그램(DRM)이나 암호로 잠긴 파일일 때다.
var ErrEncrypted = errors.New("보안 프로그램(DRM)이나 암호로 잠긴 파일이라 열 수 없어요. 엑셀에서 파일을 열고 표를 복사(Ctrl+C)한 뒤 '붙여넣기'로 넣어 주세요")

// ReadXLSX는 .xlsx 파일에서 명단을 읽는다. 시트 앞쪽 10줄 안에서 머리글을 찾고,
// 머리글이 있는 첫 시트를 쓴다. 열 순서는 상관없다.
func ReadXLSX(r io.Reader) (Sheet, error) {
	data, err := io.ReadAll(io.LimitReader(r, 64<<20))
	if err != nil {
		return Sheet{}, err
	}
	// .xlsx는 zip(PK…)이다. 사내 DRM 파일은 앞부분이 다르고, 암호 건 엑셀·예전 .xls는 OLE(D0 CF 11 E0)다.
	if !bytes.HasPrefix(data, []byte("PK")) {
		return Sheet{}, ErrEncrypted
	}
	f, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		return Sheet{}, fmt.Errorf("엑셀(.xlsx) 파일을 열 수 없어요. 엑셀에서 표를 복사해 '붙여넣기'로 넣어 보세요: %w", err)
	}
	defer f.Close()

	for _, name := range f.GetSheetList() {
		rows, err := f.GetRows(name)
		if err != nil {
			return Sheet{}, fmt.Errorf("시트 %q 읽기: %w", name, err)
		}
		if h, cols, ignored, ok := findHeader(rows); ok {
			return parseRows(name, rows[h+1:], h+2, cols, ignored)
		}
	}
	return Sheet{}, ErrNoHeader
}

// PastedSheetName은 붙여넣은 표의 '시트 이름'이다.
const PastedSheetName = "붙여넣은 표"

// ReadText는 엑셀에서 복사해 붙여넣은 표(탭으로 나뉜 글자)를 읽는다.
// 머리글(이름·ID·IP)이 있으면 그것으로 열을 찾고, 없으면 앞의 세 열을 이름·ID·IP 순서로 본다.
func ReadText(text string) (Sheet, error) {
	cr := csv.NewReader(strings.NewReader(strings.TrimPrefix(text, "\ufeff")))
	cr.Comma = '\t'
	cr.FieldsPerRecord = -1
	cr.LazyQuotes = true
	rows, err := cr.ReadAll()
	if err != nil {
		return Sheet{}, fmt.Errorf("붙여넣은 내용을 읽지 못했어요: %w", err)
	}
	if h, cols, ignored, ok := findHeader(rows); ok {
		return parseRows(PastedSheetName, rows[h+1:], h+2, cols, ignored)
	}
	for _, r := range rows {
		if nonEmpty(r) == 0 {
			continue
		}
		if len(r) < 3 {
			return Sheet{}, errors.New("이름·ID·IP 세 칸을 함께 복사해 주세요(머리글 줄을 포함하면 열 순서는 상관없어요)")
		}
		break
	}
	s, err := parseRows(PastedSheetName, rows, 1, map[string]int{"name": 0, "id": 1, "ip": 2}, nil)
	s.AssumedOrder = true
	return s, err
}

func nonEmpty(r []string) int {
	n := 0
	for _, c := range r {
		if strings.TrimSpace(c) != "" {
			n++
		}
	}
	return n
}

// findHeader는 앞쪽 10줄에서 이름·ID·IP 머리글이 있는 줄을 찾는다.
func findHeader(rows [][]string) (idx int, cols map[string]int, ignored []string, ok bool) {
	for h := 0; h < len(rows) && h < 10; h++ {
		cols = map[string]int{}
		ignored = nil
		for i, cell := range rows[h] {
			key := headerKey(cell)
			if key == "" {
				if strings.TrimSpace(cell) != "" {
					ignored = append(ignored, strings.TrimSpace(cell))
				}
				continue
			}
			if _, dup := cols[key]; !dup {
				cols[key] = i
			}
		}
		_, okName := cols["name"]
		_, okID := cols["id"]
		_, okIP := cols["ip"]
		if okName && okID && okIP {
			return h, cols, ignored, true
		}
	}
	return 0, nil, nil, false
}

func parseRows(sheet string, rows [][]string, firstLine int, cols map[string]int, ignored []string) (Sheet, error) {
	_, hasGroup := cols["group"]
	s := Sheet{SheetName: sheet, HasGroup: hasGroup, IgnoredColumns: ignored, Errors: []RowError{}}
	if s.IgnoredColumns == nil {
		s.IgnoredColumns = []string{}
	}
	cell := func(row []string, key string) string {
		i, ok := cols[key]
		if !ok || i >= len(row) {
			return ""
		}
		return row[i]
	}

	seenID := map[string]int{} // 소문자 ID → 행 번호
	seenIP := map[string]int{}
	count := 0
	for i, row := range rows {
		line := firstLine + i
		raw := RowError{
			Line: line,
			ID:   strings.TrimSpace(cell(row, "id")),
			Name: strings.TrimSpace(cell(row, "name")),
			IP:   strings.TrimSpace(cell(row, "ip")),
		}
		group := cell(row, "group")
		if raw.ID == "" && raw.Name == "" && raw.IP == "" && strings.TrimSpace(group) == "" {
			continue // 빈 줄
		}
		count++
		if count > MaxRows {
			return s, fmt.Errorf("줄이 너무 많아요(%d줄까지)", MaxRows)
		}
		fail := func(msg string) {
			raw.Message = msg
			s.Errors = append(s.Errors, raw)
		}

		id, err := NormalizeID(raw.ID)
		if err != nil {
			fail(err.Error())
			continue
		}
		name, err := NormalizeName(raw.Name)
		if err != nil {
			fail(err.Error())
			continue
		}
		ip, err := NormalizeIP(raw.IP)
		if err != nil {
			fail(err.Error())
			continue
		}
		g, err := NormalizeGroup(group)
		if err != nil {
			fail(err.Error())
			continue
		}
		if prev, dup := seenID[strings.ToLower(id)]; dup {
			fail(fmt.Sprintf("%d행과 ID가 같아요", prev))
			continue
		}
		if ip != "" {
			if prev, dup := seenIP[ip]; dup {
				fail(fmt.Sprintf("%d행과 IP가 같아요", prev))
				continue
			}
			seenIP[ip] = line
		}
		seenID[strings.ToLower(id)] = line
		s.Rows = append(s.Rows, Row{Line: line, ID: id, Name: name, IP: ip, Group: g})
	}
	return s, nil
}

// WriteXLSX는 명단을 엑셀로 만든다. members가 비어 있으면 머리글만 있는 빈 양식이다.
// ID·IP 열은 '텍스트' 서식이라 앞자리 0이나 IP가 숫자로 바뀌지 않는다.
func WriteXLSX(members []Member) ([]byte, error) {
	f := excelize.NewFile()
	defer f.Close()
	const sheet = "부서원"
	if err := f.SetSheetName("Sheet1", sheet); err != nil {
		return nil, err
	}
	text, err := f.NewStyle(&excelize.Style{NumFmt: 49})
	if err != nil {
		return nil, err
	}
	head, err := f.NewStyle(&excelize.Style{
		Font: &excelize.Font{Bold: true},
		Fill: excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"DCE6F1"}},
	})
	if err != nil {
		return nil, err
	}
	if err := f.SetColStyle(sheet, "A:C", text); err != nil {
		return nil, err
	}
	for col, w := range map[string]float64{"A": 14, "B": 18, "C": 18} {
		if err := f.SetColWidth(sheet, col, col, w); err != nil {
			return nil, err
		}
	}
	if err := f.SetSheetRow(sheet, "A1", &[]any{"이름", "ID", "IP"}); err != nil {
		return nil, err
	}
	if err := f.SetCellStyle(sheet, "A1", "C1", head); err != nil {
		return nil, err
	}
	for i, m := range members {
		cell, _ := excelize.CoordinatesToCellName(1, i+2)
		if err := f.SetSheetRow(sheet, cell, &[]any{m.Name, m.ID, m.IP}); err != nil {
			return nil, err
		}
	}
	if err := f.SetPanes(sheet, &excelize.Panes{Freeze: true, YSplit: 1, TopLeftCell: "A2", ActivePane: "bottomLeft"}); err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if _, err := f.WriteTo(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
