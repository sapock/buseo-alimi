import { useEffect, useState } from "react";
import { Link, useSearchParams } from "react-router";
import {
  AlertTriangle,
  ArrowDownUp,
  CalendarRange,
  ListTodo,
  Megaphone,
  Search,
  Trash2,
  X,
  Archive,
} from "lucide-react";

import { Card, Notice, Segmented, cx } from "../components/ui";
import { useMe } from "../hooks/useMe";
import { dday } from "../lib/due";
import { isNew } from "../lib/seen";
import { PostRows, usePosts, type ListParams } from "./posts/PostListPage";

const PAGE = 30;

type View = NonNullable<ListParams["view"]>;
type Sort = NonNullable<ListParams["sort"]>;
type Status = NonNullable<ListParams["status"]>;
type Cat = NonNullable<ListParams["category"]>;

/** 주소(?view=...)에 목록 조건을 담아, 글을 보고 돌아와도 그대로 있게 해요. */
function useListParams() {
  const [sp, setSp] = useSearchParams();
  const view = (sp.get("view") as View) || "mine";
  const p: ListParams = {
    view,
    category: (sp.get("category") as Cat) || "",
    status: (sp.get("status") as Status | null) ?? (view === "mine" ? "open" : ""),
    pending: sp.get("pending") === "1",
    overdue: sp.get("overdue") === "1",
    q: sp.get("q") || "",
    sort: (sp.get("sort") as Sort) || "due",
  };
  const set = (patch: Partial<ListParams>) => {
    const next = { ...p, ...patch };
    const out = new URLSearchParams();
    if (next.view !== "mine") out.set("view", next.view!);
    if (next.category) out.set("category", next.category);
    const defStatus = next.view === "mine" ? "open" : "";
    if (next.status !== defStatus) out.set("status", next.status ?? "");
    if (next.pending) out.set("pending", "1");
    if (next.overdue) out.set("overdue", "1");
    if (next.q) out.set("q", next.q);
    if (next.sort !== "due") out.set("sort", next.sort!);
    setSp(out, { replace: true });
  };
  return [p, set] as const;
}

