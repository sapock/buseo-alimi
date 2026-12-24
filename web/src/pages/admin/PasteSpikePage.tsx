import { useRef, useState } from "react";
import { EditorContent, useEditor } from "@tiptap/react";
import StarterKit from "@tiptap/starter-kit";
import { TableKit } from "@tiptap/extension-table";
import Image from "@tiptap/extension-image";
import { TextStyleKit } from "@tiptap/extension-text-style";

import { Card } from "../../components/ui";
import { analyzeHtml, verdicts, type ClipboardInfo, type HtmlStats } from "../../spike/analyze";

interface PasteResult {
  at: string;
  clipboard: ClipboardInfo;
  source: HtmlStats;
  result: HtmlStats;
  rawHtml: string;
  resultHtml: string;
}

const MAX_SHOWN = 20_000;

export function PasteSpikePage() {
  const [result, setResult] = useState<PasteResult | null>(null);
  const [includeRaw, setIncludeRaw] = useState(false);
  const [tab, setTab] = useState<"result" | "raw">("result");
  const [copied, setCopied] = useState(false);
  const [imgStatus, setImgStatus] = useState<{ ok: number; broken: number } | null>(null);
  const lastPaste = useRef<{ clipboard: ClipboardInfo; rawHtml: string } | null>(null);

  const editor = useEditor({
    extensions: [
      StarterKit.configure({ link: { openOnClick: false } }),
      TableKit.configure({ table: { resizable: false } }),
      // 시험에서는 data: 이미지도 받아 어떤 형태로 오는지 본다(실제 저장은 서버 업로드로 바꾼다).
      Image.configure({ inline: true, allowBase64: true }),
      TextStyleKit,
    ],
    editorProps: {
      attributes: { class: "tiptap prose-body" },
      handlePaste(view, event) {
        const cd = event.clipboardData;
        if (!cd) return false;
        const html = cd.getData("text/html");
        const files = Array.from(cd.files).map((f) => ({ name: f.name, type: f.type, size: f.size }));
        lastPaste.current = {
          rawHtml: html,
          clipboard: {
            types: Array.from(cd.types),
            htmlLength: html.length,
            textLength: cd.getData("text/plain").length,
            rtfLength: cd.getData("text/rtf").length,
            files,
          },
        };

        // 이미지 파일이 있고 HTML이 없거나 이미지 태그뿐이면(캡처 도구, 메일 이미지 '이미지 복사')
        // 파일로 넣는다. HTML의 주소(사내 메일 서버 등)는 로그인 없이는 안 열릴 수 있어서다.
        // 엑셀·워드는 표와 함께 그림(png)도 넣으므로, 글자가 있는 HTML이면 HTML을 쓴다.
        // 실제 기능에서는 이 자리에서 서버로 올리고 받은 주소를 넣는다.
        const images = Array.from(cd.files).filter((f) => f.type.startsWith("image/"));
        if (images.length > 0 && (!html || onlyImages(html))) {
          const { schema } = view.state;
          const nodes = images.map((f) =>
            schema.nodes.image!.create({ src: URL.createObjectURL(f), alt: f.name }),
          );
          let tr = view.state.tr;
          for (const n of nodes) tr = tr.replaceSelectionWith(n, false);
          view.dispatch(tr);
          queueMicrotask(capture);
          return true;
        }
        // 나머지는 편집기 기본 동작에 맡기고, 반영된 뒤 결과를 잰다.
        setTimeout(capture, 0);
        return false;
      },
    },
  });

  function capture() {
    if (!editor || !lastPaste.current) return;
    setImgStatus(null);
    // 편집기 안의 이미지가 실제로 보이는지(주소가 열리는지) 잠시 뒤에 잰다.
    setTimeout(() => {
      const imgs = Array.from(
        editor.view.dom.querySelectorAll<HTMLImageElement>("img:not(.ProseMirror-separator)"),
      );
      const ok = imgs.filter((i) => i.complete && i.naturalWidth > 0).length;
      setImgStatus({ ok, broken: imgs.length - ok });
    }, 2000);
    const resultHtml = editor.getHTML();
    const { clipboard, rawHtml } = lastPaste.current;
    setResult({
      at: new Date().toISOString(),
      clipboard,
      source: analyzeHtml(rawHtml),
      result: analyzeHtml(resultHtml),
      rawHtml,
      resultHtml,
    });
  }

  const lines = result ? verdicts(result.clipboard, result.source, result.result) : [];
  if (result) {
    const f = result.clipboard.files;
    lines.unshift(
      `클립보드 파일: ${f.length ? f.map((x) => `${x.type || "?"} ${x.size}B`).join(", ") : "없음"}`,
      imgStatus
        ? `편집기 이미지 표시: 보임 ${imgStatus.ok}개, 깨짐 ${imgStatus.broken}개`
        : "편집기 이미지 표시: 확인 중…",
    );
  }

  function report() {
    if (!result) return null;
    return {
      kind: "buseo-alimi/paste-spike",
      version: 1,
      at: result.at,
      userAgent: navigator.userAgent,
      verdicts: lines,
      clipboard: result.clipboard,
      source: result.source,
      result: result.result,
      ...(includeRaw ? { rawHtml: result.rawHtml, resultHtml: result.resultHtml } : {}),
    };
  }

  function download() {
    const r = report();
    if (!r) return;
    const blob = new Blob([JSON.stringify(r, null, 2)], { type: "application/json" });
    const a = document.createElement("a");
    a.href = URL.createObjectURL(blob);
    a.download = `paste-report-${result!.at.replace(/[:.]/g, "-")}.json`;
    a.click();
    URL.revokeObjectURL(a.href);
  }

  async function copySummary() {
    if (!result) return;
    const text = [
      `[붙여넣기 시험] ${new Date(result.at).toLocaleString("ko-KR")}`,
      `브라우저: ${navigator.userAgent}`,
      `클립보드 형식: ${result.clipboard.types.join(", ")}`,
      ...lines.map((l) => "- " + l),
    ].join("\n");
    try {
      await navigator.clipboard.writeText(text);
      setCopied(true);
      setTimeout(() => setCopied(false), 1500);
    } catch {
      window.prompt("아래 내용을 복사하세요", text);
    }
  }

  return (
    <div className="space-y-5">
      <div>
        <h1 className="text-2xl font-bold">메일 붙여넣기 시험</h1>
        <ol className="mt-2 list-decimal space-y-1 pl-5 text-sm text-slate-600">
          <li>Outlook에서 표·이미지가 들어간 메일을 열고 본문을 전부 선택해 복사(Ctrl+A, Ctrl+C)해요.</li>
          <li>아래 칸을 누르고 붙여넣기(Ctrl+V)해요.</li>
          <li>'판정'을 확인하고, '보고서 내려받기'나 '요약 복사'로 결과를 공유해 주세요.</li>
        </ol>
        <p className="mt-2 text-xs text-slate-500">
          붙여넣은 내용은 이 브라우저 안에만 있고 서버로 보내지 않아요. 새로 고치면 사라져요.
        </p>
      </div>

      <Card
        title="붙여넣는 곳"
        actions={
          <button
            type="button"
            className="rounded-md border border-slate-300 px-3 py-1 text-sm hover:bg-slate-50"
            onClick={() => {
              editor?.commands.clearContent();
              setResult(null);
            }}
          >
            비우기
          </button>
        }
      >
        <div className="rounded-lg border border-slate-300 p-3 focus-within:border-blue-500 focus-within:ring-2 focus-within:ring-blue-100">
          <EditorContent editor={editor} />
        </div>
      </Card>

      {result && (
        <>
          <Card
            title="판정"
            actions={
              <div className="flex flex-wrap items-center gap-2">
                <label className="flex items-center gap-1 text-xs text-slate-600">
                  <input
                    type="checkbox"
                    checked={includeRaw}
                    onChange={(e) => setIncludeRaw(e.target.checked)}
                  />
                  보고서에 원본 HTML 포함(메일 내용이 들어가요)
                </label>
                <button
                  type="button"
                  onClick={copySummary}
                  className="rounded-md border border-slate-300 px-3 py-1 text-sm hover:bg-slate-50"
                >
                  {copied ? "복사했어요" : "요약 복사"}
                </button>
                <button
                  type="button"
                  onClick={download}
                  className="rounded-md bg-blue-600 px-3 py-1 text-sm font-medium text-white hover:bg-blue-700"
                >
                  보고서 내려받기
                </button>
              </div>
            }
          >
            <ul className="list-disc space-y-1 pl-5 text-sm">
              {lines.map((l) => (
                <li key={l} className={l.startsWith("⚠") ? "font-medium text-red-700" : undefined}>
                  {l}
                </li>
              ))}
            </ul>
          </Card>

          <Card title="자세히">
            <StatsTable source={result.source} result={result.result} />
            <p className="mt-3 text-xs text-slate-500">
              클립보드 형식: {result.clipboard.types.join(", ") || "(없음)"} · HTML{" "}
              {result.clipboard.htmlLength}자 · 글자 {result.clipboard.textLength}자 · RTF{" "}
              {result.clipboard.rtfLength}자 · 파일{" "}
              {result.clipboard.files.map((f) => `${f.name}(${f.type}, ${f.size}B)`).join(", ") || "없음"}
            </p>
            <div className="mt-4 flex gap-1 border-b border-slate-200 text-sm">
              {(
                [
                  ["result", "편집기 결과 HTML"],
                  ["raw", "클립보드 원본 HTML"],
                ] as const
              ).map(([key, label]) => (
                <button
                  key={key}
                  type="button"
                  onClick={() => setTab(key)}
                  className={
                    "-mb-px border-b-2 px-3 py-1.5 " +
                    (tab === key
                      ? "border-blue-600 font-semibold text-blue-700"
                      : "border-transparent text-slate-500")
                  }
                >
                  {label}
                </button>
              ))}
            </div>
            <pre className="mt-2 max-h-96 overflow-auto rounded-md bg-slate-900 p-3 text-xs whitespace-pre-wrap break-all text-slate-100">
              {truncate(tab === "result" ? result.resultHtml : result.rawHtml)}
            </pre>
          </Card>
        </>
      )}
    </div>
  );
}

