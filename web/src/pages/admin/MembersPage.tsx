import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { useSearchParams } from "react-router";

import { api, ApiError, send, type Member, type MemberInput } from "../../api/client";
import { Button, Card, inputClass } from "../../components/ui";
import { useMe } from "../../hooks/useMe";
import { matches } from "../../lib/format";
import { ImportDialog } from "./ImportDialog";

const today = () => new Date().toLocaleDateString("sv-SE", { timeZone: "Asia/Seoul" }).replaceAll("-", "");

const errText = (e: unknown) => (e instanceof ApiError ? e.message : e ? String(e) : "");

export function MembersPage() {
  const qc = useQueryClient();
  const { data: me } = useMe();
  const [showInactive, setShowInactive] = useState(false);
  const [query, setQuery] = useState("");
  // alimi.exe excel 이 연 주소(/admin/members?import=토큰)면 미리보기를 바로 띄운다.
  const [params, setParams] = useSearchParams();
  const stagedToken = params.get("import") ?? undefined;
  const [importing, setImporting] = useState(!!stagedToken);
  const [adding, setAdding] = useState(false);
  const [editing, setEditing] = useState<string | null>(null);

  const list = useQuery({
    queryKey: ["members", { inactive: showInactive }],
    queryFn: () => api<Member[]>(`/api/members${showInactive ? "?inactive=1" : ""}`),
  });
  const refresh = () => {
    qc.invalidateQueries({ queryKey: ["members"] });
    qc.invalidateQueries({ queryKey: ["me"] });
  };
  const update = useMutation({
    mutationFn: ({ id, input }: { id: string; input: MemberInput }) =>
      send<Member>("PATCH", `/api/members/${encodeURIComponent(id)}`, input),
    onSuccess: refresh,
  });

  const all = list.data ?? [];
  const activeCount = all.filter((m) => m.active).length;
  const adminCount = all.filter((m) => m.active && (m.isAdmin || m.configAdmin)).length;
  const shown = all.filter((m) => matches(query, m.name, m.id, m.ip, m.group));

  return (
    <div className="space-y-4">
      <Card
        title={`부서원 ${activeCount}명`}
        actions={
          <div className="flex flex-wrap gap-2">
            <a
              href="/api/members/template.xlsx"
              download="부서원_명단_양식.xlsx"
              className="rounded-md px-2 py-1.5 text-sm text-blue-700 underline hover:bg-blue-50"
            >
              빈 양식
            </a>
            <a
              href="/api/members/export.xlsx"
              download={`부서원_명단_${today()}.xlsx`}
              className="rounded-md px-2 py-1.5 text-sm text-blue-700 underline hover:bg-blue-50"
            >
              지금 명단 내려받기
            </a>
            <Button onClick={() => setImporting(true)}>엑셀 올리기</Button>
            <Button variant="primary" onClick={() => setAdding(true)} disabled={adding}>
              + 추가
            </Button>
          </div>
        }
      >
        {me?.setup && adminCount === 0 && all.length > 0 && (
          <p className="mb-3 rounded-md bg-amber-50 p-2 text-sm text-amber-900">
            관리자로 지정된 사람이 없어요. '관리자' 칸을 체크해 한 명 이상 지정해 주세요.
          </p>
        )}

        <div className="mb-3 flex flex-wrap items-center gap-3">
          <input
            className={inputClass + " max-w-xs"}
            placeholder="이름·ID·IP 찾기"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            aria-label="찾기"
          />
          <label className="flex items-center gap-1.5 text-sm text-slate-600">
            <input
              type="checkbox"
              checked={showInactive}
              onChange={(e) => setShowInactive(e.target.checked)}
            />
            비활성도 보기
          </label>
        </div>

        {adding && <AddForm onDone={() => setAdding(false)} onSaved={refresh} />}

        {list.isPending && <p className="text-sm text-slate-500">불러오는 중…</p>}
        {list.isError && <p className="text-sm text-red-700">{list.error.message}</p>}
        {list.data && all.length === 0 && (
          <p className="py-6 text-center text-sm text-slate-500">
            아직 명단이 없어요. <b>빈 양식</b>을 내려받아 채운 뒤 <b>엑셀 올리기</b>를 눌러 주세요.
          </p>
        )}
        {update.error && <p className="mb-2 text-sm text-red-700">{errText(update.error)}</p>}

        {shown.length > 0 && (
          <div className="overflow-x-auto">
            <table className="w-full text-sm">
              <thead className="text-left text-slate-500">
                <tr className="border-b border-slate-200">
                  <th className="py-2 pr-3 font-medium">이름</th>
                  <th className="py-2 pr-3 font-medium">ID</th>
                  <th className="py-2 pr-3 font-medium">IP</th>
                  <th className="py-2 pr-3 font-medium">그룹</th>
                  <th className="py-2 pr-3 text-center font-medium">관리자</th>
                  <th className="py-2 font-medium" />
                </tr>
              </thead>
              <tbody>
                {shown.map((m) =>
                  editing === m.id ? (
                    <EditRow key={m.id} m={m} onDone={() => setEditing(null)} onSaved={refresh} />
                  ) : (
                    <tr
                      key={m.id}
                      className={"border-b border-slate-100 " + (m.active ? "" : "text-slate-400")}
                    >
                      <td className="py-1.5 pr-3 whitespace-nowrap">
                        {m.name}
                        {!m.active && <span className="ml-1.5 text-xs">(비활성)</span>}
                        {me?.member?.id === m.id && (
                          <span className="ml-1.5 rounded bg-slate-100 px-1 text-xs text-slate-600">나</span>
                        )}
                      </td>
                      <td className="py-1.5 pr-3">{m.id}</td>
                      <td className="py-1.5 pr-3 font-mono">
                        {m.ip || <span className="text-slate-400">없음</span>}
                      </td>
                      <td className="py-1.5 pr-3">{m.group}</td>
                      <td className="py-1.5 pr-3 text-center">
                        <input
                          type="checkbox"
                          aria-label={`${m.name} 관리자`}
                          checked={m.isAdmin || m.configAdmin}
                          disabled={!m.active || m.configAdmin || update.isPending}
                          title={
                            m.configAdmin ? "설정 파일(alimi.toml)의 admins에 있어 여기서 바꿀 수 없어요" : ""
                          }
                          onChange={(e) => update.mutate({ id: m.id, input: { isAdmin: e.target.checked } })}
                        />
                      </td>
                      <td className="py-1.5 text-right whitespace-nowrap">
                        {m.active ? (
                          <Button variant="ghost" onClick={() => setEditing(m.id)}>
                            고치기
                          </Button>
                        ) : (
                          <Button
                            variant="ghost"
                            onClick={() => update.mutate({ id: m.id, input: { active: true } })}
                          >
                            다시 활성
                          </Button>
                        )}
                      </td>
                    </tr>
                  ),
                )}
              </tbody>
            </table>
          </div>
        )}
        {list.data && all.length > 0 && shown.length === 0 && (
          <p className="py-4 text-center text-sm text-slate-500">찾는 사람이 없어요.</p>
        )}
      </Card>

      {importing && (
        <ImportDialog
          activeCount={activeCount}
          stagedToken={stagedToken}
          onClose={() => {
            setImporting(false);
            if (stagedToken) setParams({}, { replace: true });
          }}
        />
      )}
    </div>
  );
}

