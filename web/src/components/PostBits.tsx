import { CheckCircle2, Megaphone, ListTodo, Vote } from "lucide-react";

import type { Category, PostStatus } from "../api/client";
import { dday } from "../lib/due";
import { Badge } from "./ui";

export function CategoryChip({ category, poll }: { category: Category; poll?: boolean }) {
  if (category === "todo" && poll)
    return (
      <Badge tone="violet">
        <Vote size={12} strokeWidth={2.5} /> 투표
      </Badge>
    );
  return category === "todo" ? (
    <Badge tone="violet">
      <ListTodo size={12} strokeWidth={2.5} /> Todo
    </Badge>
  ) : (
    <Badge tone="sky">
      <Megaphone size={12} strokeWidth={2.5} /> 공지
    </Badge>
  );
}

/** 목록 왼쪽 큰 아이콘. */
export function CategoryIcon({
  category,
  muted,
  poll,
}: {
  category: Category;
  muted?: boolean;
  poll?: boolean;
}) {
  const Icon = category === "todo" ? (poll ? Vote : ListTodo) : Megaphone;
  const color = muted
    ? "bg-zinc-100 text-zinc-400"
    : category === "todo"
      ? "bg-violet-50 text-violet-600 ring-violet-600/10"
      : "bg-sky-50 text-sky-600 ring-sky-600/10";
  return (
    <span
      className={`inline-flex h-10 w-10 shrink-0 items-center justify-center rounded-xl ring-1 ring-inset ring-transparent ${color}`}
    >
      <Icon size={19} />
    </span>
  );
}

export function DueBadge({ dueAt, status }: { dueAt: number | null; status: PostStatus }) {
  if (dueAt == null) return null;
  const d = dday(dueAt);
  if (status !== "open") return <Badge tone="gray">{d.label}</Badge>;
  const tone = ({ overdue: "red", soon: "amber", normal: "gray", none: "gray" } as const)[d.tone];
  return <Badge tone={tone}>{d.label}</Badge>;
}

export function StatusChip({ status }: { status: PostStatus }) {
  if (status === "open") return null;
  if (status === "done")
    return (
      <Badge tone="green">
        <CheckCircle2 size={12} strokeWidth={2.5} /> 완료
      </Badge>
    );
  return <Badge tone="gray">{status === "archived" ? "보관" : "휴지통"}</Badge>;
}
