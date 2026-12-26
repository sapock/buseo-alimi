import { describe, expect, it } from "vitest";

import { dday, formatDue, fromInputs, quickDues, toInputs } from "./due";

// 2026-12-23(수) 10:00
const now = new Date(2026, 11, 23, 10, 0).getTime();

describe("dday", () => {
  it("남은 날·오늘·지남", () => {
    expect(dday(null, now)).toEqual({ label: "", tone: "none" });
    expect(dday(new Date(2026, 11, 23, 18).getTime(), now)).toEqual({ label: "D-Day", tone: "soon" });
    expect(dday(new Date(2026, 11, 24, 9).getTime(), now)).toEqual({ label: "D-1", tone: "soon" });
    expect(dday(new Date(2026, 11, 28, 18).getTime(), now)).toEqual({ label: "D-5", tone: "normal" });
    expect(dday(new Date(2026, 11, 23, 9).getTime(), now)).toEqual({ label: "마감 지남", tone: "overdue" });
    expect(dday(new Date(2026, 11, 21, 18).getTime(), now)).toEqual({ label: "D+2", tone: "overdue" });
  });
});

describe("quickDues", () => {
  it("오늘·내일·이번 주 금·다음 주 금 18:00", () => {
    const q = quickDues(now).map((x) => formatDue(x.at));
    expect(q).toEqual(["12/23(수) 18:00", "12/24(목) 18:00", "12/25(금) 18:00", "1/1(금) 18:00"]);
  });
});

describe("inputs", () => {
  it("왕복", () => {
    const t = new Date(2026, 0, 5, 9, 30).getTime();
    expect(toInputs(t)).toEqual({ date: "2026-01-05", time: "09:30" });
    expect(fromInputs("2026-01-05", "09:30")).toBe(t);
    expect(fromInputs("2026-01-05", "")).toBe(new Date(2026, 0, 5, 18, 0).getTime());
    expect(fromInputs("", "09:30")).toBeNull();
  });
});
