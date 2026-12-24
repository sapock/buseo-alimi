import { Link } from "react-router";

import { Card } from "../components/ui";
import { useMe } from "../hooks/useMe";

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
    <div className="space-y-5">
      <h1 className="text-2xl font-bold">안녕하세요, {me.member?.name}님</h1>
      <Card title="준비 중">
        <p className="text-sm text-slate-600">
          공지·Todo 글 목록은 다음 단계(2단계)에서 이 자리에 생겨요.
          {me.via === "ip" && " 지금은 이 PC의 IP로 알아봤어요."}
        </p>
      </Card>
    </div>
  );
}
