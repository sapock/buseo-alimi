import { useRef, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Link } from "react-router";
import { AlertTriangle, CheckCircle2, Database, FileJson, FolderOpen, RotateCcw, Upload } from "lucide-react";

import { api, ApiError, send, type BackupDir, type BackupStatus, type Restored } from "../../api/client";
import { Button, Card, cx, Notice } from "../../components/ui";
import { formatTime } from "../../lib/format";
import { FolderPicker } from "./FolderPicker";

const errText = (e: unknown) => (e instanceof ApiError ? e.message : String(e));

function size(n: number) {
  if (n >= 1 << 20) return `${(n / (1 << 20)).toFixed(1)}MB`;
  return `${Math.max(1, Math.round(n / 1024))}KB`;
}

export function BackupPage() {
  const qc = useQueryClient();
  const q = useQuery({
    queryKey: ["admin-backup"],
    queryFn: () => api<BackupStatus>("/api/admin/backup"),
    refetchInterval: 30_000,
  });
  const save = useMutation({
    mutationFn: (body: { archiveDir?: string; backupDir?: string; rewriteAll?: boolean }) =>
      send<BackupStatus>("PUT", "/api/admin/backup", body),
    onSuccess: (d) => qc.setQueryData(["admin-backup"], d),
  });
  const run = useMutation({
    mutationFn: () => send<{ written: number; error?: string }>("POST", "/api/admin/backup/run"),
    onSettled: () => qc.invalidateQueries({ queryKey: ["admin-backup"] }),
  });
  const dbNow = useMutation({
    mutationFn: () => send<{ path: string }>("POST", "/api/admin/backup/db"),
    onSettled: () => qc.invalidateQueries({ queryKey: ["admin-backup"] }),
  });
  const [picking, setPicking] = useState<"archive" | "backup" | null>(null);
  const [rewriteAll, setRewriteAll] = useState(true);

  if (q.isPending) return <p className="text-sm text-zinc-500">불러오는 중…</p>;
  if (q.error) return <Notice tone="red">{q.error.message}</Notice>;
  const d = q.data;

  return (
    <div className="space-y-5">
      <div>
        <h2 className="text-xl font-bold">백업</h2>
        <p className="mt-1 text-sm text-zinc-600">
          글이 <b>완료</b>되면 글마다 폴더 하나(<code>post.json</code> + 이미지)를 백업 폴더에 자동으로 써요.
          매일 새벽 {d.dailyHour}시에는 DB 파일 사본도 떠요(최근 {d.keep}개).
        </p>
      </div>

      {save.error && (
        <Notice tone="red" icon={<AlertTriangle size={17} />}>
          {errText(save.error)}
        </Notice>
      )}
      {d.status.lastError && (
        <Notice tone="red" icon={<AlertTriangle size={17} />}>
          <b>백업을 쓰지 못하고 있어요</b> ({formatTime(d.status.lastErrorAt)}): {d.status.lastError}
          <br />
          폴더가 사라졌거나 권한이 없을 수 있어요. 아래에서 폴더를 다시 골라 주세요. 1분마다 다시 시도해요.
        </Notice>
      )}

      <div className="grid gap-5 xl:grid-cols-2">
        <DirCard
          title="글 백업 폴더"
          description="완료된 글이 YYYY/MM/번호_제목/ 폴더로 쌓여요."
          dir={d.archive}
          busy={save.isPending}
          onPick={() => setPicking("archive")}
          onReset={() => save.mutate({ archiveDir: "", rewriteAll })}
          footer={
            <div className="space-y-3">
              <div className="flex flex-wrap items-center gap-x-4 gap-y-1 text-sm">
                <span className="inline-flex items-center gap-1.5 text-emerald-700">
                  <CheckCircle2 size={15} /> 백업한 글 <b className="tabular-nums">{d.written}</b>개
                </span>
                <span className={cx("tabular-nums", d.pending > 0 ? "text-amber-700" : "text-zinc-500")}>
                  쓸 차례 {d.pending}개
                </span>
                {d.status.lastRunAt > 0 && (
                  <span className="text-[13px] text-zinc-400">
                    마지막 확인 {formatTime(d.status.lastRunAt)}
                  </span>
                )}
              </div>
              <div className="flex flex-wrap items-center gap-3">
                <Button size="sm" onClick={() => run.mutate()} disabled={run.isPending}>
                  <RotateCcw size={14} /> 지금 쓰기
                </Button>
                <label className="flex items-center gap-1.5 text-[13px] text-zinc-600">
                  <input
                    type="checkbox"
                    className="h-4 w-4 accent-brand-600"
                    checked={rewriteAll}
                    onChange={(e) => setRewriteAll(e.target.checked)}
                  />
                  폴더를 바꾸면 완료된 글을 새 폴더에 모두 다시 쓰기
                </label>
              </div>
              {run.data && (
                <p className={cx("text-[13px]", run.data.error ? "text-red-600" : "text-emerald-700")}>
                  {run.data.written}개 썼어요{run.data.error && ` · 오류: ${run.data.error}`}
                </p>
              )}
            </div>
          }
        />

        <DirCard
          title="DB 사본 폴더"
          description={`매일 ${d.dailyHour}시 alimi-날짜.db (최근 ${d.keep}개). 업데이트 전 사본도 여기에 둬요.`}
          dir={d.backup}
          busy={save.isPending}
          onPick={() => setPicking("backup")}
          onReset={() => save.mutate({ backupDir: "" })}
          footer={
            <div className="space-y-3">
              <div className="flex flex-wrap items-center gap-3">
                <Button size="sm" onClick={() => dbNow.mutate()} disabled={dbNow.isPending}>
                  <Database size={14} /> 지금 사본 뜨기
                </Button>
                {dbNow.data && <span className="text-[13px] text-emerald-700">만들었어요</span>}
                {dbNow.error && <span className="text-[13px] text-red-600">{errText(dbNow.error)}</span>}
              </div>
              {d.dbFiles.length > 0 && (
                <ul className="max-h-40 divide-y divide-zinc-100 overflow-y-auto rounded-lg text-[13px] ring-1 ring-zinc-100">
                  {d.dbFiles.slice(0, 20).map((f) => (
                    <li key={f.name} className="flex items-center gap-3 px-3 py-1.5">
                      <span className="flex-1 truncate font-mono">{f.name}</span>
                      <span className="text-zinc-400 tabular-nums">{size(f.size)}</span>
                      <span className="text-zinc-500">{formatTime(f.at)}</span>
                    </li>
                  ))}
                </ul>
              )}
            </div>
          }
        />
      </div>

      <Notice tone="gray">
        <b>폴더를 고를 때</b>
        <ul className="mt-1 list-disc space-y-0.5 pl-4">
          <li>
            알리미는 Windows 서비스({d.account || "LocalSystem"})로 돌아서, 사람이 연결한{" "}
            <b>네트워크 드라이브 문자(Z: 등)는 못 봐요</b>. 공유 폴더는 <code>\\서버이름\공유\알리미</code>
            처럼 적어 주세요.
          </li>
          <li>
            공유 폴더라면 그 공유에 이 PC(<b>{d.computer}</b>)의 컴퓨터 계정(<code>{d.computer}$</code>)이 쓸
            수 있어야 해요. 저장할 때 실제로 파일을 써 보고, 안 되면 이유를 알려 드려요.
          </li>
          <li>
            같은 PC의 다른 드라이브(D: 등)가 가장 간단해요. PC 디스크가 고장 나도 남게 하려면 공유 폴더를
            권해요.
          </li>
        </ul>
      </Notice>

      <RestoreCard />

      {picking && (
        <FolderPicker
          title={picking === "archive" ? "글 백업 폴더 고르기" : "DB 사본 폴더 고르기"}
          start={picking === "archive" ? d.archive.path : d.backup.path}
          onClose={() => setPicking(null)}
          onPick={(path) => {
            setPicking(null);
            save.mutate(picking === "archive" ? { archiveDir: path, rewriteAll } : { backupDir: path });
          }}
        />
      )}
    </div>
  );
}

