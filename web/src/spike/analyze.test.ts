import { describe, expect, it } from "vitest";

import {
  analyzeHtml,
  classifySrc,
  lostStyleProps,
  topEntries,
  unreachableImages,
  verdicts,
  type ClipboardInfo,
} from "./analyze";

describe("classifySrc", () => {
  it.each([
    ["https://a.com/x.png", "https"],
    ["http://intra/x.png", "http"],
    ["data:image/png;base64,AAA", "data"],
    ["cid:image001.png@01DA", "cid"],
    ["file:///C:/Users/me/AppData/Local/Temp/msohtmlclip1/01/clip_image001.png", "file"],
    ["C:\\Users\\me\\img.png", "file"],
    ["\\\\server\\share\\img.png", "file"],
    ["blob:http://localhost/123", "blob"],
    ["images/a.png", "relative"],
    ["javascript:alert(1)", "other"],
  ] as const)("%s → %s", (src, kind) => {
    expect(classifySrc(src)).toBe(kind);
  });
});

describe("analyzeHtml", () => {
  // Outlook에서 복사했을 때와 비슷한 HTML.
  const outlook = `
    <html xmlns:v="urn:schemas-microsoft-com:vml" xmlns:o="urn:schemas-microsoft-com:office:office">
    <body>
      <p class=MsoNormal><span style='font-size:10.0pt;mso-ascii-font-family:"맑은 고딕"'>안녕하세요<o:p></o:p></span></p>
      <table class=MsoTableGrid border=1 style='border-collapse:collapse'>
        <tr><td style='width:100pt'>항목</td><td>마감</td></tr>
      </table>
      <v:shape><v:imagedata src="file:///C:/Users/me/AppData/Local/Temp/msohtmlclip1/01/clip_image001.png"/></v:shape>
      <img width=300 src="file:///C:/Users/me/AppData/Local/Temp/msohtmlclip1/01/clip_image002.png">
      <img src='cid:image003.png@01DA1234.5678'>
      <img src="https://intranet.example.com/logo.png">
      <a href="https://intranet.example.com/form">양식</a>
    </body></html>`;

  it("표·이미지·링크·서식을 센다", () => {
    const s = analyzeHtml(outlook);
    expect(s.tables).toBe(1);
    expect(s.imageTotal).toBe(3);
    expect(s.images.file).toBe(1);
    expect(s.images.cid).toBe(1);
    expect(s.images.https).toBe(1);
    expect(s.vmlImages).toBe(1);
    expect(s.links).toBe(1);
    expect(s.styled).toBe(3);
    expect(s.msoMarkers).toBeGreaterThanOrEqual(3);
    expect(unreachableImages(s)).toBe(2);
  });

  it("빈 문자열", () => {
    const s = analyzeHtml("");
    expect(s.imageTotal).toBe(0);
    expect(s.tables).toBe(0);
  });
});

describe("verdicts", () => {
  const clip = (over: Partial<ClipboardInfo> = {}): ClipboardInfo => ({
    types: ["text/html", "text/plain"],
    htmlLength: 100,
    textLength: 10,
    rtfLength: 0,
    files: [],
    ...over,
  });

  it("깨지는 이미지와 사라진 표를 알린다", () => {
    const src = analyzeHtml(`<table></table><table></table><img src="cid:a"><img src="file:///b">`);
    const res = analyzeHtml(`<table></table>`);
    const v = verdicts(clip(), src, res).join("\n");
    expect(v).toContain("표 2개 중 1개가 사라졌어요");
    expect(v).toContain("읽을 수 없는 이미지(cid:·file: 등)가 2개");
  });

  it("클립보드 이미지 파일과 HTML 없음을 알린다", () => {
    const v = verdicts(
      clip({ htmlLength: 0, files: [{ name: "image.png", type: "image/png", size: 10 }] }),
      analyzeHtml(""),
      analyzeHtml(""),
    ).join("\n");
    expect(v).toContain("HTML이 없어요");
    expect(v).toContain("이미지 파일 1개");
  });

  it("문제가 없으면 그렇다고 말한다", () => {
    expect(verdicts(clip(), analyzeHtml("<p>a</p>"), analyzeHtml("<p>a</p>"))).toEqual([
      "특이한 점이 없어요.",
    ]);
  });
});

describe("서식·이미지 서버 통계", () => {
  const html = `<p style="margin:0;font-family:'맑은 고딕'"><span style="font-size:10pt; color:#c00">a</span></p>
    <td style='text-align:center;background-color:#eee'>b</td>
    <img src="https://mail.example.co.kr/attach/1.png"><img src="https://mail.example.co.kr/attach/2.png">
    <img src="http://cdn.example.com/x.gif">`;

  it("태그·속성·이미지 서버를 센다", () => {
    const s = analyzeHtml(html);
    expect(s.styledTags).toEqual({ p: 1, span: 1, td: 1 });
    expect(s.styleProps).toEqual({
      margin: 1,
      "font-family": 1,
      "font-size": 1,
      color: 1,
      "text-align": 1,
      "background-color": 1,
    });
    expect(s.imageHosts).toEqual({ "mail.example.co.kr": 2, "cdn.example.com": 1 });
  });

  it("사라진 속성을 많이 줄어든 순으로 알려 준다", () => {
    const src = analyzeHtml(html + `<span style="font-size:9pt">c</span>`);
    const res = analyzeHtml(`<span style="color:#c00">a</span>`);
    expect(lostStyleProps(src, res).map(([p]) => p)).toEqual([
      "font-size",
      "background-color",
      "font-family",
      "margin",
      "text-align",
    ]);
    const v = verdicts(
      { types: ["text/html"], htmlLength: 1, textLength: 1, rtfLength: 0, files: [] },
      src,
      res,
    ).join("\n");
    expect(v).toContain("사라진 서식 속성(원본→편집기): font-size 2→0");
    expect(v).toContain("이미지 주소의 서버: mail.example.co.kr 2, cdn.example.com 1");
    expect(v).toContain("서식이 붙은 태그(원본): span 2, p 1, td 1");
  });

  it("topEntries는 개수 순, 같으면 이름 순", () => {
    expect(topEntries({ b: 1, a: 1, c: 3 }, 2)).toEqual([
      ["c", 3],
      ["a", 1],
    ]);
  });
});
