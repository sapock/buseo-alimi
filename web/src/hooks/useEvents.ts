import { useEffect, useRef, useState } from "react";

// 서버 → 브라우저 알림(SSE). 서버는 {type, data} 하나의 형식으로 보낸다.
export interface ServerEvent {
  type: string;
  data?: unknown;
}

export type EventsStatus = "connecting" | "open" | "closed";

/**
 * /api/events에 연결해 이벤트를 onEvent로 넘긴다. 끊기면 브라우저가 3초 뒤 저절로 다시 붙는다.
 * 화면은 이벤트를 받으면 해당 데이터만 다시 불러오면 된다(이벤트에 데이터 전체를 싣지 않는다).
 */
export function useEvents(onEvent: (ev: ServerEvent) => void): EventsStatus {
  const [status, setStatus] = useState<EventsStatus>("connecting");
  const handler = useRef(onEvent);
  handler.current = onEvent;

  useEffect(() => {
    const es = new EventSource("/api/events");
    es.onopen = () => setStatus("open");
    es.onerror = () => setStatus(es.readyState === EventSource.CLOSED ? "closed" : "connecting");
    es.onmessage = (msg) => {
      try {
        handler.current(JSON.parse(msg.data) as ServerEvent);
      } catch {
        // 형식이 다른 메시지는 무시한다.
      }
    };
    return () => es.close();
  }, []);

  return status;
}