export function HomePage() {
  const { data: me } = useMe();
  const [params, setParams] = useListParams();
  const [limit, setLimit] = useState(PAGE);
  const [q, setQ] = useState(params.q ?? "");
  const list = usePosts({ ...params, limit });
  // 숫자 카드용: 나를 대상으로 한 진행 중 글 전체
  const mine = usePosts({ view: "mine", status: "open", limit: 200 });

  // 조건이 바뀌면 첫 쪽부터
  const key = JSON.stringify(params);
  useEffect(() => setLimit(PAGE), [key]);
  // 검색은 입력이 멈추면
  useEffect(() => {
    const t = setTimeout(() => q !== params.q && setParams({ q: q.trim() }), 300);
    return () => clearTimeout(t);
  }, [q]); // eslint-disable-line react-hooks/exhaustive-deps

  if (!me) return null;

  if (me.setup && !me.member) {
    return (
      <div className="space-y-6">
        <h1 className="text-2xl font-bold tracking-tight">처음 설정</h1>
        <Card title="이렇게 시작해요">
          <ol className="list-decimal space-y-2 pl-5 text-sm text-zinc-700">
            <li>
              <Link to="/admin/members" className="font-medium text-brand-600 underline">
                관리 › 부서원
              </Link>
              에서 <b>빈 양식 내려받기</b> → 이름·ID·IP를 채워 <b>엑셀 올리기</b>
            </li>
            <li>명단에서 관리자를 한 명 이상 지정 (관리자 칸 체크)</li>
            <li>
              위쪽 <b>ID로 들어가기</b>에서 관리자 ID로 들어가기 — 관리자가 생기면 이 PC를 관리자로 보지
              않아요
            </li>
          </ol>
        </Card>
      </div>
    );
  }

  const my = mine.data?.items ?? [];
  const pendingTodos = my.filter((p) => p.category === "todo" && !p.myRespondedAt);
  const overdue = pendingTodos.filter((p) => dday(p.dueAt).tone === "overdue");
  const weekEnd = Date.now() + 7 * 24 * 3600 * 1000;
  const newNotices = my.filter((p) => p.category === "notice" && isNew(p, me.member?.id));
  const stats = [
    {
      label: "남은 할 일",
      value: pendingTodos.length,
      icon: ListTodo,
      tone: "text-violet-600 bg-violet-50",
      on: () => setParams({ view: "mine", category: "todo", status: "open", pending: true, overdue: false }),
    },
    {
      label: "마감 지남",
      value: overdue.length,
      icon: AlertTriangle,
      tone: "text-red-600 bg-red-50",
      on: () => setParams({ view: "mine", category: "todo", status: "open", pending: true, overdue: true }),
    },
    {
      label: "7일 안 마감",
      value: pendingTodos.filter((p) => p.dueAt != null && p.dueAt >= Date.now() && p.dueAt <= weekEnd)
        .length,
      icon: CalendarRange,
      tone: "text-amber-600 bg-amber-50",
      on: () => setParams({ view: "mine", category: "todo", status: "open", pending: true, overdue: false }),
    },
    {
      label: newNotices.length > 0 ? "새 공지" : "진행 중 공지",
      value: newNotices.length || my.filter((p) => p.category === "notice").length,
      icon: Megaphone,
      tone: "text-sky-600 bg-sky-50",
      on: () =>
        setParams({ view: "mine", category: "notice", status: "open", pending: false, overdue: false }),
    },
  ];
  const today = new Date().toLocaleDateString("ko-KR", { month: "long", day: "numeric", weekday: "long" });
  const items = list.data?.items ?? [];
  const total = list.data?.total ?? 0;
  const filtered =
    params.category ||
    params.pending ||
    params.overdue ||
    params.q ||
    params.status !== (params.view === "mine" ? "open" : "");

  return (
    <div className="space-y-6">
      <div>
        <p className="text-sm font-medium text-zinc-500">{today}</p>
        <h1 className="mt-1 text-2xl font-bold tracking-tight sm:text-[28px]">
          안녕하세요, {me.member?.name ?? "관리자"}님
        </h1>
      </div>

      <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
        {stats.map((s) => (
          <button
            key={s.label}
            type="button"
            onClick={s.on}
            className="surface flex items-center gap-3 p-4 text-left transition hover:ring-zinc-900/10"
          >
            <span className={cx("inline-flex h-10 w-10 items-center justify-center rounded-xl", s.tone)}>
              <s.icon size={20} />
            </span>
            <span>
              <span className="block text-2xl leading-none font-bold tracking-tight tabular-nums">
                {mine.isPending ? "–" : s.value}
              </span>
              <span className="mt-1 block text-[13px] text-zinc-500">{s.label}</span>
            </span>
          </button>
        ))}
      </div>

      {overdue.length > 0 && !params.overdue && (
        <button
          type="button"
          className="block w-full text-left"
          onClick={() =>
            setParams({ view: "mine", category: "todo", status: "open", pending: true, overdue: true })
          }
        >
          <Notice tone="red" icon={<AlertTriangle size={17} />}>
            <b>마감이 지난 할 일이 {overdue.length}개 있어요.</b>{" "}
            {overdue
              .slice(0, 2)
              .map((p) => p.title)
              .join(", ")}
            {overdue.length > 2 && ` 외 ${overdue.length - 2}개`} — 눌러서 보기
          </Notice>
        </button>
      )}

      <div className="space-y-3">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <Segmented
            label="보기"
            value={params.view!}
            onChange={(v) =>
              setParams({ view: v, status: v === "mine" ? "open" : "", pending: false, overdue: false })
            }
            options={[
              ["mine", "내 할 일"],
              ["all", "전체 글"],
              ["authored", "내가 쓴 글"],
            ]}
          />
          <div className="flex items-center gap-4">
            <Link
              to="/archive"
              className="inline-flex items-center gap-1 text-sm text-zinc-500 hover:text-zinc-900"
            >
              <Archive size={15} /> 보관함
            </Link>
            <Link
              to="/trash"
              className="inline-flex items-center gap-1 text-sm text-zinc-500 hover:text-zinc-900"
            >
              <Trash2 size={15} /> 휴지통
            </Link>
          </div>
        </div>

        <div className="surface flex flex-wrap items-center gap-2 p-2.5">
          <div className="relative min-w-0 flex-1 basis-full sm:basis-48">
            <Search
              size={15}
              className="pointer-events-none absolute top-1/2 left-3 -translate-y-1/2 text-zinc-400"
            />
            <input
              value={q}
              onChange={(e) => setQ(e.target.value)}
              placeholder="제목·본문 찾기"
              aria-label="찾기"
              className="h-9 w-full rounded-lg border-0 bg-zinc-100/70 pr-8 pl-9 text-sm placeholder:text-zinc-400 focus:bg-white focus:ring-2 focus:ring-brand-500 focus:outline-none"
            />
            {q && (
              <button
                type="button"
                aria-label="찾기 지우기"
                onClick={() => setQ("")}
                className="absolute top-1/2 right-2 -translate-y-1/2 text-zinc-400 hover:text-zinc-700"
              >
                <X size={15} />
              </button>
            )}
          </div>
          <div className="-mx-2.5 flex w-[calc(100%+1.25rem)] shrink-0 items-center gap-2 overflow-x-auto px-2.5 [scrollbar-width:none] sm:mx-0 sm:w-auto sm:px-0 [&>*]:shrink-0">
            <Select
              label="종류"
              value={params.category ?? ""}
              onChange={(v) => setParams({ category: v as Cat })}
              options={[
                ["", "모든 종류"],
                ["todo", "Todo"],
                ["notice", "공지"],
              ]}
            />
            <Select
              label="상태"
              value={params.status ?? ""}
              onChange={(v) => setParams({ status: v as Status })}
              options={[
                ["open", "진행 중"],
                ["done", "완료"],
                ["archived", "보관"],
                ["", "진행 중+완료"],
              ]}
            />
            <Select
              label="정렬"
              icon={<ArrowDownUp size={14} />}
              value={params.sort ?? "due"}
              onChange={(v) => setParams({ sort: v as Sort })}
              options={[
                ["due", "마감 가까운 순"],
                ["created_desc", "최근 등록 순"],
                ["created_asc", "오래된 등록 순"],
                ["updated", "최근 고친 순"],
              ]}
            />
            <Toggle on={!!params.pending} onClick={() => setParams({ pending: !params.pending })}>
              내 미완료만
            </Toggle>
            <Toggle on={!!params.overdue} onClick={() => setParams({ overdue: !params.overdue })}>
              마감 지남
            </Toggle>
            {filtered && (
              <button
                type="button"
                className="h-8 px-2 text-[13px] text-zinc-500 hover:text-zinc-900"
                onClick={() => {
                  setQ("");
                  setParams({
                    category: "",
                    status: params.view === "mine" ? "open" : "",
                    pending: false,
                    overdue: false,
                    q: "",
                  });
                }}
              >
                조건 지우기
              </button>
            )}
          </div>
        </div>

        {list.isPending ? (
          <p className="text-sm text-zinc-500">불러오는 중…</p>
        ) : list.error ? (
          <p className="text-sm text-red-700">{list.error.message}</p>
        ) : (
          <>
            <p className="px-1 text-[13px] text-zinc-500">
              {total}개{list.isFetching && " · 불러오는 중…"}
            </p>
            <div className={cx(list.isPlaceholderData && "opacity-60 transition-opacity")}>
              <PostRows
                posts={items}
                empty={
                  filtered
                    ? "조건에 맞는 글이 없어요."
                    : params.view === "mine"
                      ? "지금 나에게 온 글이 없어요."
                      : "아직 글이 없어요. '새 글'로 첫 글을 써 보세요."
                }
              />
            </div>
            {items.length < total && (
              <button
                type="button"
                onClick={() => setLimit((l) => l + PAGE)}
                className="surface w-full py-3 text-sm font-medium text-zinc-600 hover:text-zinc-900"
              >
                더 보기 ({total - items.length}개 남음)
              </button>
            )}
          </>
        )}
      </div>
    </div>
  );
}

