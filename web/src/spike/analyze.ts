// 붙여넣은 메일 HTML을 분석한다(0단계 붙여넣기 시험).
// 테스트를 Node에서 돌리려고 DOM 대신 정규식으로 센다 — 개수·종류 파악에는 충분하다.

export type SrcKind = "http" | "https" | "data" | "cid" | "file" | "blob" | "relative" | "other";

export interface HtmlStats {
  length: number;
  tables: number;
  links: number;
  /** <img>의 src 종류별 개수 */
  images: Record<SrcKind, number>;
  imageTotal: number;
  /** Outlook(Word) VML 이미지 <v:imagedata src=...> 개수 */
  vmlImages: number;
  /** style 속성이 붙은 요소 수 */
  styled: number;
  /** Outlook·Word가 남기는 흔적(mso- 스타일, MsoNormal, <o:p>) 개수 */
  msoMarkers: number;
}

const emptyImages = (): Record<SrcKind, number> => ({
  http: 0,
  https: 0,
  data: 0,
  cid: 0,
  file: 0,
  blob: 0,
  relative: 0,
  other: 0,
});

export function classifySrc(src: string): SrcKind {
  const s = src.trim().toLowerCase();
  if (s.startsWith("https:")) return "https";
  if (s.startsWith("http:")) return "http";
  if (s.startsWith("data:")) return "data";
  if (s.startsWith("cid:")) return "cid";
  if (s.startsWith("file:") || /^[a-z]:[\\/]/.test(s) || s.startsWith("\\\\")) return "file";
  if (s.startsWith("blob:")) return "blob";
  if (/^[a-z][a-z0-9+.-]*:/.test(s)) return "other";
  return "relative";
}

const attrValue = String.raw`\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s>]+))`;

function srcs(html: string, tag: string): string[] {
  const re = new RegExp(String.raw`<${tag}\b[^>]*?\bsrc${attrValue}`, "gi");
  const out: string[] = [];
  for (const m of html.matchAll(re)) out.push(m[1] ?? m[2] ?? m[3] ?? "");
  return out;
}

function count(html: string, re: RegExp): number {
  return html.match(re)?.length ?? 0;
}

export function analyzeHtml(html: string): HtmlStats {
  const images = emptyImages();
  const imgSrcs = srcs(html, "img");
  for (const s of imgSrcs) images[classifySrc(s)]++;
  return {
    length: html.length,
    tables: count(html, /<table\b/gi),
    links: count(html, /<a\b[^>]*\bhref\s*=/gi),
    images,
    imageTotal: imgSrcs.length,
    vmlImages: srcs(html, "v:imagedata").length,
    styled: count(html, /<[a-z][^>]*\bstyle\s*=/gi),
    msoMarkers: count(html, /mso-[a-z-]+\s*:|class\s*=\s*["']?Mso|<o:p\b/gi),
  };
}

/** 브라우저가 서버 없이는 보여 줄 수 없는 이미지 수(cid:·file:·상대 경로). */
export function unreachableImages(s: HtmlStats): number {
  return s.images.cid + s.images.file + s.images.relative + s.images.other;
}

export interface ClipboardInfo {
  types: string[];
  htmlLength: number;
  textLength: number;
  rtfLength: number;
  files: { name: string; type: string; size: number }[];
}

/** 시험 결과를 사람이 읽을 한 줄짜리 판정 목록으로 바꾼다. */
export function verdicts(clip: ClipboardInfo, source: HtmlStats, result: HtmlStats): string[] {
  const out: string[] = [];
  const imageFiles = clip.files.filter((f) => f.type.startsWith("image/")).length;

  if (clip.htmlLength === 0) {
    out.push("클립보드에 HTML이 없어요 — 서식 없이 글자만 들어와요.");
  }
  if (source.tables > 0) {
    out.push(
      result.tables >= source.tables
        ? `표 ${source.tables}개가 그대로 들어왔어요.`
        : `표 ${source.tables}개 중 ${source.tables - result.tables}개가 사라졌어요.`,
    );
  }
  const bad = unreachableImages(source);
  if (source.imageTotal + source.vmlImages > 0) {
    out.push(
      `원본 이미지 ${source.imageTotal}개(+ Outlook VML ${source.vmlImages}개): ` +
        `http(s) ${source.images.http + source.images.https}, data ${source.images.data}, ` +
        `cid ${source.images.cid}, file ${source.images.file}, 기타 ${source.images.relative + source.images.other + source.images.blob}`,
    );
  }
  if (bad > 0) {
    out.push(
      `⚠ 브라우저가 읽을 수 없는 이미지(cid:·file: 등)가 ${bad}개 있어요 — 따로 붙여넣기 안내가 필요해요.`,
    );
  }
  if (source.images.data > 0) {
    out.push(`이미지 ${source.images.data}개가 data: 형태로 들어와요 — 서버에 올려 파일로 바꿀 수 있어요.`);
  }
  if (imageFiles > 0) {
    out.push(`클립보드에 이미지 파일 ${imageFiles}개가 함께 있어요 — 자동 업로드에 쓸 수 있어요.`);
  }
  if (source.styled > 0) {
    const kept = result.styled;
    out.push(`서식(style)이 붙은 요소: 원본 ${source.styled}개 → 편집기 ${kept}개`);
  }
  if (source.msoMarkers > 0) {
    out.push(`Outlook/Word 서식 흔적 ${source.msoMarkers}개 — 저장할 때 정리 대상이에요.`);
  }
  if (out.length === 0) out.push("특이한 점이 없어요.");
  return out;
}
