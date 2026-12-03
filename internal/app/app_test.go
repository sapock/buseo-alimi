package app

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/sapock/buseo-alimi/internal/config"
)

func loadTempConfig(t *testing.T) config.Config {
	t.Helper()
	cfg, _, err := config.Load(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	cfg.PreventSleep = false
	return cfg
}

func startApp(t *testing.T, cfg config.Config, opt Options) (base string, cancel context.CancelFunc, done <-chan error) {
	t.Helper()
	ready := make(chan string, 1)
	opt.Ready = ready
	if opt.PortOverride == 0 {
		opt.PortOverride = -1
	}
	ctx, cancel := context.WithCancel(context.Background())
	errc := make(chan error, 1)
	go func() { errc <- Run(ctx, cfg, opt) }()

	select {
	case addr := <-ready:
		_, port, _ := net.SplitHostPort(addr)
		return "http://127.0.0.1:" + port, cancel, errc
	case err := <-errc:
		cancel()
		t.Fatalf("시작 실패: %v", err)
	case <-time.After(10 * time.Second):
		cancel()
		t.Fatal("시작하지 못했다")
	}
	return "", cancel, errc
}

func TestRunServesAndStopsWithOpenSSE(t *testing.T) {
	cfg := loadTempConfig(t)
	base, cancel, done := startApp(t, cfg, Options{})

	resp, err := http.Get(base + "/api/health")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || !strings.Contains(string(b), `"status":"ok"`) {
		t.Fatalf("health = %d %s", resp.StatusCode, b)
	}

	// SSE 연결을 열어 둔 채로 멈춰도 바로 끝나야 한다.
	sse, err := http.Get(base + "/api/events")
	if err != nil {
		t.Fatal(err)
	}
	defer sse.Body.Close()
	buf := make([]byte, 256)
	if _, err := sse.Body.Read(buf); err != nil {
		t.Fatalf("SSE 첫 이벤트: %v", err)
	}

	start := time.Now()
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Run 오류: %v", err)
		}
	case <-time.After(ShutdownTimeout + 2*time.Second):
		t.Fatal("멈추지 않았다")
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Errorf("SSE가 열려 있어 멈추는 데 %v 걸렸다", d)
	}
}

func TestRunMigratesDB(t *testing.T) {
	cfg := loadTempConfig(t)
	_, cancel, done := startApp(t, cfg, Options{})
	cancel()
	<-done

	// 다시 켜도 같은 DB로 문제없이 시작한다.
	_, cancel2, done2 := startApp(t, cfg, Options{})
	cancel2()
	if err := <-done2; err != nil {
		t.Fatal(err)
	}
}

func TestRunReportsPortInUse(t *testing.T) {
	ln, err := net.Listen("tcp", ":0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	port := ln.Addr().(*net.TCPAddr).Port

	cfg := loadTempConfig(t)
	err = Run(context.Background(), cfg, Options{PortOverride: port})
	if err == nil || !strings.Contains(err.Error(), fmt.Sprintf("%d 포트를 이미", port)) {
		t.Fatalf("포트가 쓰이는 중일 때 오류 = %v", err)
	}
}
