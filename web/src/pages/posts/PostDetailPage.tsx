import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Link, useLocation, useNavigate, useParams } from "react-router";

import { api, ApiError, send, type FailedImage, type PostView } from "../../api/client";
import { CategoryChip, DueBadge, StatusChip } from "../../components/PostBits";
import { Button, inputBase } from "../../components/ui";
import { formatDue, fromInputs, toInputs } from "../../lib/due";
import { formatTime } from "../../lib/format";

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
    mutationFn: (a: { method: "POST" | "PATCH" | "DELETE"; path: string; body?: unknown }) =>
      send<PostView | undefined>(a.method, `/api/posts/${id}${a.path}`, a.body),
    onSuccess: (r, a) => {
      qc.invalidateQueries({ queryKey: ["posts"] });
      if (a.method === "DELETE") {
        qc.removeQueries({ queryKey: ["post", Number(id)] });
        navigate("/", { replace: true });
      } else if (r) qc.setQueryData(["post", Number(id)], r);
    },
  });

  if (q.isPending) return <p className="text-sm text-slate-500">불러오는 중…</p>;
  if (q.error) {
    return (
      <div className="space-y-3">
        <p className="text-sm text-red-700">{q.error.message}</p>
        <Link to="/" className="text-sm text-blue-700 underline">
          목록으로
        </Link>
      </div>
    );
  }
  const { post: p, canEdit } = q.data;
  const trashed = p.status === "trashed";

  return (
    <article className="space-y-5">
      <Link to="/" className="text-sm text-slate-500 underline">
        ← 목록
      </Link>

      {failed.length > 0 && (
        <div className="rounded-lg border border-amber-200 bg-amber-50 p-3 text-sm text-amber-900">
          <p>
            ⚠ <b>이미지 {failed.length}개를 가져오지 못해 본문에서 빠졌거나 깨져 보일 수 있어요.</b> 메일에서
            그 이미지를 <b>오른쪽 클릭 → 이미지 복사</b>한 뒤, <b>수정</b>에서 붙여 넣어 주세요.
          </p>
          <ul className="mt-1 list-disc pl-5 text-amber-800">
            {failed.slice(0, 5).map((f, i) => (
              <li key={i} className="break-all">
                {f.src} — {f.reason}
              </li>
            ))}
          </ul>
          <button type="button" className="mt-1 underline" onClick={() => setFailed([])}>
            닫기
          </button>
        </div>
      )}

      {trashed && (
        <div className="flex flex-wrap items-center gap-2 rounded-lg border border-slate-300 bg-slate-100 p-3 text-sm">
          휴지통에 있는 글이에요({p.trashedAt && formatTime(p.trashedAt)}에 지움). 대상자에게는 보이지 않아요.
          <Button variant="primary" onClick={() => act.mutate({ method: "POST", path: "/restore" })}>
            되살리기
          </Button>
        </div>
      )}

      <header className="space-y-3 rounded-xl border border-slate-200 bg-white p-5 shadow-sm">
        <div className="flex flex-wrap items-center gap-2">
          <CategoryChip category={p.category} />
          <StatusChip status={p.status} />
          {canEdit && !trashed && (
            <div className="ml-auto">
              <Menu id={p.id} status={p.status} onAct={act.mutate} />
            </div>
          )}
        </div>
        <h1 className="text-xl font-bold break-words">{p.title}</h1>
        <dl className="grid gap-x-6 gap-y-1.5 text-sm sm:grid-cols-[auto_1fr]">
          <dt className="text-slate-500">마감</dt>
          <dd>
            <DueRow
              dueAt={p.dueAt}
              status={p.status}
              canEdit={canEdit && !trashed}
              required={p.category === "todo"}
              onSave={(dueAt) => act.mutate({ method: "PATCH", path: "/due", body: { dueAt } })}
            />
          </dd>
          <dt className="text-slate-500">글쓴이</dt>
          <dd>
            {p.author?.name ?? "시스템"}
            {p.editors.length > 0 && (
              <span className="text-slate-500"> · 공동 담당 {p.editors.map((e) => e.name).join(", ")}</span>
            )}
          </dd>
          <dt className="text-slate-500">대상</dt>
          <dd>
            {p.targetType === "all" && p.targets.length === 0 ? (
              "부서 전체"
            ) : (
              <Targets names={p.targets.map((t) => t.name)} all={p.targetType === "all"} />
            )}
          </dd>
          <dt className="text-slate-500">등록</dt>
          <dd className="text-slate-600">
            {formatTime(p.createdAt)}
            {p.updatedAt - p.createdAt > 60_000 && (
              <span className="text-slate-400"> · 고침 {formatTime(p.updatedAt)}</span>
            )}
          </dd>
        </dl>
        {p.links.length > 0 && (
          <ul className="flex flex-wrap gap-2 border-t border-slate-100 pt-3">
            {p.links.map((l, i) => (
              <li key={i}>
                <a
                  href={l.url}
                  target="_blank"
                  rel="noopener noreferrer"
                  className="inline-flex max-w-80 items-center gap-1 truncate rounded-md border border-slate-300 px-2.5 py-1 text-sm text-blue-700 hover:bg-blue-50"
                >
                  🔗 {l.label || l.url}
                </a>
              </li>
            ))}
          </ul>
        )}
        {act.error && (
          <p className="text-sm text-red-700">
            {act.error instanceof ApiError ? act.error.message : String(act.error)}
          </p>
        )}
      </header>

      <section className="rounded-xl border border-slate-200 bg-white p-5 shadow-sm">
        {p.bodyHtml ? (
          <div
            className="prose-body overflow-x-auto break-words"
            dangerouslySetInnerHTML={{ __html: p.bodyHtml }}
          />
        ) : (
          <p className="text-sm text-slate-400">본문 없음</p>
        )}
      </section>

      {p.category === "todo" && (
        <p className="text-sm text-slate-500">
          '완료했어요' 응답과 응답 현황은 다음 단계(3단계)에서 이 아래에 생겨요.
        </p>
      )}
    </article>
  );
}

