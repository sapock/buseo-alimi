// alimi는 부서 알리미 서버 실행 파일이다.
//
//	alimi run        콘솔에서 바로 실행(시험용). Windows 서비스도 이 명령으로 실행된다.
//	alimi install    Windows 서비스로 등록 + 방화벽 허용 + 시작 (관리자 권한)
//	alimi uninstall  서비스 등록 해제 + 방화벽 규칙 삭제 (데이터는 남김)
//	alimi start | stop | restart | status
//	alimi backup     DB 사본 만들기
//	alimi loadtest   부하 시험(읽기만)
//	alimi version
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/kardianos/service"

	"github.com/sapock/buseo-alimi/internal/app"
	"github.com/sapock/buseo-alimi/internal/archive"
	"github.com/sapock/buseo-alimi/internal/buildinfo"
	"github.com/sapock/buseo-alimi/internal/config"
	"github.com/sapock/buseo-alimi/internal/db"
	"github.com/sapock/buseo-alimi/internal/logging"
	"github.com/sapock/buseo-alimi/internal/netinfo"
	"github.com/sapock/buseo-alimi/internal/winsvc"
)

const usage = `부서 알리미 %s

사용법: alimi <명령> [옵션]

명령:
  run        콘솔에서 바로 실행 (Ctrl+C로 멈춤)
  install    서비스로 등록하고 시작 (관리자 권한 필요)
  uninstall  서비스 등록 해제 (데이터 폴더는 남겨요)
  start      서비스 시작
  stop       서비스 멈춤
  restart    서비스 다시 시작 (설정을 고친 뒤)
  status     서비스 상태
  backup     DB 사본 만들기
  excel      이 PC의 엑셀에 열린 명단을 읽어 알리미로 보내기 (DRM 파일용)
  loadtest   부하 시험: 부서원 N명이 동시에 쓰는 상황을 흉내 내 응답 시간 재기 (읽기만 함)
  version    버전 보기

공통 옵션:
  --data <폴더>  데이터 폴더 (기본: %s)

run 옵션:
  --port <번호>  설정 파일의 port 대신 쓸 포트
  --dev          개발·시험용 API 켜기 (/api/dev/*)

예:
  alimi run --dev
  alimi install
  alimi backup --out D:\백업\alimi.db
  alimi excel --server http://10.1.2.3:8070
  alimi loadtest --server http://10.1.2.3:8070 --id hong --clients 60 --duration 1m
`

func main() {
	if len(os.Args) < 2 {
		printUsage(os.Stderr)
		os.Exit(2)
	}
	cmd, args := os.Args[1], os.Args[2:]

	var err error
	switch cmd {
	case "run":
		err = cmdRun(args)
	case "install":
		err = cmdInstall(args)
	case "uninstall":
		err = cmdUninstall(args)
	case "start", "stop", "restart":
		err = cmdControl(cmd, args)
	case "status":
		err = cmdStatus(args)
	case "backup":
		err = cmdBackup(args)
	case "loadtest":
		err = cmdLoadtest(args)
	case "excel":
		err = cmdExcel(args, os.Stdin, os.Stdout)
		if err != nil {
			fmt.Fprintln(os.Stderr, "오류:", err)
		}
		// 바로가기·bat로 띄운 창이 바로 닫히지 않게 기다린다.
		fmt.Print("\n창을 닫으려면 Enter를 누르세요…")
		fmt.Scanln()
		if err != nil {
			os.Exit(1)
		}
		return
	case "version", "--version", "-v":
		fmt.Println(buildinfo.String())
	case "help", "--help", "-h":
		printUsage(os.Stdout)
	default:
		fmt.Fprintf(os.Stderr, "모르는 명령이에요: %s\n\n", cmd)
		printUsage(os.Stderr)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "오류:", err)
		os.Exit(1)
	}
}

func printUsage(w io.Writer) {
	fmt.Fprintf(w, usage, buildinfo.String(), config.DefaultDataDir())
}

func newFlags(name string) (*flag.FlagSet, *string) {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	data := fs.String("data", config.DefaultDataDir(), "데이터 폴더")
	return fs, data
}

// program은 kardianos/service가 부르는 시작·멈춤 훅이다.
type program struct {
	cfg    config.Config
	opt    app.Options
	cancel context.CancelFunc
	// finished는 app.Run이 돌아오면 닫힌다. err는 그 결과(닫힌 뒤에만 읽는다).
	finished chan struct{}
	err      error
}

