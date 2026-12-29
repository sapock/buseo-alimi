import { useEffect, useRef, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Link, useLocation, useNavigate, useParams } from "react-router";
import {
  AlertTriangle,
  Archive,
  HardDriveDownload,
  ArrowLeft,
  CalendarClock,
  Check,
  Copy,
  FileSpreadsheet,
  CheckCircle2,
  ExternalLink,
  MoreHorizontal,
  Pencil,
  RotateCcw,
  Trash2,
  Users,
  X,
} from "lucide-react";

import {
  api,
  ApiError,
  send,
  type FailedImage,
  type MyResponse,
  type Person,
  type PostView,
  type Responses,
} from "../../api/client";
import { CategoryChip, DueBadge, StatusChip } from "../../components/PostBits";
import { PollBox } from "./PollBox";
import { Avatar, Badge, Button, buttonClass, cx, inputBase, Notice, Segmented } from "../../components/ui";
import { copyText } from "../../lib/clipboard";
import { formatDue, fromInputs, toInputs } from "../../lib/due";
import { formatTime } from "../../lib/format";
import { markOpened } from "../../lib/seen";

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
  useEffect(() => {
    if (q.data) markOpened(q.data.post.id);
  }, [q.data]);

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

  const backupNow = useMutation({
    mutationFn: () => send<{ path: string }>("POST", `/api/posts/${id}/backup`),
    onSettled: () => qc.invalidateQueries({ queryKey: ["post", Number(id)] }),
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
  const { post: p, canEdit, isTarget, progress, myResponse, backup, pollResult } = q.data;
  const archived = p.status === "archived";
  const trashed = p.status === "trashed";

  return (
    <article className="space-y-5">
      <div className="flex items-center justify-between gap-2">
        <BackLink />
        {canEdit && !trashed && (
          <Actions id={p.id} status={p.status} onAct={act.mutate} onBackup={() => backupNow.mutate()} />
        )}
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

      {archived && (
        <Notice tone="gray" icon={<Archive size={17} />}>
          보관함에 있는 글이에요({p.doneAt && `완료 ${formatTime(p.doneAt)}`}). 읽기만 할 수 있어요
          {canEdit && " — 고치려면 ⋯ › 다시 열기"}.
        </Notice>
      )}
      {backupNow.error && <Notice tone="red">{backupNow.error.message}</Notice>}
      {backupNow.data && (
        <Notice tone="green" icon={<CheckCircle2 size={17} />}>
          백업 파일을 다시 썼어요: <code className="break-all">{backupNow.data.path}</code>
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

      {act.error && (
        <Notice tone="red">{act.error instanceof ApiError ? act.error.message : String(act.error)}</Notice>
      )}

      <div className="grid items-start gap-5 lg:grid-cols-[minmax(0,1fr)_360px] xl:grid-cols-[minmax(0,1fr)_400px]">
        <div className="surface min-w-0 overflow-hidden">
          <header className="space-y-4 border-b border-zinc-100 p-5 sm:p-8">
            <div className="flex flex-wrap items-center gap-1.5">
              <CategoryChip category={p.category} poll={!!p.poll} />
              <StatusChip status={p.status} />
              <DueBadge dueAt={p.dueAt} status={p.status} />
            </div>
            <h1 className="text-[22px] leading-snug font-bold tracking-tight break-words sm:text-[28px]">
              {p.title}
            </h1>
            <div className="flex items-center gap-2.5">
              <Avatar name={p.author?.name ?? "시"} />
              <div className="text-sm leading-tight">
                <p className="font-medium">{p.author?.name ?? "시스템"}</p>
                <p className="text-[13px] text-zinc-500">
                  등록 {formatTime(p.createdAt)}
                  {p.updatedAt - p.createdAt > 60_000 && ` · 고침 ${formatTime(p.updatedAt)}`}
                </p>
              </div>
            </div>
            {p.links.length > 0 && (
              <div className="flex flex-wrap gap-2 pt-1">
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
          </header>
          <div className="p-5 sm:p-8">
            {p.bodyHtml ? (
              <div className="prose-body overflow-x-auto" dangerouslySetInnerHTML={{ __html: p.bodyHtml }} />
            ) : (
              <p className="text-sm text-zinc-400">본문 없음</p>
            )}
          </div>
        </div>

        <aside className="order-first space-y-4 lg:sticky lg:top-24 lg:order-none">
          {p.poll && pollResult && !trashed ? (
            <PollBox
              key={`${p.id}-${myResponse?.respondedAt ?? 0}`}
              postId={p.id}
              poll={p.poll}
              result={pollResult}
              canVote={isTarget && p.status === "open"}
              open={p.status === "open"}
              votedAt={myResponse?.respondedAt ?? null}
            />
          ) : (
            p.category === "todo" &&
            isTarget &&
            !trashed && <ResponseBox postId={p.id} open={p.status === "open"} mine={myResponse} />
          )}
          <dl className="surface divide-y divide-zinc-100 overflow-hidden">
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
            {progress && (
              <Meta icon={<CheckCircle2 size={16} />} label={p.poll ? "투표 현황" : "완료 현황"}>
                <ProgressBar done={progress.done} total={progress.total} word={p.poll ? "투표" : "완료"} />
              </Meta>
            )}
            {backup && (
              <Meta icon={<HardDriveDownload size={16} />} label="백업 파일">
                {backup.at ? (
                  <span className="text-[13px]">
                    <code className="break-all text-zinc-700">{backup.path}</code>
                    <span className="block text-zinc-400">{formatTime(backup.at)}에 씀</span>
                  </span>
                ) : (
                  <span className="text-[13px] text-zinc-500">곧 써요(1분 안)</span>
                )}
              </Meta>
            )}
            {p.editors.length > 0 && (
              <Meta icon={<Pencil size={16} />} label="공동 담당">
                {p.editors.map((e) => e.name).join(", ")}
              </Meta>
            )}
          </dl>
          {p.category === "todo" && canEdit && !trashed && <ResponsesPanel postId={p.id} />}
        </aside>
      </div>
    </article>
  );
}

function ProgressBar({ done, total, word = "완료" }: { done: number; total: number; word?: string }) {
  const pct = total > 0 ? Math.round((done / total) * 100) : 0;
  return (
    <span className="flex items-center gap-3">
      <span className="h-2 max-w-48 flex-1 overflow-hidden rounded-full bg-zinc-100">
        <span
          className={`block h-full rounded-full transition-all ${pct === 100 ? "bg-emerald-500" : "bg-brand-500"}`}
          style={{ width: `${pct}%` }}
        />
      </span>
      <span className="tabular-nums">
        <b className="font-semibold">{done}</b> / {total}명 {word}
      </span>
    </span>
  );
}

/** 대상자의 '완료했어요' 상자. */
function ResponseBox({ postId, open, mine }: { postId: number; open: boolean; mine: MyResponse | null }) {
  const qc = useQueryClient();
  const [editing, setEditing] = useState(false);
  const [memo, setMemo] = useState(mine?.memo ?? "");
  const m = useMutation({
    mutationFn: (a: { del: boolean }) =>
      a.del
        ? send<PostView>("DELETE", `/api/posts/${postId}/response`)
        : send<PostView>("PUT", `/api/posts/${postId}/response`, { memo }),
    onSuccess: (r) => {
      qc.setQueryData(["post", postId], r);
      qc.invalidateQueries({ queryKey: ["posts"] });
      setEditing(false);
      setMemo(r.myResponse?.memo ?? "");
    },
  });
  const err = m.error ? (m.error instanceof ApiError ? m.error.message : String(m.error)) : null;

  if (mine && !editing) {
    return (
      <div className="surface flex flex-wrap items-center gap-3 p-4 ring-emerald-600/20 sm:p-5">
        <span className="inline-flex h-10 w-10 shrink-0 items-center justify-center rounded-full bg-emerald-500 text-white">
          <Check size={20} strokeWidth={3} />
        </span>
        <div className="min-w-0 flex-1">
          <p className="font-semibold text-emerald-800">완료했어요</p>
          <p className="text-[13px] text-zinc-500">
            {formatTime(mine.respondedAt)}
            {mine.memo && <> · “{mine.memo}”</>}
          </p>
        </div>
        {open && (
          <div className="flex w-full justify-end gap-1.5 sm:w-auto">
            <Button size="sm" variant="ghost" onClick={() => setEditing(true)}>
              메모 고치기
            </Button>
            <Button
              size="sm"
              disabled={m.isPending}
              onClick={() => window.confirm("완료를 취소할까요?") && m.mutate({ del: true })}
            >
              완료 취소
            </Button>
          </div>
        )}
        {err && <p className="w-full text-[13px] text-red-600">{err}</p>}
      </div>
    );
  }
  if (!open && !mine) {
    return (
      <Notice tone="gray" icon={<CheckCircle2 size={17} />}>
        끝난 Todo예요. 완료 응답을 남기지 않았어요.
      </Notice>
    );
  }
  return (
    <div className="surface space-y-3 p-4 ring-brand-600/20 sm:p-5">
      <div>
        <p className="font-semibold">이 일을 마쳤나요?</p>
        <p className="text-[13px] text-zinc-500">
          완료를 누르면 글쓴이가 현황에서 바로 볼 수 있어요. 메모는 남기지 않아도 돼요.
        </p>
      </div>
      <textarea
        value={memo}
        onChange={(e) => setMemo(e.target.value)}
        maxLength={500}
        rows={2}
        placeholder="메모 (예: 공유 폴더에 올렸어요)"
        aria-label="완료 메모"
        className={inputBase + " h-auto w-full resize-none py-2"}
      />
      <div className="flex flex-wrap items-center justify-end gap-2">
        {err && <p className="mr-auto text-[13px] text-red-600">{err}</p>}
        {editing && (
          <Button variant="ghost" onClick={() => (setEditing(false), setMemo(mine?.memo ?? ""))}>
            취소
          </Button>
        )}
        <Button variant="primary" size="lg" disabled={m.isPending} onClick={() => m.mutate({ del: false })}>
          <Check size={18} strokeWidth={2.6} /> {editing ? "메모 저장" : "완료했어요"}
        </Button>
      </div>
    </div>
  );
}

/** 완료자·미응답자(글쓴이·담당자·관리자만). */
function ResponsesPanel({ postId }: { postId: number }) {
  const q = useQuery({
    queryKey: ["responses", postId],
    queryFn: () => api<Responses>(`/api/posts/${postId}/responses`),
  });
  const [tab, setTab] = useState<"pending" | "done">("pending");
  const [copied, setCopied] = useState<"" | "ok" | "fail">("");
  if (q.isPending) return <div className="surface p-5 text-sm text-zinc-500">응답 현황 불러오는 중…</div>;
  if (q.error) return <Notice tone="red">{q.error.message}</Notice>;
  const { done, pending, poll } = q.data;
  const doneWord = poll ? "투표" : "완료";
  const list = tab === "pending" ? pending : done;
  const copy = async () => {
    const ok = await copyText(pending.map((x) => x.name).join(", "));
    setCopied(ok ? "ok" : "fail");
    setTimeout(() => setCopied(""), 2500);
  };
  return (
    <section className="surface overflow-hidden">
      <div className="flex items-center justify-between gap-2 border-b border-zinc-100 px-4 py-3">
        <h2 className="text-sm font-semibold">응답 현황</h2>
        <a
          href={`/api/posts/${postId}/responses.xlsx`}
          download={`응답현황_${postId}.xlsx`}
          className={buttonClass("ghost", "sm")}
        >
          <FileSpreadsheet size={15} /> 엑셀
        </a>
      </div>
      <div className="flex gap-1 px-4 pt-3">
        <Segmented
          label="응답 현황"
          value={tab}
          onChange={setTab}
          options={[
            [
              "pending",
              <>
                미응답 <b className="tabular-nums">{pending.length}</b>
              </>,
            ],
            [
              "done",
              <>
                {doneWord} <b className="tabular-nums">{done.length}</b>
              </>,
            ],
          ]}
        />
      </div>
      {tab === "pending" && pending.length > 0 && (
        <div className="flex flex-wrap items-center gap-2 px-4 pt-3">
          <Button size="sm" variant="soft" onClick={() => void copy()}>
            <Copy size={14} /> 미응답자 이름 복사
          </Button>
          {copied === "ok" && (
            <span className="text-[13px] text-emerald-600">복사했어요. 메신저에 붙여 넣으세요</span>
          )}
          {copied === "fail" && (
            <span className="text-[13px] text-red-600">복사하지 못했어요. 아래 이름을 직접 골라 주세요</span>
          )}
        </div>
      )}
      <ul className="max-h-[420px] divide-y divide-zinc-50 overflow-y-auto px-2 py-2">
        {list.length === 0 && (
          <li className="px-2 py-6 text-center text-[13px] text-zinc-400">
            {tab === "pending" ? `모두 ${doneWord}했어요 🎉` : `아직 ${doneWord}한 사람이 없어요`}
          </li>
        )}
        {list.map((x) => (
          <li key={x.id} className="flex items-start gap-2.5 px-2 py-2">
            <Avatar name={x.name} size="sm" />
            <div className="min-w-0 flex-1 text-sm">
              <p>
                <span className="font-medium">{x.name}</span>{" "}
                <span className="text-xs text-zinc-400">
                  {x.id}
                  {x.group && ` · ${x.group}`}
                  {!x.active && " · 비활성"}
                </span>
              </p>
              {x.respondedAt && (
                <p className="text-[13px] text-zinc-500">
                  {formatTime(x.respondedAt)}
                  {x.memo && <span className="text-zinc-700"> · “{x.memo}”</span>}
                </p>
              )}
              {x.respondedAt && poll && (x.choices?.length || x.other) && (
                <p className="mt-0.5 flex flex-wrap gap-1">
                  {x.choices?.map((c) => (
                    <Badge key={c} tone="brand">
                      {c}
                    </Badge>
                  ))}
                  {x.other && <Badge tone="gray">기타: {x.other}</Badge>}
                </p>
              )}
            </div>
          </li>
        ))}
      </ul>
    </section>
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

function Actions({
  id,
  status,
  onAct,
  onBackup,
}: {
  id: number;
  status: string;
  onAct: (a: Act) => void;
  onBackup: () => void;
}) {
  const [open, setOpen] = useState(false);
  const ref = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (!open) return;
    const close = (e: MouseEvent) => !ref.current?.contains(e.target as Node) && setOpen(false);
    document.addEventListener("mousedown", close);
    return () => document.removeEventListener("mousedown", close);
  }, [open]);
  const isOpen = status === "open";
  const archived = status === "archived";
  const toggleDone = () =>
    onAct({ method: "POST", path: "/status", body: { status: isOpen ? "done" : "open" } });
  const trash = () => {
    if (window.confirm("이 글을 휴지통으로 옮길까요? 30일 안에는 되살릴 수 있어요."))
      onAct({ method: "DELETE", path: "" });
  };
  const item = "flex w-full items-center gap-2 rounded-lg px-2.5 py-2 text-sm text-zinc-700 hover:bg-zinc-50";
  const pick = (f: () => void) => () => {
    setOpen(false);
    f();
  };
  return (
    <div ref={ref} className="relative flex items-center gap-2">
      {!archived && (
        <Link to={`/posts/${id}/edit`} className={buttonClass("secondary", "sm")}>
          <Pencil size={14} /> 수정
        </Link>
      )}
      {!archived && (
        <span className="hidden sm:contents">
          <Button size="sm" onClick={toggleDone}>
            {isOpen ? <CheckCircle2 size={14} /> : <RotateCcw size={14} />}
            {isOpen ? "완료 처리" : "다시 열기"}
          </Button>
        </span>
      )}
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
        <div className="absolute top-full right-0 z-10 mt-2 w-52 rounded-xl bg-white p-1.5 shadow-xl ring-1 ring-zinc-900/10">
          <button type="button" onClick={pick(toggleDone)} className={cx(item, !archived && "sm:hidden")}>
            {isOpen ? <CheckCircle2 size={16} /> : <RotateCcw size={16} />}
            {isOpen ? "완료 처리" : "다시 열기"}
          </button>
          {status === "done" && (
            <button
              type="button"
              onClick={pick(() => onAct({ method: "POST", path: "/status", body: { status: "archived" } }))}
              className={item}
            >
              <Archive size={16} /> 보관함으로 옮기기
            </button>
          )}
          {!isOpen && (
            <button type="button" onClick={pick(onBackup)} className={item}>
              <HardDriveDownload size={16} /> 백업 파일 다시 쓰기
            </button>
          )}
          <button
            type="button"
            onClick={pick(trash)}
            className="flex w-full items-center gap-2 rounded-lg px-2.5 py-2 text-sm text-red-600 hover:bg-red-50"
          >
            <Trash2 size={16} /> 삭제
          </button>
        </div>
      )}
    </div>
  );
}
