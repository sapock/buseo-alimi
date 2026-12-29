// Package config는 데이터 폴더의 alimi.toml을 읽고, 없으면 기본값으로 만든다.
package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"

	"github.com/BurntSushi/toml"
)

// FileName은 데이터 폴더 안의 설정 파일 이름이다.
const FileName = "alimi.toml"

// Config는 alimi.toml의 내용이다. 경로 항목은 Load가 절대 경로로 채운다.
type Config struct {
	Port         int      `toml:"port"`
	Admins       []string `toml:"admins"`
	PublicHost   string   `toml:"public_host"`
	ArchiveDir   string   `toml:"archive_dir"`
	BackupDir    string   `toml:"backup_dir"`
	BackupKeep   int      `toml:"backup_keep"`
	PreventSleep bool     `toml:"prevent_sleep"`

	Auto        AutoConfig        `toml:"auto"`
	MergeMaster MergeMasterConfig `toml:"mergemaster"`

	// DataDir는 설정 파일이 있는 데이터 폴더(파일에는 쓰지 않는다).
	DataDir string `toml:"-"`
}

// AutoConfig는 글 상태를 자동으로 바꾸는 기준(일)이다.
type AutoConfig struct {
	TodoDoneAfterDueDays     int `toml:"todo_done_after_due_days"`
	NoticeDoneWithoutDueDays int `toml:"notice_done_without_due_days"`
	ArchiveAfterDoneDays     int `toml:"archive_after_done_days"`
	TrashPurgeDays           int `toml:"trash_purge_days"`
}

// MergeMasterConfig는 merge-master 업무 수집기 설정이다(7단계).
type MergeMasterConfig struct {
	Enabled         bool     `toml:"enabled"`
	Sources         []string `toml:"sources"`
	IntervalMinutes int      `toml:"interval_minutes"`
	ScanMemberPCs   bool     `toml:"scan_member_pcs"`
}

// DefaultFile은 처음 실행할 때 쓰는 설정 파일 내용이다(설명 주석 포함).
const DefaultFile = `# 부서 알리미 설정 파일
# 고친 뒤에는 서비스를 다시 시작해야 적용돼요. (alimi.exe restart)

# 접속 포트 — 부서원은 http://<이 PC IP>:<port> 로 접속해요.
port = 8070

# 관리자 ID 목록 (부서원 명단의 id). 예: admins = ["hong", "kim"]
admins = []

# 글·안내에 넣을 이 PC의 주소. 비우면 자동으로 찾은 LAN 주소를 써요. 예: "10.1.2.3"
public_host = ""

# 완료된 글 백업(post.json) 폴더. 비우면 데이터 폴더 아래 archive 폴더.
# 관리 › 백업 화면에서 폴더를 고르면 그 값이 이보다 먼저 쓰여요(아래 backup_dir도 같아요).
# 주의: 서비스 계정(LocalSystem)은 네트워크 드라이브에 쓸 수 없어요.
archive_dir = ""

# DB 백업 폴더와 남길 개수. 비우면 데이터 폴더 아래 backups 폴더.
backup_dir = ""
backup_keep = 14

# 서비스가 도는 동안 PC가 절전에 들어가지 않게 해요(Windows).
prevent_sleep = true

[auto]
# Todo: 마감 뒤 이 일수가 지나면 '완료'
todo_done_after_due_days = 7
# 공지: 마감이 없으면 등록 뒤 이 일수가 지나면 '완료'
notice_done_without_due_days = 30
# '완료' 뒤 이 일수가 지나면 '보관'
archive_after_done_days = 30
# 휴지통에서 이 일수가 지나면 영구 삭제
trash_purge_days = 30

[mergemaster]
# merge-master 업무 자동 등록 (7단계에서 켜요)
enabled = false
sources = ["http://127.0.0.1:8090"]
interval_minutes = 5
# 부서원 PC(:8080)도 훑을지 — 사내 보안 정책을 확인한 뒤에 켜요
scan_member_pcs = false
`

// Default는 DefaultFile과 같은 값을 돌려준다(경로는 비어 있음).
func Default() Config {
	return Config{
		Port:         8070,
		Admins:       []string{},
		BackupKeep:   14,
		PreventSleep: true,
		Auto: AutoConfig{
			TodoDoneAfterDueDays:     7,
			NoticeDoneWithoutDueDays: 30,
			ArchiveAfterDoneDays:     30,
			TrashPurgeDays:           30,
		},
		MergeMaster: MergeMasterConfig{
			Sources:         []string{"http://127.0.0.1:8090"},
			IntervalMinutes: 5,
		},
	}
}

