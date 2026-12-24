package events

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// readEvents는 SSE 응답에서 data 줄을 읽어 ch로 보낸다.
func readEvents(t *testing.T, resp *http.Response) <-chan Event {
	t.Helper()
	ch := make(chan Event, 16)
	go func() {
		defer close(ch)
		sc := bufio.NewScanner(resp.Body)
		for sc.Scan() {
			line := sc.Text()
			if !strings.HasPrefix(line, "data: ") {
				continue
			}
			var ev Event
			if err := json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &ev); err == nil {
				ch <- ev
			}
		}
	}()
	return ch
}

func next(t *testing.T, ch <-chan Event) Event {
	t.Helper()
	select {
	case ev, ok := <-ch:
		if !ok {
			t.Fatal("스트림이 닫혔다")
		}
		return ev
	case <-time.After(3 * time.Second):
		t.Fatal("이벤트가 오지 않았다")
	}
	return Event{}
}

func connect(t *testing.T, ctx context.Context, url string) *http.Response {
	t.Helper()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/event-stream") {
		t.Fatalf("Content-Type = %q", ct)
	}
	return resp
}

func waitClients(t *testing.T, h *Hub, n int) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for h.Clients() != n {
		if time.Now().After(deadline) {
			t.Fatalf("연결 수 = %d, want %d", h.Clients(), n)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestPublishReachesEveryClient(t *testing.T) {
	h := NewHub()
	srv := httptest.NewServer(h)
	defer srv.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	a := readEvents(t, connect(t, ctx, srv.URL))
	b := readEvents(t, connect(t, ctx, srv.URL))
	if ev := next(t, a); ev.Type != "hello" {
		t.Fatalf("첫 이벤트 = %q, want hello", ev.Type)
	}
	next(t, b)
	waitClients(t, h, 2)

	h.Publish(Event{Type: "post.changed", Data: map[string]int{"id": 42}})
	for name, ch := range map[string]<-chan Event{"a": a, "b": b} {
		ev := next(t, ch)
		if ev.Type != "post.changed" {
			t.Errorf("%s: type = %q", name, ev.Type)
		}
		if m, _ := ev.Data.(map[string]any); m["id"] != float64(42) {
			t.Errorf("%s: data = %v", name, ev.Data)
		}
	}
}

func TestDisconnectUnsubscribes(t *testing.T) {
	h := NewHub()
	srv := httptest.NewServer(h)
	defer srv.Close()

	ctx, cancel := context.WithCancel(context.Background())
	ch := readEvents(t, connect(t, ctx, srv.URL))
	next(t, ch)
	waitClients(t, h, 1)

	cancel() // 브라우저가 탭을 닫음
	waitClients(t, h, 0)
}

func TestHeartbeat(t *testing.T) {
	h := NewHub()
	h.Heartbeat = 20 * time.Millisecond
	srv := httptest.NewServer(h)
	defer srv.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	resp := connect(t, ctx, srv.URL)
	sc := bufio.NewScanner(resp.Body)
	got := make(chan bool, 1)
	go func() {
		for sc.Scan() {
			if sc.Text() == ": ping" {
				got <- true
				return
			}
		}
	}()
	select {
	case <-got:
	case <-time.After(2 * time.Second):
		t.Fatal("연결 유지 줄이 오지 않았다")
	}
}

func TestSlowClientDoesNotBlockPublish(t *testing.T) {
	h := NewHub()
	h.Buffer = 1
	// 읽지 않는 구독자(느린 브라우저)를 직접 붙인다.
	slow := h.subscribe()
	defer h.unsubscribe(slow)

	done := make(chan struct{})
	go func() {
		for i := 0; i < 100; i++ {
			h.Publish(Event{Type: "x"})
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("느린 브라우저 때문에 Publish가 막혔다")
	}
}
