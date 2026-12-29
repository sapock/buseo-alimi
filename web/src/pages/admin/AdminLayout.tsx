import { NavLink, Outlet } from "react-router";

import { useMe } from "../../hooks/useMe";

const tabs = [
  { to: "members", label: "부서원" },
  { to: "id-logins", label: "ID로 들어온 접속" },
  { to: "feedback", label: "의견" },
  { to: "backup", label: "백업" },
  { to: "system", label: "설치 확인" },
  { to: "paste", label: "붙여넣기 시험" },
  { to: "sse", label: "실시간 시험" },
];

const tabClass = ({ isActive }: { isActive: boolean }) =>
  "inline-flex h-8 items-center whitespace-nowrap rounded-lg px-3.5 text-sm font-medium transition " +
  (isActive
    ? "bg-white text-zinc-900 shadow-sm ring-1 ring-zinc-900/5"
    : "text-zinc-500 hover:text-zinc-800");

export function AdminLayout() {
  const { data: me } = useMe();
  if (!me?.admin) {
    return <p className="text-sm text-zinc-600">관리자만 볼 수 있는 화면이에요.</p>;
  }
  return (
    <div className="space-y-6">
      <div>
        <h1 className="text-2xl font-bold tracking-tight">관리</h1>
        <p className="mt-1 text-sm text-zinc-500">부서원 명단, 백업, 설치 상태를 관리해요.</p>
      </div>
      <nav className="flex w-fit max-w-full gap-0.5 overflow-x-auto rounded-xl bg-zinc-100 p-1 [scrollbar-width:none]">
        {tabs.map((t) => (
          <NavLink key={t.to} to={t.to} className={tabClass}>
            {t.label}
          </NavLink>
        ))}
      </nav>
      <Outlet />
    </div>
  );
}
