package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/sapock/buseo-alimi/internal/excelcom"
)

// cmdExcel은 이 PC에서 열려 있는 엑셀 문서를 읽어 알리미 서버로 보낸다.
// 사내 DRM 파일은 올리기도, 복사·붙여넣기도 막히지만 엑셀 안에서는 풀려 있어서
// 엑셀에 직접 붙어(COM) 값을 읽는다. 반영은 브라우저의 미리보기 화면에서 관리자가 한다.
func cmdExcel(args []string, in io.Reader, out io.Writer) error {
	fs := flag.NewFlagSet("excel", flag.ContinueOnError)
	server := fs.String("server", "", "알리미 주소 (예: http://10.1.2.3:8070). 비우면 묻고 기억해요")
	book := fs.String("book", "", "읽을 문서 이름 (비우면 고르기)")
	sheet := fs.String("sheet", "", "읽을 시트 이름 (비우면 그 문서에서 보고 있는 시트)")
	noBrowser := fs.Bool("no-browser", false, "미리보기 화면을 브라우저로 열지 않기")
	if err := fs.Parse(args); err != nil {
		return err
	}
	rd := bufio.NewReader(in)
	ask := func(prompt string) string {
		fmt.Fprint(out, prompt)
		line, _ := rd.ReadString('\n')
		return strings.TrimSpace(line)
	}

	fmt.Fprintln(out, "부서 알리미 — 엑셀에서 부서원 명단 보내기")
	fmt.Fprintln(out, "(명단 파일을 엑셀에서 열어 둔 채로 실행해요. 이름·ID·IP 머리글이 있는 시트를 읽어요.)")
	fmt.Fprintln(out)

	base := *server
	if base == "" {
		saved := loadServer()
		def := saved
		if def == "" {
			def = "http://localhost:8070"
		}
		ans := ask(fmt.Sprintf("알리미 주소 [Enter = %s]: ", def))
		if ans == "" {
			ans = def
		}
		base = ans
	}
	base, err := normalizeServer(base)
	if err != nil {
		return err
	}
	saveServer(base)

	x, err := excelcom.Open()
	if err != nil {
		return err
	}
	defer x.Close()
	snap, err := x.Snapshot()
	if err != nil {
		return err
	}
	books := visibleBooks(snap.Books)
	if len(books) == 0 {
		return errors.New("엑셀에 열린 문서가 없어요. 명단 파일을 엑셀에서 열어 주세요")
	}

	var b excelcom.Book
	switch {
	case *book != "":
		found := false
		for _, bk := range books {
			if strings.EqualFold(bk.Name, *book) {
				b, found = bk, true
			}
		}
		if !found {
			return fmt.Errorf("엑셀에 %q 문서가 열려 있지 않아요", *book)
		}
	case len(books) == 1:
		b = books[0]
	default:
		def := 1
		fmt.Fprintln(out, "엑셀에 열린 문서:")
		for i, bk := range books {
			mark := ""
			if bk.Name == snap.ActiveBook {
				mark, def = "  ← 지금 보고 있는 문서", i+1
			}
			fmt.Fprintf(out, "  %d) %s%s\n", i+1, bk.Name, mark)
		}
		n := pickNumber(ask(fmt.Sprintf("읽을 문서 번호 [Enter = %d]: ", def)), def, len(books))
		b = books[n-1]
	}

	sh := *sheet
	if sh == "" {
		switch {
		case len(b.Sheets) == 1:
			sh = b.Sheets[0]
		default:
			def := 1
			fmt.Fprintf(out, "%s 의 시트:\n", b.Name)
			for i, s := range b.Sheets {
				mark := ""
				if s == b.Active {
					mark, def = "  ← 지금 보고 있는 시트", i+1
				}
				fmt.Fprintf(out, "  %d) %s%s\n", i+1, s, mark)
			}
			n := pickNumber(ask(fmt.Sprintf("읽을 시트 번호 [Enter = %d]: ", def)), def, len(b.Sheets))
			sh = b.Sheets[n-1]
		}
	}

	fmt.Fprintf(out, "\n%s › %s 시트를 읽는 중…\n", b.Name, sh)
	rows, err := x.ReadSheet(b.Name, sh)
	if err != nil {
		return err
	}
	text := excelcom.ToTSV(rows)
	if strings.TrimSpace(text) == "" {
		return fmt.Errorf("%s 시트가 비어 있어요", sh)
	}

	res, err := stageMembers(base, text, b.Name+" › "+sh)
	if err != nil {
		return err
	}
	link := base + res.Path
	fmt.Fprintf(out, "알리미로 보냈어요: 부서원 %d명", res.Rows)
	if res.Errors > 0 {
		fmt.Fprintf(out, ", 확인이 필요한 줄 %d개", res.Errors)
	}
	fmt.Fprintln(out)
	fmt.Fprintln(out, "아직 반영하지 않았어요. 브라우저의 미리보기 화면에서 확인하고 '반영하기'를 눌러 주세요(15분 안에).")
	fmt.Fprintln(out, "  "+link)
	if !*noBrowser {
		openBrowser(link)
	}
	return nil
}

