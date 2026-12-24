package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadCreatesDefaultFile(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data")

	cfg, created, err := Load(dir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !created {
		t.Fatal("처음 읽을 때 설정 파일을 만들어야 한다")
	}
	if _, err := os.Stat(filepath.Join(dir, FileName)); err != nil {
		t.Fatalf("설정 파일이 없다: %v", err)
	}

	// 파일에서 읽은 값이 Default()와 같아야 한다(두 곳의 기본값이 어긋나지 않게).
	want := Default()
	if cfg.Port != want.Port || cfg.BackupKeep != want.BackupKeep || cfg.PreventSleep != want.PreventSleep {
		t.Errorf("기본값이 다르다: got %+v", cfg)
	}
	if cfg.Auto != want.Auto {
		t.Errorf("auto 기본값이 다르다: got %+v want %+v", cfg.Auto, want.Auto)
	}
	if cfg.MergeMaster.Enabled || cfg.MergeMaster.IntervalMinutes != 5 || len(cfg.MergeMaster.Sources) != 1 {
		t.Errorf("mergemaster 기본값이 다르다: %+v", cfg.MergeMaster)
	}

	abs, _ := filepath.Abs(dir)
	if cfg.DataDir != abs {
		t.Errorf("DataDir = %q, want %q", cfg.DataDir, abs)
	}
	if cfg.ArchiveDir != filepath.Join(abs, "archive") || cfg.BackupDir != filepath.Join(abs, "backups") {
		t.Errorf("기본 폴더가 다르다: archive=%q backup=%q", cfg.ArchiveDir, cfg.BackupDir)
	}

	// 두 번째로 읽을 때는 새로 만들지 않는다.
	if _, created, err := Load(dir); err != nil || created {
		t.Fatalf("두 번째 Load: created=%v err=%v", created, err)
	}
}

func TestLoadReadsValues(t *testing.T) {
	dir := t.TempDir()
	content := `port = 9000
admins = ["hong"]
archive_dir = "D:\\alimi-archive"
backup_dir = "bk"
[auto]
todo_done_after_due_days = 3
`
	if err := os.WriteFile(filepath.Join(dir, FileName), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, created, err := Load(dir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if created {
		t.Error("이미 있는 파일을 덮어쓰면 안 된다")
	}
	if cfg.Port != 9000 || len(cfg.Admins) != 1 || cfg.Admins[0] != "hong" {
		t.Errorf("값을 잘못 읽었다: %+v", cfg)
	}
	if cfg.Auto.TodoDoneAfterDueDays != 3 || cfg.Auto.ArchiveAfterDoneDays != 30 {
		t.Errorf("auto: 적은 값은 바뀌고 나머지는 기본값이어야 한다: %+v", cfg.Auto)
	}
	if cfg.BackupDir != filepath.Join(cfg.DataDir, "bk") {
		t.Errorf("상대 경로는 데이터 폴더 기준이어야 한다: %q", cfg.BackupDir)
	}
}

func TestLoadRejectsBadValues(t *testing.T) {
	cases := map[string]string{
		"포트 범위":   "port = 70000\n",
		"모르는 항목":  "prot = 8070\n",
		"음수 일수":   "[auto]\ntrash_purge_days = -1\n",
		"백업 개수 0": "backup_keep = 0\n",
		"문법 오류":   "port = \n",
	}
	for name, content := range cases {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, FileName), []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
			if _, _, err := Load(dir); err == nil {
				t.Fatal("오류가 나야 한다")
			}
		})
	}
}

func TestDefaultFileMentionsEveryKey(t *testing.T) {
	// 새 항목을 Config에 더하면 기본 파일에도 설명과 함께 넣었는지 확인한다.
	for _, key := range []string{"port", "admins", "public_host", "archive_dir", "backup_dir", "backup_keep",
		"prevent_sleep", "todo_done_after_due_days", "notice_done_without_due_days", "archive_after_done_days",
		"trash_purge_days", "enabled", "sources", "interval_minutes", "scan_member_pcs"} {
		if !strings.Contains(DefaultFile, key+" =") {
			t.Errorf("DefaultFile에 %q 항목이 없다", key)
		}
	}
}
