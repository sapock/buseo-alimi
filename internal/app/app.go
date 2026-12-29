// Package app은 설정·DB·HTTP 서버를 묶어 서버 하나를 띄우고 멈춘다.
// 콘솔 실행(alimi run)과 Windows 서비스가 같은 Run을 쓴다.
package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"github.com/sapock/buseo-alimi/internal/archive"
	"github.com/sapock/buseo-alimi/internal/auth"
	"github.com/sapock/buseo-alimi/internal/buildinfo"
	"github.com/sapock/buseo-alimi/internal/config"
	"github.com/sapock/buseo-alimi/internal/db"
	"github.com/sapock/buseo-alimi/internal/events"
	"github.com/sapock/buseo-alimi/internal/httpapi"
	"github.com/sapock/buseo-alimi/internal/members"
	"github.com/sapock/buseo-alimi/internal/netinfo"
	"github.com/sapock/buseo-alimi/internal/posts"
	"github.com/sapock/buseo-alimi/internal/scheduler"
	"github.com/sapock/buseo-alimi/internal/uploads"
	"github.com/sapock/buseo-alimi/internal/webui"
	"github.com/sapock/buseo-alimi/internal/winsvc"
)

// Options는 설정 파일 밖에서 정하는 실행 옵션이다.
type Options struct {
	Dev bool
	// PortOverride가 0이 아니면 설정 파일의 port 대신 쓴다(-1이면 빈 포트를 아무거나 — 테스트용).
	PortOverride int
	// AsService는 Windows 서비스로 도는 중인지(방화벽 규칙을 지금 포트로 맞춘다).
	AsService bool
	// Ready는 접속을 받기 시작하면 실제 주소(예: 0.0.0.0:8070)를 한 번 받는다. nil이면 보내지 않는다.
	Ready chan<- string
}

// ShutdownTimeout은 멈출 때 진행 중인 요청을 기다리는 최대 시간이다.
const ShutdownTimeout = 5 * time.Second

