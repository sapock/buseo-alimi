import { useEffect, useMemo, useRef, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Link, useNavigate, useParams } from "react-router";
import type { Editor } from "@tiptap/react";
import TurndownService from "turndown";
import { gfm } from "turndown-plugin-gfm";

import {
  api,
  ApiError,
  send,
  type BodyFormat,
  type Category,
  type Member,
  type PostInput,
  type PostLink,
  type PostView,
  type SaveResult,
} from "../../api/client";
import { MarkdownEditor } from "../../components/MarkdownEditor";
import { PeoplePicker } from "../../components/PeoplePicker";
import { RichEditor } from "../../components/RichEditor";
import { Button, inputBase, inputClass } from "../../components/ui";
import { formatDue, fromInputs, quickDues, toInputs } from "../../lib/due";

interface Draft {
  category: Category;
  title: string;
  format: BodyFormat;
  html: string;
  md: string;
  dueDate: string;
  dueTime: string;
  targetType: "all" | "selected";
  targets: string[];
  editors: string[];
  links: PostLink[];
}

const empty: Draft = {
  category: "notice",
  title: "",
  format: "html",
  html: "",
  md: "",
  dueDate: "",
  dueTime: "18:00",
  targetType: "all",
  targets: [],
  editors: [],
  links: [],
};

function fromPost(v: PostView): Draft {
  const p = v.post;
  const due = toInputs(p.dueAt);
  return {
    category: p.category,
    title: p.title,
    format: p.bodyFormat,
    html: p.bodyFormat === "html" ? p.bodySource : "",
    md: p.bodyFormat === "md" ? p.bodySource : "",
    dueDate: due.date,
    dueTime: due.time,
    targetType: p.targetType,
    targets: p.targetType === "selected" ? p.targets.map((t) => t.id) : [],
    editors: p.editors.map((e) => e.id),
    links: p.links,
  };
}

/** 마크다운 표로 바뀌도록 편집기 표를 다듬는다: colgroup을 빼고, 칸 안의 문단을 줄바꿈으로 잇는다. */
function tidyTables(html: string) {
  const doc = new DOMParser().parseFromString(html, "text/html");
  doc.querySelectorAll("colgroup").forEach((c) => c.remove());
  doc.querySelectorAll("td, th").forEach((cell) => {
    const ps = Array.from(cell.children).filter((c) => c.tagName === "P");
    if (ps.length === 0) return;
    cell.innerHTML = ps.map((p) => p.innerHTML).join("<br>");
  });
  return doc.body.innerHTML;
}

const draftKey = (id?: string) => `alimi.draft.${id ? "edit." + id : "new"}`;

function same(a: Draft, b: Draft) {
  return JSON.stringify(a) === JSON.stringify(b);
}

/** 글쓰기·고치기(한 화면). */
export function PostFormPage() {
  const { id } = useParams();
  const existing = useQuery({
    queryKey: ["post", Number(id)],
    queryFn: () => api<PostView>(`/api/posts/${id}`),
    enabled: !!id,
  });
  if (id && existing.isPending) return <p className="text-sm text-slate-500">불러오는 중…</p>;
  if (id && existing.error) return <p className="text-sm text-red-700">{existing.error.message}</p>;
  if (id && existing.data && !existing.data.canEdit) {
    return <p className="text-sm text-red-700">이 글을 고칠 권한이 없어요.</p>;
  }
  const initial = existing.data ? fromPost(existing.data) : empty;
  return <PostForm key={id ?? "new"} id={id} initial={initial} />;
}

