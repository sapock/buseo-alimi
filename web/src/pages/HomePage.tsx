import { useQuery } from "@tanstack/react-query";
import { Link } from "react-router";

import { api, type Health, type WhoAmI } from "../api/client";
import { Card } from "../components/Layout";
import { useEvents } from "../hooks/useEvents";

function formatTime(ms: number) {
  return new Date(ms).toLocaleString("ko-KR", { timeZone: "Asia/Seoul" });
}

function Row({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div className="flex gap-3 py-1.5 text-sm">
      <dt className="w-28 shrink-0 text-slate-500">{label}</dt>
      <dd className="min-w-0 break-all">{children}</dd>
    </div>
  );
}

function Badge({ ok, children }: { ok: boolean; children: React.ReactNode }) {
  return (
    <span
      className={
        "inline-flex items-center gap-1 rounded-full px-2 py-0.5 text-xs font-medium " +
        (ok ? "bg-emerald-50 text-emerald-700" : "bg-red-50 text-red-700")
      }
    >
      <span className={"h-1.5 w-1.5 rounded-full " + (ok ? "bg-emerald-500" : "bg-red-500")} />
      {children}
    </span>
  );
}

export function HomePage() {
  const health = useQuery({
    queryKey: ["health"],
    queryFn: () => api<Health>("/api/health"),
    refetchInterval: 15_000,
  });
  const who = useQuery({ queryKey: ["whoami"], queryFn: () => api<WhoAmI>("/api/whoami") });
  const sse = useEvents(() => {});

  return (
    <div className="space-y-5">
      <div>
        <h1 className="text-2xl font-bold">0단계 — 설치 확인</h1>
        <p className="mt-1 text-sm text-slate-600">
          이 화면이 다른 PC에서도 열리고, 아래 '내 접속 IP'가 그 PC의 실제 IP와 같으면 설치가 잘 된 거예요.
        </p>
      </div>

      <Card title="서버 상태">
        {health.isPending && <p className="text-sm text-slate-500">확인하는 중…</p>}
        {health.isError && <Badge ok={false}>서버에 연결할 수 없어요: {String(health.error.message)}</Badge>}
        {health.data && (
          <dl>
            <Row label="상태">
              <Badge ok={health.data.status === "ok"}>{health.data.status === "ok" ? "정상" : "오류"}</Badge>
            </Row>
            <Row label="버전">{health.data.version}</Row>
            <Row label="DB">{health.data.db === "ok" ? "정상" : health.data.db}</Row>
            <Row label="시작 시각">{formatTime(health.data.startedAt)}</Row>
            <Row label="서버 시각">{formatTime(health.data.now)}</Row>
            <Row label="실시간 연결">{health.data.sseClients}개</Row>
            <Row label="개발 모드">{health.data.dev ? "켜짐 (--dev)" : "꺼짐"}</Row>
          </dl>
        )}
      </Card>

      <Card title="이 PC">
        <dl>
          <Row label="내 접속 IP">
            <span className="font-mono">{who.data?.ip ?? "…"}</span>
            <span className="ml-2 text-xs text-slate-500">
              (서버가 본 IP — 명단의 IP와 비교해 사람을 알아봐요)
            </span>
          </Row>
          <Row label="실시간 알림">
            <Badge ok={sse === "open"}>
              {sse === "open" ? "연결됨" : sse === "connecting" ? "연결하는 중" : "끊김"}
            </Badge>
          </Row>
          <Row label="브라우저">{navigator.userAgent}</Row>
        </dl>
      </Card>

      <Card title="0단계 시험">
        <ul className="space-y-2 text-sm">
          <li>
            <Link to="/spike/paste" className="font-medium text-blue-700 underline">
              메일 붙여넣기 시험
            </Link>{" "}
            — 사내 메일 본문을 붙여 표·서식·이미지가 어떻게 들어오는지 확인하고 보고서를 내려받아요.
          </li>
          <li>
            <Link to="/spike/sse" className="font-medium text-blue-700 underline">
              실시간 알림 시험
            </Link>{" "}
            — 두 PC(또는 두 창)에서 열어 한쪽에서 보낸 메시지가 다른 쪽에 바로 뜨는지 확인해요. 서버를{" "}
            <code className="rounded bg-slate-100 px-1">--dev</code>로 실행해야 해요.
          </li>
        </ul>
      </Card>
    </div>
  );
}
