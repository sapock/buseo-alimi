/** 서울 시각으로 "2026. 12. 3. 오전 11:05" 형식. */
export function formatTime(ms: number) {
  return new Date(ms).toLocaleString("ko-KR", {
    timeZone: "Asia/Seoul",
    dateStyle: "medium",
    timeStyle: "short",
  });
}

/** 찾기 칸: 공백·대소문자를 무시하고 여러 값 중 하나라도 포함하면 참. */
export function matches(query: string, ...values: (string | undefined)[]) {
  const q = query.replace(/\s+/g, "").toLowerCase();
  if (!q) return true;
  return values.some((v) => v?.replace(/\s+/g, "").toLowerCase().includes(q));
}
