import { useEffect, useRef, useState } from "react";
import { EditorContent, useEditor, useEditorState, type Editor } from "@tiptap/react";
import StarterKit from "@tiptap/starter-kit";
import Image from "@tiptap/extension-image";
import { TableCell, TableHeader, TableKit } from "@tiptap/extension-table";
import { BackgroundColor, Color, TextStyle } from "@tiptap/extension-text-style";
import TextAlign from "@tiptap/extension-text-align";

import { uploadImage } from "../api/client";

// 표 칸 배경색(메일 표의 색 칸을 살린다).
const cellBackground = {
  backgroundColor: {
    default: null as string | null,
    parseHTML: (el: HTMLElement) => el.style.backgroundColor || el.getAttribute("bgcolor") || null,
    renderHTML: (attrs: Record<string, unknown>) =>
      attrs.backgroundColor ? { style: `background-color: ${attrs.backgroundColor as string}` } : {},
  },
};
const ColorCell = TableCell.extend({
  addAttributes() {
    return { ...this.parent?.(), ...cellBackground };
  },
});
const ColorHeader = TableHeader.extend({
  addAttributes() {
    return { ...this.parent?.(), ...cellBackground };
  },
});

const TEXT_COLORS = [
  ["빨강", "#dc2626"],
  ["주황", "#ea580c"],
  ["초록", "#16a34a"],
  ["파랑", "#2563eb"],
  ["회색", "#64748b"],
] as const;
const BG_COLORS = [
  ["노랑", "#fef08a"],
  ["연두", "#bbf7d0"],
  ["하늘", "#bfdbfe"],
  ["분홍", "#fecdd3"],
  ["회색", "#e2e8f0"],
] as const;

/** HTML에 글자는 없고 이미지만 있는지(브라우저 '이미지 복사'가 넣는 모양). */
function onlyImages(html: string) {
  const doc = new DOMParser().parseFromString(html, "text/html");
  return doc.body.textContent?.trim() === "" && doc.body.querySelector("img") !== null;
}

/** 서식(HTML) 본문 편집기. 붙여넣은 이미지 파일은 바로 서버에 올린다. */
export function RichEditor({
  initialHtml,
  onChange,
  onReady,
}: {
  initialHtml: string;
  onChange: (html: string) => void;
  onReady?: (editor: Editor) => void;
}) {
  const [uploading, setUploading] = useState(0);
  const [uploadError, setUploadError] = useState("");
  const [broken, setBroken] = useState(0);
  const fileRef = useRef<HTMLInputElement>(null);
  const editorRef = useRef<Editor | null>(null);

  async function insertFiles(files: File[], pos?: number) {
    const ed = editorRef.current;
    if (!ed) return;
    setUploadError("");
    for (const f of files) {
      setUploading((n) => n + 1);
      try {
        const u = await uploadImage(f, f.name || "image.png");
        const chain = ed.chain().focus();
        if (pos != null) chain.insertContentAt(pos, { type: "image", attrs: { src: u.url } });
        else chain.setImage({ src: u.url });
        chain.run();
      } catch (e) {
        setUploadError(e instanceof Error ? e.message : String(e));
      } finally {
        setUploading((n) => n - 1);
      }
    }
  }

  const editor = useEditor({
    extensions: [
      StarterKit.configure({ link: { openOnClick: false, autolink: true, defaultProtocol: "https" } }),
      // 메일에서 붙인 data: 이미지는 저장할 때 서버가 파일로 바꾼다.
      Image.configure({ inline: true, allowBase64: true }),
      TableKit.configure({ table: { resizable: false }, tableCell: false, tableHeader: false }),
      ColorCell,
      ColorHeader,
      TextStyle,
      Color,
      BackgroundColor,
      TextAlign.configure({ types: ["heading", "paragraph", "tableCell", "tableHeader"] }),
    ],
    content: initialHtml,
    editorProps: {
      attributes: { class: "tiptap prose-body px-3 py-2", "aria-label": "본문" },
      handlePaste(_view, event) {
        const cd = event.clipboardData;
        if (!cd) return false;
        const images = Array.from(cd.files).filter((f) => f.type.startsWith("image/"));
        const html = cd.getData("text/html");
        // 엑셀·워드는 표와 함께 그림(png)도 넣으므로, 글자가 있는 HTML이면 HTML을 쓴다.
        if (images.length > 0 && (!html || onlyImages(html))) {
          void insertFiles(images);
          return true;
        }
        return false;
      },
      handleDrop(view, event) {
        const images = Array.from(event.dataTransfer?.files ?? []).filter((f) => f.type.startsWith("image/"));
        if (images.length === 0) return false;
        const pos = view.posAtCoords({ left: event.clientX, top: event.clientY })?.pos;
        void insertFiles(images, pos);
        return true;
      },
    },
    onUpdate: ({ editor }) => onChange(editor.getHTML()),
    onCreate: ({ editor }) => {
      editorRef.current = editor;
      onReady?.(editor);
    },
  });

  // 열리지 않는 이미지(사내 메일 서버 주소 등) 세기.
  const boxRef = useRef<HTMLDivElement>(null);
  useEffect(() => {
    const dom = boxRef.current;
    if (!editor || !dom) return;
    const count = () => {
      const imgs = Array.from(dom.querySelectorAll<HTMLImageElement>("img:not(.ProseMirror-separator)"));
      let n = 0;
      for (const i of imgs) {
        const bad = i.complete && i.naturalWidth === 0;
        i.classList.toggle("img-broken", bad);
        if (bad) n++;
      }
      setBroken(n);
    };
    const onLoadOrError = (e: Event) => {
      if (e.target instanceof HTMLImageElement) count();
    };
    dom.addEventListener("error", onLoadOrError, true);
    dom.addEventListener("load", onLoadOrError, true);
    editor.on("update", count);
    const t = setTimeout(count, 500);
    return () => {
      clearTimeout(t);
      dom.removeEventListener("error", onLoadOrError, true);
      dom.removeEventListener("load", onLoadOrError, true);
      editor.off("update", count);
    };
  }, [editor]);

  return (
    <div className="rounded-lg border border-slate-300 bg-white focus-within:border-blue-500">
      {editor && <Toolbar editor={editor} onImage={() => fileRef.current?.click()} />}
      <input
        ref={fileRef}
        type="file"
        accept="image/png,image/jpeg,image/gif,image/webp"
        multiple
        className="hidden"
        onChange={(e) => {
          const files = Array.from(e.target.files ?? []);
          e.target.value = "";
          void insertFiles(files);
        }}
      />
      <div ref={boxRef}>
        <EditorContent editor={editor} />
      </div>
      {(uploading > 0 || uploadError || broken > 0) && (
        <div className="space-y-1 border-t border-slate-200 px-3 py-2 text-sm">
          {uploading > 0 && <p className="text-slate-600">이미지 올리는 중… ({uploading})</p>}
          {uploadError && <p className="text-red-700">이미지를 올리지 못했어요: {uploadError}</p>}
          {broken > 0 && (
            <p className="text-amber-800">
              ⚠ 열리지 않는 이미지 {broken}개(빨간 점선). 사내 메일 안의 이미지는 알리미가 가져오지 못할 수
              있어요 — 메일에서 이미지를 <b>오른쪽 클릭 → 이미지 복사</b>한 뒤 여기에 붙여 넣어 주세요.
            </p>
          )}
        </div>
      )}
    </div>
  );
}