function Targets({ names, all }: { names: string[]; all: boolean }) {
  const [open, setOpen] = useState(false);
  const head = names.slice(0, 5).join(", ");
  return (
    <span>
      {all ? "부서 전체(완료 때 고정) " : ""}
      {names.length}명 — {open ? names.join(", ") : head}
      {names.length > 5 && (
        <button type="button" className="ml-1 text-blue-700 underline" onClick={() => setOpen((o) => !o)}>
          {open ? "접기" : `외 ${names.length - 5}명`}
        </button>
      )}
    </span>
  );
}

function DueRow({
  dueAt,
  status,
  canEdit,
  required,
  onSave,
}: {
  dueAt: number | null;
  status: PostView["post"]["status"];
  canEdit: boolean;
  required: boolean;
  onSave: (dueAt: number | null) => void;
}) {
  const [editing, setEditing] = useState(false);
  const init = toInputs(dueAt);
  const [date, setDate] = useState(init.date);
  const [time, setTime] = useState(init.time);
  if (!editing) {
    return (
      <span className="inline-flex flex-wrap items-center gap-2">
        {dueAt != null ? (
          <>
            {formatDue(dueAt)} <DueBadge dueAt={dueAt} status={status} />
          </>
        ) : (
          <span className="text-slate-500">없음</span>
        )}
        {canEdit && (
          <button
            type="button"
            className="text-blue-700 underline"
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
    <span className="inline-flex flex-wrap items-center gap-2">
      <input
        type="date"
        value={date}
        onChange={(e) => setDate(e.target.value)}
        aria-label="마감 날짜"
        className={inputBase + " w-40"}
      />
      <input
        type="time"
        value={time}
        onChange={(e) => setTime(e.target.value)}
        aria-label="마감 시각"
        className={inputBase + " w-32"}
      />
      <Button
        variant="primary"
        disabled={required && next == null}
        onClick={() => {
          onSave(next);
          setEditing(false);
        }}
      >
        저장
      </Button>
      <Button onClick={() => setEditing(false)}>취소</Button>
    </span>
  );
}

function Menu({
  id,
  status,
  onAct,
}: {
  id: number;
  status: string;
  onAct: (a: { method: "POST" | "PATCH" | "DELETE"; path: string; body?: unknown }) => void;
}) {
  return (
    <div className="flex flex-wrap gap-2">
      <Link
        to={`/posts/${id}/edit`}
        className="inline-flex items-center rounded-md border border-slate-300 bg-white px-3 py-1.5 text-sm font-medium text-slate-700 hover:bg-slate-50"
      >
        수정
      </Link>
      {status === "open" ? (
        <Button onClick={() => onAct({ method: "POST", path: "/status", body: { status: "done" } })}>
          완료 처리
        </Button>
      ) : (
        <Button onClick={() => onAct({ method: "POST", path: "/status", body: { status: "open" } })}>
          다시 열기
        </Button>
      )}
      <Button
        variant="danger"
        onClick={() => {
          if (window.confirm("이 글을 휴지통으로 옮길까요? 30일 안에는 되살릴 수 있어요."))
            onAct({ method: "DELETE", path: "" });
        }}
      >
        삭제
      </Button>
    </div>
  );
}
