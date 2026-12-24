package db

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"
)

func openTemp(t *testing.T) (*sql.DB, string) {
	t.Helper()
	dir := t.TempDir()
	conn, err := Open(filepath.Join(dir, "alimi.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	return conn, dir
}

func TestOpenAppliesPragmas(t *testing.T) {
	conn, _ := openTemp(t)
	ctx := context.Background()

	var mode string
	if err := conn.QueryRowContext(ctx, "PRAGMA journal_mode").Scan(&mode); err != nil || mode != "wal" {
		t.Errorf("journal_mode = %q (%v), want wal", mode, err)
	}
	var fk int
	if err := conn.QueryRowContext(ctx, "PRAGMA foreign_keys").Scan(&fk); err != nil || fk != 1 {
		t.Errorf("foreign_keys = %d (%v), want 1", fk, err)
	}
}

func TestMigrateFreshDB(t *testing.T) {
	conn, dir := openTemp(t)
	ctx := context.Background()

	res, err := Migrate(ctx, conn, filepath.Join(dir, "backups"))
	if err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	migs, _ := Migrations()
	if res.From != 0 || res.To != len(migs) {
		t.Errorf("버전 %d → %d, want 0 → %d", res.From, res.To, len(migs))
	}
	if res.BackupPath != "" {
		t.Errorf("새 DB에는 백업을 뜨지 않아야 한다: %q", res.BackupPath)
	}

	for _, table := range []string{"members", "posts", "post_targets", "post_editors", "post_links", "uploads",
		"post_uploads", "responses", "audit_log", "id_logins", "notifications", "mm_sources", "settings"} {
		var name string
		err := conn.QueryRowContext(ctx, "SELECT name FROM sqlite_master WHERE type='table' AND name=?", table).Scan(&name)
		if err != nil {
			t.Errorf("테이블 %s가 없다: %v", table, err)
		}
	}

	// 다시 실행하면 아무 일도 하지 않는다.
	res2, err := Migrate(ctx, conn, filepath.Join(dir, "backups"))
	if err != nil || res2.From != res2.To {
		t.Fatalf("두 번째 Migrate: %+v %v", res2, err)
	}
}

func TestSchemaConstraints(t *testing.T) {
	conn, dir := openTemp(t)
	ctx := context.Background()
	if _, err := Migrate(ctx, conn, dir); err != nil {
		t.Fatal(err)
	}

	mustExec := func(q string, args ...any) {
		t.Helper()
		if _, err := conn.ExecContext(ctx, q, args...); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	mustExec(`INSERT INTO members (id, name, ip, created_at, updated_at) VALUES ('hong', '홍길동', '10.0.0.1', 1, 1)`)

	// 같은 IP는 두 사람에게 줄 수 없다.
	if _, err := conn.ExecContext(ctx, `INSERT INTO members (id, name, ip, created_at, updated_at) VALUES ('kim', '김철수', '10.0.0.1', 1, 1)`); err == nil {
		t.Error("IP 중복을 막아야 한다")
	}
	// IP가 없는 사람은 여럿이어도 된다.
	mustExec(`INSERT INTO members (id, name, created_at, updated_at) VALUES ('a', 'A', 1, 1)`)
	mustExec(`INSERT INTO members (id, name, created_at, updated_at) VALUES ('b', 'B', 1, 1)`)

	// 카테고리 값 검사.
	if _, err := conn.ExecContext(ctx, `INSERT INTO posts (category, title, body_format, target_type, created_at, updated_at)
		VALUES ('memo', 't', 'md', 'all', 1, 1)`); err == nil {
		t.Error("모르는 카테고리를 막아야 한다")
	}
	// 외래 키 검사(없는 글쓴이).
	if _, err := conn.ExecContext(ctx, `INSERT INTO posts (category, title, body_format, target_type, author_id, created_at, updated_at)
		VALUES ('todo', 't', 'md', 'all', 'nobody', 1, 1)`); err == nil {
		t.Error("없는 글쓴이를 막아야 한다")
	}

	// 글을 지우면 대상자·응답도 함께 지워진다.
	mustExec(`INSERT INTO posts (id, category, title, body_format, target_type, author_id, created_at, updated_at)
		VALUES (1, 'todo', '조사', 'md', 'selected', 'hong', 1, 1)`)
	mustExec(`INSERT INTO post_targets (post_id, member_id) VALUES (1, 'a')`)
	mustExec(`INSERT INTO responses (post_id, member_id, responded_at) VALUES (1, 'a', 2)`)
	mustExec(`DELETE FROM posts WHERE id = 1`)
	var n int
	conn.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM post_targets) + (SELECT COUNT(*) FROM responses)`).Scan(&n)
	if n != 0 {
		t.Errorf("글을 지운 뒤 남은 대상자·응답 %d건", n)
	}
}

func TestMigrateBacksUpExistingDB(t *testing.T) {
	conn, dir := openTemp(t)
	ctx := context.Background()
	backups := filepath.Join(dir, "backups")

	v1 := []Migration{{Version: 1, Name: "0001_a.sql", SQL: "CREATE TABLE a (x INTEGER); INSERT INTO a VALUES (42);"}}
	if _, err := migrate(ctx, conn, v1, backups); err != nil {
		t.Fatal(err)
	}

	v2 := append(v1, Migration{Version: 2, Name: "0002_b.sql", SQL: "CREATE TABLE b (y TEXT);"})
	res, err := migrate(ctx, conn, v2, backups)
	if err != nil {
		t.Fatal(err)
	}
	if res.From != 1 || res.To != 2 || res.BackupPath == "" {
		t.Fatalf("결과 %+v", res)
	}

	// 사본에는 바꾸기 전 상태(테이블 a만, 값 42)가 들어 있어야 한다.
	bk, err := Open(res.BackupPath)
	if err != nil {
		t.Fatal(err)
	}
	defer bk.Close()
	var x int
	if err := bk.QueryRowContext(ctx, "SELECT x FROM a").Scan(&x); err != nil || x != 42 {
		t.Errorf("백업의 값 = %d (%v)", x, err)
	}
	if v, _ := SchemaVersion(ctx, bk); v != 1 {
		t.Errorf("백업의 스키마 버전 = %d, want 1", v)
	}
}

func TestMigrateFailureLeavesPreviousVersion(t *testing.T) {
	conn, dir := openTemp(t)
	ctx := context.Background()

	migs := []Migration{
		{Version: 1, Name: "0001_ok.sql", SQL: "CREATE TABLE ok (x INTEGER);"},
		{Version: 2, Name: "0002_bad.sql", SQL: "CREATE TABLE half (y INTEGER); THIS IS NOT SQL;"},
	}
	if _, err := migrate(ctx, conn, migs, dir); err == nil {
		t.Fatal("잘못된 SQL에서 오류가 나야 한다")
	}
	if v, _ := SchemaVersion(ctx, conn); v != 1 {
		t.Errorf("실패한 뒤 스키마 버전 = %d, want 1", v)
	}
	var n int
	conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM sqlite_master WHERE name = 'half'").Scan(&n)
	if n != 0 {
		t.Error("실패한 마이그레이션의 일부가 남으면 안 된다")
	}
}

func TestMigrateRejectsNewerDB(t *testing.T) {
	conn, dir := openTemp(t)
	ctx := context.Background()
	if _, err := conn.ExecContext(ctx, "PRAGMA user_version = 999"); err != nil {
		t.Fatal(err)
	}
	if _, err := Migrate(ctx, conn, dir); err == nil {
		t.Fatal("더 새로운 DB는 거절해야 한다")
	}
}

func TestLoadMigrationsValidation(t *testing.T) {
	cases := map[string]fstest.MapFS{
		"번호 빠짐": {"m/0001_a.sql": {Data: []byte("")}, "m/0003_c.sql": {Data: []byte("")}},
		"번호 겹침": {"m/0001_a.sql": {Data: []byte("")}, "m/1_b.sql": {Data: []byte("")}},
		"이름 형식": {"m/init.sql": {Data: []byte("")}},
		"번호 아님": {"m/abc_x.sql": {Data: []byte("")}},
	}
	for name, fsys := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := loadMigrations(fsys, "m"); err == nil {
				t.Fatal("오류가 나야 한다")
			}
		})
	}
}

func TestBackupRefusesOverwrite(t *testing.T) {
	conn, dir := openTemp(t)
	ctx := context.Background()
	dst := filepath.Join(dir, "copy.db")
	if err := Backup(ctx, conn, dst); err != nil {
		t.Fatalf("Backup: %v", err)
	}
	if _, err := os.Stat(dst); err != nil {
		t.Fatal(err)
	}
	if err := Backup(ctx, conn, dst); err == nil {
		t.Fatal("이미 있는 파일은 덮어쓰지 않아야 한다")
	}
}
