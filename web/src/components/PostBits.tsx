import type { Category, PostStatus } from "../api/client";
import { dday } from "../lib/due";

export function CategoryChip({ category }: { category: Category }) {
  return category === "todo" ? (
    <span className="shrink-0 rounded bg-violet-100 px-1.5 py-0.5 text-xs font-semibold text-violet-800">
      Todo
    </span>
  ) : (
    <span className="shrink-0 rounded bg-sky-100 px-1.5 py-0.5 text-xs font-semibold text-sky-800">공지</span>
  );
}

export function DueBadge({ dueAt, status }: { dueAt: number | null; status: PostStatus }) {
  if (dueAt == null) return null;
  if (status !== "open") return <span className="shrink-0 text-xs text-slate-400">{dday(dueAt).label}</span>;
  const d = dday(dueAt);
  const cls = {
    overdue: "bg-red-100 text-red-800",
    soon: "bg-orange-100 text-orange-800",
    normal: "bg-slate-100 text-slate-700",
    none: "",
  }[d.tone];
  return <span className={`shrink-0 rounded px-1.5 py-0.5 text-xs font-semibold ${cls}`}>{d.label}</span>;
}

export function StatusChip({ status }: { status: PostStatus }) {
  if (status === "open") return null;
  const label = { done: "완료", archived: "보관", trashed: "휴지통", open: "" }[status];
  return <span className="shrink-0 rounded bg-slate-200 px-1.5 py-0.5 text-xs text-slate-700">{label}</span>;
}