type stageResult struct {
	Token  string `json:"token"`
	Rows   int    `json:"rows"`
	Errors int    `json:"errors"`
	Path   string `json:"path"`
}

// stageMembers는 읽은 표를 서버에 받아 두게 한다(반영 아님).
func stageMembers(base, text, source string) (stageResult, error) {
	var res stageResult
	body, _ := json.Marshal(map[string]string{"text": text, "source": source})
	req, err := http.NewRequest(http.MethodPost, base+"/api/members/import/stage", bytes.NewReader(body))
	if err != nil {
		return res, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Alimi", "1")
	// 사내 프록시를 거치지 않고 공유PC로 바로 간다.
	client := &http.Client{Timeout: 30 * time.Second, Transport: &http.Transport{Proxy: nil}}
	resp, err := client.Do(req)
	if err != nil {
		return res, fmt.Errorf("알리미(%s)에 연결하지 못했어요. 주소와 서버가 켜져 있는지 확인해 주세요: %w", base, err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		var e struct {
			Error struct{ Message string } `json:"error"`
		}
		if json.Unmarshal(b, &e) == nil && e.Error.Message != "" {
			return res, errors.New(e.Error.Message)
		}
		return res, fmt.Errorf("알리미가 받지 못했어요(%s). 알리미를 최신 버전으로 바꿨는지 확인해 주세요", resp.Status)
	}
	if err := json.Unmarshal(b, &res); err != nil {
		return res, fmt.Errorf("알리미 응답을 읽지 못했어요: %w", err)
	}
	return res, nil
}

// normalizeServer는 "10.1.2.3"처럼 넣어도 http://10.1.2.3:8070 으로 고친다.
func normalizeServer(s string) (string, error) {
	s = strings.TrimSpace(s)
	if !strings.Contains(s, "://") {
		s = "http://" + s
	}
	u, err := url.Parse(s)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return "", fmt.Errorf("알리미 주소가 올바르지 않아요: %q (예: http://10.1.2.3:8070)", s)
	}
	if u.Port() == "" && u.Scheme == "http" {
		u.Host += ":8070"
	}
	return u.Scheme + "://" + u.Host, nil
}

func pickNumber(ans string, def, max int) int {
	if n, err := strconv.Atoi(ans); err == nil && n >= 1 && n <= max {
		return n
	}
	return def
}

// visibleBooks는 개인용 매크로 통합문서(PERSONAL.XLSB)처럼 명단일 리 없는 것을 뺀다.
func visibleBooks(books []excelcom.Book) []excelcom.Book {
	var out []excelcom.Book
	for _, b := range books {
		if strings.EqualFold(b.Name, "PERSONAL.XLSB") || strings.EqualFold(b.Name, "PERSONAL.XLS") {
			continue
		}
		out = append(out, b)
	}
	return out
}

func serverFile() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "BuseoAlimi", "server.txt")
}

func loadServer() string {
	p := serverFile()
	if p == "" {
		return ""
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

func saveServer(s string) {
	if p := serverFile(); p != "" {
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		_ = os.WriteFile(p, []byte(s+"\n"), 0o644)
	}
}

func openBrowser(link string) {
	if runtime.GOOS == "windows" {
		_ = exec.Command("rundll32", "url.dll,FileProtocolHandler", link).Start()
	}
}
