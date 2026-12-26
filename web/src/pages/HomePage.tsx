import { useState } from "react";
import { Link } from "react-router";
import { AlertTriangle, CalendarRange, ListTodo, Megaphone, Trash2 } from "lucide-react";

import { Card, Segmented, cx } from "../components/ui";
import { useMe } from "../hooks/useMe";
import { dday } from "../lib/due";
import { PostRows, usePosts } from "./posts/PostListPage";

type Filter = "all" | "todo" | "notice" | "done";

export function HomePage() {
  const { data: me } = useMe();
  const [filter, setFilter] = useState<Filter>("all");
  const list = usePosts();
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

  const posts = list.data ?? [];
  const open = posts.filter((p) => p.status === "open");
  const weekEnd = Date.now() + 7 * 24 * 3600 * 1000;
  const stats = [
    {
      label: "진행 중 Todo",
      value: open.filter((p) => p.category === "todo" && p.mine).length,
      icon: ListTodo,
      tone: "text-violet-600 bg-violet-50",
      on: () => setFilter("todo"),
    },
    {
      label: "마감 지남",
      value: open.filter((p) => dday(p.dueAt).tone === "overdue").length,
      icon: AlertTriangle,
      tone: "text-red-600 bg-red-50",
      on: () => setFilter("all"),
    },
    {
      label: "7일 안 마감",
      value: open.filter((p) => p.dueAt != null && p.dueAt >= Date.now() && p.dueAt <= weekEnd).length,
      icon: CalendarRange,
      tone: "text-amber-600 bg-amber-50",
      on: () => setFilter("all"),
    },
    {
      label: "공지",
      value: open.filter((p) => p.category === "notice").length,
      icon: Megaphone,
      tone: "text-sky-600 bg-sky-50",
      on: () => setFilter("notice"),
    },
  ];
  const shown = posts.filter((p) =>
    filter === "done"
      ? p.status !== "open"
      : p.status === "open" && (filter === "all" || p.category === filter),
  );
  const today = new Date().toLocaleDateString("ko-KR", { month: "long", day: "numeric", weekday: "long" });

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <p className="text-sm font-medium text-zinc-500">{today}</p>
          <h1 className="mt-1 text-2xl font-bold tracking-tight sm:text-[28px]">
            안녕하세요, {me.member?.name ?? "관리자"}님
          </h1>
        </div>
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
              <span className="block text-2xl font-bold leading-none tracking-tight tabular-nums">
                {list.isPending ? "–" : s.value}
              </span>
              <span className="mt-1 block text-[13px] text-zinc-500">{s.label}</span>
            </span>
          </button>
        ))}
      </div>

      <div className="space-y-3">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <Segmented
            label="보기"
            value={filter}
            onChange={setFilter}
            options={[
              ["all", "진행 중"],
              ["todo", "Todo"],
              ["notice", "공지"],
              ["done", "완료"],
            ]}
          />
          <Link
            to="/trash"
            className="inline-flex items-center gap-1 text-sm text-zinc-500 hover:text-zinc-900"
          >
            <Trash2 size={15} /> 휴지통
          </Link>
        </div>
        {list.isPending ? (
          <p className="text-sm text-zinc-500">불러오는 중…</p>
        ) : list.error ? (
          <p className="text-sm text-red-700">{list.error.message}</p>
        ) : (
          <PostRows
            posts={shown}
            empty={
              posts.length === 0
                ? "아직 글이 없어요. '새 글'로 첫 글을 써 보세요."
                : "여기에 해당하는 글이 없어요."
            }
          />
        )}
      </div>
    </div>
  );
}
