// Package logging은 로그를 화면(콘솔)과 데이터 폴더의 파일에 함께 남긴다.
// Windows 서비스로 돌 때는 콘솔이 없으므로 파일 로그가 유일한 기록이다.
package logging

import (
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
)

// FileName은 로그 폴더 안의 현재 로그 파일 이름이다.
const FileName = "alimi.log"

// MaxSize를 넘은 로그 파일은 시작할 때 alimi.log.1로 밀어 둔다(그 전 .1은 지운다).
const MaxSize = 10 << 20

// Setup은 기본 slog 로거를 콘솔 + logsDir/alimi.log로 바꾼다. 돌려준 io.Closer로 파일을 닫는다.
// console이 false면 파일에만 쓴다(서비스 모드).
func Setup(logsDir string, console bool, level slog.Level) (io.Closer, error) {
	if err := os.MkdirAll(logsDir, 0o755); err != nil {
		return nil, fmt.Errorf("로그 폴더 만들기: %w", err)
	}
	path := filepath.Join(logsDir, FileName)
	rotate(path)

	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return nil, fmt.Errorf("로그 파일 열기: %w", err)
	}
	var w io.Writer = f
	if console {
		w = io.MultiWriter(os.Stderr, f)
	}
	slog.SetDefault(slog.New(slog.NewTextHandler(w, &slog.HandlerOptions{Level: level})))
	return f, nil
}

func rotate(path string) {
	st, err := os.Stat(path)
	if err != nil || st.Size() < MaxSize {
		return
	}
	old := path + ".1"
	_ = os.Remove(old)
	_ = os.Rename(path, old)
}
