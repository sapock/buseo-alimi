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
  type Poll,
  type PostInput,
  type PostLink,
  type PostView,
  type SaveResult,
} from "../../api/client";
import { MarkdownEditor } from "../../components/MarkdownEditor";
import { PeoplePicker } from "../../components/PeoplePicker";
import { RichEditor } from "../../components/RichEditor";
import {
  ArrowLeft,
  CalendarClock,
  ChevronDown,
  Hash,
  History,
  Link as LinkIcon,
  ListTodo,
  Megaphone,
  Vote,
  Plus,
  Send,
  Type,
  UserCog,
  Users,
  X,
} from "lucide-react";
import { Badge, Button, cx, inputBase, Notice, Segmented } from "../../components/ui";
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
  /** Todo 응답 방식: 완료 체크 | 투표 */
  response: "check" | "poll";
  poll: Poll;
}

const emptyPoll = (): Poll => ({
  multi: false,
  anonymous: false,
  other: false,
  options: [
    { id: 0, label: "" },
    { id: 0, label: "" },
  ],
});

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
  response: "check",
  poll: emptyPoll(),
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
    response: p.poll ? "poll" : "check",
    poll: p.poll ?? emptyPoll(),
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
  if (id && existing.isPending) return <p className="text-sm text-zinc-500">불러오는 중…</p>;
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
  const isPoll = d.category === "todo" && d.response === "poll";
  const needsOptions = isPoll && d.poll.options.filter((o) => o.label.trim() !== "").length < 2;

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
        poll: isPoll ? { ...d.poll, options: d.poll.options.filter((o) => o.label.trim() !== "") } : null,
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
      className="mx-auto max-w-5xl space-y-5 pb-4"
      onSubmit={(e) => {
        e.preventDefault();
        if (!needsDue && !needsTargets && d.title.trim()) save.mutate();
      }}
    >
      <div className="flex items-center justify-between gap-2">
        <Link
          to={id ? `/posts/${id}` : "/"}
          className="inline-flex items-center gap-1 text-sm font-medium text-zinc-500 hover:text-zinc-900"
        >
          <ArrowLeft size={16} /> 취소
        </Link>
        <span className="text-xs text-zinc-400">작성 중인 글은 이 브라우저에 임시 저장돼요</span>
      </div>
      <h1 className="text-2xl font-bold tracking-tight sm:text-[28px]">{id ? "글 고치기" : "새 글 쓰기"}</h1>

      {saved && (
        <Notice tone="brand" icon={<History size={17} />}>
          <div className="flex flex-wrap items-center gap-2">
            <span className="mr-auto">
              저장하지 않고 닫은 글이 있어요{saved.title ? ` — '${saved.title}'` : ""}. 이어서 쓸까요?
            </span>
            <Button
              variant="primary"
              size="sm"
              onClick={() => {
                setD(saved);
                setSaved(null);
                setEditorKey((k) => k + 1);
              }}
            >
              이어서 쓰기
            </Button>
            <Button
              size="sm"
              onClick={() => {
                localStorage.removeItem(key);
                setSaved(null);
              }}
            >
              지우기
            </Button>
          </div>
        </Notice>
      )}

      <section className="surface divide-y divide-zinc-100">
        <div className="space-y-4 p-5 sm:p-6">
          <div className="flex flex-wrap items-center gap-3">
            <Segmented
              label="종류"
              value={d.category}
              onChange={(v) => set("category", v)}
              options={[
                [
                  "notice",
                  <>
                    <Megaphone size={15} /> 공지
                  </>,
                ],
                [
                  "todo",
                  <>
                    <ListTodo size={15} /> Todo
                  </>,
                ],
              ]}
            />
            <span className="text-[13px] text-zinc-500">
              {d.category === "todo"
                ? isPoll
                  ? "대상자가 선택지를 골라 투표해요. 마감이 꼭 있어야 해요."
                  : "대상자가 '완료했어요'로 답해요. 마감이 꼭 있어야 해요."
                : "알리기만 해요(응답 없음)."}
            </span>
          </div>
          <input
            value={d.title}
            onChange={(e) => set("title", e.target.value)}
            placeholder="제목을 입력하세요"
            aria-label="제목"
            maxLength={200}
            className="w-full border-0 bg-transparent p-0 text-xl font-semibold tracking-tight placeholder:text-zinc-300 focus:ring-0 focus:outline-none sm:text-2xl"
            required
          />
        </div>

        {d.category === "todo" && (
          <Field icon={<Vote size={17} />} label="응답 방식">
            <PollEditor
              response={d.response}
              poll={d.poll}
              onResponse={(v) => set("response", v)}
              onPoll={(v) => set("poll", v)}
            />
          </Field>
        )}

        <Field icon={<CalendarClock size={17} />} label="마감">
          <div className="flex flex-wrap items-center gap-2">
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
          </div>
          <div className="mt-2.5 flex flex-wrap items-center gap-1.5">
            {quickDues().map((q) => (
              <button
                key={q.label}
                type="button"
                className="h-7 rounded-full bg-zinc-100 px-3 text-[13px] font-medium text-zinc-600 transition hover:bg-brand-50 hover:text-brand-700"
                onClick={() => {
                  const v = toInputs(q.at);
                  setD((x) => ({ ...x, dueDate: v.date, dueTime: v.time }));
                }}
              >
                {q.label}
              </button>
            ))}
            {d.dueDate && (
              <button
                type="button"
                className="h-7 rounded-full px-2 text-[13px] text-zinc-400 hover:text-zinc-700"
                onClick={() => set("dueDate", "")}
              >
                마감 없음
              </button>
            )}
          </div>
          <p className={cx("mt-2 text-[13px]", needsDue ? "font-medium text-red-600" : "text-zinc-500")}>
            {dueAt != null ? formatDue(dueAt) : needsDue ? "Todo는 마감을 정해 주세요" : "마감 없는 공지"}
          </p>
        </Field>

        <Field icon={<Users size={17} />} label="대상">
          <div className="flex flex-wrap items-center gap-3">
            <Segmented
              label="대상"
              value={d.targetType}
              onChange={(v) => set("targetType", v)}
              options={[
                ["all", "부서 전체"],
                ["selected", "개인 선택"],
              ]}
            />
            <span className="text-[13px] text-zinc-500">
              {d.targetType === "all"
                ? "지금 부서원 모두 + 나중에 들어온 사람도 대상이에요."
                : `${d.targets.length}명 골랐어요. 고른 사람만 이 글을 볼 수 있어요.`}
            </span>
          </div>
          {d.targetType === "selected" && (
            <div className="mt-3">
              <PeoplePicker
                label="대상자"
                members={memberList}
                value={d.targets}
                onChange={(v) => set("targets", v)}
              />
            </div>
          )}
        </Field>

        <details className="group" open={d.editors.length > 0}>
          <summary className="flex cursor-pointer list-none items-center gap-3 px-5 py-4 sm:px-6">
            <UserCog size={17} className="text-zinc-400" />
            <span className="text-sm font-medium">공동 담당자</span>
            {d.editors.length > 0 && <Badge tone="brand">{d.editors.length}명</Badge>}
            <span className="hidden text-[13px] text-zinc-500 sm:inline">
              나처럼 이 글을 고치고 응답 현황을 볼 수 있어요
            </span>
            <ChevronDown size={16} className="ml-auto text-zinc-400 transition group-open:rotate-180" />
          </summary>
          <div className="px-5 pb-5 sm:px-6">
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
          <Segmented
            role="tablist"
            label="본문 형식"
            value={d.format}
            onChange={(v) => void switchFormat(v)}
            options={[
              [
                "html",
                <>
                  <Type size={15} /> 서식
                </>,
              ],
              [
                "md",
                <>
                  <Hash size={15} /> 마크다운
                </>,
              ],
            ]}
          />
          <span className="text-[13px] text-zinc-500">
            {d.format === "html"
              ? "메일 본문을 그대로 붙여 넣어도 돼요(표·굵게·색 유지). 이미지는 붙여 넣으면 올라가요."
              : "마크다운으로 써요. 아래에 미리보기가 보여요."}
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

      <section className="surface space-y-3 p-5 sm:p-6">
        <div className="flex items-center justify-between">
          <h2 className="flex items-center gap-2 text-sm font-medium">
            <LinkIcon size={16} className="text-zinc-400" /> 링크
          </h2>
          <Button
            size="sm"
            variant="soft"
            onClick={() => set("links", [...d.links, { label: "", url: "" }])}
            disabled={d.links.length >= 20}
          >
            <Plus size={14} /> 링크 추가
          </Button>
        </div>
        {d.links.length === 0 && (
          <p className="text-[13px] text-zinc-400">공유 폴더·사내 시스템 주소 등을 붙일 수 있어요.</p>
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
              className={inputBase + " w-full sm:w-48"}
            />
            <div className="flex min-w-0 flex-1 gap-2">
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
                className={inputBase + " min-w-0 flex-1"}
              />
              <Button
                variant="ghost"
                className="w-10 px-0"
                aria-label={`링크 ${i + 1} 지우기`}
                onClick={() =>
                  set(
                    "links",
                    d.links.filter((_, j) => j !== i),
                  )
                }
              >
                <X size={16} />
              </Button>
            </div>
          </div>
        ))}
      </section>

      <div className="sticky bottom-3 z-10">
        <div className="flex items-center justify-end gap-3 rounded-2xl bg-white/90 p-2.5 pl-4 shadow-lg ring-1 shadow-zinc-900/5 ring-zinc-900/[0.06] backdrop-blur-xl">
          {save.error ? (
            <p className="mr-auto text-[13px] text-red-600">
              {save.error instanceof ApiError ? save.error.message : String(save.error)}
            </p>
          ) : (
            (needsDue || needsTargets || needsOptions || !d.title.trim()) && (
              <p className="mr-auto text-[13px] text-zinc-500">
                {!d.title.trim()
                  ? "제목을 넣어 주세요"
                  : needsDue
                    ? "Todo는 마감을 정해야 등록할 수 있어요"
                    : needsTargets
                      ? "대상자를 골라 주세요"
                      : "투표 선택지를 두 개 이상 넣어 주세요"}
              </p>
            )
          )}
          <Button
            type="submit"
            variant="primary"
            size="lg"
            disabled={save.isPending || needsDue || needsTargets || needsOptions || !d.title.trim()}
          >
            <Send size={16} /> {save.isPending ? "저장하는 중…" : id ? "저장" : "등록"}
          </Button>
        </div>
      </div>
    </form>
  );
}

