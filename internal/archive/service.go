package archive

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"sync"
	"time"

	"github.com/sapock/buseo-alimi/internal/db"
)

// DailyHour는 매일 DB 사본을 뜨는 시각(KST)이다. 그 시각에 PC가 꺼져 있었으면 켜진 뒤 바로 뜬다.
const DailyHour = 3

var dailyRe = regexp.MustCompile(`^alimi-(\d{8})\.db$`)

// DBFile은 DB 사본 파일 하나다.
type DBFile struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
	At   int64  `json:"at"`
}

// Status는 관리 화면에 보여 줄 백업 상태다.
type Status struct {
	LastRunAt   int64  `json:"lastRunAt"`
	LastError   string `json:"lastError"`
	LastErrorAt int64  `json:"lastErrorAt"`
	LastDaily   string `json:"lastDaily"`
}

// Service는 1분마다 밀린 글 백업을 쓰고, 매일 DB 사본을 뜬다.
type Service struct {
	DB     *sql.DB
	Dirs   *Dirs
	Writer *Writer
	Keep   int // DB 사본을 남길 개수(0이면 14)
	Now    func() time.Time

	kickOnce sync.Once
	kick     chan struct{}
	mu       sync.Mutex
	st       Status
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// Kick은 다음 주기를 기다리지 않고 곧 백업하게 한다(완료 처리 직후 등).
func (s *Service) Kick() {
	select {
	case s.kickCh() <- struct{}{}:
	default:
	}
}

func (s *Service) kickCh() chan struct{} {
	s.kickOnce.Do(func() { s.kick = make(chan struct{}, 1) })
	return s.kick
}

// Status는 마지막 실행 결과다.
func (s *Service) Status() Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.st
}

// Run은 ctx가 끝날 때까지 돈다.
func (s *Service) Run(ctx context.Context) {
	kick := s.kickCh()
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for {
		s.Tick(ctx)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		case <-kick:
			// 여러 번 눌려도 잠깐 모아서 한 번에
			select {
			case <-ctx.Done():
				return
			case <-time.After(2 * time.Second):
			}
		}
	}
}

// Tick은 한 번 일한다.
func (s *Service) Tick(ctx context.Context) {
	if ctx.Err() != nil {
		return
	}
	n, err := s.WritePending(ctx)
	if n > 0 {
		slog.Info("완료된 글 백업", "count", n, "dir", s.Dirs.Archive(ctx))
	}
	if ctx.Err() != nil {
		return
	}
	s.record(err)
	if err := s.daily(ctx); err != nil && ctx.Err() == nil {
		slog.Error("매일 DB 사본 실패", "err", err)
		s.record(fmt.Errorf("DB 사본: %w", err))
	}
}

func (s *Service) record(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now().UnixMilli()
	s.st.LastRunAt = now
	if err == nil {
		if s.st.LastError != "" {
			slog.Info("백업이 다시 잘 돼요")
		}
		s.st.LastError = ""
		return
	}
	if s.st.LastError != err.Error() {
		slog.Error("백업 실패", "err", err) // 같은 오류는 한 번만 남긴다(1분마다 다시 시도)
	}
	s.st.LastError, s.st.LastErrorAt = err.Error(), now
}

// WritePending은 밀린 글 백업을 쓴다. 하나라도 실패하면 첫 오류를 돌려준다.
func (s *Service) WritePending(ctx context.Context) (int, error) {
	ids, err := Pending(ctx, s.DB, 50)
	if err != nil {
		return 0, err
	}
	n := 0
	var first error
	for _, id := range ids {
		if _, err := s.Writer.Write(ctx, id); err != nil {
			if first == nil {
				first = fmt.Errorf("%d번 글: %w", id, err)
			}
			continue
		}
		n++
	}
	return n, first
}

// daily는 오늘(KST) 사본이 없고 DailyHour가 지났으면 사본을 뜨고 오래된 것을 지운다.
func (s *Service) daily(ctx context.Context) error {
	now := s.now().In(seoul)
	if now.Hour() < DailyHour {
		return nil
	}
	day := now.Format("20060102")
	s.mu.Lock()
	done := s.st.LastDaily == day
	s.mu.Unlock()
	if done {
		return nil
	}
	dir := s.Dirs.Backup(ctx)
	dst := filepath.Join(dir, "alimi-"+day+".db")
	if _, err := os.Stat(dst); err != nil {
		if err := db.Backup(ctx, s.DB, dst); err != nil {
			return err
		}
		slog.Info("매일 DB 사본", "file", dst)
	}
	s.mu.Lock()
	s.st.LastDaily = day
	s.mu.Unlock()
	return Prune(dir, s.Keep)
}

// BackupNow는 지금 바로 DB 사본을 뜬다(관리 화면 단추, alimi backup).
func BackupNow(ctx context.Context, conn *sql.DB, dir string) (string, error) {
	dst := filepath.Join(dir, "alimi-manual-"+time.Now().In(seoul).Format("20060102-150405")+".db")
	return dst, db.Backup(ctx, conn, dst)
}

// Prune은 매일 사본(alimi-YYYYMMDD.db)을 최근 keep개만 남긴다. 손으로 뜬 사본·업데이트 전 사본은 그대로 둔다.
func Prune(dir string, keep int) error {
	if keep <= 0 {
		keep = 14
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	var daily []string
	for _, e := range entries {
		if !e.IsDir() && dailyRe.MatchString(e.Name()) {
			daily = append(daily, e.Name())
		}
	}
	sort.Strings(daily)
	for len(daily) > keep {
		if err := os.Remove(filepath.Join(dir, daily[0])); err != nil {
			return err
		}
		daily = daily[1:]
	}
	return nil
}

// ListDB는 백업 폴더의 DB 사본을 최신순으로 돌려준다.
func ListDB(dir string) []DBFile {
	entries, err := os.ReadDir(dir)
	out := []DBFile{}
	if err != nil {
		return out
	}
	for _, e := range entries {
		if e.IsDir() || filepath.Ext(e.Name()) != ".db" {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		out = append(out, DBFile{Name: e.Name(), Size: info.Size(), At: info.ModTime().UnixMilli()})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].At > out[j].At })
	return out
}
