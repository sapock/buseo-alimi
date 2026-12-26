import { Link } from "react-router";

import { Card } from "../components/ui";
import { useMe } from "../hooks/useMe";
import { PostList } from "./posts/PostListPage";

export function HomePage() {
  const { data: me } = useMe();
  if (!me) return null;

  if (me.setup && !me.member) {
    return (
      <div className="space-y-5">
        <h1 className="text-2xl font-bold">처음 설정</h1>
        <Card title="이렇게 시작해요">
          <ol className="list-decimal space-y-2 pl-5 text-sm">
            <li>
              <Link to="/admin/members" className="font-medium text-blue-700 underline">
                관리 › 부서원
              </Link>
              에서 <b>빈 양식 내려받기</b> → 이름·ID·IP를 채워 <b>엑셀 올리기</b>
            </li>
            <li>명단에서 관리자를 한 명 이상 지정 (관리자 칸 체크)</li>
            <li>
              위쪽 <b>ID로 들어가기</b>에서 관리자 ID로 들어가기 — 관리자가 생기면 이 PC를 관리자로 보지
              않아요
            </li>
          </ol>
        </Card>
      </div>
    );
  }

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h1 className="text-xl font-bold">안녕하세요, {me.member?.name}님</h1>
        {me.member && (
          <Link
            to="/posts/new"
            className="inline-flex items-center rounded-md bg-blue-600 px-4 py-2 text-sm font-semibold text-white hover:bg-blue-700"
          >
            + 새 글
          </Link>
        )}
      </div>
      <PostList />
      <p className="text-right text-sm">
        <Link to="/trash" className="text-slate-500 underline">
          휴지통
        </Link>
      </p>
    </div>
  );
}
