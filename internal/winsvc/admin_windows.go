//go:build windows

package winsvc

import "golang.org/x/sys/windows"

// IsAdmin은 관리자 권한(UAC 승격)으로 실행 중인지 알려 준다.
func IsAdmin() bool {
	return windows.GetCurrentProcessToken().IsElevated()
}

// AdminHint는 관리자 권한이 없을 때 보여 줄 안내다.
const AdminHint = "시작 메뉴에서 '명령 프롬프트'를 오른쪽 클릭 → '관리자 권한으로 실행'한 창에서 다시 실행해 주세요."
