import { Fragment, useState } from "react";
import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { Link } from "react-router";
import {
  AlertTriangle,
  BarChart3,
  CalendarRange,
  ChevronDown,
  Copy,
  FileSpreadsheet,
  ListTodo,
  Megaphone,
} from "lucide-react";

import { api, type DashboardData, type PostSummary, type Responses } from "../api/client";
import { DueBadge } from "../components/PostBits";
import { Avatar, Button, buttonClass, cx, Notice, Segmented } from "../components/ui";
import { useMe } from "../hooks/useMe";
import { copyText } from "../lib/clipboard";
import { formatDue, formatShort } from "../lib/due";
import { formatTime } from "../lib/format";

/** 미응답자 이름을 쉼표로 이어 복사해요. */
function useCopyNames() {
  const [msg, setMsg] = useState<{ id: number; ok: boolean } | null>(null);
  const copy = async (id: number, names: string[]) => {
    const ok = await copyText(names.join(", "));
    setMsg({ id, ok });
    setTimeout(() => setMsg((m) => (m?.id === id ? null : m)), 2500);
  };
  return [msg, copy] as const;
}

export function DashboardPage() {
  const { data: me } = useMe();
  const [status, setStatus] = useState<"open" | "done">("open");
  const [all, setAll] = useState(false);
  const qs = `status=${status}${all ? "&all=1" : ""}`;
  const q = useQuery({
    queryKey: ["dashboard", status, all],
    queryFn: () => api<DashboardData>(`/api/dashboard?${qs}`),
    placeholderData: keepPreviousData,
  });
  const [open, setOpen] = useState<number | null>(null);
  const [copied, copy] = useCopyNames();

  if (q.isPending) return <p className="text-sm text-zinc-500">불러오는 중…</p>;
  if (q.error) return <Notice tone="red">{q.error.message}</Notice>;
  const d = q.data;
  const cards = [
    {
      label: "남은 할 일",
      value: d.cards.pending,
      icon: ListTodo,
      tone: "text-violet-600 bg-violet-50",
      to: "/?category=todo&pending=1",
    },
    {
      label: "마감 지남",
      value: d.cards.overdue,
      icon: AlertTriangle,
      tone: "text-red-600 bg-red-50",
      to: "/?category=todo&pending=1&overdue=1",
    },
    {
      label: "이번 주 마감",
      value: d.cards.dueThisWeek,
      icon: CalendarRange,
      tone: "text-amber-600 bg-amber-50",
      to: "/?category=todo&pending=1",
    },
    {
      label: "진행 중 공지",
      value: d.cards.openNotices,
      icon: Megaphone,
      tone: "text-sky-600 bg-sky-50",
      to: "/?category=notice",
    },
  ];

  return (
    <div className="space-y-6">
      <div>
        <h1 className="flex items-center gap-2 text-2xl font-bold tracking-tight sm:text-[28px]">
          <BarChart3 size={24} className="text-brand-600" /> 현황
        </h1>
        <p className="mt-1 text-sm text-zinc-500">내 할 일과, 내가 올린 Todo의 응답 현황을 한눈에 봐요.</p>
      </div>

      <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
        {cards.map((c) => (
          <Link
            key={c.label}
            to={c.to}
            className="surface flex items-center gap-3 p-4 transition hover:ring-zinc-900/10"
          >
            <span className={cx("inline-flex h-10 w-10 items-center justify-center rounded-xl", c.tone)}>
              <c.icon size={20} />
            </span>
            <span>
              <span className="block text-2xl leading-none font-bold tracking-tight tabular-nums">
                {c.value}
              </span>
              <span className="mt-1 block text-[13px] text-zinc-500">{c.label}</span>
            </span>
          </Link>
        ))}
      </div>

      <div className="grid items-start gap-5 xl:grid-cols-[minmax(0,1fr)_380px]">
        {/* Todo별 응답 현황 */}
        <section className="surface min-w-0 overflow-hidden">
          <div className="flex flex-wrap items-center gap-3 border-b border-zinc-100 px-5 py-4">
            <div className="mr-auto">
              <h2 className="text-[15px] font-semibold">Todo별 응답 현황</h2>
              <p className="text-[13px] text-zinc-500">
                {d.managedAll ? "모든 Todo" : "내가 쓰거나 담당한 Todo"} · 줄을 누르면 완료자·미응답자가
                보여요
              </p>
            </div>
            <Segmented
              label="상태"
              value={status}
              onChange={setStatus}
              options={[
                ["open", "진행 중"],
                ["done", "완료"],
              ]}
            />
            {me?.admin && (
              <label className="flex items-center gap-1.5 text-[13px] text-zinc-600">
                <input
                  type="checkbox"
                  className="h-4 w-4 accent-brand-600"
                  checked={all}
                  onChange={(e) => setAll(e.target.checked)}
                />
                모든 Todo(관리자)
              </label>
            )}
            <a
              href={`/api/dashboard/export.xlsx?${qs}`}
              download={`응답현황_${new Date().toISOString().slice(0, 10).replaceAll("-", "")}.xlsx`}
              className={buttonClass("secondary", "sm")}
            >
              <FileSpreadsheet size={15} /> 엑셀로 받기
            </a>
          </div>

          {d.managed.length === 0 ? (
            <p className="px-5 py-14 text-center text-sm text-zinc-500">
              {status === "open" ? "진행 중인 Todo가 없어요." : "완료된 Todo가 없어요."}
            </p>
          ) : (
            <div className="overflow-x-auto">
              <table className="w-full min-w-[720px] table-fixed text-sm">
                <thead className="bg-zinc-50/70 text-left text-xs text-zinc-500">
                  <tr>
                    <th className="w-[45%] px-5 py-2.5 font-medium">Todo</th>
                    <th className="w-48 px-3 py-2.5 font-medium whitespace-nowrap">마감</th>
                    <th className="w-72 min-w-56 px-3 py-2.5 font-medium">응답률</th>
                    <th className="w-20 px-3 py-2.5 text-right font-medium whitespace-nowrap">미응답</th>
                    <th className="w-12 px-5 py-2.5" />
                  </tr>
                </thead>
                <tbody className="divide-y divide-zinc-100">
                  {d.managed.map((t) => (
                    <Fragment key={t.id}>
                      <TodoRow
                        t={t}
                        open={open === t.id}
                        onToggle={() => setOpen((o) => (o === t.id ? null : t.id))}
                      />
                      {open === t.id && (
                        <tr className="bg-zinc-50/50">
                          <td colSpan={5} className="px-5 py-4">
                            <ResponseColumns
                              postId={t.id}
                              copied={copied?.id === t.id ? copied.ok : null}
                              onCopy={(names) => void copy(t.id, names)}
                            />
                          </td>
                        </tr>
                      )}
                    </Fragment>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </section>

        {/* 이번 주 내 마감 */}
        <section className="surface overflow-hidden">
          <div className="border-b border-zinc-100 px-5 py-4">
            <h2 className="text-[15px] font-semibold">이번 주 내 마감</h2>
            <p className="text-[13px] text-zinc-500">
              아직 완료하지 않은 Todo · {formatDue(d.weekEnd - 60_000).replace(/ \d\d:\d\d$/, "")}까지
            </p>
          </div>
          {d.dueThisWeek.length === 0 ? (
            <p className="px-5 py-10 text-center text-sm text-zinc-500">이번 주에 마감인 할 일이 없어요.</p>
          ) : (
            <ul className="divide-y divide-zinc-100">
              {d.dueThisWeek.map((p) => (
                <li key={p.id}>
                  <Link
                    to={`/posts/${p.id}`}
                    className="flex items-center gap-3 px-5 py-3 hover:bg-zinc-50/80"
                  >
                    <div className="min-w-0 flex-1">
                      <p className="truncate font-medium">{p.title}</p>
                      <p className="text-[13px] text-zinc-500">
                        {p.author?.name ?? "시스템"} · 마감 {p.dueAt != null && formatDue(p.dueAt)}
                      </p>
                    </div>
                    <DueBadge dueAt={p.dueAt} status={p.status} />
                  </Link>
                </li>
              ))}
            </ul>
          )}
        </section>
      </div>
    </div>
  );
}

function TodoRow({ t, open, onToggle }: { t: PostSummary; open: boolean; onToggle: () => void }) {
  const pct = t.targetCount > 0 ? Math.round((t.doneCount / t.targetCount) * 100) : 0;
  const left = t.targetCount - t.doneCount;
  return (
    <tr
      className={cx("cursor-pointer transition-colors hover:bg-zinc-50/80", open && "bg-zinc-50/80")}
      onClick={onToggle}
    >
      <td className="px-5 py-3">
        <Link
          to={`/posts/${t.id}`}
          onClick={(e) => e.stopPropagation()}
          className="block truncate font-medium hover:text-brand-700 hover:underline"
        >
          {t.poll && (
            <span className="mr-1.5 rounded bg-violet-50 px-1.5 py-0.5 text-[11px] font-semibold text-violet-700">
              투표
            </span>
          )}
          {t.title}
        </Link>
        <p className="truncate text-[13px] text-zinc-500">
          {t.author?.name ?? "시스템"} · 등록 {formatShort(t.createdAt)}
        </p>
      </td>
      <td className="px-3 py-3 whitespace-nowrap">
        <div className="flex items-center gap-2">
          <span className="text-[13px] text-zinc-600">{t.dueAt != null ? formatDue(t.dueAt) : "-"}</span>
          <DueBadge dueAt={t.dueAt} status={t.status} />
        </div>
      </td>
      <td className="px-3 py-3">
        <div className="flex items-center gap-2.5">
          <span className="h-2 flex-1 overflow-hidden rounded-full bg-zinc-100">
            <span
              className={cx("block h-full rounded-full", pct === 100 ? "bg-emerald-500" : "bg-brand-500")}
              style={{ width: `${pct}%` }}
            />
          </span>
          <span className="w-24 text-right text-[13px] whitespace-nowrap tabular-nums">
            <b className="font-semibold">{pct}%</b>{" "}
            <span className="text-zinc-500">
              {t.doneCount}/{t.targetCount}
            </span>
          </span>
        </div>
      </td>
      <td className="px-3 py-3 text-right tabular-nums">
        {left > 0 ? (
          <b className="font-semibold text-red-600">{left}명</b>
        ) : (
          <span className="text-emerald-600">0</span>
        )}
      </td>
      <td className="px-5 py-3 text-right">
        <ChevronDown size={16} className={cx("inline text-zinc-400 transition", open && "rotate-180")} />
      </td>
    </tr>
  );
}

/** 완료자·미응답자 두 칸(대시보드 펼침). */
export function ResponseColumns({
  postId,
  copied,
  onCopy,
}: {
  postId: number;
  copied: boolean | null;
  onCopy: (names: string[]) => void;
}) {
  const q = useQuery({
    queryKey: ["responses", postId],
    queryFn: () => api<Responses>(`/api/posts/${postId}/responses`),
  });
  if (q.isPending) return <p className="text-sm text-zinc-500">불러오는 중…</p>;
  if (q.error) return <p className="text-sm text-red-600">{q.error.message}</p>;
  const { done, pending } = q.data;
  return (
    <div className="grid gap-4 md:grid-cols-2">
      <div className="rounded-xl bg-white p-4 ring-1 ring-zinc-900/5">
        <div className="mb-3 flex flex-wrap items-center gap-2">
          <h3 className="text-sm font-semibold text-red-700">미응답 {pending.length}명</h3>
          {pending.length > 0 && (
            <Button
              size="sm"
              variant="soft"
              className="ml-auto"
              onClick={() => onCopy(pending.map((x) => x.name))}
            >
              <Copy size={14} /> 이름 복사
            </Button>
          )}
        </div>
        {copied === true && (
          <p className="mb-2 text-[13px] text-emerald-600">복사했어요. 메신저에 붙여 넣으세요</p>
        )}
        {copied === false && (
          <p className="mb-2 text-[13px] text-red-600">복사하지 못했어요. 이름을 직접 골라 복사해 주세요</p>
        )}
        {pending.length === 0 ? (
          <p className="text-[13px] text-zinc-400">모두 완료했어요 🎉</p>
        ) : (
          <div className="flex flex-wrap gap-1.5">
            {pending.map((x) => (
              <span
                key={x.id}
                className="inline-flex items-center gap-1.5 rounded-full bg-zinc-50 py-0.5 pr-2.5 pl-0.5 text-[13px] ring-1 ring-zinc-200"
                title={`${x.id}${x.group ? " · " + x.group : ""}`}
              >
                <Avatar name={x.name} size="sm" />
                {x.name}
              </span>
            ))}
          </div>
        )}
      </div>
      <div className="rounded-xl bg-white p-4 ring-1 ring-zinc-900/5">
        <h3 className="mb-3 text-sm font-semibold text-emerald-700">완료 {done.length}명</h3>
        {done.length === 0 ? (
          <p className="text-[13px] text-zinc-400">아직 완료한 사람이 없어요</p>
        ) : (
          <ul className="max-h-64 space-y-2 overflow-y-auto">
            {done.map((x) => (
              <li key={x.id} className="flex items-start gap-2 text-[13px]">
                <Avatar name={x.name} size="sm" />
                <div className="min-w-0">
                  <span className="font-medium">{x.name}</span>{" "}
                  <span className="text-zinc-400">{x.respondedAt && formatTime(x.respondedAt)}</span>
                  {x.memo && <p className="text-zinc-600">“{x.memo}”</p>}
                </div>
              </li>
            ))}
          </ul>
        )}
      </div>
    </div>
  );
}
