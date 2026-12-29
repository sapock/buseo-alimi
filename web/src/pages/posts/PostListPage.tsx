import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { Link } from "react-router";
import { ArrowLeft, CalendarClock, Check, Clock, Inbox, Trash2 } from "lucide-react";

import { api, type PostList, type PostSummary } from "../../api/client";
import { CategoryIcon, DueBadge, StatusChip } from "../../components/PostBits";
import { Badge, cx } from "../../components/ui";
import { useMe } from "../../hooks/useMe";
import { dday, formatDue, formatShort } from "../../lib/due";
import { formatTime } from "../../lib/format";
import { isNew } from "../../lib/seen";

/** 목록 조건(서버 GET /api/posts 쿼리와 같아요). */
export interface ListParams {
  trash?: boolean;
  view?: "mine" | "all" | "authored";
  category?: "" | "notice" | "todo";
  status?: "" | "open" | "done" | "archived";
  pending?: boolean;
  overdue?: boolean;
  q?: string;
  sort?: "due" | "created_desc" | "created_asc" | "updated";
  limit?: number;
}

export function listQuery(p: ListParams) {
  const qs = new URLSearchParams();
  for (const [k, v] of Object.entries(p)) {
    if (v === undefined || v === "" || v === false) continue;
    qs.set(k, v === true ? "1" : String(v));
  }
  const s = qs.toString();
  return `/api/posts${s ? "?" + s : ""}`;
}

export function usePosts(p: ListParams) {
  return useQuery({
    queryKey: ["posts", p],
    queryFn: () => api<PostList>(listQuery(p)),
    placeholderData: keepPreviousData,
  });
}

/** Todo 완료 현황 작은 막대. */
export function ProgressMini({ done, total }: { done: number; total: number }) {
  const pct = total > 0 ? Math.round((done / total) * 100) : 0;
  return (
    <span className="inline-flex items-center gap-1.5" title={`대상 ${total}명 중 ${done}명 완료`}>
      <span className="h-1.5 w-12 overflow-hidden rounded-full bg-zinc-200">
        <span
          className={cx("block h-full rounded-full", pct === 100 ? "bg-emerald-500" : "bg-brand-500")}
          style={{ width: `${pct}%` }}
        />
      </span>
      <span className="tabular-nums">
        완료 {done}/{total}
      </span>
    </span>
  );
}

/** 글 목록 행들. */
export function PostRows({
  posts,
  trash = false,
  empty,
}: {
  posts: PostSummary[];
  trash?: boolean;
  empty: string;
}) {
  const { data: me } = useMe();
  if (posts.length === 0) {
    return (
      <div className="surface flex flex-col items-center gap-3 px-6 py-14 text-center">
        <span className="inline-flex h-12 w-12 items-center justify-center rounded-2xl bg-zinc-100 text-zinc-400">
          <Inbox size={24} />
        </span>
        <p className="text-sm text-zinc-500">{empty}</p>
      </div>
    );
  }
  return (
    <ul className="surface divide-y divide-zinc-100 overflow-hidden">
      {posts.map((p) => {
        const closed = p.status !== "open" && !trash;
        const overdue = p.status === "open" && dday(p.dueAt).tone === "overdue";
        const fresh = !trash && isNew(p, me?.member?.id);
        const isTodo = p.category === "todo";
        return (
          <li key={p.id} className="relative">
            {overdue && !p.myRespondedAt && <span className="absolute inset-y-0 left-0 w-[3px] bg-red-500" />}
            <Link
              to={`/posts/${p.id}`}
              className="flex items-center gap-3.5 px-4 py-3.5 transition-colors hover:bg-zinc-50/80 sm:px-5"
            >
              <CategoryIcon category={p.category} muted={closed} poll={p.poll} />
              <div className="min-w-0 flex-1">
                <div className="flex items-center gap-2">
                  {fresh && (
                    <span
                      className="h-2 w-2 shrink-0 rounded-full bg-brand-500"
                      aria-label="새 글"
                      title="새 글"
                    />
                  )}
                  <span
                    className={cx(
                      "truncate text-[15px] font-semibold tracking-tight",
                      closed && "text-zinc-400",
                    )}
                  >
                    {p.title}
                  </span>
                  {!trash && <StatusChip status={p.status} />}
                  {p.source === "merge_master" && <Badge tone="gray">merge-master</Badge>}
                </div>
                <div className="mt-1 flex flex-wrap items-center gap-x-2 gap-y-0.5 text-[13px] text-zinc-500">
                  <span>{p.author?.name ?? "시스템"}</span>
                  <span className="text-zinc-300">·</span>
                  <span className="inline-flex items-center gap-1" title={formatTime(p.createdAt)}>
                    <Clock size={13} className="text-zinc-400" />
                    등록 {formatShort(p.createdAt)}
                  </span>
                  {p.dueAt != null && (
                    <>
                      <span className="text-zinc-300">·</span>
                      <span className="inline-flex items-center gap-1">
                        <CalendarClock size={13} className="text-zinc-400" />
                        마감 {formatDue(p.dueAt)}
                      </span>
                    </>
                  )}
                  {isTodo && p.targetCount > 0 && (
                    <>
                      <span className="text-zinc-300">·</span>
                      <ProgressMini done={p.doneCount} total={p.targetCount} />
                    </>
                  )}
                  {p.targetType === "selected" && !isTodo && (
                    <>
                      <span className="text-zinc-300">·</span>
                      <span>{p.mine ? "나에게" : "일부 대상"}</span>
                    </>
                  )}
                </div>
              </div>
              {p.myRespondedAt ? (
                <Badge tone="green">
                  <Check size={12} strokeWidth={3} /> {p.poll ? "내 투표" : "내 완료"}
                </Badge>
              ) : (
                <DueBadge dueAt={p.dueAt} status={p.status} />
              )}
            </Link>
          </li>
        );
      })}
    </ul>
  );
}

export function TrashPage() {
  const list = usePosts({ trash: true, limit: 200 });
  return (
    <div className="space-y-6">
      <div>
        <Link to="/" className="inline-flex items-center gap-1 text-sm text-zinc-500 hover:text-zinc-900">
          <ArrowLeft size={15} /> 홈
        </Link>
        <h1 className="mt-2 flex items-center gap-2 text-2xl font-bold tracking-tight">
          <Trash2 size={22} className="text-zinc-400" /> 휴지통
        </h1>
        <p className="mt-1 text-sm text-zinc-500">
          내가 쓰거나 담당한 글 중 지운 글이에요(관리자는 모든 글). 30일이 지나면 완전히 지워져요.
        </p>
      </div>
      {list.isPending ? (
        <p className="text-sm text-zinc-500">불러오는 중…</p>
      ) : list.error ? (
        <p className="text-sm text-red-700">{list.error.message}</p>
      ) : (
        <PostRows posts={list.data.items} trash empty="휴지통이 비어 있어요." />
      )}
    </div>
  );
}