function Select({
  label,
  value,
  onChange,
  options,
  icon,
}: {
  label: string;
  value: string;
  onChange: (v: string) => void;
  options: [string, string][];
  icon?: React.ReactNode;
}) {
  return (
    <label className="relative inline-flex h-8 items-center">
      {icon && <span className="pointer-events-none absolute left-2.5 text-zinc-400">{icon}</span>}
      <select
        aria-label={label}
        value={value}
        onChange={(e) => onChange(e.target.value)}
        className={cx(
          "h-8 cursor-pointer rounded-lg border-0 bg-zinc-100/70 pr-7 text-[13px] font-medium text-zinc-700 hover:bg-zinc-100 focus:ring-2 focus:ring-brand-500 focus:outline-none",
          icon ? "pl-7" : "pl-2.5",
        )}
      >
        {options.map(([v, t]) => (
          <option key={v} value={v}>
            {t}
          </option>
        ))}
      </select>
    </label>
  );
}

function Toggle({ on, onClick, children }: { on: boolean; onClick: () => void; children: React.ReactNode }) {
  return (
    <button
      type="button"
      aria-pressed={on}
      onClick={onClick}
      className={cx(
        "h-8 rounded-lg px-3 text-[13px] font-medium transition",
        on ? "bg-brand-600 text-white" : "bg-zinc-100/70 text-zinc-600 hover:bg-zinc-100",
      )}
    >
      {children}
    </button>
  );
}
