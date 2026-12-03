//go:build !windows

package winsvc

// PreventSleep은 Windows가 아니면 아무 일도 하지 않는다.
func PreventSleep() (release func()) { return func() {} }
