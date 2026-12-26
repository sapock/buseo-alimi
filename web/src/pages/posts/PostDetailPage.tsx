import { useEffect, useRef, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Link, useLocation, useNavigate, useParams } from "react-router";
import {
  AlertTriangle,
  ArrowLeft,
  CalendarClock,
  CheckCircle2,
  ExternalLink,
  MoreHorizontal,
  Pencil,
  RotateCcw,
  Trash2,
  Users,
  X,
} from "lucide-react";

import { api, ApiError, send, type FailedImage, type Person, type PostView } from "../../api/client";
import { CategoryChip, DueBadge, StatusChip } from "../../components/PostBits";
import { Avatar, Button, buttonClass, inputBase, Notice } from "../../components/ui";
import { formatDue, fromInputs, toInputs } from "../../lib/due";
import { formatTime } from "../../lib/format";

type Act = { method: "POST" | "PATCH" | "DELETE"; path: string; body?: unknown };

export function PostDetailPage() {
  const { id } = useParams();
  const location = useLocation();
  const navigate = useNavigate();
  const qc = useQueryClient();
  const [failed, setFailed] = useState<FailedImage[]>(
    () => (location.state as { failedImages?: FailedImage[] } | null)?.failedImages ?? [],
  );
  const q = useQuery({ queryKey: ["post", Number(id)], queryFn: () => api<PostView>(`/api/posts/${id}`) });

  const act = useMutation({
    mutationFn: (a: Act) => send<PostView | undefined>(a.method, `/api/posts/${id}${a.path}`, a.body),
    onSuccess: (r, a) => {
      qc.invalidateQueries({ queryKey: ["posts"] });
      if (a.method === "DELETE") {
        qc.removeQueries({ queryKey: ["post", Number(id)] });
        navigate("/", { replace: true });
      } else if (r) qc.setQueryData(["post", Number(id)], r);
    },
  });

  if (q.isPending) return <p className="text-sm text-zinc-500">불러오는 중…</p>;
  if (q.error) {
    return (
      <div className="space-y-3">
        <BackLink />
        <Notice tone="gray">{q.error.message}</Notice>
      </div>
    );
  }
  const { post: p, canEdit } = q.data;
  const trashed = p.status === "trashed";

  return (
    <article className="mx-auto max-w-3xl space-y-5">
      <div className="flex items-center justify-between gap-2">
        <BackLink />
        {canEdit && !trashed && <Actions id={p.id} status={p.status} onAct={act.mutate} />}
      </div>

      {failed.length > 0 && (
        <Notice tone="amber" icon={<AlertTriangle size={17} />}>
          <div className="flex items-start justify-between gap-2">
            <p>
              <b>이미지 {failed.length}개를 가져오지 못했어요.</b> 메일에서 그 이미지를{" "}
              <b>오른쪽 클릭 → 이미지 복사</b>한 뒤, 수정에서 붙여 넣어 주세요.
            </p>
            <button
              type="button"
              aria-label="닫기"
              onClick={() => setFailed([])}
              className="text-amber-700/70 hover:text-amber-900"
            >
              <X size={16} />
            </button>
          </div>
          <ul className="mt-1.5 space-y-0.5 text-[13px] text-amber-800/80">
            {failed.slice(0, 5).map((f, i) => (
              <li key={i} className="break-all">
                {f.src} — {f.reason}
              </li>
            ))}
          </ul>
        </Notice>
      )}

      {trashed && (
        <Notice tone="gray" icon={<Trash2 size={17} />}>
          <div className="flex flex-wrap items-center justify-between gap-2">
            <span>
              휴지통에 있는 글이에요({p.trashedAt && formatTime(p.trashedAt)}). 대상자에게는 보이지 않아요.
            </span>
            <Button
              variant="primary"
              size="sm"
              onClick={() => act.mutate({ method: "POST", path: "/restore" })}
            >
              <RotateCcw size={14} /> 되살리기
            </Button>
          </div>
        </Notice>
      )}

      <div className="surface overflow-hidden">
        <header className="space-y-4 p-5 sm:p-7">
          <div className="flex flex-wrap items-center gap-1.5">
            <CategoryChip category={p.category} />
            <StatusChip status={p.status} />
            <DueBadge dueAt={p.dueAt} status={p.status} />
          </div>
          <h1 className="text-[22px] font-bold leading-snug tracking-tight break-words sm:text-[26px]">
            {p.title}
          </h1>
          <div className="flex items-center gap-2.5">
            <Avatar name={p.author?.name ?? "시"} />
            <div className="text-sm leading-tight">
              <p className="font-medium">{p.author?.name ?? "시스템"}</p>
              <p className="text-[13px] text-zinc-500">
                {formatTime(p.createdAt)}
                {p.updatedAt - p.createdAt > 60_000 && ` · 고침 ${formatTime(p.updatedAt)}`}
              </p>
            </div>
          </div>
        </header>

        <dl className="grid gap-px border-y border-zinc-100 bg-zinc-100 sm:grid-cols-2">
          <Meta icon={<CalendarClock size={16} />} label="마감">
            <DueRow
              dueAt={p.dueAt}
              canEdit={canEdit && !trashed}
              required={p.category === "todo"}
              onSave={(dueAt) => act.mutate({ method: "PATCH", path: "/due", body: { dueAt } })}
            />
          </Meta>
          <Meta icon={<Users size={16} />} label="대상">
            {p.targetType === "all" && p.targets.length === 0 ? (
              "부서 전체"
            ) : (
              <Targets people={p.targets} all={p.targetType === "all"} />
            )}
          </Meta>
          {p.editors.length > 0 && (
            <Meta icon={<Pencil size={16} />} label="공동 담당">
              {p.editors.map((e) => e.name).join(", ")}
            </Meta>
          )}
        </dl>

        {p.links.length > 0 && (
          <div className="flex flex-wrap gap-2 border-b border-zinc-100 px-5 py-4 sm:px-7">
            {p.links.map((l, i) => (
              <a
                key={i}
                href={l.url}
                target="_blank"
                rel="noopener noreferrer"
                className="inline-flex max-w-full items-center gap-1.5 truncate rounded-lg bg-brand-50 px-3 py-1.5 text-sm font-medium text-brand-700 transition hover:bg-brand-100"
              >
                <ExternalLink size={14} /> <span className="truncate">{l.label || l.url}</span>
              </a>
            ))}
          </div>
        )}

        <div className="p-5 sm:p-7">
          {p.bodyHtml ? (
            <div className="prose-body overflow-x-auto" dangerouslySetInnerHTML={{ __html: p.bodyHtml }} />
          ) : (
            <p className="text-sm text-zinc-400">본문 없음</p>
          )}
        </div>
      </div>

      {act.error && (
        <Notice tone="red">{act.error instanceof ApiError ? act.error.message : String(act.error)}</Notice>
      )}

      {p.category === "todo" && (
        <p className="text-center text-[13px] text-zinc-400">
          '완료했어요' 응답과 응답 현황은 다음 단계(3단계)에서 이 아래에 생겨요.
        </p>
      )}
    </article>
  );
}

