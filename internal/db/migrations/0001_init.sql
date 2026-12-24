-- 부서 알리미 첫 스키마 (설계안 6장).
-- 시각은 모두 유닉스 ms(INTEGER)로 저장하고, 화면 표시는 Asia/Seoul 기준으로 한다.

-- 부서원 명단. id는 명단 엑셀의 id(키).
CREATE TABLE members (
    id          TEXT PRIMARY KEY,
    name        TEXT NOT NULL,
    ip          TEXT UNIQUE,                 -- 명단 밖 사람은 NULL (SQLite UNIQUE는 NULL 여러 개 허용)
    group_name  TEXT,
    is_admin    INTEGER NOT NULL DEFAULT 0,
    active      INTEGER NOT NULL DEFAULT 1,  -- 명단에서 빠지면 0 (과거 글·응답 기록 유지)
    created_at  INTEGER NOT NULL,
    updated_at  INTEGER NOT NULL
);

-- 공지·Todo 글.
CREATE TABLE posts (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    category      TEXT NOT NULL CHECK (category IN ('notice', 'todo')),
    title         TEXT NOT NULL,
    body_format   TEXT NOT NULL CHECK (body_format IN ('html', 'md')),
    body_source   TEXT NOT NULL DEFAULT '',  -- 쓴 그대로(원문)
    body_html     TEXT NOT NULL DEFAULT '',  -- 서버가 렌더·소독한 결과(화면은 이것만 씀)
    body_text     TEXT NOT NULL DEFAULT '',  -- 검색용 글자만
    author_id     TEXT REFERENCES members (id),  -- merge-master 자동 등록에서 글쓴이를 못 찾으면 NULL('시스템')
    due_at        INTEGER,
    target_type   TEXT NOT NULL CHECK (target_type IN ('all', 'selected')),
    targets_fixed INTEGER NOT NULL DEFAULT 0,    -- '완료'될 때 전체 대상을 post_targets에 고정했는지
    status        TEXT NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'done', 'archived', 'trashed')),
    source        TEXT NOT NULL DEFAULT 'manual' CHECK (source IN ('manual', 'merge_master')),
    source_key    TEXT UNIQUE,                   -- merge-master: 주소 + slug + job
    created_at    INTEGER NOT NULL,
    updated_at    INTEGER NOT NULL,
    done_at       INTEGER,
    archived_at   INTEGER,
    trashed_at    INTEGER,
    trashed_from  TEXT                           -- 휴지통에서 되살릴 때 돌아갈 상태
);
CREATE INDEX posts_status_due ON posts (status, due_at);
CREATE INDEX posts_author ON posts (author_id);

-- 대상자: target_type='selected'인 글, 또는 '완료'될 때 고정한 전체 대상.
CREATE TABLE post_targets (
    post_id   INTEGER NOT NULL REFERENCES posts (id) ON DELETE CASCADE,
    member_id TEXT NOT NULL REFERENCES members (id),
    PRIMARY KEY (post_id, member_id)
);
CREATE INDEX post_targets_member ON post_targets (member_id);

-- 공동 담당자(글쓴이처럼 고칠 수 있음).
CREATE TABLE post_editors (
    post_id   INTEGER NOT NULL REFERENCES posts (id) ON DELETE CASCADE,
    member_id TEXT NOT NULL REFERENCES members (id),
    PRIMARY KEY (post_id, member_id)
);

-- 글에 붙인 링크 목록.
CREATE TABLE post_links (
    id       INTEGER PRIMARY KEY AUTOINCREMENT,
    post_id  INTEGER NOT NULL REFERENCES posts (id) ON DELETE CASCADE,
    position INTEGER NOT NULL,
    label    TEXT NOT NULL DEFAULT '',
    url      TEXT NOT NULL
);
CREATE INDEX post_links_post ON post_links (post_id, position);

-- 붙여넣은 이미지. name은 sha256 기반 파일 이름이라 같은 이미지는 한 번만 저장한다.
CREATE TABLE uploads (
    name       TEXT PRIMARY KEY,
    mime       TEXT NOT NULL,
    size       INTEGER NOT NULL,
    width      INTEGER,
    height     INTEGER,
    created_by TEXT REFERENCES members (id),
    created_at INTEGER NOT NULL
);

-- 어떤 글이 어떤 이미지를 쓰는지(어디에도 안 쓰인 이미지를 정리할 때 씀).
CREATE TABLE post_uploads (
    post_id     INTEGER NOT NULL REFERENCES posts (id) ON DELETE CASCADE,
    upload_name TEXT NOT NULL REFERENCES uploads (name),
    PRIMARY KEY (post_id, upload_name)
);
CREATE INDEX post_uploads_upload ON post_uploads (upload_name);

-- Todo 완료 응답. 공지는 응답을 받지 않는다.
CREATE TABLE responses (
    post_id      INTEGER NOT NULL REFERENCES posts (id) ON DELETE CASCADE,
    member_id    TEXT NOT NULL REFERENCES members (id),
    memo         TEXT NOT NULL DEFAULT '',
    by           TEXT NOT NULL DEFAULT 'self' CHECK (by IN ('self', 'merge_master')),
    responded_at INTEGER NOT NULL,
    PRIMARY KEY (post_id, member_id)
);
CREATE INDEX responses_member ON responses (member_id);

-- 변경 기록(누가, 어디서, 언제, 무엇을).
CREATE TABLE audit_log (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    at          INTEGER NOT NULL,
    actor_id    TEXT,
    ip          TEXT NOT NULL DEFAULT '',
    action      TEXT NOT NULL,
    target_type TEXT NOT NULL DEFAULT '',
    target_id   TEXT NOT NULL DEFAULT '',
    detail      TEXT NOT NULL DEFAULT '{}'      -- JSON
);
CREATE INDEX audit_log_target ON audit_log (target_type, target_id);
CREATE INDEX audit_log_at ON audit_log (at);

-- 명단 밖 IP에서 ID를 입력해 들어온 기록(관리 화면 'ID로 들어온 접속').
CREATE TABLE id_logins (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    member_id  TEXT NOT NULL REFERENCES members (id),
    ip         TEXT NOT NULL,
    user_agent TEXT NOT NULL DEFAULT '',
    at         INTEGER NOT NULL
);
CREATE INDEX id_logins_at ON id_logins (at);

-- 알림 발송 대기열(8단계에서 메신저·메일 어댑터가 읽음).
CREATE TABLE notifications (
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    member_id    TEXT NOT NULL REFERENCES members (id),
    post_id      INTEGER REFERENCES posts (id) ON DELETE CASCADE,
    channel      TEXT NOT NULL CHECK (channel IN ('web', 'messenger', 'mail')),
    kind         TEXT NOT NULL CHECK (kind IN ('new', 'due_soon', 'overdue', 'changed', 'remind')),
    status       TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'sent', 'failed')),
    attempts     INTEGER NOT NULL DEFAULT 0,
    last_error   TEXT NOT NULL DEFAULT '',
    scheduled_at INTEGER NOT NULL,
    sent_at      INTEGER
);
CREATE INDEX notifications_pending ON notifications (status, scheduled_at);

-- merge-master 조회 대상(7단계).
CREATE TABLE mm_sources (
    url         TEXT PRIMARY KEY,
    enabled     INTEGER NOT NULL DEFAULT 1,
    last_ok_at  INTEGER,
    last_error  TEXT NOT NULL DEFAULT ''
);

-- 앱이 스스로 관리하는 값(세션 서명 키 등).
CREATE TABLE settings (
    key   TEXT PRIMARY KEY,
    value TEXT NOT NULL
);
