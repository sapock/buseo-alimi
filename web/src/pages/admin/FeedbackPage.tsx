import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Link } from "react-router";
import { FileSpreadsheet, MessageSquare } from "lucide-react";

import { api, send, type FeedbackItem, type FeedbackList } from "../../api/client";
import { Avatar, buttonClass, cx, inputClass, Notice, Segmented } from "../../components/ui";
import { formatTime } from "../../lib/format";

const statusLabel: Record<FeedbackItem["status"], string> = {
  new: "새 의견",
  seen: "확인함",
  done: "반영함",
};
const statusTone: Record<FeedbackItem["status"], string> = {
  new: "bg-red-50 text-red-700 ring-red-600/15",
  seen: "bg-amber-50 text-amber-800 ring-amber-600/15",
  done: "bg-emerald-50 text-emerald-700 ring-emerald-600/15",
};

/** 시범 운영 의견 모아 보기(관리자). */
export function FeedbackPage() {
  const [filter, setFilter] = useState<"" | FeedbackItem["status"]>("");
  const q = useQuery({
    queryKey: ["admin-feedback", filter],
    queryFn: () => api<FeedbackList>(`/api/admin/feedback${filter ? `?status=${filter}` : ""}`),
  });
  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <h2 className="text-xl font-bold">의견</h2>
          <p className="mt-1 text-sm text-zinc-600">
            부서원이 위쪽 <b>의견</b> 단추(또는 내 정보 메뉴)로 보낸 불편 사항이에요. 처리하면 상태와 메모를
            남겨 주세요.
          </p>
        </div>
        <a href="/api/admin/feedback.xlsx" download className={buttonClass("secondary", "sm")}>
          <FileSpreadsheet size={15} /> 엑셀로 받기
        </a>
      </div>
      {q.data && (
        <Segmented
          label="상태"
          value={filter}
          onChange={setFilter}
          options={[
            ["", `전체 ${q.data.counts.new + q.data.counts.seen + q.data.counts.done}`],
            ["new", `새 의견 ${q.data.counts.new}`],
            ["seen", `확인함 ${q.data.counts.seen}`],
            ["done", `반영함 ${q.data.counts.done}`],
          ]}
        />
      )}
      {q.isPending && <p className="text-sm text-zinc-500">불러오는 중…</p>}
      {q.error && <Notice tone="red">{q.error.message}</Notice>}
      {q.data && q.data.items.length === 0 && (
        <div className="surface flex flex-col items-center gap-2 py-14 text-sm text-zinc-500">
          <MessageSquare size={28} className="text-zinc-300" /> 아직 받은 의견이 없어요.
        </div>
      )}
      <ul className="space-y-3">
        {q.data?.items.map((f) => (
          <FeedbackRow key={f.id} f={f} />
        ))}
      </ul>
    </div>
  );
}

function FeedbackRow({ f }: { f: FeedbackItem }) {
  const qc = useQueryClient();
  const [note, setNote] = useState(f.note);
  const save = useMutation({
    mutationFn: (body: { status?: string; note?: string }) =>
      send("PATCH", `/api/admin/feedback/${f.id}`, body),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["admin-feedback"] }),
  });
  return (
    <li className={cx("surface space-y-3 p-4 sm:p-5", f.status === "done" && "opacity-75")}>
      <div className="flex flex-wrap items-center gap-2.5">
        <Avatar name={f.name ?? "?"} size="sm" />
        <span className="text-sm font-medium">{f.name ?? "모르는 사람"}</span>
        <span className="text-xs text-zinc-400">
          {f.memberId ?? ""} · {f.ip} · {formatTime(f.at)}
        </span>
        {f.page && (
          <Link to={f.page} className="text-xs text-brand-700 hover:underline">
            {f.page}
          </Link>
        )}
        <span
          className={cx(
            "ml-auto rounded-full px-2 py-0.5 text-xs font-medium ring-1 ring-inset",
            statusTone[f.status],
          )}
        >
          {statusLabel[f.status]}
        </span>
      </div>
      <p className="text-[15px] leading-relaxed whitespace-pre-wrap">{f.message}</p>
      <div className="flex flex-wrap items-center gap-2">
        <input
          aria-label="처리 메모"
          className={cx(inputClass, "h-9 min-w-48 flex-1 text-[13px]")}
          placeholder="처리 메모 (예: 7단계에서 반영, 사용법 안내함)"
          value={note}
          onChange={(e) => setNote(e.target.value)}
          onBlur={() => note !== f.note && save.mutate({ note })}
        />
        <Segmented
          label="처리 상태"
          value={f.status}
          onChange={(status) => save.mutate({ status, note })}
          options={[
            ["new", "새 의견"],
            ["seen", "확인함"],
            ["done", "반영함"],
          ]}
        />
      </div>
    </li>
  );
}
