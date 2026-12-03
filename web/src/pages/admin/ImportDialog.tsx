import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useEffect, useRef, useState } from "react";

import { api, ApiError, send, type ImportPreview, type ImportResult, type Member } from "../../api/client";
import { Button } from "../../components/ui";

const fieldLabel = { name: "이름", ip: "IP", group: "그룹", active: "다시 활성" } as const;

/** 명단 엑셀 올리기: 파일 고르기 → 미리보기(추가·변경·비활성·오류) → 반영. */
export function ImportDialog({ activeCount, onClose }: { activeCount: number; onClose: () => void }) {
  const qc = useQueryClient();
  const fileRef = useRef<HTMLInputElement>(null);
  const [preview, setPreview] = useState<ImportPreview | null>(null);
  const [result, setResult] = useState<ImportResult | null>(null);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => e.key === "Escape" && onClose();
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [onClose]);

  const upload = useMutation({
    mutationFn: (file: File) => {
      const fd = new FormData();
      fd.append("file", file);
      return api<ImportPreview>("/api/members/import/preview", { method: "POST", body: fd });
    },
    onSuccess: setPreview,
  });
  const apply = useMutation({
    mutationFn: (token: string) => send<ImportResult>("POST", "/api/members/import/apply", { token }),
    onSuccess: (r) => {
      setResult(r);
      qc.invalidateQueries({ queryKey: ["members"] });
      qc.invalidateQueries({ queryKey: ["me"] });
    },
  });

  const pick = (e: React.ChangeEvent<HTMLInputElement>) => {
    const f = e.target.files?.[0];
    e.target.value = "";
    if (!f) return;
    setPreview(null);
    apply.reset();
    upload.mutate(f);
  };

  const err = (e: unknown) => (e instanceof ApiError ? e.message : e ? String(e) : null);
  const p = preview?.plan;
  const tooMany = p && activeCount > 0 && p.deactivate.length > activeCount / 2;

  return (
    <div
      className="fixed inset-0 z-20 flex items-start justify-center overflow-y-auto bg-slate-900/40 p-4 sm:pt-16"
      onMouseDown={(e) => e.target === e.currentTarget && onClose()}
    >
      <div
        role="dialog"
        aria-label="엑셀로 명단 올리기"
        className="w-full max-w-2xl rounded-xl bg-white p-5 shadow-xl"
      >
        <div className="mb-4 flex items-center justify-between">
          <h2 className="text-lg font-semibold">엑셀로 명단 올리기</h2>
          <Button variant="ghost" onClick={onClose} aria-label="닫기">
            ✕
          </Button>
        </div>

        <input ref={fileRef} type="file" accept=".xlsx" className="hidden" onChange={pick} />

        {result ? (
          <div className="space-y-4">
            <p className="rounded-md bg-emerald-50 p-3 text-sm text-emerald-800">
              반영했어요 — 추가 {result.added}명, 변경 {result.changed}명, 비활성 {result.deactivated}명
              {result.errors > 0 && `, 오류로 건너뛴 줄 ${result.errors}개`}
            </p>
            <div className="flex justify-end">
              <Button variant="primary" onClick={onClose}>
                닫기
              </Button>
            </div>
          </div>
        ) : !p ? (
          <div className="space-y-4 text-sm">
            <p className="text-slate-600">
              첫 줄(머리글)에 <b>이름</b>, <b>ID</b>, <b>IP</b> 열이 있는 .xlsx 파일을 골라 주세요. 열 순서는
              상관없어요. 올리면 <b>지금 명단과 비교한 결과를 먼저 보여 주고</b>, '반영하기'를 눌러야
              바뀌어요.
            </p>
            <ul className="list-disc space-y-1 pl-5 text-slate-600">
              <li>
                파일에 없는 부서원은 지우지 않고 <b>비활성</b>으로 바꿔요(지난 글 기록은 남아요).
              </li>
              <li>관리자 지정과 그룹은 파일로 바뀌지 않아요(그룹 열이 있으면 그룹은 반영).</li>
              <li>IP가 없는 사람은 비워 두면 돼요 — ID를 입력해 들어와요.</li>
            </ul>
            <div className="flex flex-wrap items-center gap-2">
              <Button variant="primary" onClick={() => fileRef.current?.click()} disabled={upload.isPending}>
                {upload.isPending ? "읽는 중…" : "파일 고르기"}
              </Button>
              <a
                href="/api/members/template.xlsx"
                download="부서원_명단_양식.xlsx"
                className="text-blue-700 underline"
              >
                빈 양식 내려받기
              </a>
            </div>
            {upload.error && <p className="text-red-700">{err(upload.error)}</p>}
          </div>
        ) : (
          <div className="space-y-4 text-sm">
            <p className="text-slate-600">
              <b>{preview.fileName}</b> (시트 '{p.sheetName}')을 지금 명단과 비교했어요.
            </p>
            <div className="flex flex-wrap gap-2">
              <Chip tone="green" label="추가" n={p.add.length} />
              <Chip tone="blue" label="변경" n={p.change.length} />
              <Chip tone="amber" label="비활성" n={p.deactivate.length} />
              <Chip tone="slate" label="그대로" n={p.unchanged} />
              <Chip tone="red" label="오류(건너뜀)" n={p.errors.length} />
            </div>
            {p.ignoredColumns.length > 0 && (
              <p className="text-slate-500">읽지 않은 열: {p.ignoredColumns.join(", ")}</p>
            )}
            {tooMany && (
              <p className="rounded-md bg-amber-50 p-2 text-amber-900">
                ⚠ 지금 부서원 {activeCount}명 중 {p.deactivate.length}명이 비활성이 돼요. 올바른 파일인지
                확인해 주세요.
              </p>
            )}

            <div className="max-h-[50vh] space-y-4 overflow-y-auto pr-1">
              {p.errors.length > 0 && (
                <Section title="오류 — 이 줄은 반영하지 않아요" tone="text-red-700">
                  {p.errors.map((e) => (
                    <li key={e.line}>
                      <span className="font-mono text-slate-500">{e.line}행</span> {e.name || "(이름 없음)"}{" "}
                      {e.id && <span className="text-slate-500">({e.id})</span>} — {e.message}
                    </li>
                  ))}
                </Section>
              )}
              {p.add.length > 0 && (
                <Section title="추가">
                  {p.add.map((m) => (
                    <li key={m.id}>
                      <Who m={m} /> <Ip ip={m.ip} />
                    </li>
                  ))}
                </Section>
              )}
              {p.change.length > 0 && (
                <Section title="변경">
                  {p.change.map((c) => (
                    <li key={c.after.id}>
                      <Who m={c.after} />{" "}
                      {c.fields.map((f) => (
                        <span key={f} className="mr-2 text-slate-600">
                          {f === "active" ? (
                            <b>{fieldLabel[f]}</b>
                          ) : (
                            <>
                              {fieldLabel[f]}: <s className="text-slate-400">{c.before[f] || "없음"}</s> →{" "}
                              <b>{c.after[f] || "없음"}</b>
                            </>
                          )}
                        </span>
                      ))}
                    </li>
                  ))}
                </Section>
              )}
              {p.deactivate.length > 0 && (
                <Section title="비활성 — 파일에 없는 사람">
                  {p.deactivate.map((m) => (
                    <li key={m.id}>
                      <Who m={m} />
                    </li>
                  ))}
                </Section>
              )}
            </div>

            {apply.error && <p className="text-red-700">{err(apply.error)}</p>}
            <div className="flex flex-wrap justify-end gap-2 border-t border-slate-100 pt-3">
              <Button onClick={() => fileRef.current?.click()} disabled={upload.isPending || apply.isPending}>
                다른 파일
              </Button>
              <Button
                variant="primary"
                onClick={() => apply.mutate(preview.token)}
                disabled={apply.isPending || p.add.length + p.change.length + p.deactivate.length === 0}
              >
                {p.add.length + p.change.length + p.deactivate.length === 0
                  ? "바꿀 것이 없어요"
                  : apply.isPending
                    ? "반영하는 중…"
                    : "반영하기"}
              </Button>
            </div>
          </div>
        )}
      </div>
    </div>
  );
}

