// Package loadtest는 가벼운 부하 시험이다(구현계획 6단계):
// 부서원 N명이 화면을 열어 둔 상태(SSE 연결 N개)에서 목록·현황을 주기적으로 새로 고치고,
// 실시간 알림이 모두에게 얼마나 빨리 닿는지 잰다.
//
// 읽기만 한다(글·응답을 만들지 않는다). 실시간 지연은 '관리 › 실시간 시험'과 같은 시험 메시지로 잰다.
package loadtest

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"net/http/cookiejar"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Options는 시험 조건이다.
type Options struct {
	Server   string        // 예: http://10.1.2.3:8070
	ID       string        // 들어갈 부서원 ID(명단에 있어야 해요)
	Clients  int           // 동시에 화면을 연 사람 수
	Duration time.Duration // 시험 시간
	Interval time.Duration // 사람마다 새로 고침 간격(평균)
	Progress io.Writer     // 진행 상황(없으면 출력 안 함)
}

// Stat은 요청 하나의 응답 시간 통계다(ms).
type Stat struct {
	Name   string  `json:"name"`
	Count  int     `json:"count"`
	Errors int     `json:"errors"`
	P50    float64 `json:"p50"`
	P95    float64 `json:"p95"`
	Max    float64 `json:"max"`
}

// Report는 결과다.
type Report struct {
	Clients      int    `json:"clients"`
	SSEConnected int    `json:"sseConnected"`
	Requests     []Stat `json:"requests"`
	Delivery     Stat   `json:"delivery"` // 시험 메시지가 각 연결에 닿기까지
	Broadcasts   int    `json:"broadcasts"`
	Expected     int    `json:"expected"` // 받아야 할 시험 메시지 수(보낸 수 × 그때 연결 수)
	Received     int    `json:"received"`
}

type recorder struct {
	mu   sync.Mutex
	vals map[string][]float64
	errs map[string]int
}

func (r *recorder) add(name string, d time.Duration, err bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err {
		r.errs[name]++
		return
	}
	r.vals[name] = append(r.vals[name], float64(d.Microseconds())/1000)
}

func stat(name string, v []float64, errs int) Stat {
	s := Stat{Name: name, Count: len(v), Errors: errs}
	if len(v) == 0 {
		return s
	}
	sort.Float64s(v)
	pick := func(p float64) float64 { return v[min(len(v)-1, int(p*float64(len(v))))] }
	s.P50, s.P95, s.Max = pick(0.5), pick(0.95), v[len(v)-1]
	return s
}

