// 서버 API를 부르는 얇은 래퍼. 오류 응답 {"error": {"code", "message"}}을 ApiError로 바꾼다.

export class ApiError extends Error {
  constructor(
    readonly status: number,
    readonly code: string,
    message: string,
  ) {
    super(message);
    this.name = "ApiError";
  }
}

export async function api<T>(path: string, init?: RequestInit): Promise<T> {
  const headers = new Headers(init?.headers);
  const method = (init?.method ?? "GET").toUpperCase();
  // 쓰기 요청에는 이 헤더가 있어야 서버가 받는다(다른 사이트에서 보낸 요청을 막기 위해).
  if (method !== "GET" && method !== "HEAD") headers.set("X-Alimi", "1");
  if (init?.body && !(init.body instanceof FormData) && !headers.has("Content-Type")) {
    headers.set("Content-Type", "application/json");
  }
  const res = await fetch(path, { ...init, headers, credentials: "same-origin" });
  const text = await res.text();
  const body: unknown = text ? safeJson(text) : undefined;

  if (!res.ok) {
    const err = (body as { error?: { code?: string; message?: string } } | undefined)?.error;
    throw new ApiError(res.status, err?.code ?? "http_" + res.status, err?.message ?? res.statusText);
  }
  return body as T;
}

function safeJson(text: string): unknown {
  try {
    return JSON.parse(text);
  } catch {
    return undefined;
  }
}

export interface Health {
  status: "ok" | "error";
  version: string;
  startedAt: number;
  now: number;
  db: string;
  sseClients: number;
  dev: boolean;
}

export interface WhoAmI {
  ip: string;
}

/** JSON 본문으로 쓰기 요청을 보낸다. */
export function send<T>(method: "POST" | "PATCH" | "PUT" | "DELETE", path: string, body?: unknown) {
  return api<T>(path, { method, body: JSON.stringify(body ?? {}) });
}

export interface Member {
  id: string;
  name: string;
  /** 관리자에게만 채워져 와요. */
  ip: string;
  group: string;
  isAdmin: boolean;
  active: boolean;
  createdAt: number;
  updatedAt: number;
  /** 설정 파일(alimi.toml)의 admins에 있어 화면에서 해제할 수 없는 관리자 */
  configAdmin: boolean;
}

export interface Me {
  member: Member | null;
  via: "cookie" | "ip" | "dev" | "";
  admin: boolean;
  /** 관리자가 아직 없어 공유PC(localhost) 접속을 관리자로 보는 상태 */
  setup: boolean;
  ip: string;
  canLogout: boolean;
  /** 활성 부서원 수. 0이면 명단을 아직 올리지 않은 것 */
  memberCount: number;
}

export interface MemberInput {
  id?: string;
  name?: string;
  ip?: string;
  group?: string;
  isAdmin?: boolean;
  active?: boolean;
}

export interface RowError {
  line: number;
  id: string;
  name: string;
  ip: string;
  message: string;
}

export interface ImportPlan {
  add: Member[];
  change: { before: Member; after: Member; fields: ("name" | "ip" | "group" | "active")[] }[];
  deactivate: Member[];
  unchanged: number;
  errors: RowError[];
  sheetName: string;
  hasGroup: boolean;
  ignoredColumns: string[];
  /** 머리글 없이 붙여넣어 앞의 세 열을 이름·ID·IP로 본 경우 */
  assumedOrder: boolean;
}

export interface ImportPreview {
  token: string;
  fileName: string;
  plan: ImportPlan;
}

export interface ImportResult {
  file: string;
  added: number;
  changed: number;
  deactivated: number;
  unchanged: number;
  errors: number;
}

export interface IdLogin {
  at: number;
  memberId: string;
  name: string;
  memberIp: string;
  ip: string;
  userAgent: string;
}

// ── 글(2단계) ──

export type Category = "notice" | "todo";
export type PostStatus = "open" | "done" | "archived" | "trashed";
export type BodyFormat = "html" | "md";

export interface Person {
  id: string;
  name: string;
  active: boolean;
}

export interface PostLink {
  label: string;
  url: string;
}

export interface Post {
  id: number;
  category: Category;
  title: string;
  bodyFormat: BodyFormat;
  bodySource: string;
  bodyHtml: string;
  author: Person | null;
  dueAt: number | null;
  targetType: "all" | "selected";
  targets: Person[];
  editors: Person[];
  links: PostLink[];
  /** 투표 Todo만(완료 체크 Todo·공지는 null) */
  poll: Poll | null;
  status: PostStatus;
  source: "manual" | "merge_master";
  createdAt: number;
  updatedAt: number;
  doneAt: number | null;
  trashedAt: number | null;
}