func (p *program) Start(s service.Service) error {
	ctx, cancel := context.WithCancel(context.Background())
	p.cancel = cancel
	p.finished = make(chan struct{})
	result := make(chan error, 1)
	ready := make(chan string, 1)
	p.opt.Ready = ready

	go func() { result <- app.Run(ctx, p.cfg, p.opt) }()

	// 시작 오류(포트 사용 중 등)는 서비스 관리자에 바로 실패로 알린다.
	select {
	case <-ready:
		go func() {
			p.err = <-result
			close(p.finished)
			// 멈추라고 하지 않았는데 끝났으면(심각한 오류) 프로세스를 끝내서 '실패 시 재시작'이 동작하게 한다.
			if p.err != nil && ctx.Err() == nil {
				slog.Error("서버가 멈췄어요", "err", p.err)
				os.Exit(1)
			}
		}()
		return nil
	case err := <-result:
		cancel()
		if err == nil {
			err = errors.New("시작하자마자 멈췄어요")
		}
		p.err = err
		close(p.finished)
		slog.Error("시작 실패", "err", err)
		return err
	}
}

func (p *program) Stop(s service.Service) error {
	if p.cancel != nil {
		p.cancel()
	}
	return nil
}

func cmdRun(args []string) error {
	fs, data := newFlags("run")
	port := fs.Int("port", 0, "포트")
	dev := fs.Bool("dev", false, "개발용 API")
	if err := fs.Parse(args); err != nil {
		return err
	}

	cfg, created, err := config.Load(*data)
	if err != nil {
		return err
	}
	interactive := service.Interactive()
	closer, err := logging.Setup(cfg.LogsDir(), interactive, slog.LevelInfo)
	if err != nil {
		return err
	}
	defer closer.Close()
	if created {
		slog.Info("기본 설정 파일을 만들었어요", "path", filepath.Join(cfg.DataDir, config.FileName))
	}

	prog := &program{cfg: cfg, opt: app.Options{
		Dev:          *dev,
		PortOverride: *port,
		AsService:    !interactive && runtime.GOOS == "windows",
	}}
	s, err := service.New(prog, winsvc.Config(nil))
	if err != nil {
		return err
	}
	// 콘솔에서는 Ctrl+C까지, 서비스에서는 서비스 관리자가 멈출 때까지 돈다.
	if err := s.Run(); err != nil {
		return err
	}
	// Stop을 부른 뒤 서버가 정리될 때까지 기다린다.
	if prog.finished != nil {
		select {
		case <-prog.finished:
			return prog.err
		case <-time.After(app.ShutdownTimeout + 5*time.Second):
			return errors.New("제때 멈추지 못했어요")
		}
	}
	return nil
}

// serviceFor는 install·uninstall·control에서 쓸 서비스 핸들을 만든다.
func serviceFor(cfg config.Config) (service.Service, error) {
	return service.New(&program{}, winsvc.Config([]string{"run", "--data", cfg.DataDir}))
}

func requireAdmin() error {
	if !winsvc.IsAdmin() {
		return errors.New("관리자 권한이 필요해요. " + winsvc.AdminHint)
	}
	return nil
}

func cmdInstall(args []string) error {
	fs, data := newFlags("install")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if err := requireAdmin(); err != nil {
		return err
	}
	cfg, _, err := config.Load(*data)
	if err != nil {
		return err
	}
	s, err := serviceFor(cfg)
	if err != nil {
		return err
	}

	if err := s.Install(); err != nil {
		return fmt.Errorf("서비스 등록: %w (이미 등록돼 있으면 먼저 'alimi uninstall')", err)
	}
	fmt.Println("✔ 서비스를 등록했어요:", winsvc.ServiceName)

	if winsvc.FirewallSupported() {
		exe, err := winsvc.ExecutablePath()
		if err == nil {
			err = winsvc.EnsureFirewallRule(cfg.Port, exe)
		}
		if err != nil {
			fmt.Printf("⚠ 방화벽 규칙을 만들지 못했어요(%v). 다른 PC에서 접속이 안 되면 TCP %d 포트 인바운드를 허용해 주세요.\n", err, cfg.Port)
		} else {
			fmt.Printf("✔ 방화벽에서 TCP %d 포트를 허용했어요\n", cfg.Port)
		}
	} else {
		fmt.Printf("ℹ 방화벽은 직접 설정해 주세요 (TCP %d 포트 인바운드 허용)\n", cfg.Port)
	}

	if err := s.Start(); err != nil {
		return fmt.Errorf("서비스 시작: %w (로그: %s)", err, filepath.Join(cfg.LogsDir(), logging.FileName))
	}
	fmt.Println("✔ 서비스를 시작했어요")
	printSummary(cfg)
	return nil
}