function PostForm({ id, initial }: { id?: string; initial: Draft }) {
  const navigate = useNavigate();
  const qc = useQueryClient();
  const key = draftKey(id);
  const [d, setD] = useState<Draft>(initial);
  const [saved, setSaved] = useState<Draft | null>(() => {
    try {
      const raw = localStorage.getItem(key);
      const x = raw ? ({ ...empty, ...JSON.parse(raw) } as Draft) : null;
      return x && !same(x, initial) ? x : null;
    } catch {
      return null;
    }
  });
  const [editorKey, setEditorKey] = useState(0); // 본문을 바깥에서 바꿀 때 편집기를 새로 만든다
  const editorRef = useRef<Editor | null>(null);
  const set = <K extends keyof Draft>(k: K, v: Draft[K]) => setD((x) => ({ ...x, [k]: v }));

  const members = useQuery({
    queryKey: ["members", { inactive: false }],
    queryFn: () => api<Member[]>("/api/members"),
  });

  // 입력을 멈추고 1초 뒤 브라우저에 임시 저장(이어서 쓸지 묻는 동안은 저장하지 않는다).
  useEffect(() => {
    if (saved) return;
    const t = setTimeout(() => {
      if (same(d, initial)) localStorage.removeItem(key);
      else localStorage.setItem(key, JSON.stringify(d));
    }, 1000);
    return () => clearTimeout(t);
  }, [d, initial, key, saved]);

  const dueAt = fromInputs(d.dueDate, d.dueTime);
  const needsDue = d.category === "todo" && dueAt == null;
  const needsTargets = d.targetType === "selected" && d.targets.length === 0;

  const save = useMutation({
    mutationFn: () => {
      const input: PostInput = {
        category: d.category,
        title: d.title,
        bodyFormat: d.format,
        bodySource: d.format === "html" ? d.html : d.md,
        dueAt,
        targetType: d.targetType,
        targets: d.targetType === "selected" ? d.targets : [],
        editors: d.editors,
        links: d.links.filter((l) => l.url.trim() !== ""),
      };
      return id
        ? send<SaveResult>("PUT", `/api/posts/${id}`, input)
        : send<SaveResult>("POST", "/api/posts", input);
    },
    onSuccess: (r) => {
      localStorage.removeItem(key);
      qc.invalidateQueries({ queryKey: ["posts"] });
      qc.setQueryData(["post", r.post.id], { post: r.post, canEdit: r.canEdit, isTarget: r.isTarget });
      navigate(`/posts/${r.post.id}`, { state: { failedImages: r.failedImages } });
    },
  });

  async function switchFormat(to: BodyFormat) {
    if (to === d.format) return;
    if (to === "md") {
      const html = editorRef.current?.getHTML() ?? d.html;
      const blank =
        !new DOMParser().parseFromString(html, "text/html").body.textContent?.trim() &&
        !html.includes("<img");
      if (
        !blank &&
        !window.confirm("마크다운으로 바꾸면 글자색·표 칸 색 같은 서식이 일부 사라질 수 있어요. 바꿀까요?")
      )
        return;
      const td = new TurndownService({
        headingStyle: "atx",
        bulletListMarker: "-",
        codeBlockStyle: "fenced",
      });
      td.use(gfm);
      setD((x) => ({ ...x, format: "md", md: blank ? "" : td.turndown(tidyTables(html)) }));
    } else {
      let html = "";
      if (d.md.trim()) {
        try {
          html = (
            await send<{ html: string }>("POST", "/api/content/preview", { format: "md", source: d.md })
          ).html;
        } catch {
          return;
        }
      }
      setD((x) => ({ ...x, format: "html", html }));
      setEditorKey((k) => k + 1);
    }
  }

  const memberList = useMemo(() => members.data ?? [], [members.data]);

  return (
    <form
      className="space-y-5"
      onSubmit={(e) => {
        e.preventDefault();
        if (!needsDue && !needsTargets && d.title.trim()) save.mutate();
      }}
    >
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h1 className="text-2xl font-bold">{id ? "글 고치기" : "새 글"}</h1>
        <Link to={id ? `/posts/${id}` : "/"} className="text-sm text-slate-500 underline">
          취소
        </Link>
      </div>

      {saved && (
        <div className="flex flex-wrap items-center gap-2 rounded-lg border border-amber-200 bg-amber-50 p-3 text-sm text-amber-900">
          <span>
            저장하지 않고 닫은 글이 있어요{saved.title ? ` — '${saved.title}'` : ""}. 이어서 쓸까요?
          </span>
          <Button
            variant="primary"
            onClick={() => {
              setD(saved);
              setSaved(null);
              setEditorKey((k) => k + 1);
            }}
          >
            이어서 쓰기
          </Button>
          <Button
            onClick={() => {
              localStorage.removeItem(key);
              setSaved(null);
            }}
          >
            지우기
          </Button>
        </div>
      )}

      <section className="space-y-4 rounded-xl border border-slate-200 bg-white p-5 shadow-sm">
        <div className="flex flex-wrap items-center gap-3">
          <div
            role="radiogroup"
            aria-label="종류"
            className="inline-flex overflow-hidden rounded-lg border border-slate-300"
          >
            {(["notice", "todo"] as const).map((c) => (
              <button
                key={c}
                type="button"
                role="radio"
                aria-checked={d.category === c}
                onClick={() => set("category", c)}
                className={`px-4 py-1.5 text-sm font-medium ${d.category === c ? "bg-blue-600 text-white" : "bg-white text-slate-700 hover:bg-slate-50"}`}
              >
                {c === "notice" ? "공지" : "Todo"}
              </button>
            ))}
          </div>
          <span className="text-sm text-slate-500">
            {d.category === "todo"
              ? "대상자가 '완료했어요'로 답해요. 마감이 꼭 있어야 해요."
              : "알리기만 해요(응답 없음)."}
          </span>
        </div>

        <input
          value={d.title}
          onChange={(e) => set("title", e.target.value)}
          placeholder="제목"
          aria-label="제목"
          maxLength={200}
          className={inputClass + " text-base font-medium"}
          required
        />

        <div className="space-y-2">
          <div className="flex flex-wrap items-center gap-2">
            <span className="w-14 text-sm font-medium">마감</span>
            <input
              type="date"
              value={d.dueDate}
              onChange={(e) => set("dueDate", e.target.value)}
              aria-label="마감 날짜"
              className={inputBase + " w-40"}
            />
            <input
              type="time"
              value={d.dueTime}
              onChange={(e) => set("dueTime", e.target.value)}
              aria-label="마감 시각"
              className={inputBase + " w-32"}
            />
            {quickDues().map((q) => (
              <Button
                key={q.label}
                onClick={() => {
                  const v = toInputs(q.at);
                  setD((x) => ({ ...x, dueDate: v.date, dueTime: v.time }));
                }}
              >
                {q.label}
              </Button>
            ))}
            {d.dueDate && (
              <button
                type="button"
                className="text-sm text-slate-500 underline"
                onClick={() => set("dueDate", "")}
              >
                마감 없음
              </button>
            )}
          </div>
          <p className={`pl-16 text-sm ${needsDue ? "text-red-700" : "text-slate-500"}`}>
            {dueAt != null ? formatDue(dueAt) : needsDue ? "Todo는 마감을 정해 주세요" : "마감 없는 공지"}
          </p>
        </div>

        <div className="space-y-2">
          <div className="flex flex-wrap items-center gap-2">
            <span className="w-14 text-sm font-medium">대상</span>
            <div
              role="radiogroup"
              aria-label="대상"
              className="inline-flex overflow-hidden rounded-lg border border-slate-300"
            >
              {(
                [
                  ["all", "부서 전체"],
                  ["selected", "개인 선택"],
                ] as const
              ).map(([v, label]) => (
                <button
                  key={v}
                  type="button"
                  role="radio"
                  aria-checked={d.targetType === v}
                  onClick={() => set("targetType", v)}
                  className={`px-3 py-1.5 text-sm ${d.targetType === v ? "bg-blue-600 text-white" : "bg-white text-slate-700 hover:bg-slate-50"}`}
                >
                  {label}
                </button>
              ))}
            </div>
            <span className="text-sm text-slate-500">
              {d.targetType === "all"
                ? "지금 부서원 모두 + 나중에 들어온 사람도 대상이에요."
                : `${d.targets.length}명 골랐어요. 고른 사람만 이 글을 볼 수 있어요.`}
            </span>
          </div>
          {d.targetType === "selected" && (
            <PeoplePicker
              label="대상자"
              members={memberList}
              value={d.targets}
              onChange={(v) => set("targets", v)}
            />
          )}
        </div>

        <details className="group" open={d.editors.length > 0}>
          <summary className="cursor-pointer text-sm font-medium">
            공동 담당자 {d.editors.length > 0 && <span className="text-blue-700">{d.editors.length}명</span>}
            <span className="ml-2 font-normal text-slate-500">
              — 나처럼 이 글을 고치고 응답 현황을 볼 수 있어요
            </span>
          </summary>
          <div className="mt-2">
            <PeoplePicker
              label="담당자"
              members={memberList}
              value={d.editors}
              onChange={(v) => set("editors", v)}
            />
          </div>
        </details>
      </section>

      <section className="space-y-3">
        <div className="flex flex-wrap items-center gap-3">
          <div
            role="tablist"
            aria-label="본문 형식"
            className="inline-flex overflow-hidden rounded-lg border border-slate-300"
          >
            {(
              [
                ["html", "서식"],
                ["md", "마크다운"],
              ] as const
            ).map(([v, label]) => (
              <button
                key={v}
                type="button"
                role="tab"
                aria-selected={d.format === v}
                onClick={() => void switchFormat(v)}
                className={`px-3 py-1.5 text-sm ${d.format === v ? "bg-slate-800 text-white" : "bg-white text-slate-700 hover:bg-slate-50"}`}
              >
                {label}
              </button>
            ))}
          </div>
          <span className="text-sm text-slate-500">
            {d.format === "html"
              ? "메일 본문을 그대로 붙여 넣어도 돼요(표·굵게·색 유지). 이미지는 붙여 넣으면 올라가요."
              : "마크다운으로 써요. 오른쪽에 미리보기가 보여요."}
          </span>
        </div>
        {d.format === "html" ? (
          <RichEditor
            key={editorKey}
            initialHtml={d.html}
            onChange={(html) => set("html", html)}
            onReady={(e) => (editorRef.current = e)}
          />
        ) : (
          <MarkdownEditor value={d.md} onChange={(v) => set("md", v)} />
        )}
      </section>

      <section className="space-y-2 rounded-xl border border-slate-200 bg-white p-5 shadow-sm">
        <div className="flex items-center justify-between">
          <h2 className="text-sm font-medium">링크</h2>
          <Button
            onClick={() => set("links", [...d.links, { label: "", url: "" }])}
            disabled={d.links.length >= 20}
          >
            + 링크
          </Button>
        </div>
        {d.links.length === 0 && (
          <p className="text-sm text-slate-400">공유 폴더·사내 시스템 주소 등을 붙일 수 있어요.</p>
        )}
        {d.links.map((l, i) => (
          <div key={i} className="flex flex-wrap gap-2">
            <input
              value={l.label}
              onChange={(e) =>
                set(
                  "links",
                  d.links.map((x, j) => (j === i ? { ...x, label: e.target.value } : x)),
                )
              }
              placeholder="이름 (예: 제출 양식)"
              aria-label={`링크 ${i + 1} 이름`}
              className={inputBase + " w-48"}
            />
            <input
              value={l.url}
              onChange={(e) =>
                set(
                  "links",
                  d.links.map((x, j) => (j === i ? { ...x, url: e.target.value } : x)),
                )
              }
              placeholder="https://"
              aria-label={`링크 ${i + 1} 주소`}
              className={inputBase + " min-w-60 flex-1"}
            />
            <Button
              variant="ghost"
              aria-label={`링크 ${i + 1} 지우기`}
              onClick={() =>
                set(
                  "links",
                  d.links.filter((_, j) => j !== i),
                )
              }
            >
              ✕
            </Button>
          </div>
        ))}
      </section>

      <div className="sticky bottom-0 -mx-4 flex flex-wrap items-center justify-end gap-3 border-t border-slate-200 bg-white/95 px-4 py-3 backdrop-blur">
        {save.error && (
          <p className="mr-auto text-sm text-red-700">
            {save.error instanceof ApiError ? save.error.message : String(save.error)}
          </p>
        )}
        {(needsDue || needsTargets || !d.title.trim()) && (
          <p className="mr-auto text-sm text-slate-500">
            {!d.title.trim()
              ? "제목을 넣어 주세요"
              : needsDue
                ? "Todo는 마감을 정해야 등록할 수 있어요"
                : "대상자를 골라 주세요"}
          </p>
        )}
        <Button
          type="submit"
          variant="primary"
          className="px-5"
          disabled={save.isPending || needsDue || needsTargets || !d.title.trim()}
        >
          {save.isPending ? "저장하는 중…" : id ? "저장" : "등록"}
        </Button>
      </div>
    </form>
  );
}