/** Todo의 응답 방식(완료 체크/투표)과 투표 선택지·설정. */
function PollEditor({
  response,
  poll,
  onResponse,
  onPoll,
}: {
  response: "check" | "poll";
  poll: Poll;
  onResponse: (v: "check" | "poll") => void;
  onPoll: (v: Poll) => void;
}) {
  const setOpt = (i: number, label: string) =>
    onPoll({ ...poll, options: poll.options.map((o, j) => (j === i ? { ...o, label } : o)) });
  const move = (i: number, by: number) => {
    const o = [...poll.options];
    const j = i + by;
    const a = o[i];
    const b = o[j];
    if (!a || !b) return;
    o[i] = b;
    o[j] = a;
    onPoll({ ...poll, options: o });
  };
  const flags: [keyof Pick<Poll, "multi" | "other" | "anonymous">, string, string][] = [
    ["multi", "여러 개 고르기", "한 사람이 선택지를 여러 개 고를 수 있어요"],
    ["other", "기타(직접 쓰기)", "선택지에 없으면 직접 적어서 답할 수 있어요"],
    ["anonymous", "익명", "누가 무엇을 골랐는지 아무도 볼 수 없어요(투표했는지는 보여요)"],
  ];
  return (
    <div className="space-y-3">
      <div className="flex flex-wrap items-center gap-3">
        <Segmented
          label="응답 방식"
          value={response}
          onChange={onResponse}
          options={[
            ["check", "완료 체크"],
            ["poll", "투표"],
          ]}
        />
        <span className="text-[13px] text-zinc-500">
          {response === "poll"
            ? "투표하면 응답한 것으로 쳐요. 결과는 글을 보는 사람 모두에게 늘 보여요."
            : "대상자가 '완료했어요'를 눌러 답해요."}
        </span>
      </div>
      {response === "poll" && (
        <div className="space-y-3 rounded-xl bg-zinc-50 p-3 ring-1 ring-zinc-900/5 sm:p-4">
          <ol className="space-y-2">
            {poll.options.map((o, i) => (
              <li key={i} className="flex items-center gap-2">
                <span className="w-5 shrink-0 text-right text-[13px] text-zinc-400 tabular-nums">
                  {i + 1}
                </span>
                <input
                  value={o.label}
                  onChange={(e) => setOpt(i, e.target.value)}
                  maxLength={100}
                  placeholder={i === 0 ? "예: 3/5(목) 저녁" : "선택지"}
                  aria-label={`선택지 ${i + 1}`}
                  className={inputBase + " min-w-0 flex-1 bg-white"}
                />
                <span className="hidden sm:contents">
                  <Button
                    variant="ghost"
                    size="sm"
                    className="w-8 px-0"
                    aria-label={`선택지 ${i + 1} 위로`}
                    disabled={i === 0}
                    onClick={() => move(i, -1)}
                  >
                    ↑
                  </Button>
                </span>
                <Button
                  variant="ghost"
                  className="w-10 px-0"
                  aria-label={`선택지 ${i + 1} 지우기`}
                  disabled={poll.options.length <= 2}
                  onClick={() => onPoll({ ...poll, options: poll.options.filter((_, j) => j !== i) })}
                >
                  <X size={16} />
                </Button>
              </li>
            ))}
          </ol>
          <Button
            size="sm"
            variant="soft"
            disabled={poll.options.length >= 20}
            onClick={() => onPoll({ ...poll, options: [...poll.options, { id: 0, label: "" }] })}
          >
            <Plus size={14} /> 선택지 추가
          </Button>
          <div className="grid gap-2 border-t border-zinc-200/70 pt-3 sm:grid-cols-3">
            {flags.map(([k, label, help]) => (
              <label
                key={k}
                className="flex cursor-pointer items-start gap-2.5 rounded-lg p-1.5 hover:bg-white"
              >
                <input
                  type="checkbox"
                  checked={poll[k]}
                  onChange={(e) => onPoll({ ...poll, [k]: e.target.checked })}
                  className="mt-0.5 h-4 w-4 rounded border-zinc-300 text-brand-600 focus:ring-brand-500"
                />
                <span className="text-sm leading-snug">
                  <span className="font-medium">{label}</span>
                  <span className="block text-[12px] text-zinc-500">{help}</span>
                </span>
              </label>
            ))}
          </div>
        </div>
      )}
    </div>
  );
}

function Field({
  icon,
  label,
  children,
}: {
  icon: React.ReactNode;
  label: string;
  children: React.ReactNode;
}) {
  return (
    <div className="flex gap-3 px-5 py-4 sm:px-6">
      <span className="mt-2.5 text-zinc-400">{icon}</span>
      <div className="min-w-0 flex-1">
        <p className="mb-2 text-sm font-medium">{label}</p>
        {children}
      </div>
    </div>
  );
}
