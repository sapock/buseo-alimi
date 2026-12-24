import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useEffect, useRef, useState } from "react";

import { api, ApiError, send, type ImportPreview, type ImportResult, type Member } from "../../api/client";
import { Button } from "../../components/ui";

const fieldLabel = { name: "이름", ip: "IP", group: "그룹", active: "다시 활성" } as const;

/** 명단 엑셀 올리기: 파일 고르기 → 미리보기(추가·변경·비활성·오류) → 반영. */
export function ImportDialog({
  activeCount,
  stagedToken,
  onClose,
}: {
  activeCount: number;
  /** 엑셀 도우미(alimi.exe excel)가 보내 둔 명단의 토큰. 있으면 바로 미리보기를 불러온다. */
  stagedToken?: string;
  onClose: () => void;
}) {
  const qc = useQueryClient();
  const fileRef = useRef<HTMLInputElement>(null);
  const [preview, setPreview] = useState<ImportPreview | null>(null);
  const [result, setResult] = useState<ImportResult | null>(null);

  const staged = useQuery({
    queryKey: ["import-staged", stagedToken],
    queryFn: () => api<ImportPreview>(`/api/members/import/preview/${encodeURIComponent(stagedToken!)}`),
    enabled: !!stagedToken,
    retry: false,
    staleTime: Infinity,
  });
  useEffect(() => {
    if (staged.data) setPreview(staged.data);
  }, [staged.data]);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => e.key === "Escape" && onClose();
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [onClose]);

  // 파일(File) 또는 엑셀에서 복사해 붙여넣은 글자(string)를 보내 미리보기를 받는다.
  const upload = useMutation({
    mutationFn: (input: File | string) => {
      if (typeof input === "string") {
        return send<ImportPreview>("POST", "/api/members/import/preview", { text: input });
      }
      const fd = new FormData();
      fd.append("file", input);
      return api<ImportPreview>("/api/members/import/preview", { method: "POST", body: fd });
    },
    onSuccess: setPreview,
  });

  // 사내 DRM 파일은 서버가 열 수 없어서, 엑셀에서 표를 복사해 붙여넣는 것을 기본으로 한다.
  const onPaste = (e: React.ClipboardEvent) => {
    const text = e.clipboardData.getData("text/plain");
    e.preventDefault();
    if (!text.trim()) return;
    setPreview(null);
    apply.reset();
    upload.mutate(text);
  };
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
            {stagedToken && staged.isPending && (
              <p className="text-slate-600">엑셀에서 보낸 명단을 불러오는 중…</p>
            )}
            {staged.error && <p className="rounded-md bg-amber-50 p-2 text-amber-900">{err(staged.error)}</p>}
            <ol className="list-decimal space-y-1 pl-5 text-slate-700">
              <li>엑셀에서 명단 파일을 열어요.</li>
              <li>
                <b>이름·ID·IP</b> 머리글 줄부터 마지막 사람까지 선택하고 <b>Ctrl+C</b>
              </li>
              <li>
                아래 칸을 누르고 <b>Ctrl+V</b>
              </li>
            </ol>
            <textarea
              className="h-28 w-full resize-none rounded-lg border-2 border-dashed border-blue-300 bg-blue-50/40 p-3 text-center text-slate-500 placeholder:text-slate-500 focus:border-blue-500 focus:outline-none"
              placeholder={upload.isPending ? "읽는 중…" : "여기를 누르고 Ctrl+V"}
              value=""
              onChange={() => {}}
              onPaste={onPaste}
              aria-label="엑셀에서 복사한 표 붙여넣기"
              autoFocus
            />
            <ul className="list-disc space-y-1 pl-5 text-slate-600">
              <li>머리글이 있으면 열 순서는 상관없어요. 머리글 없이 복사하면 이름·ID·IP 순서로 읽어요.</li>
              <li>
                넣으면 <b>지금 명단과 비교한 결과를 먼저 보여 주고</b>, '반영하기'를 눌러야 바뀌어요.
              </li>
              <li>
                명단에 없는 부서원은 지우지 않고 <b>비활성</b>으로 바꿔요. 관리자 지정과 그룹은 그대로예요.
              </li>
              <li>IP가 없는 사람은 비워 두면 돼요 — ID를 입력해 들어와요.</li>
            </ul>
            <div className="rounded-md border border-slate-200 bg-slate-50 p-3 text-slate-700">
              <b>보안(DRM) 때문에 붙여넣기가 안 되면</b> — 명단 파일을 엑셀에서 열어 둔 채로, 그 PC에서{" "}
              <code className="rounded bg-white px-1">alimi.exe excel</code>을 실행하세요. 엑셀에서 직접 읽어
              보내고, 이 미리보기 화면이 열려요.
            </div>
            <div className="flex flex-wrap items-center gap-x-3 gap-y-1 border-t border-slate-100 pt-3 text-slate-600">
              <span>보안(DRM)이 걸리지 않은 .xlsx 파일이면</span>
              <Button onClick={() => fileRef.current?.click()} disabled={upload.isPending}>
                파일 고르기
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
              {p.sheetName === preview.fileName ? (
                <b>{preview.fileName}</b>
              ) : (
                <>
                  <b>{preview.fileName}</b> (시트 '{p.sheetName}')
                </>
              )}
              을 지금 명단과 비교했어요.
            </p>
            <div className="flex flex-wrap gap-2">
              <Chip tone="green" label="추가" n={p.add.length} />
              <Chip tone="blue" label="변경" n={p.change.length} />
              <Chip tone="amber" label="비활성" n={p.deactivate.length} />
              <Chip tone="slate" label="그대로" n={p.unchanged} />
              <Chip tone="red" label="오류(건너뜀)" n={p.errors.length} />
            </div>
            {p.assumedOrder && (
              <p className="rounded-md bg-slate-50 p-2 text-slate-600">
                머리글(이름·ID·IP)이 없어 <b>첫 열 = 이름, 둘째 = ID, 셋째 = IP</b>로 읽었어요. 아래 목록이
                맞는지 확인해 주세요.
              </p>
            )}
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
              <Button
                onClick={() => {
                  setPreview(null);
                  upload.reset();
                  apply.reset();
                }}
                disabled={apply.isPending}
              >
                다시 넣기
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