function AddForm({ onDone, onSaved }: { onDone: () => void; onSaved: () => void }) {
  const [v, setV] = useState({ name: "", id: "", ip: "", group: "" });
  const create = useMutation({
    mutationFn: () => send<Member>("POST", "/api/members", v),
    onSuccess: () => {
      onSaved();
      onDone();
    },
  });
  const set = (k: keyof typeof v) => (e: React.ChangeEvent<HTMLInputElement>) =>
    setV({ ...v, [k]: e.target.value });

  return (
    <form
      className="mb-4 rounded-lg border border-blue-200 bg-blue-50/50 p-3"
      onSubmit={(e) => {
        e.preventDefault();
        create.mutate();
      }}
    >
      <div className="grid gap-2 sm:grid-cols-4">
        <input className={inputClass} placeholder="이름 *" value={v.name} onChange={set("name")} autoFocus />
        <input className={inputClass} placeholder="ID *" value={v.id} onChange={set("id")} />
        <input className={inputClass} placeholder="IP (없으면 비움)" value={v.ip} onChange={set("ip")} />
        <input className={inputClass} placeholder="그룹 (선택)" value={v.group} onChange={set("group")} />
      </div>
      {create.error && <p className="mt-2 text-sm text-red-700">{errText(create.error)}</p>}
      <div className="mt-2 flex justify-end gap-2">
        <Button onClick={onDone}>취소</Button>
        <Button type="submit" variant="primary" disabled={!v.name.trim() || !v.id.trim() || create.isPending}>
          추가
        </Button>
      </div>
    </form>
  );
}

function EditRow({ m, onDone, onSaved }: { m: Member; onDone: () => void; onSaved: () => void }) {
  const [v, setV] = useState({ name: m.name, ip: m.ip, group: m.group });
  const save = useMutation({
    mutationFn: (input: MemberInput) =>
      send<Member>("PATCH", `/api/members/${encodeURIComponent(m.id)}`, input),
    onSuccess: () => {
      onSaved();
      onDone();
    },
  });
  const set = (k: keyof typeof v) => (e: React.ChangeEvent<HTMLInputElement>) =>
    setV({ ...v, [k]: e.target.value });
  const deactivate = () => {
    if (confirm(`${m.name}(${m.id})을 비활성으로 바꿀까요?\n지난 글·응답 기록은 남고, IP는 비워져요.`)) {
      save.mutate({ active: false });
    }
  };

  return (
    <tr className="border-b border-slate-100 bg-blue-50/40">
      <td className="py-1.5 pr-2">
        <input className={inputClass} value={v.name} onChange={set("name")} aria-label="이름" autoFocus />
      </td>
      <td className="py-1.5 pr-2 text-slate-500" title="ID는 바꿀 수 없어요">
        {m.id}
      </td>
      <td className="py-1.5 pr-2">
        <input className={inputClass + " font-mono"} value={v.ip} onChange={set("ip")} aria-label="IP" />
      </td>
      <td className="py-1.5 pr-2">
        <input className={inputClass} value={v.group} onChange={set("group")} aria-label="그룹" />
      </td>
      <td colSpan={2} className="py-1.5 text-right">
        <div className="flex flex-wrap justify-end gap-1">
          <Button variant="danger" onClick={deactivate} disabled={save.isPending}>
            비활성
          </Button>
          <Button onClick={onDone}>취소</Button>
          <Button
            variant="primary"
            onClick={() => save.mutate(v)}
            disabled={save.isPending || !v.name.trim()}
          >
            저장
          </Button>
        </div>
        {save.error && <p className="mt-1 text-left text-xs text-red-700">{errText(save.error)}</p>}
      </td>
    </tr>
  );
}
