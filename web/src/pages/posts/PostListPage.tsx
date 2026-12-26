import { useQuery } from "@tanstack/react-query";
import { Link } from "react-router";
import { ArrowLeft, CalendarClock, Inbox, Trash2 } from "lucide-react";

import { api, type PostSummary } from "../../api/client";
import { CategoryIcon, DueBadge, StatusChip } from "../../components/PostBits";
import { cx } from "../../components/ui";
import { dday, formatDue } from "../../lib/due";

export function usePosts(trash = false) {
  return useQuery({
    queryKey: ["posts", { trash }],
    queryFn: () => api<PostSummary[]>(`/api/posts${trash ? "?trash=1" : ""}`),
  });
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
        return (
          <li key={p.id} className="relative">
            {overdue && <span className="absolute inset-y-0 left-0 w-[3px] bg-red-500" />}
            <Link
              to={`/posts/${p.id}`}
              className="flex items-center gap-3.5 px-4 py-3.5 transition-colors hover:bg-zinc-50/80 sm:px-5"
            >
              <CategoryIcon category={p.category} muted={closed} />
              <div className="min-w-0 flex-1">
                <div className="flex items-center gap-2">
                  <span
                    className={cx(
                      "truncate text-[15px] font-semibold tracking-tight",
                      closed && "text-zinc-400",
                    )}
                  >
                    {p.title}
                  </span>
                  {!trash && <StatusChip status={p.status} />}
                </div>
                <div className="mt-1 flex flex-wrap items-center gap-x-2 gap-y-0.5 text-[13px] text-zinc-500">
                  <span>{p.author?.name ?? "시스템"}</span>
                  {p.dueAt != null && (
                    <>
                      <span className="text-zinc-300">·</span>
                      <span className="inline-flex items-center gap-1">
                        <CalendarClock size={13} className="text-zinc-400" />
                        {formatDue(p.dueAt)}
                      </span>
                    </>
                  )}
                  {p.targetType === "selected" && (
                    <>
                      <span className="text-zinc-300">·</span>
                      <span>{p.mine ? "나에게" : "일부 대상"}</span>
                    </>
                  )}
                </div>
              </div>
              <DueBadge dueAt={p.dueAt} status={p.status} />
            </Link>
          </li>
        );
      })}
    </ul>
  );
}

export function TrashPage() {
  const list = usePosts(true);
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
        <PostRows posts={list.data} trash empty="휴지통이 비어 있어요." />
      )}
    </div>
  );
}
