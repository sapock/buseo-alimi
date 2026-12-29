import { useEffect, useRef, useState } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { Link, NavLink, Outlet, useLocation } from "react-router";
import {
  BarChart3,
  Bell,
  MessageSquarePlus,
  ChevronDown,
  Home,
  LogIn,
  PenSquare,
  Settings,
  ShieldCheck,
} from "lucide-react";

import { useEvents } from "../hooks/useEvents";
import { useMe } from "../hooks/useMe";
import { LoginPage } from "../pages/LoginPage";
import { FeedbackDialog } from "./FeedbackDialog";
import { Avatar, buttonClass, cx } from "./ui";

const navClass = ({ isActive }: { isActive: boolean }) =>
  cx(
    "inline-flex h-9 items-center gap-1.5 rounded-lg px-3 text-sm font-medium transition-colors",
    isActive
      ? "bg-zinc-900/[0.05] text-zinc-900"
      : "text-zinc-500 hover:bg-zinc-900/[0.04] hover:text-zinc-900",
  );

/** 서버 알림을 받으면 관련 데이터만 다시 불러와요. */
function useLiveInvalidation() {
  const qc = useQueryClient();
  useEvents((ev) => {
    if (ev.type === "post.changed" || ev.type === "post.deleted") {
      const id = (ev.data as { id?: number } | undefined)?.id;
      qc.invalidateQueries({ queryKey: ["posts"] });
      qc.invalidateQueries({ queryKey: ["dashboard"] });
      if (id != null) {
        qc.invalidateQueries({ queryKey: ["post", id] });
        qc.invalidateQueries({ queryKey: ["responses", id] });
      }
    }
    if (ev.type === "response.changed") {
      const id = (ev.data as { postId?: number } | undefined)?.postId;
      qc.invalidateQueries({ queryKey: ["posts"] });
      qc.invalidateQueries({ queryKey: ["dashboard"] });
      if (id != null) {
        qc.invalidateQueries({ queryKey: ["post", id] });
        qc.invalidateQueries({ queryKey: ["responses", id] });
      }
    }
    if (ev.type === "feedback.changed") qc.invalidateQueries({ queryKey: ["admin-feedback"] });
    if (ev.type === "members.changed") {
      qc.invalidateQueries({ queryKey: ["members"] });
      qc.invalidateQueries({ queryKey: ["me"] });
    }
  });
}

export function Logo() {
  return (
    <span className="inline-flex h-8 w-8 items-center justify-center rounded-xl bg-gradient-to-br from-brand-500 to-brand-700 text-white shadow-sm shadow-brand-600/30">
      <Bell size={17} strokeWidth={2.4} />
    </span>
  );
}

export function Layout() {
  const me = useMe();
  const location = useLocation();
  useLiveInvalidation();

  const [feedback, setFeedback] = useState(false);
  const m = me.data;
  const known = !!m && (m.member !== null || m.setup);
  const onLogin = location.pathname === "/login";
  const onForm = /^\/posts\/(new|\d+\/edit)$/.test(location.pathname);

  let main: React.ReactNode;
  if (me.isPending) main = <p className="text-sm text-zinc-500">확인하는 중…</p>;
  else if (me.isError)
    main = <p className="text-sm text-red-700">서버에 연결할 수 없어요: {me.error.message}</p>;
  else if (!known && !onLogin) main = <LoginPage />;
  else main = <Outlet />;

  return (
    <div className="min-h-screen">
      <header className="sticky top-0 z-20 border-b border-zinc-900/[0.06] bg-white/80 backdrop-blur-xl">
        <div className="mx-auto flex h-16 max-w-screen-2xl items-center gap-2 px-4 sm:px-6 lg:px-10">
          <Link to="/" className="mr-3 flex items-center gap-2.5">
            <Logo />
            <span className="text-[17px] font-bold tracking-tight">부서 알리미</span>
          </Link>
          {known && (
            <nav className="hidden gap-1 sm:flex">
              <NavLink to="/" end className={navClass}>
                <Home size={16} /> 홈
              </NavLink>
              <NavLink to="/dashboard" className={navClass}>
                <BarChart3 size={16} /> 현황
              </NavLink>
              {m.admin && (
                <NavLink to="/admin" className={navClass}>
                  <Settings size={16} /> 관리
                </NavLink>
              )}
            </nav>
          )}
          <div className="ml-auto flex items-center gap-2">
            {m?.member && (
              <span className="hidden md:block">
                <button
                  type="button"
                  onClick={() => setFeedback(true)}
                  className={buttonClass("ghost", "md")}
                >
                  <MessageSquarePlus size={16} /> 의견
                </button>
              </span>
            )}
            {m?.member && !onForm && (
              <span className="hidden sm:block">
                <Link to="/posts/new" className={buttonClass("primary", "md")}>
                  <PenSquare size={16} /> 새 글
                </Link>
              </span>
            )}
            {m && <UserMenu onFeedback={() => setFeedback(true)} />}
          </div>
        </div>
      </header>
      {m?.setup && (
        <div className="border-b border-amber-200/70 bg-amber-50">
          <p className="mx-auto max-w-screen-2xl px-4 py-2.5 text-sm text-amber-900 sm:px-6 lg:px-10">
            <b>첫 설정 중</b> — 관리자가 아직 없어서 이 PC(공유PC)를 관리자로 보고 있어요. 부서원 명단을
            올리고 관리자를 한 명 이상 지정해 주세요.
          </p>
        </div>
      )}
      <main
        className={cx(
          "mx-auto max-w-screen-2xl px-4 py-6 sm:px-6 sm:py-8 lg:px-10",
          known && !onForm && "pb-28 sm:pb-8",
        )}
      >
        {main}
      </main>
      {known && !onForm && <TabBar admin={m.admin} canWrite={!!m.member} />}
      {feedback && <FeedbackDialog onClose={() => setFeedback(false)} />}
    </div>
  );
}

