import { describe, expect, it } from "vitest";

import { matches } from "./format";

describe("matches", () => {
  it("공백·대소문자 무시", () => {
    expect(matches("홍 길", "홍길동")).toBe(true);
    expect(matches("HONG", "x", "hong")).toBe(true);
    expect(matches("", "아무거나")).toBe(true);
    expect(matches("김", "홍길동", undefined)).toBe(false);
  });
});