function Toolbar({ editor, onImage }: { editor: Editor; onImage: () => void }) {
  const s = useEditorState({
    editor,
    selector: ({ editor: e }) => ({
      bold: e.isActive("bold"),
      italic: e.isActive("italic"),
      underline: e.isActive("underline"),
      strike: e.isActive("strike"),
      h2: e.isActive("heading", { level: 2 }),
      h3: e.isActive("heading", { level: 3 }),
      bullet: e.isActive("bulletList"),
      ordered: e.isActive("orderedList"),
      quote: e.isActive("blockquote"),
      link: e.isActive("link"),
      table: e.isActive("table"),
      left: e.isActive({ textAlign: "left" }),
      center: e.isActive({ textAlign: "center" }),
      right: e.isActive({ textAlign: "right" }),
    }),
  });
  const c = () => editor.chain().focus();

  const setLink = () => {
    const prev = (editor.getAttributes("link").href as string | undefined) ?? "";
    const url = window.prompt("링크 주소 (비우면 링크 지우기)", prev || "https://");
    if (url === null) return;
    if (url.trim() === "" || url.trim() === "https://") c().extendMarkRange("link").unsetLink().run();
    else c().extendMarkRange("link").setLink({ href: url.trim() }).run();
  };

  return (
    <div className="sticky top-14 z-[5] flex flex-wrap items-center gap-0.5 rounded-t-lg border-b border-slate-200 bg-slate-50 px-1.5 py-1">
      <Btn on={s.bold} title="굵게 (Ctrl+B)" onClick={() => c().toggleBold().run()}>
        <b>B</b>
      </Btn>
      <Btn on={s.italic} title="기울임 (Ctrl+I)" onClick={() => c().toggleItalic().run()}>
        <i>I</i>
      </Btn>
      <Btn on={s.underline} title="밑줄 (Ctrl+U)" onClick={() => c().toggleUnderline().run()}>
        <u>U</u>
      </Btn>
      <Btn on={s.strike} title="취소선" onClick={() => c().toggleStrike().run()}>
        <s>S</s>
      </Btn>
      <Sep />
      <Palette
        label="글자색"
        swatch="A"
        colors={TEXT_COLORS}
        onPick={(v) => (v ? c().setColor(v).run() : c().unsetColor().run())}
      />
      <Palette
        label="형광펜"
        swatch="▮"
        colors={BG_COLORS}
        onPick={(v) => (v ? c().setBackgroundColor(v).run() : c().unsetBackgroundColor().run())}
      />
      <Sep />
      <Btn on={s.h2} title="큰 제목" onClick={() => c().toggleHeading({ level: 2 }).run()}>
        제목
      </Btn>
      <Btn on={s.h3} title="작은 제목" onClick={() => c().toggleHeading({ level: 3 }).run()}>
        소제목
      </Btn>
      <Btn on={s.bullet} title="글머리 목록" onClick={() => c().toggleBulletList().run()}>
        • 목록
      </Btn>
      <Btn on={s.ordered} title="번호 목록" onClick={() => c().toggleOrderedList().run()}>
        1. 목록
      </Btn>
      <Btn on={s.quote} title="인용" onClick={() => c().toggleBlockquote().run()}>
        ❝
      </Btn>
      <Sep />
      <Btn on={s.left} title="왼쪽 정렬" onClick={() => c().setTextAlign("left").run()}>
        ⇤
      </Btn>
      <Btn on={s.center} title="가운데 정렬" onClick={() => c().setTextAlign("center").run()}>
        ↔
      </Btn>
      <Btn on={s.right} title="오른쪽 정렬" onClick={() => c().setTextAlign("right").run()}>
        ⇥
      </Btn>
      <Sep />
      <Btn on={s.link} title="링크" onClick={setLink}>
        🔗 링크
      </Btn>
      <Btn title="이미지 넣기" onClick={onImage}>
        🖼 이미지
      </Btn>
      <Btn title="표 넣기" onClick={() => c().insertTable({ rows: 3, cols: 3, withHeaderRow: true }).run()}>
        ▦ 표
      </Btn>
      {s.table && (
        <>
          <Sep />
          <Btn title="아래에 줄 넣기" onClick={() => c().addRowAfter().run()}>
            +줄
          </Btn>
          <Btn title="오른쪽에 칸 넣기" onClick={() => c().addColumnAfter().run()}>
            +칸
          </Btn>
          <Btn title="줄 지우기" onClick={() => c().deleteRow().run()}>
            −줄
          </Btn>
          <Btn title="칸 지우기" onClick={() => c().deleteColumn().run()}>
            −칸
          </Btn>
          <Palette
            label="칸 색"
            swatch="■"
            colors={BG_COLORS}
            onPick={(v) => c().setCellAttribute("backgroundColor", v).run()}
          />
          <Btn title="표 지우기" onClick={() => c().deleteTable().run()}>
            표 삭제
          </Btn>
        </>
      )}
      <Sep />
      <Btn title="되돌리기 (Ctrl+Z)" onClick={() => c().undo().run()}>
        ↶
      </Btn>
      <Btn title="다시 하기 (Ctrl+Y)" onClick={() => c().redo().run()}>
        ↷
      </Btn>
    </div>
  );
}

