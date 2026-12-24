// Package events는 서버에서 브라우저로 한 방향 알림을 보내는 SSE(Server-Sent Events) 허브다.
//
// 화면은 이벤트를 받으면 그 데이터만 다시 불러온다(이벤트에 데이터 전체를 싣지 않는다).
// 실시간 동시 편집이 없으므로 WebSocket 대신 SSE 하나로 충분하다.
package events

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"sync"
	"time"
)

// Event는 브라우저로 보내는 알림 하나다.
type Event struct {
	Type string `json:"type"`           // 예: post.changed, response.changed
	Data any    `json:"data,omitempty"` // 예: {"id": 42}
}

// Hub는 접속한 브라우저들에게 이벤트를 나눠 준다. 0값은 쓰지 말고 NewHub로 만든다.
type Hub struct {
	mu      sync.Mutex
	clients map[chan Event]struct{}

	// Heartbeat는 연결 유지용 주석 줄을 보내는 간격(프록시·브라우저가 끊지 않게).
	Heartbeat time.Duration
	// Buffer는 브라우저 하나당 쌓아 둘 수 있는 이벤트 수. 넘치면 그 브라우저의 이벤트는 버린다
	// (느린 브라우저 하나 때문에 다른 사람이 기다리지 않게 — 화면은 다시 연결될 때 전체를 다시 읽는다).
	Buffer int
}

// NewHub는 기본값(25초 연결 유지, 버퍼 32)으로 허브를 만든다.
func NewHub() *Hub {
	return &Hub{clients: map[chan Event]struct{}{}, Heartbeat: 25 * time.Second, Buffer: 32}
}

// Publish는 접속한 모든 브라우저에 ev를 보낸다. 막히지 않는다.
func (h *Hub) Publish(ev Event) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for ch := range h.clients {
		select {
		case ch <- ev:
		default:
			slog.Warn("SSE 버퍼가 가득 차 이벤트를 버렸어요", "type", ev.Type)
		}
	}
}

// Clients는 지금 연결된 브라우저 수다.
func (h *Hub) Clients() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.clients)
}

func (h *Hub) subscribe() chan Event {
	ch := make(chan Event, h.Buffer)
	h.mu.Lock()
	h.clients[ch] = struct{}{}
	h.mu.Unlock()
	return ch
}

func (h *Hub) unsubscribe(ch chan Event) {
	h.mu.Lock()
	delete(h.clients, ch)
	h.mu.Unlock()
}

// ServeHTTP는 GET /api/events 를 처리한다. 요청의 context가 끝나면(브라우저가 닫거나
// 서버가 멈추면) 돌아간다.
func (h *Hub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	ch := h.subscribe()
	defer h.unsubscribe(ch)

	// 브라우저가 끊긴 뒤 다시 붙을 때까지 기다리는 시간(ms)과 연결 확인용 첫 이벤트.
	fmt.Fprint(w, "retry: 3000\n\n")
	if err := writeEvent(w, Event{Type: "hello", Data: map[string]any{"at": time.Now().UnixMilli()}}); err != nil {
		return
	}
	flusher.Flush()

	tick := time.NewTicker(h.Heartbeat)
	defer tick.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case ev := <-ch:
			if err := writeEvent(w, ev); err != nil {
				return
			}
			flusher.Flush()
		case <-tick.C:
			if _, err := fmt.Fprint(w, ": ping\n\n"); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}

func writeEvent(w http.ResponseWriter, ev Event) error {
	b, err := json.Marshal(ev)
	if err != nil {
		return err
	}
	// 이벤트 이름은 하나(message)로 두고 type을 데이터에 싣는다 — 화면 쪽 구독이 단순해진다.
	_, err = fmt.Fprintf(w, "data: %s\n\n", b)
	return err
}