function Chip({
  tone,
  label,
  n,
}: {
  tone: "green" | "blue" | "amber" | "slate" | "red";
  label: string;
  n: number;
}) {
  const c = {
    green: "bg-emerald-50 text-emerald-800",
    blue: "bg-blue-50 text-blue-800",
    amber: "bg-amber-50 text-amber-900",
    slate: "bg-slate-100 text-slate-700",
    red: "bg-red-50 text-red-800",
  }[tone];
  return (
    <span
      className={`rounded-full px-2.5 py-1 text-xs font-medium ${n === 0 ? "bg-slate-50 text-slate-400" : c}`}
    >
      {label} {n}
    </span>
  );
}

function Section({
  title,
  tone = "",
  children,
}: {
  title: string;
  tone?: string;
  children: React.ReactNode;
}) {
  return (
    <div>
      <h3 className={`mb-1 font-semibold ${tone}`}>{title}</h3>
      <ul className="space-y-0.5">{children}</ul>
    </div>
  );
}

function Who({ m }: { m: Pick<Member, "name" | "id"> }) {
  return (
    <>
      {m.name} <span className="text-slate-500">({m.id})</span>
    </>
  );
}

function Ip({ ip }: { ip: string }) {
  return <span className="font-mono text-slate-500">{ip || "IP 없음"}</span>;
}
