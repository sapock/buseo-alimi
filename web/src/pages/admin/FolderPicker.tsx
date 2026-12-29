import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { ArrowUp, Check, Folder, FolderPlus, HardDrive, X } from "lucide-react";

import { api, ApiError, send, type FolderListing } from "../../api/client";
import { Button, cx, inputClass, Notice } from "../../components/ui";

/**
 * 서버 PC(알리미가 도는 PC)의 폴더를 찾아 고르는 창.
 * 브라우저가 아니라 서버가 폴더를 읽으므로, 여기 보이는 폴더는 알리미 서비스도 볼 수 있어요.
 */
export function FolderPicker({
  title,
  start,
  onPick,
  onClose,
}: {
  title: string;
  start: string;
  onPick: (path: string) => void;
  onClose: () => void;
}) {
  const [path, setPath] = useState(start);
  const [typed, setTyped] = useState(start);
  const [newName, setNewName] = useState("");
  const [mkErr, setMkErr] = useState("");
  const q = useQuery({
    queryKey: ["fs", path],
    queryFn: () => api<FolderListing>(`/api/admin/fs?path=${encodeURIComponent(path)}`),
  });
  const go = (p: string) => {
    setPath(p);
    setTyped(p);
    setMkErr("");
  };
  const mkdir = async () => {
    try {
      const r = await send<{ path: string }>("POST", "/api/admin/fs/mkdir", { parent: path, name: newName });
      setNewName("");
      go(r.path);
    } catch (e) {
      setMkErr(e instanceof ApiError ? e.message : String(e));
    }
  };
  const l = q.data;
  return (
    <div
      className="fixed inset-0 z-30 flex items-start justify-center overflow-y-auto bg-zinc-900/40 p-4 sm:pt-16"
      onMouseDown={(e) => e.target === e.currentTarget && onClose()}
    >
      <div role="dialog" aria-label={title} className="w-full max-w-2xl rounded-2xl bg-white shadow-xl">
        <div className="flex items-center justify-between border-b border-zinc-100 px-5 py-4">
          <div>
            <h2 className="font-semibold">{title}</h2>
            <p className="text-[13px] text-zinc-500">
              알리미가 설치된 PC의 폴더예요. 공유 폴더는 \\서버\공유 를 위 칸에 적어 열어 보세요.
            </p>
          </div>
          <button
            type="button"
            aria-label="닫기"
            onClick={onClose}
            className="text-zinc-400 hover:text-zinc-700"
          >
            <X size={18} />
          </button>
        </div>

        <div className="space-y-3 px-5 py-4">
          <form
            className="flex gap-2"
            onSubmit={(e) => {
              e.preventDefault();
              go(typed.trim());
            }}
          >
            <input
              aria-label="폴더 경로"
              className={cx(inputClass, "font-mono text-[13px]")}
              value={typed}
              onChange={(e) => setTyped(e.target.value)}
              placeholder="D:\알리미백업"
            />
            <Button type="submit">열기</Button>
          </form>

          {l && l.roots.length > 1 && (
            <div className="flex flex-wrap gap-1.5">
              {l.roots.map((r) => (
                <button
                  key={r.path}
                  type="button"
                  onClick={() => go(r.path)}
                  className={cx(
                    "inline-flex items-center gap-1 rounded-lg px-2.5 py-1 text-[13px] ring-1 ring-zinc-200 hover:bg-zinc-50",
                    l.path.toUpperCase().startsWith(r.path.toUpperCase()) &&
                      "bg-brand-50 text-brand-700 ring-brand-200",
                  )}
                >
                  <HardDrive size={13} /> {r.name}
                </button>
              ))}
            </div>
          )}

          <div className="overflow-hidden rounded-xl ring-1 ring-zinc-200">
            <div className="flex items-center gap-2 border-b border-zinc-100 bg-zinc-50 px-3 py-2 text-[13px]">
              <Button
                size="sm"
                variant="ghost"
                disabled={!l?.parent && !l?.path}
                onClick={() => go(l?.parent ?? "")}
              >
                <ArrowUp size={14} /> 위로
              </Button>
              <span className="truncate font-mono text-zinc-600">{l?.path || "드라이브"}</span>
            </div>
            <ul className="h-72 overflow-y-auto py-1">
              {q.isPending && <li className="px-4 py-3 text-sm text-zinc-500">불러오는 중…</li>}
              {l?.error && <li className="px-4 py-3 text-sm text-red-600">{l.error}</li>}
              {l && !l.error && l.dirs.length === 0 && (
                <li className="px-4 py-3 text-sm text-zinc-400">하위 폴더가 없어요</li>
              )}
              {l?.dirs.map((d) => (
                <li key={d.path}>
                  <button
                    type="button"
                    onClick={() => go(d.path)}
                    className="flex w-full items-center gap-2 px-4 py-1.5 text-left text-sm hover:bg-brand-50/60"
                  >
                    <Folder size={16} className="shrink-0 text-amber-500" />
                    <span className="truncate">{d.name}</span>
                  </button>
                </li>
              ))}
            </ul>
          </div>

          {l?.path && !l.error && (
            <div className="flex flex-wrap items-center gap-2">
              <input
                aria-label="새 폴더 이름"
                className={cx(inputClass, "max-w-56")}
                value={newName}
                onChange={(e) => setNewName(e.target.value)}
                placeholder="새 폴더 이름"
              />
              <Button size="sm" disabled={!newName.trim()} onClick={() => void mkdir()}>
                <FolderPlus size={14} /> 새 폴더
              </Button>
              {mkErr && <span className="text-[13px] text-red-600">{mkErr}</span>}
            </div>
          )}
          {!l?.path && <Notice tone="gray">드라이브를 고른 뒤 폴더로 들어가세요.</Notice>}
        </div>

        <div className="flex items-center justify-end gap-2 border-t border-zinc-100 px-5 py-3">
          <Button variant="ghost" onClick={onClose}>
            취소
          </Button>
          <Button variant="primary" disabled={!l?.path || !!l.error} onClick={() => l && onPick(l.path)}>
            <Check size={15} /> 이 폴더로 정하기
          </Button>
        </div>
      </div>
    </div>
  );
}
