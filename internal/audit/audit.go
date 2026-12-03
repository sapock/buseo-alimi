// Package audit은 변경 기록(audit_log)을 남긴다: 누가, 어디서, 언제, 무엇을.
package audit

import (
	"context"
	"database/sql"
	"encoding/json"
	"log/slog"
	"time"
)

// Execer는 *sql.DB와 *sql.Tx 둘 다 받기 위한 것이다.
type Execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// Entry는 기록 한 줄이다.
type Entry struct {
	ActorID    string // 없으면 "" (설정 모드 등)
	IP         string
	Action     string // 예: member.create, member.update, members.import, login
	TargetType string // 예: member, post
	TargetID   string
	Detail     any // JSON으로 저장(전후 값 등)
}

// Write는 기록을 남긴다. 실패해도 본래 작업을 막지 않도록 호출하는 쪽이 판단한다.
func Write(ctx context.Context, db Execer, e Entry) error {
	detail := "{}"
	if e.Detail != nil {
		b, err := json.Marshal(e.Detail)
		if err != nil {
			return err
		}
		detail = string(b)
	}
	var actor any
	if e.ActorID != "" {
		actor = e.ActorID
	}
	_, err := db.ExecContext(ctx,
		`INSERT INTO audit_log (at, actor_id, ip, action, target_type, target_id, detail) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		time.Now().UnixMilli(), actor, e.IP, e.Action, e.TargetType, e.TargetID, detail)
	return err
}

// Log는 Write와 같지만 실패하면 로그만 남긴다(본래 작업은 이미 끝난 뒤에 쓸 때).
func Log(ctx context.Context, db Execer, e Entry) {
	if err := Write(ctx, db, e); err != nil {
		slog.Warn("변경 기록을 남기지 못했어요", "action", e.Action, "err", err)
	}
}
