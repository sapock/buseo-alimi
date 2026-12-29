-- 5단계: 완료된 글의 파일 백업(post.json) 상태.
-- backup_at: 마지막으로 백업 파일을 쓴 시각(updated_at보다 오래되면 다시 쓴다).
-- backup_path: 그 폴더(다시 쓸 때 예전 폴더를 지우려고).
ALTER TABLE posts ADD COLUMN backup_at INTEGER;
ALTER TABLE posts ADD COLUMN backup_path TEXT NOT NULL DEFAULT '';