// Run은 시험을 하고 결과를 돌려준다.
func Run(ctx context.Context, o Options) (Report, error) {
	if o.Clients <= 0 {
		o.Clients = 60
	}
	if o.Duration <= 0 {
		o.Duration = time.Minute
	}
	if o.Interval <= 0 {
		o.Interval = 5 * time.Second
	}
	o.Server = strings.TrimRight(o.Server, "/")
	logf := func(format string, a ...any) {
		if o.Progress != nil {
			fmt.Fprintf(o.Progress, format+"\n", a...)
		}
	}
	jar, _ := cookiejar.New(nil)
	tr := &http.Transport{MaxIdleConnsPerHost: o.Clients*2 + 10, IdleConnTimeout: 30 * time.Second}
	defer tr.CloseIdleConnections()
	c := &http.Client{Jar: jar, Transport: tr}

	// 들어가기
	body, _ := json.Marshal(map[string]string{"id": o.ID})
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, o.Server+"/api/login", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Alimi", "1")
	resp, err := c.Do(req)
	if err != nil {
		return Report{}, fmt.Errorf("서버에 연결할 수 없어요: %w", err)
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return Report{}, fmt.Errorf("들어가기 실패(%d): %s", resp.StatusCode, strings.TrimSpace(string(b)))
	}
	logf("%s로 들어갔어요. 화면 %d개를 열고 %s 동안 시험해요…", o.ID, o.Clients, o.Duration)

	rec := &recorder{vals: map[string][]float64{}, errs: map[string]int{}}
	runCtx, cancel := context.WithTimeout(ctx, o.Duration)
	defer cancel()

	var connected atomic.Int32
	var wg sync.WaitGroup
	sseCtx, stopSSE := context.WithCancel(ctx)
	defer stopSSE()

	// 1) SSE 연결 N개
	ready := make(chan struct{}, o.Clients)
	for range o.Clients {
		wg.Go(func() {
			req, _ := http.NewRequestWithContext(sseCtx, http.MethodGet, o.Server+"/api/events", nil)
			resp, err := c.Do(req)
			if err != nil || resp.StatusCode != http.StatusOK {
				rec.add("SSE 연결", 0, true)
				ready <- struct{}{}
				return
			}
			defer resp.Body.Close()
			connected.Add(1)
			defer connected.Add(-1)
			ready <- struct{}{}
			sc := bufio.NewScanner(resp.Body)
			for sc.Scan() {
				line, ok := strings.CutPrefix(sc.Text(), "data: ")
				if !ok || !strings.Contains(line, `"dev.broadcast"`) {
					continue
				}
				var ev struct {
					Data struct{ Message string } `json:"data"`
				}
				if json.Unmarshal([]byte(line), &ev) != nil {
					continue
				}
				if f := strings.Fields(ev.Data.Message); len(f) == 3 && f[0] == "loadtest" {
					if ns, err := strconv.ParseInt(f[2], 10, 64); err == nil {
						rec.add("delivery", time.Since(time.Unix(0, ns)), false)
					}
				}
			}
		})
	}
	for range o.Clients {
		<-ready
	}
	logf("실시간 연결 %d/%d개", connected.Load(), o.Clients)

	get := func(name, path string) {
		start := time.Now()
		req, _ := http.NewRequestWithContext(runCtx, http.MethodGet, o.Server+path, nil)
		resp, err := c.Do(req)
		if err != nil {
			if !errors.Is(runCtx.Err(), context.DeadlineExceeded) {
				rec.add(name, 0, true)
			}
			return
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
		rec.add(name, time.Since(start), resp.StatusCode != http.StatusOK)
	}

	// 2) 사람마다 목록·현황 새로 고침(처음 들어올 때처럼 한꺼번에 한 번 + 그 뒤 간격마다)
	var load sync.WaitGroup
	for range o.Clients {
		load.Go(func() {
			for {
				get("목록(내 할 일)", "/api/posts?view=mine&status=open")
				get("목록(전체)", "/api/posts?view=all")
				get("현황", "/api/dashboard")
				get("내 정보", "/api/me")
				wait := time.Duration(float64(o.Interval) * (0.5 + rand.Float64()))
				select {
				case <-runCtx.Done():
					return
				case <-time.After(wait):
				}
			}
		})
	}

	// 3) 5초마다 시험 메시지 → 모든 연결에 닿는 시간
	begin := time.Now()
	sent, expected := 0, 0
	tick := time.NewTicker(5 * time.Second)
	defer tick.Stop()
loop:
	for {
		select {
		case <-runCtx.Done():
			break loop
		case <-tick.C:
			sent++
			expected += int(connected.Load())
			msg, _ := json.Marshal(map[string]string{"message": fmt.Sprintf("loadtest %d %d", sent, time.Now().UnixNano())})
			start := time.Now()
			req, _ := http.NewRequestWithContext(runCtx, http.MethodPost, o.Server+"/api/test/broadcast", bytes.NewReader(msg))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("X-Alimi", "1")
			if resp, err := c.Do(req); err == nil {
				_, _ = io.Copy(io.Discard, resp.Body)
				resp.Body.Close()
				rec.add("시험 메시지 보내기", time.Since(start), resp.StatusCode != http.StatusOK)
			} else if runCtx.Err() == nil {
				rec.add("시험 메시지 보내기", 0, true)
			}
			logf("  %s 지남 · 요청 %d개 · 실시간 연결 %d개", time.Since(begin).Truncate(time.Second), rec.total(), connected.Load())
		}
	}
	load.Wait()
	time.Sleep(time.Second) // 마지막 메시지가 닿을 틈
	rep := Report{Clients: o.Clients, SSEConnected: int(connected.Load()), Broadcasts: sent, Expected: expected}
	stopSSE()
	wg.Wait()

	rec.mu.Lock()
	defer rec.mu.Unlock()
	for _, n := range []string{"목록(내 할 일)", "목록(전체)", "현황", "내 정보", "시험 메시지 보내기", "SSE 연결"} {
		if len(rec.vals[n]) > 0 || rec.errs[n] > 0 {
			rep.Requests = append(rep.Requests, stat(n, rec.vals[n], rec.errs[n]))
		}
	}
	rep.Delivery = stat("실시간 전달", rec.vals["delivery"], 0)
	rep.Received = rep.Delivery.Count
	return rep, nil
}

func (r *recorder) total() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	n := 0
	for k, v := range r.vals {
		if k != "delivery" {
			n += len(v)
		}
	}
	return n
}

// Print는 결과를 표로 쓴다.
func (rep Report) Print(w io.Writer) {
	fmt.Fprintf(w, "\n결과 — 화면 %d개(실시간 연결 끝까지 유지 %d개)\n\n", rep.Clients, rep.SSEConnected)
	fmt.Fprintf(w, "%s %7s %6s %10s %10s %10s\n", pad("요청", 20), "횟수", "오류", "중간(ms)", "95%(ms)", "최대(ms)")
	for _, s := range rep.Requests {
		fmt.Fprintf(w, "%s %7d %6d %10.1f %10.1f %10.1f\n", pad(s.Name, 20), s.Count, s.Errors, s.P50, s.P95, s.Max)
	}
	d := rep.Delivery
	fmt.Fprintf(w, "\n실시간 알림: 보낸 %d번 × 연결 → 받아야 할 %d개 중 %d개 받음\n", rep.Broadcasts, rep.Expected, rep.Received)
	if d.Count > 0 {
		fmt.Fprintf(w, "  닿는 시간: 중간 %.1fms · 95%% %.1fms · 최대 %.1fms\n", d.P50, d.P95, d.Max)
	}
	fmt.Fprintln(w, "\n판단 기준: 목록·현황 95%가 500ms 안, 오류 0, 실시간 알림을 모두 받으면 OK")
}

// pad는 한글을 두 칸으로 세어 오른쪽을 공백으로 채운다(콘솔 표 맞춤).
func pad(s string, width int) string {
	w := 0
	for _, r := range s {
		if r >= 0x1100 {
			w += 2
		} else {
			w++
		}
	}
	if w >= width {
		return s
	}
	return s + strings.Repeat(" ", width-w)
}

// OK는 판단 기준을 넘었는지다.
func (rep Report) OK() bool {
	for _, s := range rep.Requests {
		if s.Errors > 0 || (s.Name != "SSE 연결" && s.P95 > 500) {
			return false
		}
	}
	return rep.Received >= rep.Expected && rep.SSEConnected == rep.Clients
}
