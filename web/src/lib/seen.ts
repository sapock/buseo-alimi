// '새 글' 표시: 지난번 알리미를 연 시각 뒤에 올라온 글에 '새' 표시를 붙여요.
// 이번 창(세션)에서 열어 본 글은 표시를 지워요.

const LAST = "alimi.lastVisit";
const BASE = "alimi.seenBase";
const OPENED = "alimi.opened";

/** 이번 세션의 기준 시각(지난번 방문). 처음 쓰는 브라우저면 지금(새 표시 없음). */
export function seenBase(): number {
  const cur = sessionStorage.getItem(BASE);
  if (cur) return Number(cur);
  const now = Date.now();
  const last = Number(localStorage.getItem(LAST) || now);
  sessionStorage.setItem(BASE, String(last));
  localStorage.setItem(LAST, String(now));
  return last;
}

function opened(): Set<number> {
  try {
    return new Set(JSON.parse(sessionStorage.getItem(OPENED) || "[]") as number[]);
  } catch {
    return new Set();
  }
}

export function markOpened(id: number) {
  const s = opened();
  s.add(id);
  sessionStorage.setItem(OPENED, JSON.stringify([...s]));
}

/** 새 글인지: 기준 시각 뒤에 남이 올렸고, 이번 세션에 열어 보지 않은 글. */
export function isNew(p: { id: number; createdAt: number; author: { id: string } | null }, me?: string) {
  if (p.author && me && p.author.id.toLowerCase() === me.toLowerCase()) return false;
  return p.createdAt > seenBase() && !opened().has(p.id);
}