function DirCard({
  title,
  description,
  dir,
  busy,
  onPick,
  onReset,
  footer,
}: {
  title: string;
  description: string;
  dir: BackupDir;
  busy: boolean;
  onPick: () => void;
  onReset: () => void;
  footer: React.ReactNode;
}) {
  return (
    <Card title={title} description={description}>
      <div className="space-y-4">
        <div className="flex flex-wrap items-center gap-2 rounded-xl bg-zinc-50 p-3 ring-1 ring-zinc-100">
          <FolderOpen size={18} className="shrink-0 text-amber-500" />
          <code className="min-w-0 flex-1 text-[13px] break-all">{dir.path}</code>
          <span
            className={cx(
              "rounded-full px-2 py-0.5 text-[11px] font-medium",
              dir.custom ? "bg-brand-50 text-brand-700" : "bg-zinc-200/60 text-zinc-600",
            )}
          >
            {dir.custom ? "직접 고름" : "기본"}
          </span>
        </div>
        <div className="flex flex-wrap gap-2">
          <Button variant="primary" size="sm" onClick={onPick} disabled={busy}>
            <FolderOpen size={14} /> 폴더 고르기
          </Button>
          {dir.custom && (
            <Button
              size="sm"
              variant="ghost"
              disabled={busy}
              onClick={() => window.confirm(`기본 폴더(${dir.default})로 돌릴까요?`) && onReset()}
            >
              기본 폴더로
            </Button>
          )}
        </div>
        {footer}
      </div>
    </Card>
  );
}

