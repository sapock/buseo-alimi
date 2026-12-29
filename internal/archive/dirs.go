// Package archive는 완료된 글의 파일 백업(post.json + 이미지), 되살리기, DB 사본을 맡는다(구현계획 5단계).
//
// 백업 폴더는 관리 화면에서 고를 수 있다. 고른 값은 DB(settings)에 두고, 비어 있으면 설정 파일(alimi.toml) 값을 쓴다.
package archive

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// settings 표의 키.
const (
	KeyArchiveDir = "archive_dir"
	KeyBackupDir  = "backup_dir"
)

// Dirs는 백업 폴더 두 개(글 백업, DB 사본)를 알려 준다.
type Dirs struct {
	DB *sql.DB
	// 설정 파일에서 온 기본값(절대 경로).
	DefaultArchive string
	DefaultBackup  string
}

// Archive는 글 백업 폴더다.
func (d *Dirs) Archive(ctx context.Context) string {
	return d.get(ctx, KeyArchiveDir, d.DefaultArchive)
}

// Backup은 DB 사본 폴더다.
func (d *Dirs) Backup(ctx context.Context) string { return d.get(ctx, KeyBackupDir, d.DefaultBackup) }

// Custom은 관리 화면에서 고른 값이다(안 골랐으면 "").
func (d *Dirs) Custom(ctx context.Context, key string) string {
	var v string
	if err := d.DB.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = ?`, key).Scan(&v); err != nil {
		return ""
	}
	return v
}

func (d *Dirs) get(ctx context.Context, key, def string) string {
	if v := d.Custom(ctx, key); v != "" {
		return v
	}
	return def
}

// Set은 폴더를 바꾼다. ""이면 기본값으로 돌린다. 쓸 수 있는 폴더인지 먼저 시험한다.
func (d *Dirs) Set(ctx context.Context, key, dir string) (string, error) {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		_, err := d.DB.ExecContext(ctx, `DELETE FROM settings WHERE key = ?`, key)
		return "", err
	}
	clean, err := CheckWritable(dir)
	if err != nil {
		return "", err
	}
	_, err = d.DB.ExecContext(ctx, `INSERT INTO settings (key, value) VALUES (?, ?)
		ON CONFLICT (key) DO UPDATE SET value = excluded.value`, key, clean)
	return clean, err
}

// ReadBackupDir는 DB를 마이그레이션하기 전에 쓴다(설정 표가 없으면 def).
func ReadBackupDir(ctx context.Context, conn *sql.DB, def string) string {
	var v string
	if err := conn.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = ?`, KeyBackupDir).Scan(&v); err != nil || v == "" {
		return def
	}
	return v
}

// ValidationError는 사용자가 고칠 수 있는 입력 오류다(400).
type ValidationError struct{ Msg string }

func (e *ValidationError) Error() string { return e.Msg }

func invalid(format string, a ...any) error { return &ValidationError{Msg: fmt.Sprintf(format, a...)} }

// CheckWritable은 dir이 절대 경로이고, 만들 수 있고, 파일을 쓸 수 있는지 시험한다.
func CheckWritable(dir string) (string, error) {
	if !filepath.IsAbs(dir) {
		return "", invalid(`전체 경로로 적어 주세요 (예: D:\알리미백업, \\서버\공유\알리미)`)
	}
	dir = filepath.Clean(dir)
	if runtime.GOOS == "windows" && len(dir) == 2 && dir[1] == ':' {
		dir += `\`
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", invalid("폴더를 만들 수 없어요: %s%s", reason(err), networkHint(dir))
	}
	f, err := os.CreateTemp(dir, ".alimi-write-test-*")
	if err != nil {
		return "", invalid("이 폴더에 파일을 쓸 수 없어요: %s%s", reason(err), networkHint(dir))
	}
	name := f.Name()
	f.Close()
	os.Remove(name)
	return dir, nil
}

func reason(err error) string {
	switch {
	case errors.Is(err, os.ErrPermission):
		return "권한이 없어요"
	case errors.Is(err, os.ErrNotExist):
		return "경로를 찾을 수 없어요"
	}
	var pe *os.PathError
	if errors.As(err, &pe) {
		return pe.Err.Error()
	}
	return err.Error()
}

// networkHint는 Windows 서비스(LocalSystem)가 네트워크 드라이브 문자를 못 보는 경우를 알려 준다.
func networkHint(dir string) string {
	if runtime.GOOS != "windows" {
		return ""
	}
	if strings.HasPrefix(dir, `\\`) {
		return ` — 공유 폴더라면 이 PC(컴퓨터 계정)에 쓰기 권한이 있어야 해요`
	}
	if len(dir) >= 2 && dir[1] == ':' {
		if c := strings.ToUpper(dir[:1]); c != "C" && c != "D" && c != "E" {
			return ` — 네트워크 드라이브(Z: 등)는 서비스가 볼 수 없어요. \\서버\공유 형태로 적어 주세요`
		}
	}
	return ""
}
