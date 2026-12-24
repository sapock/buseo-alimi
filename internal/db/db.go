// Package db는 SQLite 파일을 열고 스키마 마이그레이션과 백업을 맡는다.
//
// 드라이버는 CGO가 없는 modernc.org/sqlite라서 Linux에서 Windows용 exe를 그대로 만들 수 있다.
package db

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	_ "modernc.org/sqlite" // "sqlite" 드라이버 등록
)

//go:embed migrations/*.sql
var migrationFiles embed.FS

// Migration은 번호가 붙은 스키마 변경 하나다(파일 이름 NNNN_설명.sql).
type Migration struct {
	Version int
	Name    string
	SQL     string
}

// Open은 path의 SQLite 파일을 연다(없으면 만든다).
// WAL·외래 키·대기 시간은 연결마다 적용되도록 DSN에 넣는다.
func Open(path string) (*sql.DB, error) {
	if dir := filepath.Dir(path); dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, fmt.Errorf("DB 폴더 만들기: %w", err)
		}
	}
	q := url.Values{}
	for _, p := range []string{
		"journal_mode(WAL)",
		"synchronous(NORMAL)",
		"foreign_keys(1)",
		"busy_timeout(5000)",
	} {
		q.Add("_pragma", p)
	}
	dsn := "file:" + filepath.ToSlash(path) + "?" + q.Encode()

	conn, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("DB 열기: %w", err)
	}
	// 쓰기는 SQLite가 한 번에 하나만 받는다. 부서 규모(60명)에서는 연결 몇 개면 충분하다.
	conn.SetMaxOpenConns(4)
	if err := conn.Ping(); err != nil {
		conn.Close()
		return nil, fmt.Errorf("DB 연결 확인: %w", err)
	}
	return conn, nil
}

// Migrations는 내장된 마이그레이션을 번호 순으로 돌려준다.
func Migrations() ([]Migration, error) {
	return loadMigrations(migrationFiles, "migrations")
}

func loadMigrations(fsys fs.FS, dir string) ([]Migration, error) {
	entries, err := fs.ReadDir(fsys, dir)
	if err != nil {
		return nil, err
	}
	var list []Migration
	seen := map[int]string{}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".sql") {
			continue
		}
		num, _, ok := strings.Cut(e.Name(), "_")
		if !ok {
			return nil, fmt.Errorf("마이그레이션 파일 이름은 NNNN_설명.sql 이어야 해요: %s", e.Name())
		}
		v, err := strconv.Atoi(num)
		if err != nil || v <= 0 {
			return nil, fmt.Errorf("마이그레이션 번호가 잘못됐어요: %s", e.Name())
		}
		if prev, dup := seen[v]; dup {
			return nil, fmt.Errorf("마이그레이션 번호 %d가 겹쳐요: %s, %s", v, prev, e.Name())
		}
		seen[v] = e.Name()
		body, err := fs.ReadFile(fsys, dir+"/"+e.Name())
		if err != nil {
			return nil, err
		}
		list = append(list, Migration{Version: v, Name: e.Name(), SQL: string(body)})
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Version < list[j].Version })
	for i, m := range list {
		if m.Version != i+1 {
			return nil, fmt.Errorf("마이그레이션 번호가 1부터 빠짐없이 이어져야 해요: %s", m.Name)
		}
	}
	return list, nil
}

// SchemaVersion은 지금 DB에 적용된 마이그레이션 번호(PRAGMA user_version)다.
func SchemaVersion(ctx context.Context, conn *sql.DB) (int, error) {
	var v int
	err := conn.QueryRowContext(ctx, "PRAGMA user_version").Scan(&v)
	return v, err
}

// MigrateResult는 Migrate가 한 일을 알려 준다.
type MigrateResult struct {
	From, To   int
	BackupPath string // 적용 전에 뜬 DB 사본(새 DB였거나 할 일이 없으면 빈 문자열)
}

// Migrate는 아직 적용하지 않은 마이그레이션을 차례로 적용한다.
// 이미 데이터가 있는 DB를 바꿀 때는 먼저 backupDir에 사본을 뜬다(업데이트 안전망).
// 마이그레이션 하나는 트랜잭션 하나로 적용해, 실패하면 그 번호 전 상태로 남는다.
func Migrate(ctx context.Context, conn *sql.DB, backupDir string) (MigrateResult, error) {
	migs, err := Migrations()
	if err != nil {
		return MigrateResult{}, err
	}
	return migrate(ctx, conn, migs, backupDir)
}

func migrate(ctx context.Context, conn *sql.DB, migs []Migration, backupDir string) (MigrateResult, error) {
	cur, err := SchemaVersion(ctx, conn)
	if err != nil {
		return MigrateResult{}, fmt.Errorf("스키마 버전 읽기: %w", err)
	}
	res := MigrateResult{From: cur, To: cur}
	latest := len(migs)
	if cur > latest {
		return res, fmt.Errorf("DB 스키마(%d)가 이 프로그램(%d)보다 새로워요 — 새 버전의 alimi를 쓰세요", cur, latest)
	}
	if cur == latest {
		return res, nil
	}

	if cur > 0 && backupDir != "" {
		name := fmt.Sprintf("alimi-before-v%d-%s.db", latest, time.Now().Format("20060102-150405"))
		res.BackupPath = filepath.Join(backupDir, name)
		if err := Backup(ctx, conn, res.BackupPath); err != nil {
			return res, fmt.Errorf("마이그레이션 전 백업: %w", err)
		}
	}

	for _, m := range migs[cur:] {
		if err := applyOne(ctx, conn, m); err != nil {
			return res, fmt.Errorf("마이그레이션 %s: %w", m.Name, err)
		}
		res.To = m.Version
	}
	return res, nil
}

func applyOne(ctx context.Context, conn *sql.DB, m Migration) error {
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck // 커밋한 뒤에는 아무 일도 하지 않는다.

	if _, err := tx.ExecContext(ctx, m.SQL); err != nil {
		return err
	}
	// PRAGMA는 자리표시자를 받지 않는다. Version은 정수라 그대로 넣어도 안전하다.
	if _, err := tx.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d", m.Version)); err != nil {
		return err
	}
	return tx.Commit()
}

// Backup은 쓰는 중인 DB의 일관된 사본을 dst에 만든다(VACUUM INTO).
// 같은 이름의 파일이 있으면 오류다(덮어쓰지 않는다).
func Backup(ctx context.Context, conn *sql.DB, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	if _, err := os.Stat(dst); err == nil {
		return fmt.Errorf("백업 파일이 이미 있어요: %s", dst)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	_, err := conn.ExecContext(ctx, "VACUUM INTO ?", dst)
	return err
}
