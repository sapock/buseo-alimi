//go:build !windows

package winsvc

// EnsureFirewallRule은 Windows가 아니면 아무 일도 하지 않는다(firewalld·ufw는 직접 설정).
func EnsureFirewallRule(port int, exe string) error { return nil }

// RemoveFirewallRule은 Windows가 아니면 아무 일도 하지 않는다.
func RemoveFirewallRule() error { return nil }

// FirewallSupported는 이 운영체제에서 방화벽 규칙을 다루는지 알려 준다.
func FirewallSupported() bool { return false }
