//go:build windows

package winsvc

import (
	"log/slog"
	"runtime"

	"golang.org/x/sys/windows"
)

const (
	esContinuous     = 0x80000000
	esSystemRequired = 0x00000001
)

var setThreadExecutionState = windows.NewLazySystemDLL("kernel32.dll").NewProc("SetThreadExecutionState")

// PreventSleep은 돌려준 함수를 부를 때까지 PC가 유휴 절전에 들어가지 않게 한다.
//
// SetThreadExecutionState는 '부른 스레드'에 걸리는데 Go 고루틴은 OS 스레드를 옮겨 다니므로,
// 스레드 하나를 붙잡아 두는 고루틴에서 걸고 푼다. 화면 끄기·사용자가 직접 누르는 절전은 막지 않는다.
func PreventSleep() (release func()) {
	stop := make(chan struct{})
	done := make(chan struct{})
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		defer close(done)

		if r, _, err := setThreadExecutionState.Call(esContinuous | esSystemRequired); r == 0 {
			slog.Warn("절전 막기를 켜지 못했어요 — 전원 옵션에서 절전을 꺼 주세요", "err", err)
			<-stop
			return
		}
		slog.Info("절전 막기 켜짐")
		<-stop
		setThreadExecutionState.Call(esContinuous)
	}()
	return func() {
		close(stop)
		<-done
	}
}
