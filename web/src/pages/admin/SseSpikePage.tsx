import { useState } from "react";
import { useQuery } from "@tanstack/react-query";

import { api, ApiError, type Health } from "../../api/client";
import { Card } from "../../components/ui";
import { useEvents, type ServerEvent } from "../../hooks/useEvents";

interface Received {
  key: number;
  message: string;
  from: string;
  sentAt: number;
  receivedAt: number;
}

interface BroadcastData {
  message?: string;
  from?: string;
  at?: number;
}

export function SseSpikePage() {
  const [items, setItems] = useState<Received[]>([]);
  const [text, setText] = useState("");
  const [error, setError] = useState("");
  const health = useQuery({ queryKey: ["health"], queryFn: () => api<Health>("/api/health") });

  const status = useEvents((ev: ServerEvent) => {
    if (ev.type !== "dev.broadcast") return;
    const d = (ev.data ?? {}) as BroadcastData;
    const now = Date.now();
    setItems((prev) =>
      [
        {
          key: now + Math.random(),
          message: d.message ?? "",
          from: d.from ?? "?",
          sentAt: d.at ?? now,
          receivedAt: now,
        },
        ...prev,
      ].slice(0, 50),
    );
  });

  async function send(e: React.FormEvent) {
    e.preventDefault();
    if (!text.trim()) return;
    setError("");
    try {
      await api("/api/dev/broadcast", { method: "POST", body: JSON.stringify({ message: text.trim() }) });
      setText("");
    } catch (err) {
      setError(
        err instanceof ApiError && err.status === 404
          ? "서버가 개발 모드가 아니에요. 'alimi run --dev'로 실행해 주세요."
          : String(err),
      );
    }
  }

  return (
    <div className="space-y-5">
      <div>
        <h1 className="text-2xl font-bold">실시간 알림 시험</h1>
        <p className="mt-1 text-sm text-slate-600">
          이 화면을 두 PC(또는 두 창)에서 열고 한쪽에서 메시지를 보내면, 다른 쪽에 새로 고침 없이 바로 떠야
          해요.
        </p>
      </div>

      <Card
        title={`연결: ${status === "open" ? "연결됨" : status === "connecting" ? "연결하는 중…" : "끊김"}`}
      >
        {health.data && !health.data.dev && (
          <p className="mb-3 rounded-md bg-amber-50 p-2 text-sm text-amber-800">
            서버가 개발 모드가 아니라 메시지를 보낼 수 없어요. <code>alimi run --dev</code>로 실행해 주세요.
          </p>
        )}
        <form onSubmit={send} className="flex gap-2">
          <input
            value={text}
            onChange={(e) => setText(e.target.value)}
            placeholder="보낼 메시지"
            maxLength={200}
            className="min-w-0 flex-1 rounded-md border border-slate-300 px-3 py-1.5 text-sm focus:border-blue-500 focus:outline-none"
          />
          <button
            type="submit"
            className="rounded-md bg-blue-600 px-4 py-1.5 text-sm font-medium text-white hover:bg-blue-700"
          >
            모두에게 보내기
          </button>
        </form>
        {error && <p className="mt-2 text-sm text-red-700">{error}</p>}
      </Card>

      <Card title="받은 메시지">
        {items.length === 0 ? (
          <p className="text-sm text-slate-500">아직 없어요.</p>
        ) : (
          <ul className="divide-y divide-slate-100 text-sm">
            {items.map((it) => (
              <li key={it.key} className="flex flex-wrap items-baseline gap-x-3 py-2">
                <span className="font-medium">{it.message}</span>
                <span className="text-xs text-slate-500">
                  보낸 PC {it.from} · {new Date(it.receivedAt).toLocaleTimeString("ko-KR")} · 지연{" "}
                  {Math.max(0, it.receivedAt - it.sentAt)}ms
                </span>
              </li>
            ))}
          </ul>
        )}
        <p className="mt-3 text-xs text-slate-500">
          '지연'은 두 PC의 시계 차이가 섞여 있어 대략적인 값이에요.
        </p>
      </Card>
    </div>
  );
}
