// Package excelcom은 이 PC에서 실행 중인 엑셀(Excel.Application)에 COM으로 붙어
// 열려 있는 통합문서의 칸 값을 읽는다.
//
// 사내 DRM 문서는 파일 자체가 암호화돼 있고 복사·붙여넣기도 막히지만, 엑셀 안에서는 풀려 있다.
// 그래서 merge-master처럼 엑셀에 직접 붙어 값을 읽는다(엑셀 화면에서 파일을 열어 두기만 하면 된다).
// Windows에서만 동작한다.
package excelcom

import (
	"errors"
	"strconv"
	"strings"
)

// Book은 엑셀에 열린 통합문서 하나다.
type Book struct {
	Name   string   // 파일 이름(예: 명단.xlsx)
	Sheets []string // 워크시트 이름
	Active string   // 이 문서에서 지금 보고 있는 시트
}

// Snapshot은 실행 중인 엑셀의 상태다.
type Snapshot struct {
	Books      []Book
	ActiveBook string // 지금 보고 있는 통합문서 이름("" = 없음)
}

// 읽는 최대 크기(부서 명단이라 넉넉하다). 넘으면 앞부분만 읽는다.
const (
	MaxRows = 3000
	MaxCols = 40
)

// ErrNoExcel은 실행 중인 엑셀이 없을 때다.
var ErrNoExcel = errors.New("실행 중인 엑셀을 찾지 못했어요. 명단 파일을 엑셀에서 열어 둔 채로 다시 해 주세요")

// ErrNotWindows는 Windows가 아닌 곳에서 부를 때다.
var ErrNotWindows = errors.New("엑셀에서 읽기는 Windows에서만 할 수 있어요")

// FormatNumber는 엑셀 숫자 칸(Value2의 double)을 글자로 바꾼다: 1234 → "1234", 1.5 → "1.5".
func FormatNumber(f float64) string {
	return strconv.FormatFloat(f, 'f', -1, 64)
}

// ToTSV는 표를 탭·줄바꿈으로 이은 글자로 만든다(엑셀에서 복사했을 때와 같은 모양).
// 칸 안의 탭·줄바꿈·따옴표가 있으면 따옴표로 감싼다. 끝의 빈 줄·빈 칸은 뺀다.
func ToTSV(rows [][]string) string {
	var b strings.Builder
	last := len(rows) - 1
	for last >= 0 && isBlank(rows[last]) {
		last--
	}
	for _, r := range rows[:last+1] {
		end := len(r)
		for end > 0 && strings.TrimSpace(r[end-1]) == "" {
			end--
		}
		for i, c := range r[:end] {
			if i > 0 {
				b.WriteByte('\t')
			}
			if strings.ContainsAny(c, "\t\r\n\"") {
				c = `"` + strings.ReplaceAll(c, `"`, `""`) + `"`
			}
			b.WriteString(c)
		}
		b.WriteString("\r\n")
	}
	return b.String()
}

func isBlank(r []string) bool {
	for _, c := range r {
		if strings.TrimSpace(c) != "" {
			return false
		}
	}
	return true
}
