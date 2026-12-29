// 마감 표시(D-day)와 빠른 마감 고르기. 시각은 이 PC의 시간대(사내 PC는 한국 시간)로 본다.

const DAY = 24 * 60 * 60 * 1000;

/** 마감 기본 시각(18:00). */
export const DEFAULT_DUE_HOUR = 18;

function startOfDay(t: number) {
  const d = new Date(t);
  d.setHours(0, 0, 0, 0);
  return d.getTime();
}

export type DueTone = "overdue" | "soon" | "normal" | "none";

/** D-day 글자와 색 구분. 오늘이면 D-Day, 지났으면 D+n. 오늘 마감인데 시각이 지났으면 '마감 지남'. */
export function dday(dueAt: number | null, now = Date.now()): { label: string; tone: DueTone } {
  if (dueAt == null) return { label: "", tone: "none" };
  const days = Math.round((startOfDay(dueAt) - startOfDay(now)) / DAY);
  if (dueAt < now) {
    return { label: days === 0 ? "마감 지남" : `D+${-days}`, tone: "overdue" };
  }
  if (days === 0) return { label: "D-Day", tone: "soon" };
  return { label: `D-${days}`, tone: days <= 1 ? "soon" : "normal" };
}

/** 빠른 마감 단추: 오늘·내일·이번 주 금·다음 주 금 (18:00). */
export function quickDues(now = Date.now()): { label: string; at: number }[] {
  const at = (d: Date) => {
    const x = new Date(d);
    x.setHours(DEFAULT_DUE_HOUR, 0, 0, 0);
    return x.getTime();
  };
  const today = new Date(now);
  const tomorrow = new Date(now + DAY);
  const fri = new Date(now);
  fri.setDate(fri.getDate() + ((5 - fri.getDay() + 7) % 7)); // 오늘이 금요일이면 오늘
  const nextFri = new Date(fri.getTime() + 7 * DAY);
  return [
    { label: "오늘", at: at(today) },
    { label: "내일", at: at(tomorrow) },
    { label: "이번 주 금", at: at(fri) },
    { label: "다음 주 금", at: at(nextFri) },
  ];
}

/** <input type="date"> 값(YYYY-MM-DD)과 <input type="time"> 값(HH:MM). */
export function toInputs(t: number | null): { date: string; time: string } {
  if (t == null) return { date: "", time: `${DEFAULT_DUE_HOUR}:00` };
  const d = new Date(t);
  const p = (n: number) => String(n).padStart(2, "0");
  return {
    date: `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}`,
    time: `${p(d.getHours())}:${p(d.getMinutes())}`,
  };
}

/** 입력 값을 시각으로. 날짜가 비면 null, 시각이 비면 18:00. */
export function fromInputs(date: string, time: string): number | null {
  const m = /^(\d{4})-(\d{2})-(\d{2})$/.exec(date);
  if (!m) return null;
  const [hh, mm] = /^\d{1,2}:\d{2}$/.test(time) ? time.split(":").map(Number) : [DEFAULT_DUE_HOUR, 0];
  return new Date(Number(m[1]), Number(m[2]) - 1, Number(m[3]), hh, mm).getTime();
}

const WEEK = ["일", "월", "화", "수", "목", "금", "토"];

/** 12/26(금) 18:00 */
export function formatDue(t: number): string {
  const d = new Date(t);
  const p = (n: number) => String(n).padStart(2, "0");
  return `${d.getMonth() + 1}/${d.getDate()}(${WEEK[d.getDay()]}) ${p(d.getHours())}:${p(d.getMinutes())}`;
}

/** 목록용 짧은 등록 시각: 올해면 "12/29 14:05", 다른 해면 "2025.12/29 14:05". */
export function formatShort(t: number): string {
  const d = new Date(t);
  const p = (n: number) => String(n).padStart(2, "0");
  const y = d.getFullYear() === new Date().getFullYear() ? "" : `${d.getFullYear()}.`;
  return `${y}${d.getMonth() + 1}/${d.getDate()} ${p(d.getHours())}:${p(d.getMinutes())}`;
}
