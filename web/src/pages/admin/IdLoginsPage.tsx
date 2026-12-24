import { useQuery } from "@tanstack/react-query";

import { api, type IdLogin } from "../../api/client";
import { Card } from "../../components/ui";
import { formatTime } from "../../lib/format";

/** 브라우저 이름만 짧게. */
function browser(ua: string) {
  if (/Edg\//.test(ua)) return "Edge";
  if (/Whale\//.test(ua)) return "Whale";
  if (/Chrome\//.test(ua)) return "Chrome";
  if (/Firefox\//.test(ua)) return "Firefox";
  if (/Safari\//.test(ua)) return "Safari";
  return ua.slice(0, 30);
}

export function IdLoginsPage() {
  const q = useQuery({ queryKey: ["id-logins"], queryFn: () => api<IdLogin[]>("/api/admin/id-logins") });

  return (
    <Card title="ID로 들어온 접속">
      <p className="mb-3 text-sm text-slate-600">
        명단의 IP가 아닌 PC에서 ID를 입력해 들어온 기록이에요(최근 300건). 자리를 옮겼거나 IP가 바뀐 사람이
        있으면 부서원 명단의 IP를 고쳐 주세요.
      </p>
      {q.isPending && <p className="text-sm text-slate-500">불러오는 중…</p>}
      {q.isError && <p className="text-sm text-red-700">{q.error.message}</p>}
      {q.data && q.data.length === 0 && <p className="text-sm text-slate-500">아직 없어요.</p>}
      {q.data && q.data.length > 0 && (
        <div className="overflow-x-auto">
          <table className="w-full text-sm">
            <thead className="text-left text-slate-500">
              <tr className="border-b border-slate-200">
                <th className="py-2 pr-3 font-medium">시각</th>
                <th className="py-2 pr-3 font-medium">부서원</th>
                <th className="py-2 pr-3 font-medium">접속한 IP</th>
                <th className="py-2 pr-3 font-medium">명단의 IP</th>
                <th className="py-2 font-medium">브라우저</th>
              </tr>
            </thead>
            <tbody>
              {q.data.map((l, i) => (
                <tr key={i} className="border-b border-slate-100">
                  <td className="py-1.5 pr-3 whitespace-nowrap">{formatTime(l.at)}</td>
                  <td className="py-1.5 pr-3 whitespace-nowrap">
                    {l.name} <span className="text-slate-500">({l.memberId})</span>
                  </td>
                  <td className="py-1.5 pr-3 font-mono">{l.ip}</td>
                  <td className="py-1.5 pr-3 font-mono text-slate-500">{l.memberIp || "없음"}</td>
                  <td className="py-1.5" title={l.userAgent}>
                    {browser(l.userAgent)}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </Card>
  );
}
