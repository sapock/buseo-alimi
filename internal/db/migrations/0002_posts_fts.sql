-- 글 검색(3단계 목록 검색에서 씀). 한글은 띄어쓰기 단위가 아니라 글자 3개 단위(trigram)로 찾는다.
-- rowid = posts.id. 글을 쓰거나 고칠 때 posts 패키지가 함께 고친다.
CREATE VIRTUAL TABLE posts_fts USING fts5(title, body_text, tokenize = 'trigram');
