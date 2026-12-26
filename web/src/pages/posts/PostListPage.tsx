import { useQuery } from "@tanstack/react-query";
import { Link } from "react-router";

import { api, type PostSummary } from "../../api/client";
import { CategoryChip, DueBadge, StatusChip } from "../../components/PostBits";
import { formatDue } from "../../lib/due";

/** 글 목록(2단계: 볼 수 있는 글 전체. 필터·정렬은 3단계). */
export function PostList({ trash = false }: { trash?: boolean }) {
  const list = useQuery({
    queryKey: ["posts", { trash }],
    queryFn: () => api<PostSummary[]>(`/api/posts${trash ? "?trash=1" : ""}`),
  });
  if (list.isPending) return <p className="text-sm text-slate-500">불러오는 중…</p>;
  if (list.error) return <p className="text-sm text-red-700">{list.error.message}</p>;
  if (list.data.length === 0) {
    return (
      <p className="rounded-xl border border-dashed border-slate-300 bg-white p-8 text-center text-sm text-slate-500">
        {trash ? "휴지통이 비어 있어요." : "아직 글이 없어요. 오른쪽 위 '+ 새 글'로 첫 글을 써 보세요."}
      </p>
    );
  }
  return (
    <ul className="divide-y divide-slate-100 overflow-hidden rounded-xl border border-slate-200 bg-white shadow-sm">
      {list.data.map((p) => (
        <li key={p.id}>
          <Link
            to={`/posts/${p.id}`}
            className={`flex flex-wrap items-center gap-x-2 gap-y-1 px-4 py-3 hover:bg-slate-50 ${p.status !== "open" && !trash ? "opacity-60" : ""}`}
          >
            <CategoryChip category={p.category} />
            <span className="min-w-0 flex-1 truncate font-medium">{p.title}</span>
            <StatusChip status={trash ? "open" : p.status} />
            <DueBadge dueAt={p.dueAt} status={p.status} />
            {p.dueAt != null && (
              <span className="hidden text-xs text-slate-500 sm:inline">{formatDue(p.dueAt)}</span>
            )}
            <span className="w-16 truncate text-right text-sm text-slate-500">
              {p.author?.name ?? "시스템"}
            </span>
          </Link>
        </li>
      ))}
    </ul>
  );
}

export function TrashPage() {
  return (
    <div className="space-y-4">
      <div className="flex items-center justify-between">
        <h1 className="text-2xl font-bold">휴지통</h1>
        <Link to="/" className="text-sm text-slate-500 underline">
          목록으로
        </Link>
      </div>
      <p className="text-sm text-slate-600">
        내가 쓰거나 담당한 글 중 지운 글이에요(관리자는 모든 글). 30일이 지나면 완전히 지워져요. 글을 열어
        <b> 되살리기</b>를 누르면 돌아와요.
      </p>
      <PostList trash />
    </div>
  );
}
