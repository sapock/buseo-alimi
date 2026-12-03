// Package winsvc는 Windows 서비스 등록, 방화벽 규칙, 절전 막기를 맡는다.
// Windows가 아닌 곳에서는 kardianos/service가 systemd 등으로 등록하고, 방화벽·절전은 아무 일도 하지 않는다.
package winsvc

import (
	"os"
	"path/filepath"

	"github.com/kardianos/service"
)

const (
	// ServiceName은 서비스 관리자에 등록되는 이름이다(sc query BuseoAlimi).
	ServiceName = "BuseoAlimi"
	// DisplayName은 services.msc에 보이는 이름이다.
	DisplayName = "부서 알리미"
	// Description은 services.msc의 설명이다.
	Description = "부서 공지·Todo 알림 서비스 (http://<이 PC IP>:<port>)"
	// FirewallRuleName은 인바운드 방화벽 규칙 이름이다.
	FirewallRuleName = "BuseoAlimi"
)

// Config는 서비스 등록 정보다. args는 서비스가 실행할 때 넘길 인자(예: run --data C:\ProgramData\BuseoAlimi).
func Config(args []string) *service.Config {
	return &service.Config{
		Name:        ServiceName,
		DisplayName: DisplayName,
		Description: Description,
		Arguments:   args,
		Option: service.KeyValue{
			// Windows: 자동(지연된 시작) — 재부팅 뒤 저절로 시작하되 네트워크가 준비된 다음에.
			"StartType":        "automatic",
			"DelayedAutoStart": true,
			// 비정상 종료하면 10초 뒤 다시 시작.
			"OnFailure":              "restart",
			"OnFailureDelayDuration": "10s",
			"OnFailureResetPeriod":   86400,
			// systemd(Linux)
			"Restart": "on-failure",
		},
	}
}

// ExecutablePath는 지금 실행 중인 파일의 절대 경로다(링크를 따라간다).
func ExecutablePath() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if real, err := filepath.EvalSymlinks(exe); err == nil {
		exe = real
	}
	return filepath.Abs(exe)
}
