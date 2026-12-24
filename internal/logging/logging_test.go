package logging

import (
	"bytes"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSetupWritesFileAndRotates(t *testing.T) {
	prev := slog.Default()
	t.Cleanup(func() { slog.SetDefault(prev) })

	dir := t.TempDir()
	path := filepath.Join(dir, FileName)
	// 크기를 넘은 이전 로그 파일.
	if err := os.WriteFile(path, bytes.Repeat([]byte("x"), MaxSize), 0o644); err != nil {
		t.Fatal(err)
	}

	closer, err := Setup(dir, false, slog.LevelInfo)
	if err != nil {
		t.Fatal(err)
	}
	slog.Info("시작", "port", 8070)
	closer.Close()

	if st, err := os.Stat(path + ".1"); err != nil || st.Size() != MaxSize {
		t.Fatalf("이전 로그를 .1로 밀어 두어야 한다: %v", err)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "시작") || !strings.Contains(string(b), "port=8070") {
		t.Fatalf("새 로그 내용: %q", b)
	}
}