function RestoreCard() {
  const fileRef = useRef<HTMLInputElement>(null);
  const [files, setFiles] = useState<File[]>([]);
  const restore = useMutation({
    mutationFn: async () => {
      const fd = new FormData();
      files.forEach((f) => fd.append("files", f));
      return api<Restored>("/api/admin/restore", { method: "POST", body: fd });
    },
    onSuccess: () => {
      setFiles([]);
      if (fileRef.current) fileRef.current.value = "";
    },
  });
  return (
    <Card
      title="백업 파일로 글 되살리기"
      description="DB가 사라졌을 때 써요. 백업 폴더의 post.json과 같은 폴더의 이미지(img_01.png …)를 함께 고르거나, 그 폴더를 zip으로 묶어 올리세요."
    >
      <div className="space-y-3">
        <div className="flex flex-wrap items-center gap-2">
          <input
            ref={fileRef}
            type="file"
            multiple
            accept=".json,.zip,image/*"
            aria-label="되살릴 파일"
            className="text-sm file:mr-3 file:h-9 file:rounded-lg file:border-0 file:bg-zinc-100 file:px-3 file:text-sm file:font-medium hover:file:bg-zinc-200"
            onChange={(e) => {
              restore.reset();
              setFiles([...(e.target.files ?? [])]);
            }}
          />
          <Button
            variant="primary"
            disabled={files.length === 0 || restore.isPending}
            onClick={() => restore.mutate()}
          >
            <Upload size={15} /> 되살리기
          </Button>
        </div>
        {files.length > 0 && (
          <p className="flex flex-wrap gap-1.5 text-[13px] text-zinc-600">
            {files.map((f) => (
              <span
                key={f.name}
                className="inline-flex items-center gap-1 rounded-md bg-zinc-100 px-2 py-0.5"
              >
                <FileJson size={12} /> {f.name}
              </span>
            ))}
          </p>
        )}
        {restore.error && <Notice tone="red">{errText(restore.error)}</Notice>}
        {restore.data && (
          <Notice tone="green" icon={<CheckCircle2 size={17} />}>
            <b>“{restore.data.title}”</b>을(를) {restore.data.id}번 글로 되살렸어요(이미지{" "}
            {restore.data.images}개).{" "}
            <Link to={`/posts/${restore.data.id}`} className="font-medium underline">
              글 보기
            </Link>
            {restore.data.notes.length > 0 && (
              <ul className="mt-1 list-disc pl-4 text-[13px]">
                {restore.data.notes.map((n) => (
                  <li key={n}>{n}</li>
                ))}
              </ul>
            )}
          </Notice>
        )}
      </div>
    </Card>
  );
}