function Btn({
  on,
  title,
  onClick,
  children,
}: {
  on?: boolean;
  title: string;
  onClick: () => void;
  children: React.ReactNode;
}) {
  return (
    <button
      type="button"
      title={title}
      aria-label={title}
      aria-pressed={on}
      onMouseDown={(e) => e.preventDefault()}
      onClick={onClick}
      className={`min-w-8 rounded px-1.5 py-1 text-sm ${on ? "bg-blue-100 text-blue-800" : "text-slate-700 hover:bg-slate-200"}`}
    >
      {children}
    </button>
  );
}

function Sep() {
  return <span className="mx-1 h-5 w-px bg-slate-300" />;
}

function Palette({
  label,
  swatch,
  colors,
  onPick,
}: {
  label: string;
  swatch: string;
  colors: readonly (readonly [string, string])[];
  onPick: (v: string | null) => void;
}) {
  const [open, setOpen] = useState(false);
  return (
    <div className="relative">
      <Btn title={label} onClick={() => setOpen((o) => !o)}>
        {swatch} ▾
      </Btn>
      {open && (
        <div
          className="absolute left-0 top-full z-10 mt-1 flex gap-1 rounded-md border border-slate-200 bg-white p-1.5 shadow-lg"
          onMouseLeave={() => setOpen(false)}
        >
          {colors.map(([name, v]) => (
            <button
              key={v}
              type="button"
              title={name}
              aria-label={`${label} ${name}`}
              onMouseDown={(e) => e.preventDefault()}
              onClick={() => {
                onPick(v);
                setOpen(false);
              }}
              className="h-6 w-6 rounded border border-slate-300"
              style={{ background: v }}
            />
          ))}
          <button
            type="button"
            title="없애기"
            onMouseDown={(e) => e.preventDefault()}
            onClick={() => {
              onPick(null);
              setOpen(false);
            }}
            className="h-6 rounded border border-slate-300 px-1 text-xs text-slate-600"
          >
            없음
          </button>
        </div>
      )}
    </div>
  );
}
