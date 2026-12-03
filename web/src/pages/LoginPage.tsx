import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { useNavigate } from "react-router";

import { ApiError, send, type Me } from "../api/client";
import { Button, Card, inputClass } from "../components/ui";
import { meKey, useMe } from "../hooks/useMe";

/**
 * ID 입력 화면. 접속 IP가 명단에 없을 때 저절로 나오고, '다른 ID로'를 눌러도 와요.
 * 비밀번호는 없어요(부서 안에서 쓰는 알림판).
 */
export function LoginPage() {
  const { data: me } = useMe();
  const qc = useQueryClient();
  const navigate = useNavigate();
  const [id, setId] = useState("");

  const login = useMutation({
    mutationFn: (memberId: string) => send<Me>("POST", "/api/login", { id: memberId }),
    onSuccess: (next) => {
      qc.setQueryData(meKey, next);
      qc.invalidateQueries();
      navigate("/", { replace: true });
    },
  });
  const logout = useMutation({
    mutationFn: () => send<Me>("POST", "/api/logout"),
    onSuccess: (next) => {
      qc.setQueryData(meKey, next);
      qc.invalidateQueries();
    },
  });

  const submit = (e: React.FormEvent) => {
    e.preventDefault();
    if (id.trim()) login.mutate(id.trim());
  };

  const error =
    login.error instanceof ApiError ? login.error.message : login.error ? "들어가지 못했어요" : null;

  return (
    <div className="mx-auto max-w-md space-y-4 pt-6">
      <Card title={me?.member ? "다른 ID로 들어가기" : "ID로 들어가기"}>
        {me && me.memberCount === 0 && (
          <div className="mb-4 rounded-md bg-amber-50 p-3 text-sm text-amber-900">
            <b>부서원 명단이 아직 비어 있어요.</b> 알리미가 실행 중인 PC(공유PC)에서{" "}
            <span className="font-mono">http://localhost:{location.port || "80"}</span> 으로 열어{" "}
            <b>관리 › 부서원 › 엑셀 올리기</b>로 명단을 먼저 올려 주세요.
          </div>
        )}
        {me && !me.member && me.memberCount > 0 && (
          <p className="mb-4 text-sm text-slate-600">
            이 PC(<span className="font-mono">{me.ip}</span>)는 부서원 명단에 없어요. 명단의 <b>ID</b>를
            입력해 주세요. 한 번 들어오면 이 브라우저에서는 30일 동안 다시 묻지 않아요.
          </p>
        )}
        {me?.member && (
          <p className="mb-4 text-sm text-slate-600">
            지금은 <b>{me.member.name}</b>({me.member.id})으로 들어와 있어요.
            {me.via === "ip" && " (이 PC의 IP로 알아봤어요)"}
          </p>
        )}
        <form onSubmit={submit} className="flex gap-2">
          <input
            className={inputClass}
            value={id}
            onChange={(e) => setId(e.target.value)}
            placeholder="ID"
            autoFocus
            autoComplete="username"
            aria-label="ID"
          />
          <Button type="submit" variant="primary" disabled={!id.trim() || login.isPending}>
            들어가기
          </Button>
        </form>
        {error && <p className="mt-2 text-sm text-red-700">{error}</p>}
        {me?.canLogout && (
          <div className="mt-4 border-t border-slate-100 pt-3 text-sm text-slate-600">
            ID로 들어온 상태예요.{" "}
            <button
              type="button"
              className="text-blue-700 underline"
              onClick={() => logout.mutate()}
              disabled={logout.isPending}
            >
              나가기
            </button>{" "}
            — 이 PC의 IP가 명단에 있으면 그 사람으로 돌아가요.
          </div>
        )}
      </Card>
      <p className="text-center text-xs text-slate-500">ID를 모르면 부서 관리자에게 물어봐 주세요.</p>
    </div>
  );
}
