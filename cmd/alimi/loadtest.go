package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"time"

	"github.com/sapock/buseo-alimi/internal/loadtest"
)

// cmdLoadtest는 alimi loadtest — 부서원 N명이 동시에 쓰는 상황을 흉내 내 응답 시간을 잰다(읽기만 함).
func cmdLoadtest(args []string) error {
	fs := flag.NewFlagSet("loadtest", flag.ContinueOnError)
	server := fs.String("server", "http://localhost:8070", "알리미 주소")
	id := fs.String("id", "", "들어갈 부서원 ID (명단에 있어야 해요)")
	clients := fs.Int("clients", 60, "동시에 화면을 연 사람 수")
	dur := fs.Duration("duration", time.Minute, "시험 시간 (예: 30s, 2m)")
	interval := fs.Duration("interval", 5*time.Second, "사람마다 새로 고침 간격(평균)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if strings.TrimSpace(*id) == "" {
		return fmt.Errorf("--id 로 들어갈 부서원 ID를 알려 주세요 (예: alimi loadtest --server http://10.1.2.3:8070 --id hong)")
	}
	if !strings.Contains(*server, "://") {
		*server = "http://" + *server
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	rep, err := loadtest.Run(ctx, loadtest.Options{Server: *server, ID: *id, Clients: *clients, Duration: *dur,
		Interval: *interval, Progress: os.Stdout})
	if err != nil {
		return err
	}
	rep.Print(os.Stdout)
	if rep.OK() {
		fmt.Println("\n✔ OK")
	} else {
		fmt.Println("\n✘ 기준을 넘었어요 — 이 결과를 그대로 알려 주세요")
	}
	return nil
}
