import { useQuery } from "@tanstack/react-query";

import { api, type Me } from "../api/client";

export const meKey = ["me"] as const;

/** 지금 접속한 사람. 모르면 member가 null이에요(로그인 화면을 보여 줘요). */
export function useMe() {
  return useQuery({ queryKey: meKey, queryFn: () => api<Me>("/api/me"), staleTime: 60_000 });
}