func cmdUninstall(args []string) error {
	fs, data := newFlags("uninstall")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if err := requireAdmin(); err != nil {
		return err
	}
	cfg := config.Default()
	cfg.DataDir, _ = filepath.Abs(*data)
	s, err := serviceFor(cfg)
	if err != nil {
		return err
	}
	_ = s.Stop() // 멈춰 있으면 실패하지만 상관없다.
	if err := s.Uninstall(); err != nil {
		return fmt.Errorf("서비스 등록 해제: %w", err)
	}
	fmt.Println("✔ 서비스 등록을 해제했어요")
	if winsvc.FirewallSupported() {
		if err := winsvc.RemoveFirewallRule(); err == nil {
			fmt.Println("✔ 방화벽 규칙을 지웠어요")
		}
	}
	fmt.Println("ℹ 데이터 폴더는 그대로 남겨 두었어요:", cfg.DataDir)
	return nil
}

func cmdControl(action string, args []string) error {
	fs, data := newFlags(action)
	if err := fs.Parse(args); err != nil {
		return err
	}
	if err := requireAdmin(); err != nil {
		return err
	}
	cfg := config.Default()
	cfg.DataDir, _ = filepath.Abs(*data)
	s, err := serviceFor(cfg)
	if err != nil {
		return err
	}
	if err := service.Control(s, action); err != nil {
		return fmt.Errorf("서비스 %s: %w", action, err)
	}
	fmt.Printf("✔ %s 완료\n", map[string]string{"start": "시작", "stop": "멈춤", "restart": "다시 시작"}[action])
	return nil
}

func cmdStatus(args []string) error {
	fs, data := newFlags("status")
	if err := fs.Parse(args); err != nil {
		return err
	}
	cfg, _, err := config.Load(*data)
	if err != nil {
		return err
	}
	s, err := serviceFor(cfg)
	if err != nil {
		return err
	}
	st, err := s.Status()
	switch {
	case errors.Is(err, service.ErrNotInstalled):
		fmt.Println("서비스: 등록 안 됨")
	case err != nil:
		fmt.Println("서비스: 알 수 없음 —", err)
	case st == service.StatusRunning:
		fmt.Println("서비스: 실행 중")
	case st == service.StatusStopped:
		fmt.Println("서비스: 멈춤")
	default:
		fmt.Println("서비스: 알 수 없음")
	}
	printSummary(cfg)
	return nil
}

func cmdBackup(args []string) error {
	fs, data := newFlags("backup")
	out := fs.String("out", "", "백업 파일 경로 (기본: 관리 › 백업에서 고른 DB 사본 폴더에 alimi-manual-날짜시각.db)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	cfg, _, err := config.Load(*data)
	if err != nil {
		return err
	}
	if _, err := os.Stat(cfg.DBPath()); err != nil {
		return fmt.Errorf("DB 파일이 없어요: %s", cfg.DBPath())
	}
	conn, err := db.Open(cfg.DBPath())
	if err != nil {
		return err
	}
	defer conn.Close()

	dst := *out
	if dst == "" {
		dir := archive.ReadBackupDir(context.Background(), conn, cfg.BackupDir)
		dst = filepath.Join(dir, "alimi-manual-"+time.Now().Format("20060102-150405")+".db")
	}
	if err := db.Backup(context.Background(), conn, dst); err != nil {
		return fmt.Errorf("백업: %w", err)
	}
	fmt.Println("✔ 백업했어요:", dst)
	return nil
}

func printSummary(cfg config.Config) {
	fmt.Println()
	fmt.Println("데이터 폴더 :", cfg.DataDir)
	fmt.Println("설정 파일   :", filepath.Join(cfg.DataDir, config.FileName))
	fmt.Println("로그        :", filepath.Join(cfg.LogsDir(), logging.FileName))
	fmt.Println("접속 주소   :")
	fmt.Printf("  이 PC      http://localhost:%d\n", cfg.Port)
	for _, ip := range netinfo.LANAddresses() {
		fmt.Printf("  다른 PC    http://%s:%d\n", ip, cfg.Port)
	}
}
