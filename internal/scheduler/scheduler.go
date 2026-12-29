// Package scheduler는 1분마다 도는 자동 작업이다(구현계획 3장).
//   - 글 자동 상태 전이(완료·보관)
//   - 휴지통 정리(N일 지난 글 영구 삭제)
//   - 어디에도 쓰이지 않는 이미지 정리
package scheduler

import (
	"context"
	"log/slog"
	"strconv"
	"time"

	"github.com/sapock/buseo-alimi/internal/audit"
	"github.com/sapock/buseo-alimi/internal/events"
	"github.com/sapock/buseo-alimi/internal/posts"
	"github.com/sapock/buseo-alimi/internal/uploads"
)

// Interval은 작업 주기다.
const Interval = time.Minute

// OrphanUploadAge는 쓰이지 않는 이미지를 지우기 전에 기다리는 시간이다.
const OrphanUploadAge = 7 * 24 * time.Hour

// Scheduler는 자동 작업 묶음이다.
type Scheduler struct {
	Posts     *posts.Store
	Uploads   *uploads.Store
	Hub       *events.Hub
	DB        audit.Execer
	TrashDays int // 0이면 30
	// OnChange는 글 상태를 자동으로 바꾼 뒤 부른다(백업을 곧 쓰게). nil이면 부르지 않는다.
	OnChange func()

	lastHourly time.Time
}

// Run은 ctx가 끝날 때까지 Interval마다 Tick을 부른다(시작하자마자 한 번).
func (s *Scheduler) Run(ctx context.Context) {
	t := time.NewTicker(Interval)
	defer t.Stop()
	for {
		s.Tick(ctx)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// Tick은 작업을 한 번 한다. 오류는 기록만 하고 다음 주기에 다시 한다.
func (s *Scheduler) Tick(ctx context.Context) {
	changes, err := s.Posts.AutoTransition(ctx)
	if err != nil {
		slog.Error("자동 상태 전이 실패", "err", err)
	}
	for _, c := range changes {
		slog.Info("글 상태 자동 변경", "post", c.ID, "title", c.Title, "to", c.To, "reason", c.Reason)
		action := "post.auto_done"
		if c.To == posts.StatusArchived {
			action = "post.auto_archive"
		}
		audit.Log(ctx, s.DB, audit.Entry{Action: action, TargetType: "post", TargetID: strconv.FormatInt(c.ID, 10),
			Detail: map[string]any{"reason": c.Reason}})
		s.Hub.Publish(events.Event{Type: "post.changed", Data: map[string]any{"id": c.ID}})
	}

	if len(changes) > 0 && s.OnChange != nil {
		s.OnChange()
	}

	// 정리 작업은 한 시간에 한 번이면 충분하다.
	if time.Since(s.lastHourly) < time.Hour {
		return
	}
	s.lastHourly = time.Now()
	days := s.TrashDays
	if days <= 0 {
		days = 30
	}
	if n, err := s.Posts.PurgeTrash(ctx, time.Duration(days)*24*time.Hour); err != nil {
		slog.Error("휴지통 정리 실패", "err", err)
	} else if n > 0 {
		slog.Info("휴지통 정리", "deleted", n)
		audit.Log(ctx, s.DB, audit.Entry{Action: "post.purge", TargetType: "post", Detail: map[string]any{"count": n, "days": days}})
	}
	if s.Uploads != nil {
		if n, err := s.Uploads.CleanOrphans(ctx, OrphanUploadAge); err != nil {
			slog.Error("이미지 정리 실패", "err", err)
		} else if n > 0 {
			slog.Info("쓰이지 않는 이미지 정리", "deleted", n)
		}
	}
}
