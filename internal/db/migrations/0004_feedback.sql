-- 6단계(시범 운영): 부서원이 화면에서 보내는 의견·불편 사항.
CREATE TABLE feedback (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    at         INTEGER NOT NULL,
    member_id  TEXT REFERENCES members (id),
    ip         TEXT NOT NULL DEFAULT '',
    page       TEXT NOT NULL DEFAULT '',     -- 보낼 때 보던 화면 주소
    user_agent TEXT NOT NULL DEFAULT '',
    message    TEXT NOT NULL,
    status     TEXT NOT NULL DEFAULT 'new' CHECK (status IN ('new', 'seen', 'done')),
    note       TEXT NOT NULL DEFAULT '',     -- 관리자 메모(어떻게 처리했는지)
    updated_at INTEGER NOT NULL
);
CREATE INDEX feedback_status ON feedback (status, at);
