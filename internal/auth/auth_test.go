package auth

import (
	"net/http/httptest"
	"testing"
	"time"
)

func TestCookieSignVerify(t *testing.T) {
	s := &Service{key: []byte("0123456789abcdef0123456789abcdef"), now: func() time.Time { return time.Unix(1000, 0) }}
	v := s.sign("홍길동", time.Unix(2000, 0))
	if id, ok := s.verify(v); !ok || id != "홍길동" {
		t.Fatalf("verify = %q %v", id, ok)
	}
	for _, bad := range []string{"", "v1", v + "x", "v2" + v[2:], v[:len(v)-2] + "AA"} {
		if _, ok := s.verify(bad); ok {
			t.Errorf("%q를 믿음", bad)
		}
	}
	other := &Service{key: []byte("another-key-another-key-another!!"), now: s.now}
	if _, ok := other.verify(v); ok {
		t.Error("다른 키로 만든 쿠키를 믿음")
	}
	s.now = func() time.Time { return time.Unix(2001, 0) }
	if _, ok := s.verify(v); ok {
		t.Error("만료된 쿠키를 믿음")
	}
}

func TestClientIP(t *testing.T) {
	for addr, want := range map[string]string{
		"10.1.2.3:5000":          "10.1.2.3",
		"[::ffff:10.1.2.3]:5000": "10.1.2.3",
		"[::1]:80":               "::1",
		"[fe80::1%eth0]:80":      "fe80::1",
	} {
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = addr
		if got := ClientIP(r); got != want {
			t.Errorf("ClientIP(%s) = %s, want %s", addr, got, want)
		}
	}
}
