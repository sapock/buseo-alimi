import { useState } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { Check, EyeOff, ListChecks, Vote } from "lucide-react";

import { ApiError, send, type Poll, type PollResult, type PostView } from "../../api/client";
import { Badge, Button, cx, inputBase } from "../../components/ui";
import { formatTime } from "../../lib/format";

/** 투표 Todo: 고르기 + 결과(결과는 글을 보는 사람 모두에게 늘 보임). */
export function PollBox({
  postId,
  poll,
  result,
  canVote,
  open,
  votedAt,
}: {
  postId: number;
  poll: Poll;
  result: PollResult;
  /** 대상자이고 진행 중일 때 */
  canVote: boolean;
  open: boolean;
  /** 내가 투표한 시각(안 했으면 null) */
  votedAt: number | null;
}) {
  const qc = useQueryClient();
  const voted = votedAt != null;
  const [editing, setEditing] = useState(false);
  const [picked, setPicked] = useState<number[]>(result.mine);
  const [other, setOther] = useState(result.myOther);
  const choosing = canVote && (!voted || editing);

  const m = useMutation({
    mutationFn: (del: boolean) =>
      del
        ? send<PostView>("DELETE", `/api/posts/${postId}/response`)
        : send<PostView>("PUT", `/api/posts/${postId}/response`, { choices: picked, other }),
    onSuccess: (r) => {
      qc.setQueryData(["post", postId], r);
      qc.invalidateQueries({ queryKey: ["posts"] });
      qc.invalidateQueries({ queryKey: ["responses", postId] });
      setEditing(false);
      setPicked(r.pollResult?.mine ?? []);
      setOther(r.pollResult?.myOther ?? "");
    },
  });
  const err = m.error ? (m.error instanceof ApiError ? m.error.message : String(m.error)) : null;

  const toggle = (id: number) => {
    if (poll.multi) {
      setPicked((x) => (x.includes(id) ? x.filter((y) => y !== id) : [...x, id]));
    } else {
      setPicked([id]);
      setOther("");
    }
  };
  const nothing = picked.length === 0 && other.trim() === "";
  const max = Math.max(1, ...result.options.map((o) => o.count));

  return (
    <section className={cx("surface overflow-hidden", choosing && "ring-brand-600/20")}>
      <header className="flex flex-wrap items-center gap-2 border-b border-zinc-100 px-4 py-3 sm:px-5">
        <Vote size={17} className="text-brand-600" />
        <h2 className="font-semibold">투표</h2>
        <span className="text-[13px] text-zinc-500 tabular-nums">{result.voters}명 투표</span>
        <span className="ml-auto flex gap-1">
          {poll.multi && (
            <Badge tone="brand">
              <ListChecks size={12} /> 여러 개
            </Badge>
          )}
          {poll.anonymous && (
            <Badge tone="gray">
              <EyeOff size={12} /> 익명
            </Badge>
          )}
        </span>
      </header>

      {choosing && (
        <p className="px-4 pt-3 text-[13px] text-zinc-500 sm:px-5">
          {poll.multi ? "알맞은 것을 모두 골라 주세요." : "하나를 골라 주세요."}
          {poll.anonymous && " 누가 무엇을 골랐는지는 아무도 볼 수 없어요."}
        </p>
      )}

      <ul
        className="space-y-1.5 p-3 sm:px-4"
        role={choosing ? (poll.multi ? "group" : "radiogroup") : undefined}
      >
        {result.options.map((o) => {
          const on = picked.includes(o.id);
          const mine = result.mine.includes(o.id);
          const pct = result.voters > 0 ? Math.round((o.count / result.voters) * 100) : 0;
          const names = o.voters?.map((v) => v.name).join(", ") ?? "";
          const row = (
            <>
              <span
                aria-hidden
                className="absolute inset-y-0 left-0 rounded-xl bg-brand-500/10 transition-all"
                style={{ width: `${(o.count / max) * 100}%` }}
              />
              <span className="relative flex items-center gap-2.5">
                {choosing ? (
                  <span
                    className={cx(
                      "flex h-[18px] w-[18px] shrink-0 items-center justify-center border-2 transition",
                      poll.multi ? "rounded-md" : "rounded-full",
                      on ? "border-brand-600 bg-brand-600 text-white" : "border-zinc-300 bg-white",
                    )}
                  >
                    {on && <Check size={12} strokeWidth={3.5} />}
                  </span>
                ) : (
                  mine && <Check size={16} strokeWidth={3} className="shrink-0 text-brand-600" />
                )}
                <span
                  className={cx("min-w-0 flex-1 break-words", (on || (!choosing && mine)) && "font-semibold")}
                >
                  {o.label}
                </span>
                <span className="shrink-0 text-[13px] text-zinc-500 tabular-nums">
                  <b className="font-semibold text-zinc-900">{o.count}</b>표 · {pct}%
                </span>
              </span>
              {names && (
                <span
                  className="relative mt-1 line-clamp-2 block pl-0.5 text-[12px] text-zinc-500"
                  title={names}
                >
                  {names}
                </span>
              )}
            </>
          );
          return (
            <li key={o.id}>
              {choosing ? (
                <button
                  type="button"
                  role={poll.multi ? "checkbox" : "radio"}
                  aria-checked={on}
                  onClick={() => toggle(o.id)}
                  className={cx(
                    "relative block w-full overflow-hidden rounded-xl px-3 py-2.5 text-left text-sm ring-1 transition",
                    on ? "ring-2 ring-brand-500" : "ring-zinc-200 hover:ring-zinc-300",
                  )}
                >
                  {row}
                </button>
              ) : (
                <div
                  className={cx(
                    "relative overflow-hidden rounded-xl px-3 py-2.5 text-sm ring-1",
                    mine ? "ring-brand-300" : "ring-zinc-100",
                  )}
                >
                  {row}
                </div>
              )}
            </li>
          );
        })}
      </ul>

      {poll.other && (choosing || result.others.length > 0) && (
        <div className="space-y-2 px-3 pb-3 sm:px-4">
          {choosing && (
            <input
              value={other}
              onChange={(e) => {
                setOther(e.target.value);
                if (!poll.multi && e.target.value.trim() !== "") setPicked([]);
              }}
              maxLength={200}
              placeholder="기타 (직접 쓰기)"
              aria-label="기타 답"
              className={inputBase + " w-full"}
            />
          )}
          {result.others.length > 0 && (
            <div className="rounded-xl bg-zinc-50 px-3 py-2">
              <p className="text-[12px] font-medium text-zinc-500">기타 {result.others.length}개</p>
              <ul className="mt-1 space-y-0.5 text-sm">
                {result.others.map((a, i) => (
                  <li key={i} className="break-words">
                    “{a.text}”
                    {a.person && <span className="text-[12px] text-zinc-500"> — {a.person.name}</span>}
                  </li>
                ))}
              </ul>
            </div>
          )}
        </div>
      )}

      <footer className="flex flex-wrap items-center gap-2 border-t border-zinc-100 px-4 py-3 sm:px-5">
        {err && <p className="w-full text-[13px] text-red-600">{err}</p>}
        {choosing ? (
          <>
            {editing && (
              <Button
                variant="ghost"
                className="ml-auto"
                onClick={() => (setEditing(false), setPicked(result.mine), setOther(result.myOther))}
              >
                취소
              </Button>
            )}
            <Button
              variant="primary"
              size="lg"
              className={editing ? "" : "ml-auto"}
              disabled={m.isPending || nothing}
              onClick={() => m.mutate(false)}
            >
              <Vote size={18} /> {editing ? "투표 바꾸기" : "투표하기"}
            </Button>
          </>
        ) : voted ? (
          <>
            <span className="inline-flex h-7 w-7 items-center justify-center rounded-full bg-emerald-500 text-white">
              <Check size={15} strokeWidth={3} />
            </span>
            <span className="text-sm">
              <b className="font-semibold text-emerald-800">투표했어요</b>{" "}
              <span className="text-[13px] text-zinc-500">{formatTime(votedAt)}</span>
            </span>
            {canVote && (
              <span className="ml-auto flex gap-1.5">
                <Button size="sm" variant="ghost" onClick={() => setEditing(true)}>
                  바꾸기
                </Button>
                <Button
                  size="sm"
                  disabled={m.isPending}
                  onClick={() => window.confirm("투표를 취소할까요?") && m.mutate(true)}
                >
                  투표 취소
                </Button>
              </span>
            )}
          </>
        ) : (
          <span className="text-[13px] text-zinc-500">
            {open ? "대상자만 투표할 수 있어요. 결과는 누구나 볼 수 있어요." : "투표가 끝났어요."}
          </span>
        )}
      </footer>
    </section>
  );
}
