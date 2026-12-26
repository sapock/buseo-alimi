import { useEffect, useRef, useState } from "react";

import { send, uploadImage } from "../api/client";

/** 마크다운 본문: 왼쪽 입력, 오른쪽 미리보기(서버가 렌더·소독한 결과). */
export function MarkdownEditor({ value, onChange }: { value: string; onChange: (v: string) => void }) {
  const ref = useRef<HTMLTextAreaElement>(null);
  const [html, setHtml] = useState("");
  const [uploading, setUploading] = useState(0);
  const [error, setError] = useState("");

  useEffect(() => {
    const t = setTimeout(() => {
      send<{ html: string }>("POST", "/api/content/preview", { format: "md", source: value })
        .then((r) => setHtml(r.html))
        .catch(() => {});
    }, 400);
    return () => clearTimeout(t);
  }, [value]);

  // 커서 자리에 글자를 넣는다.
  function insertAtCursor(text: string) {
    const ta = ref.current;
    const cur = ta?.value ?? value;
    const start = ta?.selectionStart ?? cur.length;
    const end = ta?.selectionEnd ?? cur.length;
    onChange(cur.slice(0, start) + text + cur.slice(end));
    requestAnimationFrame(() => {
      if (!ta) return;
      ta.focus();
      ta.selectionStart = ta.selectionEnd = start + text.length;
    });
  }

  async function onPaste(e: React.ClipboardEvent<HTMLTextAreaElement>) {
    const images = Array.from(e.clipboardData.files).filter((f) => f.type.startsWith("image/"));
    if (images.length === 0) return;
    e.preventDefault();
    setError("");
    for (const f of images) {
      setUploading((n) => n + 1);
      try {
        const u = await uploadImage(f, f.name || "image.png");
        insertAtCursor(`![](${u.url})\n`);
      } catch (err) {
        setError(err instanceof Error ? err.message : String(err));
      } finally {
        setUploading((n) => n - 1);
      }
    }
  }

  return (
    <div className="surface grid overflow-hidden md:grid-cols-2 md:divide-x md:divide-zinc-100">
      <div className="flex flex-col">
        <p className="border-b border-zinc-100 px-4 py-2 text-xs font-medium text-zinc-500">마크다운</p>
        <textarea
          ref={ref}
          value={value}
          onChange={(e) => onChange(e.target.value)}
          onPaste={onPaste}
          aria-label="마크다운 본문"
          placeholder={"# 제목\n\n**굵게**, - 목록, | 표 | 칸 |\n\n이미지는 붙여 넣으면 올라가요."}
          className="h-96 w-full flex-1 resize-y border-0 bg-transparent px-4 py-3 font-mono text-[13px] leading-relaxed focus:ring-0 focus:outline-none"
        />
        {(uploading > 0 || error) && (
          <p className={"px-4 pb-2 text-[13px] " + (error ? "text-red-600" : "text-zinc-600")}>
            {error ? `이미지를 올리지 못했어요: ${error}` : `이미지 올리는 중… (${uploading})`}
          </p>
        )}
      </div>
      <div className="flex flex-col border-t border-zinc-100 bg-zinc-50/50 md:border-t-0">
        <p className="border-b border-zinc-100 px-4 py-2 text-xs font-medium text-zinc-500">미리보기</p>
        <div className="prose-body h-96 overflow-auto px-4 py-3" dangerouslySetInnerHTML={{ __html: html }} />
      </div>
    </div>
  );
}
