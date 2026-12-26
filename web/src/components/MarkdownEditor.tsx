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
    <div className="grid gap-3 md:grid-cols-2">
      <div>
        <textarea
          ref={ref}
          value={value}
          onChange={(e) => onChange(e.target.value)}
          onPaste={onPaste}
          aria-label="마크다운 본문"
          placeholder={"# 제목\n\n**굵게**, - 목록, | 표 | 칸 |\n\n이미지는 붙여 넣으면 올라가요."}
          className="h-96 w-full resize-y rounded-lg border border-slate-300 p-3 font-mono text-sm focus:border-blue-500 focus:outline-none"
        />
        {uploading > 0 && <p className="text-sm text-slate-600">이미지 올리는 중… ({uploading})</p>}
        {error && <p className="text-sm text-red-700">이미지를 올리지 못했어요: {error}</p>}
      </div>
      <div className="h-96 overflow-auto rounded-lg border border-slate-200 bg-white p-3">
        <p className="mb-2 text-xs text-slate-400">미리보기</p>
        <div className="prose-body" dangerouslySetInnerHTML={{ __html: html }} />
      </div>
    </div>
  );
}
