import { useState } from "react";
import { Link } from "react-router";
import { Archive, ArrowLeft, Search, X } from "lucide-react";

import { cx, inputBase, Segmented } from "../../components/ui";
import { PostRows, usePosts } from "./PostListPage";

/** 보관함: 보관된 글을 읽기 전용으로 찾아봐요. */
export function ArchivePage() {
  const [q, setQ] = useState("");
  const [category, setCategory] = useState<"" | "notice" | "todo">("");
  const [limit, setLimit] = useState(50);
  const list = usePosts({ view: "all", status: "archived", category, q: q.trim(), sort: "updated", limit });
  return (
    <div className="space-y-6">
      <div>
        <Link to="/" className="inline-flex items-center gap-1 text-sm text-zinc-500 hover:text-zinc-900">
          <ArrowLeft size={15} /> 홈
        </Link>
        <h1 className="mt-2 flex items-center gap-2 text-2xl font-bold tracking-tight">
          <Archive size={22} className="text-zinc-400" /> 보관함
        </h1>
        <p className="mt-1 text-sm text-zinc-500">
          완료되고 시간이 지난 글이에요(완료 30일 뒤 자동으로 옮겨져요). 읽기만 할 수 있어요.
        </p>
      </div>
      <div className="surface flex flex-wrap items-center gap-2 p-2.5">
        <div className="relative min-w-0 flex-1 basis-full sm:basis-48">
          <Search
            size={15}
            className="pointer-events-none absolute top-1/2 left-3 -translate-y-1/2 text-zinc-400"
          />
          <input
            aria-label="보관함 찾기"
            className={cx(inputBase, "w-full border-0 bg-zinc-50 pr-9 pl-9 ring-0")}
            placeholder="제목·본문 찾기"
            value={q}
            onChange={(e) => setQ(e.target.value)}
          />
          {q && (
            <button
              type="button"
              aria-label="찾기 지우기"
              onClick={() => setQ("")}
              className="absolute top-1/2 right-2.5 -translate-y-1/2 text-zinc-400 hover:text-zinc-700"
            >
              <X size={15} />
            </button>
          )}
        </div>
        <Segmented
          label="종류"
          value={category}
          onChange={setCategory}
          options={[
            ["", "전체"],
            ["notice", "공지"],
            ["todo", "Todo"],
          ]}
        />
      </div>
      {list.isPending ? (
        <p className="text-sm text-zinc-500">불러오는 중…</p>
      ) : list.error ? (
        <p className="text-sm text-red-700">{list.error.message}</p>
      ) : (
        <>
          <p className="px-1 text-sm text-zinc-500">{list.data.total}개</p>
          <PostRows posts={list.data.items} empty={q ? "찾는 글이 없어요." : "보관된 글이 없어요."} />
          {list.data.items.length < list.data.total && (
            <div className="text-center">
              <button
                type="button"
                className="text-sm font-medium text-brand-700 hover:underline"
                onClick={() => setLimit((l) => l + 50)}
              >
                더 보기
              </button>
            </div>
          )}
        </>
      )}
    </div>
  );
}
