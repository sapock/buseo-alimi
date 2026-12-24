// Package buildinfo는 빌드할 때 넣는 버전 정보를 담는다.
//
//	go build -ldflags "-X github.com/sapock/buseo-alimi/internal/buildinfo.Version=v0.1.0"
package buildinfo

// Version은 빌드 스크립트가 -ldflags로 바꿔 넣는다. 개발 빌드는 "dev".
var Version = "dev"

// Commit은 빌드한 커밋의 짧은 해시(없으면 빈 문자열).
var Commit = ""

// String은 사람이 읽을 버전 문자열을 돌려준다.
func String() string {
	if Commit == "" {
		return Version
	}
	return Version + " (" + Commit + ")"
}
