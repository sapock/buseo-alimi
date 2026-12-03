import { NavLink, Outlet } from "react-router";

import { useMe } from "../../hooks/useMe";

const tabs = [
  { to: "members", label: "부서원" },
  { to: "id-logins", label: "ID로 들어온 접속" },
  { to: "system", label: "설치 확인" },
  { to: "paste", label: "붙여넣기 시험" },
  { to: "sse", label: "실시간 시험" },
];

const tabClass = ({ isActive }: { isActive: boolean }) =>
  "whitespace-nowrap border-b-2 px-3 py-2 text-sm " +
  (isActive
    ? "border-blue-600 font-semibold text-blue-700"
    : "border-transparent text-slate-600 hover:text-slate-900");

export function AdminLayout() {
  const { data: me } = useMe();
  if (!me?.admin) {
    return <p className="text-sm text-slate-600">관리자만 볼 수 있는 화면이에요.</p>;
  }
  return (
    <div className="space-y-5">
      <nav className="-mx-4 flex overflow-x-auto border-b border-slate-200 px-4">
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
