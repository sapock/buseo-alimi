//go:build !windows

package winsvc

import "os"

// IsAdmin은 root로 실행 중인지 알려 준다.
func IsAdmin() bool { return os.Geteuid() == 0 }

// AdminHint는 관리자 권한이 없을 때 보여 줄 안내다.
const AdminHint = "sudo로 다시 실행해 주세요."