// DefaultDataDir는 운영체제별 기본 데이터 폴더다.
// Windows: %ProgramData%\BuseoAlimi, 그 밖: 실행 위치의 ./data (개발용).
func DefaultDataDir() string {
	if runtime.GOOS == "windows" {
		if pd := os.Getenv("ProgramData"); pd != "" {
			return filepath.Join(pd, "BuseoAlimi")
		}
		return `C:\ProgramData\BuseoAlimi`
	}
	return "data"
}

// Load는 dataDir/alimi.toml을 읽는다. 폴더나 파일이 없으면 만든다.
// created는 이번에 설정 파일을 새로 만들었는지 알려 준다.
func Load(dataDir string) (cfg Config, created bool, err error) {
	abs, err := filepath.Abs(dataDir)
	if err != nil {
		return cfg, false, fmt.Errorf("데이터 폴더 경로: %w", err)
	}
	if err := os.MkdirAll(abs, 0o755); err != nil {
		return cfg, false, fmt.Errorf("데이터 폴더 만들기: %w", err)
	}

	path := filepath.Join(abs, FileName)
	if _, statErr := os.Stat(path); errors.Is(statErr, fs.ErrNotExist) {
		if err := writeAtomic(path, []byte(DefaultFile)); err != nil {
			return cfg, false, fmt.Errorf("기본 설정 파일 쓰기: %w", err)
		}
		created = true
	}

	cfg = Default()
	md, err := toml.DecodeFile(path, &cfg)
	if err != nil {
		return cfg, created, fmt.Errorf("%s 읽기: %w", path, err)
	}
	if undecoded := md.Undecoded(); len(undecoded) > 0 {
		return cfg, created, fmt.Errorf("%s: 알 수 없는 항목 %v", path, undecoded)
	}

	cfg.DataDir = abs
	cfg.ArchiveDir = resolveDir(abs, cfg.ArchiveDir, "archive")
	cfg.BackupDir = resolveDir(abs, cfg.BackupDir, "backups")
	if err := cfg.Validate(); err != nil {
		return cfg, created, fmt.Errorf("%s: %w", path, err)
	}
	return cfg, created, nil
}

// Validate는 값의 범위를 확인한다.
func (c Config) Validate() error {
	if c.Port < 1 || c.Port > 65535 {
		return fmt.Errorf("port는 1~65535 사이여야 해요 (지금 %d)", c.Port)
	}
	if c.BackupKeep < 1 {
		return fmt.Errorf("backup_keep은 1 이상이어야 해요 (지금 %d)", c.BackupKeep)
	}
	days := map[string]int{
		"auto.todo_done_after_due_days":     c.Auto.TodoDoneAfterDueDays,
		"auto.notice_done_without_due_days": c.Auto.NoticeDoneWithoutDueDays,
		"auto.archive_after_done_days":      c.Auto.ArchiveAfterDoneDays,
		"auto.trash_purge_days":             c.Auto.TrashPurgeDays,
	}
	for name, v := range days {
		if v < 0 {
			return fmt.Errorf("%s는 0 이상이어야 해요 (지금 %d)", name, v)
		}
	}
	if c.MergeMaster.IntervalMinutes < 1 {
		return fmt.Errorf("mergemaster.interval_minutes는 1 이상이어야 해요 (지금 %d)", c.MergeMaster.IntervalMinutes)
	}
	return nil
}

// DBPath는 SQLite 파일 경로다.
func (c Config) DBPath() string { return filepath.Join(c.DataDir, "alimi.db") }

// UploadsDir는 붙여넣은 이미지를 두는 폴더다.
func (c Config) UploadsDir() string { return filepath.Join(c.DataDir, "uploads") }

// LogsDir는 로그 폴더다.
func (c Config) LogsDir() string { return filepath.Join(c.DataDir, "logs") }

func resolveDir(dataDir, value, fallback string) string {
	if value == "" {
		return filepath.Join(dataDir, fallback)
	}
	if filepath.IsAbs(value) {
		return filepath.Clean(value)
	}
	return filepath.Join(dataDir, value)
}

// writeAtomic은 임시 파일에 쓰고 디스크에 반영한 뒤 이름을 바꿔 넣는다.
func writeAtomic(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName) // 이름을 바꾼 뒤에는 아무 일도 하지 않는다.

	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}