export interface PollOption {
  /** 새 선택지는 0 */
  id: number;
  label: string;
}

export interface Poll {
  multi: boolean;
  anonymous: boolean;
  other: boolean;
  options: PollOption[];
}

export interface PollResult {
  voters: number;
  /** 익명이면 voters가 null */
  options: { id: number; label: string; count: number; voters: Person[] | null }[];
  others: { text: string; person: Person | null }[];
  mine: number[];
  myOther: string;
}

export interface PostSummary {
  id: number;
  category: Category;
  title: string;
  author: Person | null;
  dueAt: number | null;
  targetType: "all" | "selected";
  status: PostStatus;
  createdAt: number;
  updatedAt: number;
  trashedAt: number | null;
  mine: boolean;
  poll: boolean;
  source: "manual" | "merge_master";
  /** Todo만: 대상자 수, 완료한 대상자 수, 내가 완료한 시각 */
  targetCount: number;
  doneCount: number;
  myRespondedAt: number | null;
}

export interface PostList {
  items: PostSummary[];
  total: number;
}

export interface Progress {
  done: number;
  total: number;
}

export interface MyResponse {
  memo: string;
  respondedAt: number;
}

export interface PostView {
  post: Post;
  canEdit: boolean;
  isTarget: boolean;
  progress: Progress | null;
  myResponse: MyResponse | null;
  /** 투표 Todo만: 결과(글을 볼 수 있는 사람 모두에게) */
  pollResult?: PollResult;
  /** 고칠 수 있는 사람에게만, 완료·보관 글일 때: 백업 파일 폴더와 쓴 시각(아직이면 null). */
  backup?: { path: string; at: number | null };
}

export interface FailedImage {
  src: string;
  reason: string;
}

export interface SaveResult extends PostView {
  failedImages: FailedImage[];
}

export interface PostInput {
  category: Category;
  title: string;
  bodyFormat: BodyFormat;
  bodySource: string;
  dueAt: number | null;
  targetType: "all" | "selected";
  targets: string[];
  editors: string[];
  links: PostLink[];
  poll: Poll | null;
}

export interface Upload {
  name: string;
  url: string;
  mime: string;
  size: number;
  width: number;
  height: number;
}

/** 이미지 파일을 서버에 올린다. */
export function uploadImage(file: Blob, name = "image.png") {
  const fd = new FormData();
  fd.append("file", file, name);
  return api<Upload>("/api/uploads", { method: "POST", body: fd });
}

export interface Respondent extends Person {
  group: string;
  memo: string;
  respondedAt: number | null;
  by?: string;
  /** 투표(익명 아님)만 */
  choices?: string[];
  other?: string;
}

export interface Responses {
  done: Respondent[];
  pending: Respondent[];
  poll: boolean;
  anonymous: boolean;
}

export interface DashboardData {
  cards: { pending: number; overdue: number; dueThisWeek: number; openNotices: number; openTodos: number };
  dueThisWeek: PostSummary[];
  managed: PostSummary[];
  managedAll: boolean;
  weekEnd: number;
}

export interface BackupDir {
  path: string;
  default: string;
  custom: boolean;
}

export interface BackupStatus {
  archive: BackupDir;
  backup: BackupDir;
  keep: number;
  dailyHour: number;
  status: { lastRunAt: number; lastError: string; lastErrorAt: number; lastDaily: string };
  written: number;
  pending: number;
  dbFiles: { name: string; size: number; at: number }[];
  account: string;
  computer: string;
  separator: string;
}

export interface FolderListing {
  path: string;
  parent: string;
  dirs: { name: string; path: string }[];
  roots: { name: string; path: string }[];
  error?: string;
}

export interface Restored {
  id: number;
  originalId: number;
  title: string;
  status: string;
  images: number;
  notes: string[];
}

export interface FeedbackItem {
  id: number;
  at: number;
  memberId: string | null;
  name: string | null;
  ip: string;
  page: string;
  userAgent: string;
  message: string;
  status: "new" | "seen" | "done";
  note: string;
  updatedAt: number;
}

export interface FeedbackList {
  items: FeedbackItem[];
  counts: { new: number; seen: number; done: number };
}
