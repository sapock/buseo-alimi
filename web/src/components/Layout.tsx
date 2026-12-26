import { useQueryClient } from "@tanstack/react-query";
import { NavLink, Outlet, useLocation } from "react-router";

import { useEvents } from "../hooks/useEvents";
import { useMe } from "../hooks/useMe";
import { LoginPage } from "../pages/LoginPage";

const navClass = ({ isActive }: { isActive: boolean }) =>
  "rounded-md px-3 py-1.5 text-sm " +
  (isActive ? "bg-blue-50 font-semibold text-blue-700" : "text-slate-600 hover:bg-slate-100");

/** 서버 알림을 받으면 관련 데이터만 다시 불러와요. */
function useLiveInvalidation() {
  const qc = useQueryClient();
  useEvents((ev) => {
    if (ev.type === "post.changed" || ev.type === "post.deleted") {
      const id = (ev.data as { id?: number } | undefined)?.id;
      qc.invalidateQueries({ queryKey: ["posts"] });
      if (id != null) qc.invalidateQueries({ queryKey: ["post", id] });
    }
    if (ev.type === "members.changed") {
      qc.invalidateQueries({ queryKey: ["members"] });
      qc.invalidateQueries({ queryKey: ["me"] });
    }
  });
}

export function Layout() {
  const me = useMe();
  const location = useLocation();
  useLiveInvalidation();

  const m = me.data;
  const known = !!m && (m.member !== null || m.setup);
  const onLogin = location.pathname === "/login";

  let main: React.ReactNode;
  if (me.isPending) main = <p className="text-sm text-slate-500">확인하는 중…</p>;
  else if (me.isError)
    main = <p className="text-sm text-red-700">서버에 연결할 수 없어요: {me.error.message}</p>;
  else if (!known && !onLogin) main = <LoginPage />;
  else main = <Outlet />;

  return (
    <div className="min-h-screen">
      <header className="sticky top-0 z-10 border-b border-slate-200 bg-white/90 backdrop-blur">
        <div className="mx-auto flex max-w-5xl flex-wrap items-center gap-x-4 gap-y-2 px-4 py-3">
          <NavLink to="/" className="flex items-center gap-2 text-lg font-bold">
            <img src="/favicon.svg" alt="" className="h-7 w-7" />
            부서 알리미
          </NavLink>
          {known && (
            <nav className="flex gap-1">
              <NavLink to="/" end className={navClass}>
                홈
              </NavLink>
              {m.admin && (
                <NavLink to="/admin" className={navClass}>
                  관리
                </NavLink>
              )}
            </nav>
          )}
          {m && <UserBox />}
        </div>
      </header>
      {m?.setup && (
        <div className="border-b border-amber-200 bg-amber-50">
          <p className="mx-auto max-w-5xl px-4 py-2 text-sm text-amber-900">
            <b>첫 설정 중</b> — 관리자가 아직 없어서 이 PC(공유PC)를 관리자로 보고 있어요. 부서원 명단을
            올리고 관리자를 한 명 이상 지정해 주세요.
          </p>
        </div>
      )}
      <main className="mx-auto max-w-5xl px-4 py-6">{main}</main>
    </div>
  );
}

function UserBox() {
  const { data: m } = useMe();
  if (!m) return null;
  return (
    <div className="ml-auto flex items-center gap-3 text-sm">
      {m.member ? (
        <span>
          <b>{m.member.name}</b>
          <span className="text-slate-500"> ({m.member.id})</span>
          {m.admin && (
            <span className="ml-1.5 rounded bg-blue-100 px-1.5 py-0.5 text-xs text-blue-800">관리자</span>
          )}
        </span>
      ) : (
        <span className="text-slate-500">{m.setup ? "공유PC (첫 설정)" : "아직 모르는 PC"}</span>
      )}
      <NavLink to="/login" className="text-slate-500 underline hover:text-slate-800">
        {m.member ? "다른 ID로" : "ID로 들어가기"}
      </NavLink>
    </div>
  );
}