// Run은 ctx가 끝날 때까지 서버를 돌린다. 시작에 실패하면 바로 오류를 돌려준다.
func Run(ctx context.Context, cfg config.Config, opt Options) error {
	started := time.Now()
	slog.Info("부서 알리미 시작", "version", buildinfo.String(), "data", cfg.DataDir, "dev", opt.Dev)

	conn, err := db.Open(cfg.DBPath())
	if err != nil {
		return err
	}
	defer conn.Close()

	// 관리 화면에서 고른 DB 사본 폴더가 있으면 업데이트 전 사본도 거기에 둔다.
	mres, err := db.Migrate(ctx, conn, archive.ReadBackupDir(ctx, conn, cfg.BackupDir))
	if err != nil {
		return err
	}
	if mres.From != mres.To {
		slog.Info("DB 스키마를 올렸어요", "from", mres.From, "to", mres.To, "backup", mres.BackupPath)
	}

	store := members.NewStore(conn)
	authSvc, err := auth.New(ctx, conn, store, cfg.Admins, opt.Dev)
	if err != nil {
		return err
	}

	port := cfg.Port
	switch {
	case opt.PortOverride > 0:
		port = opt.PortOverride
	case opt.PortOverride < 0:
		port = 0
	}

	if opt.AsService {
		if exe, err := winsvc.ExecutablePath(); err == nil {
			if err := winsvc.EnsureFirewallRule(port, exe); err != nil {
				slog.Warn("방화벽 규칙을 맞추지 못했어요 — 다른 PC에서 접속이 막힐 수 있어요", "port", port, "err", err)
			}
		}
	}

	ln, err := net.Listen("tcp", fmt.Sprintf(":%d", port))
	if err != nil {
		if errors.Is(err, syscall.EADDRINUSE) || isAddrInUse(err) {
			return fmt.Errorf("%d 포트를 이미 다른 프로그램이 쓰고 있어요. 그 프로그램을 끄거나 %s의 port를 바꿔 주세요: %w",
				port, config.FileName, err)
		}
		return fmt.Errorf("%d 포트 열기: %w", port, err)
	}

	if cfg.PreventSleep {
		release := winsvc.PreventSleep()
		defer release()
	}

	hub := events.NewHub()
	if !webui.Available() {
		slog.Warn("웹 화면이 실행 파일에 들어 있지 않아요(개발 빌드). scripts/build.sh로 함께 빌드하세요")
	}
	postStore := &posts.Store{DB: conn, Rules: posts.Rules{
		TodoDoneAfterDueDays:     cfg.Auto.TodoDoneAfterDueDays,
		NoticeDoneWithoutDueDays: cfg.Auto.NoticeDoneWithoutDueDays,
		ArchiveAfterDoneDays:     cfg.Auto.ArchiveAfterDoneDays,
	}}
	uploadStore := &uploads.Store{Dir: filepath.Join(cfg.DataDir, "uploads"), DB: conn}
	dirs := &archive.Dirs{DB: conn, DefaultArchive: cfg.ArchiveDir, DefaultBackup: cfg.BackupDir}
	backupSvc := &archive.Service{DB: conn, Dirs: dirs, Keep: cfg.BackupKeep,
		Writer: &archive.Writer{DB: conn, Posts: postStore, Dirs: dirs, UploadsDir: uploadStore.Dir}}
	slog.Info("백업 폴더", "글", dirs.Archive(ctx), "DB", dirs.Backup(ctx))
	handler := httpapi.New(httpapi.Deps{
		DB: conn, Hub: hub, Web: webui.FS(), Version: buildinfo.Version, Started: started, Dev: opt.Dev,
		Auth: authSvc, Members: store,
		Posts:    postStore,
		Uploads:  uploadStore,
		Backup:   backupSvc,
		Restorer: &archive.Restorer{DB: conn, Uploads: uploadStore},
	})

	// 자동 작업은 멈출 때 끝날 때까지 기다린 뒤 DB를 닫는다(defer는 거꾸로 돈다).
	schedCtx, stopSched := context.WithCancel(ctx)
	var bg sync.WaitGroup
	defer bg.Wait()
	defer stopSched()
	bg.Go(func() { backupSvc.Run(schedCtx) })
	bg.Go(func() {
		(&scheduler.Scheduler{OnChange: backupSvc.Kick, Posts: postStore, Uploads: uploadStore, Hub: hub, DB: conn,
			TrashDays: cfg.Auto.TrashPurgeDays}).Run(schedCtx)
	})

	// SSE 같은 긴 요청은 baseCtx가 끝나면 함께 끝난다. Shutdown만으로는 끝나지 않기 때문이다.
	baseCtx, cancelBase := context.WithCancel(context.Background())
	defer cancelBase()
	srv := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
		BaseContext:       func(net.Listener) context.Context { return baseCtx },
	}

	serveErr := make(chan error, 1)
	go func() { serveErr <- srv.Serve(ln) }()

	addr := ln.Addr().String()
	logAddresses(ln.Addr())
	if opt.Ready != nil {
		opt.Ready <- addr
	}

	select {
	case <-ctx.Done():
	case err := <-serveErr:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			return fmt.Errorf("HTTP 서버: %w", err)
		}
		return nil
	}

	slog.Info("멈추는 중")
	cancelBase()
	shCtx, cancel := context.WithTimeout(context.Background(), ShutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(shCtx); err != nil {
		slog.Warn("요청을 모두 기다리지 못하고 멈췄어요", "err", err)
		srv.Close()
	}
	slog.Info("멈췄어요")
	return nil
}

func logAddresses(a net.Addr) {
	tcp, ok := a.(*net.TCPAddr)
	if !ok {
		return
	}
	slog.Info("접속 주소(이 PC)", "url", fmt.Sprintf("http://localhost:%d", tcp.Port))
	for _, ip := range netinfo.LANAddresses() {
		slog.Info("접속 주소(다른 PC)", "url", fmt.Sprintf("http://%s:%d", ip, tcp.Port))
	}
}

// isAddrInUse는 Windows의 WSAEADDRINUSE(10048)도 잡는다.
func isAddrInUse(err error) bool {
	var errno syscall.Errno
	if errors.As(err, &errno) {
		return errno == syscall.EADDRINUSE || errno == 10048
	}
	return false
}