function BackLink() {
  return (
    <Link
      to="/"
      className="inline-flex items-center gap-1 text-sm font-medium text-zinc-500 hover:text-zinc-900"
    >
      <ArrowLeft size={16} /> 목록
    </Link>
  );
}

function Meta({
  icon,
  label,
  children,
}: {
  icon: React.ReactNode;
  label: string;
  children: React.ReactNode;
}) {
  return (
    <div className="flex gap-3 bg-white px-5 py-3.5 sm:px-7">
      <span className="mt-0.5 text-zinc-400">{icon}</span>
      <div className="min-w-0 flex-1">
        <dt className="text-xs font-medium text-zinc-500">{label}</dt>
        <dd className="mt-0.5 text-sm">{children}</dd>
      </div>
    </div>
  );
}

function Targets({ people, all }: { people: Person[]; all: boolean }) {
  const [open, setOpen] = useState(false);
  const names = people.map((t) => t.name);
  return (
    <span>
      {all && <span className="text-zinc-500">부서 전체(완료 때 고정) · </span>}
      <b className="font-semibold">{names.length}명</b> —{" "}
      {open ? names.join(", ") : names.slice(0, 4).join(", ")}
      {names.length > 4 && (
        <button type="button" className="ml-1 font-medium text-brand-600" onClick={() => setOpen((o) => !o)}>
          {open ? "접기" : `외 ${names.length - 4}명`}
        </button>
      )}
    </span>
  );
}