/** 휴대폰 아래쪽 탭. */
function TabBar({ admin, canWrite }: { admin: boolean; canWrite: boolean }) {
  const tab = ({ isActive }: { isActive: boolean }) =>
    cx(
      "flex flex-1 flex-col items-center gap-0.5 py-2 text-[11px] font-medium",
      isActive ? "text-brand-600" : "text-zinc-500",
    );
  return (
    <nav className="fixed inset-x-0 bottom-0 z-20 border-t border-zinc-900/[0.06] bg-white/90 pb-[env(safe-area-inset-bottom)] backdrop-blur-xl sm:hidden">
      <div className="mx-auto flex max-w-md items-stretch">
        <NavLink to="/" end className={tab}>
          <Home size={22} /> 홈
        </NavLink>
        <NavLink to="/dashboard" className={tab}>
          <BarChart3 size={22} /> 현황
        </NavLink>
        {canWrite && (
          <NavLink to="/posts/new" aria-label="새 글" className="flex flex-1 items-center justify-center">
            <span className="-mt-5 inline-flex h-12 w-12 items-center justify-center rounded-2xl bg-brand-600 text-white shadow-lg shadow-brand-600/30">
              <PenSquare size={22} />
            </span>
          </NavLink>
        )}
        {admin ? (
          <NavLink to="/admin" className={tab}>
            <Settings size={22} /> 관리
          </NavLink>
        ) : (
          <NavLink to="/login" className={tab}>
            <LogIn size={22} /> 다른 ID
          </NavLink>
        )}
      </div>
    </nav>
  );
}

function UserMenu({ onFeedback }: { onFeedback: () => void }) {
  const { data: m } = useMe();
  const [open, setOpen] = useState(false);
  const ref = useRef<HTMLDivElement>(null);
  const location = useLocation();
  useEffect(() => setOpen(false), [location.pathname]);
  useEffect(() => {
    if (!open) return;
    const close = (e: MouseEvent) => !ref.current?.contains(e.target as Node) && setOpen(false);
    document.addEventListener("mousedown", close);
    return () => document.removeEventListener("mousedown", close);
  }, [open]);
  if (!m) return null;

  if (!m.member) {
    return (
      <Link to="/login" className={buttonClass("secondary", "md")}>
        <LogIn size={16} /> {m.setup ? "ID로 들어가기" : "들어가기"}
      </Link>
    );
  }
  return (
    <div ref={ref} className="relative">
      <button
        type="button"
        onClick={() => setOpen((o) => !o)}
        aria-expanded={open}
        aria-label="내 정보"
        className="flex items-center gap-2 rounded-full py-1 pr-2 pl-1 transition hover:bg-zinc-900/[0.04]"
      >
        <Avatar name={m.member.name} />
        <span className="hidden text-sm font-medium sm:inline">{m.member.name}</span>
        <ChevronDown size={15} className="hidden text-zinc-400 sm:inline" />
      </button>
      {open && (
        <div className="absolute right-0 mt-2 w-60 overflow-hidden rounded-xl bg-white p-1.5 shadow-xl ring-1 ring-zinc-900/10">
          <div className="flex items-center gap-3 px-2.5 py-2">
            <Avatar name={m.member.name} />
            <div className="min-w-0">
              <p className="truncate text-sm font-semibold">{m.member.name}</p>
              <p className="truncate text-xs text-zinc-500">
                {m.member.id} · {m.via === "ip" ? "이 PC의 IP로 확인" : "ID로 들어옴"}
              </p>
            </div>
          </div>
          {m.admin && (
            <p className="mx-2.5 mb-1 inline-flex items-center gap-1 rounded-md bg-brand-50 px-1.5 py-0.5 text-xs font-medium text-brand-700">
              <ShieldCheck size={13} /> 관리자
            </p>
          )}
          <div className="my-1 h-px bg-zinc-100" />
          <Link
            to="/login"
            className="flex items-center gap-2 rounded-lg px-2.5 py-2 text-sm text-zinc-700 hover:bg-zinc-50"
          >
            <LogIn size={16} className="text-zinc-400" /> 다른 ID로 들어가기
          </Link>
          <button
            type="button"
            onClick={() => {
              setOpen(false);
              onFeedback();
            }}
            className="flex w-full items-center gap-2 rounded-lg px-2.5 py-2 text-sm text-zinc-700 hover:bg-zinc-50"
          >
            <MessageSquarePlus size={16} className="text-zinc-400" /> 의견 보내기
          </button>
        </div>
      )}
    </div>
  );
}
