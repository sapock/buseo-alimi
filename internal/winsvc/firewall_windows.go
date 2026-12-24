//go:build windows

package winsvc

import (
	"fmt"
	"os/exec"
	"strconv"
	"syscall"
)

// EnsureFirewallRule은 이 프로그램의 TCP port 인바운드 허용 규칙을 하나만 남긴다.
// 이미 있으면 지우고 다시 만든다(포트를 바꿨을 때도 맞춰지게). 관리자 권한(또는 LocalSystem)이 필요하다.
func EnsureFirewallRule(port int, exe string) error {
	_ = RemoveFirewallRule() // 없으면 실패하지만 상관없다.
	return netsh("advfirewall", "firewall", "add", "rule",
		"name="+FirewallRuleName,
		"dir=in", "action=allow", "protocol=TCP",
		"localport="+strconv.Itoa(port),
		"program="+exe,
		"profile=any", "enable=yes")
}

// RemoveFirewallRule은 규칙을 지운다. 규칙이 없으면 오류를 돌려준다.
func RemoveFirewallRule() error {
	return netsh("advfirewall", "firewall", "delete", "rule", "name="+FirewallRuleName)
}

// FirewallSupported는 이 운영체제에서 방화벽 규칙을 다루는지 알려 준다.
func FirewallSupported() bool { return true }

func netsh(args ...string) error {
	cmd := exec.Command("netsh", args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	out, err := cmd.CombinedOutput()
	if err != nil {
		// netsh는 시스템 코드 페이지(한국어 Windows는 CP949)로 출력해서 글자가 깨질 수 있다. 종료 코드로 판단한다.
		return fmt.Errorf("netsh %v: %w (%d bytes output)", args[:3], err, len(out))
	}
	return nil
}
