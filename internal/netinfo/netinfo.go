// Package netinfo는 이 PC의 LAN 주소를 찾는다(시작할 때 접속 주소 안내용).
package netinfo

import (
	"net"
	"sort"
)

// LANAddresses는 켜져 있는 네트워크 장치의 IPv4 주소를 돌려준다(루프백·링크 로컬 제외).
// 사설 대역(10.x, 172.16~31.x, 192.168.x)을 앞에 둔다.
func LANAddresses() []string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	var private, other []string
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			ipnet, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			ip := ipnet.IP.To4()
			if ip == nil || ip.IsLoopback() || ip.IsLinkLocalUnicast() {
				continue
			}
			if ip.IsPrivate() {
				private = append(private, ip.String())
			} else {
				other = append(other, ip.String())
			}
		}
	}
	sort.Strings(private)
	sort.Strings(other)
	return append(private, other...)
}