/** HTML에 글자는 없고 이미지만 있는지(브라우저 '이미지 복사'가 넣는 모양). */
function onlyImages(html: string) {
  const doc = new DOMParser().parseFromString(html, "text/html");
  return doc.body.textContent?.trim() === "" && doc.body.querySelector("img") !== null;
}

function truncate(s: string) {
  return s.length > MAX_SHOWN
    ? s.slice(0, MAX_SHOWN) + `\n… (${s.length - MAX_SHOWN}자 더 있음)`
    : s || "(비어 있음)";
}

function StatsTable({ source, result }: { source: HtmlStats; result: HtmlStats }) {
  const rows: [string, (s: HtmlStats) => number][] = [
    ["HTML 길이", (s) => s.length],
    ["표", (s) => s.tables],
    ["링크", (s) => s.links],
    ["이미지(전체)", (s) => s.imageTotal],
    ["  http(s)", (s) => s.images.http + s.images.https],
    ["  data:", (s) => s.images.data],
    ["  cid:", (s) => s.images.cid],
    ["  file:", (s) => s.images.file],
    ["  blob:", (s) => s.images.blob],
    ["  기타", (s) => s.images.relative + s.images.other],
    ["Outlook VML 이미지", (s) => s.vmlImages],
    ["style 붙은 요소", (s) => s.styled],
    ["Outlook 흔적", (s) => s.msoMarkers],
  ];
  return (
    <table className="w-full max-w-md text-sm">
      <thead>
        <tr className="text-left text-slate-500">
          <th className="py-1 font-medium">항목</th>
          <th className="py-1 text-right font-medium">원본</th>
          <th className="py-1 text-right font-medium">편집기</th>
        </tr>
      </thead>
      <tbody>
        {rows.map(([label, get]) => (
          <tr key={label} className="border-t border-slate-100">
            <td className="py-1 whitespace-pre">{label}</td>
            <td className="py-1 text-right tabular-nums">{get(source)}</td>
            <td className="py-1 text-right tabular-nums">{get(result)}</td>
          </tr>
        ))}
      </tbody>
    </table>
  );
}
