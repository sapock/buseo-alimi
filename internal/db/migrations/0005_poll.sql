-- 투표 Todo: Todo의 응답 방식을 '완료 체크' 대신 '투표'로 받는다.
-- 투표한 사람은 responses에 한 줄(= 응답함), 고른 선택지는 poll_votes, '기타' 직접 쓴 답은 responses.other.
ALTER TABLE posts ADD COLUMN poll INTEGER NOT NULL DEFAULT 0;           -- 1이면 투표
ALTER TABLE posts ADD COLUMN poll_multi INTEGER NOT NULL DEFAULT 0;     -- 여러 개 고르기
ALTER TABLE posts ADD COLUMN poll_anonymous INTEGER NOT NULL DEFAULT 0; -- 누가 무엇을 골랐는지 숨김
ALTER TABLE posts ADD COLUMN poll_other INTEGER NOT NULL DEFAULT 0;     -- '기타(직접 쓰기)' 허용

ALTER TABLE responses ADD COLUMN other TEXT NOT NULL DEFAULT '';

CREATE TABLE poll_options (
    id       INTEGER PRIMARY KEY AUTOINCREMENT,
    post_id  INTEGER NOT NULL REFERENCES posts (id) ON DELETE CASCADE,
    position INTEGER NOT NULL,
    label    TEXT NOT NULL
);
CREATE INDEX poll_options_post ON poll_options (post_id, position);

CREATE TABLE poll_votes (
    post_id   INTEGER NOT NULL REFERENCES posts (id) ON DELETE CASCADE,
    member_id TEXT NOT NULL REFERENCES members (id),
    option_id INTEGER NOT NULL REFERENCES poll_options (id) ON DELETE CASCADE,
    PRIMARY KEY (post_id, member_id, option_id)
);
CREATE INDEX poll_votes_option ON poll_votes (option_id);