function DueRow({
  dueAt,
  canEdit,
  required,
  onSave,
}: {
  dueAt: number | null;
  canEdit: boolean;
  required: boolean;
  onSave: (dueAt: number | null) => void;
}) {
  const [editing, setEditing] = useState(false);
  const [date, setDate] = useState("");
  const [time, setTime] = useState("");
  if (!editing) {
    return (
      <span className="inline-flex flex-wrap items-center gap-2">
        {dueAt != null ? formatDue(dueAt) : <span className="text-zinc-500">없음</span>}
        {canEdit && (
          <button
            type="button"
            className="text-[13px] font-medium text-brand-600 hover:text-brand-800"
            onClick={() => {
              const v = toInputs(dueAt);
              setDate(v.date);
              setTime(v.time);
              setEditing(true);
            }}
          >
            바꾸기
          </button>
        )}
      </span>
    );
  }
  const next = fromInputs(date, time);
  return (
    <span className="mt-1 flex flex-wrap items-center gap-2">
      <input
        type="date"
        value={date}
        onChange={(e) => setDate(e.target.value)}
        aria-label="마감 날짜"
        className={inputBase + " h-9 w-40"}
      />
      <input
        type="time"
        value={time}
        onChange={(e) => setTime(e.target.value)}
        aria-label="마감 시각"
        className={inputBase + " h-9 w-32"}
      />
      <Button
        variant="primary"
        size="sm"
        disabled={required && next == null}
        onClick={() => {
          onSave(next);
          setEditing(false);
        }}
      >
        저장
      </Button>
      <Button size="sm" variant="ghost" onClick={() => setEditing(false)}>
        취소
      </Button>
    </span>
  );
}

function Actions({ id, status, onAct }: { id: number; status: string; onAct: (a: Act) => void }) {
  const [open, setOpen] = useState(false);
  const ref = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (!open) return;
    const close = (e: MouseEvent) => !ref.current?.contains(e.target as Node) && setOpen(false);
    document.addEventListener("mousedown", close);
    return () => document.removeEventListener("mousedown", close);
  }, [open]);
  const toggleDone = () =>
    onAct({ method: "POST", path: "/status", body: { status: status === "open" ? "done" : "open" } });
  const trash = () => {
    if (window.confirm("이 글을 휴지통으로 옮길까요? 30일 안에는 되살릴 수 있어요."))
      onAct({ method: "DELETE", path: "" });
  };
  return (
    <div ref={ref} className="relative flex items-center gap-2">
      <Link to={`/posts/${id}/edit`} className={buttonClass("secondary", "sm")}>
        <Pencil size={14} /> 수정
      </Link>
      <span className="hidden sm:contents">
        <Button size="sm" onClick={toggleDone}>
          {status === "open" ? <CheckCircle2 size={14} /> : <RotateCcw size={14} />}
          {status === "open" ? "완료 처리" : "다시 열기"}
        </Button>
      </span>
      <Button
        size="sm"
        variant="ghost"
        aria-label="더 보기"
        aria-expanded={open}
        onClick={() => setOpen((o) => !o)}
      >
        <MoreHorizontal size={18} />
      </Button>
      {open && (
        <div className="absolute top-full right-0 z-10 mt-2 w-44 rounded-xl bg-white p-1.5 shadow-xl ring-1 ring-zinc-900/10">
          <button
            type="button"
            onClick={() => {
              setOpen(false);
              toggleDone();
            }}
            className="flex w-full items-center gap-2 rounded-lg px-2.5 py-2 text-sm text-zinc-700 hover:bg-zinc-50 sm:hidden"
          >
            {status === "open" ? <CheckCircle2 size={16} /> : <RotateCcw size={16} />}
            {status === "open" ? "완료 처리" : "다시 열기"}
          </button>
          <button
            type="button"
            onClick={() => {
              setOpen(false);
              trash();
            }}
            className="flex w-full items-center gap-2 rounded-lg px-2.5 py-2 text-sm text-red-600 hover:bg-red-50"
          >
            <Trash2 size={16} /> 삭제
          </button>
        </div>
      )}
    </div>
  );
}
