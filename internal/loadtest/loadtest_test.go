package loadtest

import (
	"bytes"
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/sapock/buseo-alimi/internal/app"
	"github.com/sapock/buseo-alimi/internal/config"
)

func TestRunAgainstServer(t *testing.T) {
	if testing.Short() {
		t.Skip("short")
	}
	cfg, _, err := config.Load(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	ready := make(chan string, 1)
	done := make(chan error, 1)
	go func() { done <- app.Run(ctx, cfg, app.Options{PortOverride: -1, Ready: ready}) }()
	defer func() { cancel(); <-done }()
	var addr string
	select {
	case addr = <-ready:
	case err := <-done:
		t.Fatal(err)
	}
	base := "http://" + addr
	// 첫 설정(localhost = 관리자)으로 부서원 한 명
	req, _ := http.NewRequest("POST", base+"/api/members", bytes.NewBufferString(`{"id":"kim","name":"김철수","isAdmin":true}`))
	req.Header.Set("X-Alimi", "1")
	req.Header.Set("Content-Type", "application/json")
	if resp, err := http.DefaultClient.Do(req); err != nil || resp.StatusCode != 201 {
		t.Fatalf("member: %v %v", resp, err)
	}

	if _, err := Run(context.Background(), Options{Server: base, ID: "없음", Clients: 2, Duration: time.Second}); err == nil {
		t.Fatal("없는 ID로 들어갔어요")
	}
	rep, err := Run(context.Background(), Options{Server: base, ID: "kim", Clients: 20, Duration: 6 * time.Second, Interval: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	rep.Print(&out)
	t.Log(out.String())
	if rep.SSEConnected != 20 || rep.Broadcasts != 1 || rep.Received != 20 || len(rep.Requests) < 4 || !rep.OK() {
		t.Fatalf("report = %+v", rep)
	}
}
