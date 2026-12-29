# CLAUDE.md — 부서 알리미 개발 지침

다른 PC·다른 세션에서 이 저장소 작업을 이어 갈 때 먼저 읽는 파일이에요.
여기 적힌 규칙은 지금까지 사용자와 정한 것이니 그대로 따르고, 바뀌면 이 파일도 함께 고쳐 주세요.

## 0. 먼저 읽을 것
- `README.md` — 지금 상태(맨 위 "지금 상태"), 구조, 개발 명령
- `docs/구현계획.md` — 단계별 체크리스트와 **진행 기록·다음에 할 일**(맨 아래쪽 "8. 진행 기록")
- `docs/설계안.md` — 요구사항·설계(왜 이렇게 했는지)
- `docs/배포-절차서.md` — 공유PC 설치·운영·업데이트·복구
- `docs/공유PC-시험.md` — 새 버전을 사용자가 공유PC에서 확인하는 순서(단계마다 한 장씩 늘어남)
- `docs/시범운영.md` — 6단계 시범 운영 계획

## 1. 사용자와 소통
- **답변은 반드시 한국어로.** (사용자 요청: "답변은 꼭 한글로 해줘")
- 사용자는 개발자이지만 공유PC에서 직접 시험해요. 작업을 마치면 **무엇을 했는지 + 공유PC에서 어떻게 시험하는지**를 함께 알려 줘요.
  시험 순서는 `docs/공유PC-시험.md`에 새 장으로 추가하고, 답변에는 핵심 번호(★)만 요약해요.
- 화면을 바꾸면 헤드리스 브라우저로 **스크린샷을 찍어 보여 줘요**(PC 1440~1600px, 필요하면 휴대폰 iPhone 13).
- 사용자가 정한 결정은 다시 묻지 않아요(아래 8장 "결정 기록").
- 막혀서 사용자만 할 수 있는 일(공유PC·사내망·DRM·보안 프로그램)은 분명히 구분해서 부탁해요.

## 2. 작업 흐름 (Git·PR)
- **모든 코드는 `main`에 PR을 올린 뒤 반영**해요(사용자 지시: "이후 코드는 main 에 pr 발행 후 반영해줘").
  1. `main`을 최신으로 받고 새 브랜치: `feat/phaseN-<주제>` (예: `feat/phase5-archive`), 고치기만이면 `fix/<주제>`
  2. 커밋 → `git push -u origin <브랜치>`
  3. PR 만들기(제목·본문 한국어: `## 변경`, `## 확인`) → 바로 머지(merge commit). 사용자가 따로 리뷰를 원하면 그때 멈춰요
  4. 머지한 뒤 **실행 파일 빌드**를 돌리고 성공을 확인: Actions › "실행 파일 만들기"(`build.yml`, 입력 `ref=main`) → Releases `build-latest`
     ```bash
     gh api -X POST repos/sapock/buseo-alimi/actions/workflows/build.yml/dispatches -f ref=main -f "inputs[ref]=main"
     gh api "repos/sapock/buseo-alimi/actions/runs?per_page=1" --jq '.workflow_runs[0] | "\(.status) \(.conclusion) \(.head_sha[0:7])"'
     ```
- `gh`는 **REST(`gh api`)만** 써요. 일부 환경(Claude Code 원격)에서는 GraphQL이 막혀 `gh pr create/ready/merge`가 실패해요.
  - PR 만들기: `gh api repos/sapock/buseo-alimi/pulls -f title=… -f head=<브랜치> -f base=main -f body=…`
  - 머지: `gh api -X PUT repos/sapock/buseo-alimi/pulls/<N>/merge -f merge_method=merge`
  - 초안(draft) PR은 머지가 405로 거절돼요. 초안을 풀어야 하면 Claude Code 원격 환경에서는 `gh api -X POST repos/sapock/buseo-alimi/pulls/<N>/ccr/ready_for_review`, 그 밖에서는 GitHub 화면에서 "Ready for review".
- 커밋 메시지: 첫 줄은 한국어 요약(`5단계: …`, `4단계(화면): …`), 빈 줄, `- ` 목록으로 바뀐 점. 환경이 정해 주는 공동 작성자(attribution) 줄을 끝에 붙여요.
- **모델 이름·ID는 커밋·PR·코드 주석에 넣지 않아요.**
- `dist/`, `internal/webui/dist/app`, `data/`, `web/node_modules`는 git에 넣지 않아요(.gitignore).

## 3. 개인정보·외부 저장소
- 사용자 실명·사번 ID·실제 IP·이메일 같은 **실제 개인정보를 저장소(코드·테스트·문서·스크린샷)에 넣지 않아요.** 예시는 가짜 이름(김철수 `kimcs`, 이영희 `leeyh`, 박민수 …)과 `10.1.2.3` 같은 예시 주소를 써요.
- 참고용 `swpark3179/merge-master` 저장소는 **읽기 전용**이에요. 고치거나 push하지 않아요. (로컬 메모 파일 `merge-master-기술정리.md`는 그 저장소의 `.git/info/exclude`에 넣어 둠)
- 사내 주소(사내 메일 이미지 서버 등)를 코드에 박아 넣지 않아요.

## 4. 기술 규칙 — 서버(Go)
- Go 1.26, `chi` v5, `modernc.org/sqlite`(CGO 없음 → Linux에서 `alimi.exe`를 바로 빌드), excelize, bluemonday, goldmark, kardianos/service.
- **실행 파일 하나**(`cmd/alimi`)에 화면(`internal/webui`)까지 넣어요. 새 명령은 `cmd/alimi/main.go`의 `switch`와 `usage`에 함께 추가.
- **주석·오류 메시지·로그는 한국어**, 화면에 보일 오류는 해요체로 이유와 할 일을 함께("…해 주세요").
- DB
  - 마이그레이션은 `internal/db/migrations/NNNN_설명.sql`로 **번호를 이어서 새 파일**을 만들어요. 이미 머지된 파일은 절대 고치지 않아요. 버전은 `PRAGMA user_version`, 올리기 전에 DB 사본을 떠요.
  - 시각은 모두 **유닉스 ms(INTEGER)**, 화면·파일 표시는 **Asia/Seoul**.
  - 글 검색은 FTS5 trigram 표 `posts_fts`(3자 이상 MATCH, 짧으면 LIKE). 글 본문·제목을 바꾸는 곳은 `posts_fts`도 함께 고쳐요.
  - 목록 정렬에는 항상 `p.id`를 마지막 기준으로(같은 ms에 만든 글 순서가 흔들리지 않게).
- API
  - 쓰기 요청(GET·HEAD 말고)은 `X-Alimi: 1` 헤더가 있어야 받아요(다른 사이트 요청 막기). 화면의 `api()/send()`가 붙여요.
  - 사람 알아보기 순서: (`--dev`일 때만) `X-Dev-As` 헤더 → 로그인 쿠키(HMAC) → 접속 IP가 명단에 있음 → 없으면 ID 입력. 관리자 = `alimi.toml`의 `admins` ∪ 명단의 관리자 체크.
  - 오류 응답 형식 `{"error":{"code","message"}}`. 입력 오류는 패키지의 `ValidationError` → 400, 없는 것/볼 수 없는 것 → 404, 고칠 권한 없음 → 403.
  - **권한·검사는 서버에서** 하고 화면은 결과만 반영. 바꾸는 작업에는 `audit.Log`로 변경 기록을 남겨요.
  - 바뀌면 SSE로 알려요: `post.changed{id}`, `post.deleted{id}`, `response.changed{postId}`, `members.changed`, `feedback.changed{id}`(투표는 `response.changed`+`post.changed`). 화면(`Layout.tsx`의 `useLiveInvalidation`)은 이벤트를 받으면 관련 쿼리만 다시 불러와요. 새 이벤트를 만들면 거기에도 추가.
- 글 규칙(구현계획 3장)
  - 보기: 관리자 ∨ 글쓴이 ∨ 공동 담당자 ∨ 대상자('부서 전체'면 활성 부서원 모두). 휴지통 글은 고칠 수 있는 사람만. 볼 수 없으면 **404**(있는지도 숨김).
  - 고치기: 글쓴이 ∨ 공동 담당자 ∨ 관리자, 아니면 403. 응답 명단(누가 완료/미응답)도 이 사람들만.
  - 상태: `open` → `done` → `archived`, 그리고 `trashed`(30일 뒤 영구 삭제). '부서 전체' 글이 완료되면 그때 활성 부서원을 `post_targets`에 고정.
  - 대상 수 계산: 전체·고정 전 → 활성 부서원 / 개인 선택 → 활성 대상자 / 고정됨 → 고정된 대상 전부(`posts/list.go`의 `sqlTargetCount`·`sqlDoneCount`와 `Responses`가 같은 기준).
  - 자동 작업(`internal/scheduler`, 1분마다): 모두 완료한 Todo → 완료, Todo 마감+7일 → 완료, 공지 마감 지남(마감 없으면 등록+30일) → 완료, 완료+30일 → 보관, 매시간 휴지통·안 쓰는 이미지 정리. 다시 열면 바로 자동 완료될 글은 "마감을 먼저 바꿔 주세요"로 막아요.
- 백업(`internal/archive`): 완료·보관 글은 `<글 백업 폴더>/YYYY/MM/<번호4자리>_<제목>/post.json + img_NN.*`. 폴더는 관리 › 백업에서 고르고 DB `settings`(`archive_dir`, `backup_dir`)에 저장, 비면 `alimi.toml` 값. 파일 형식 `buseo-alimi/post` v1(시각은 ms까지 RFC3339). 매일 03:00 KST `alimi-YYYYMMDD.db`(14개).
- Windows 서비스는 **LocalSystem**으로 돌아요 → 네트워크 드라이브 문자(Z:)를 못 보고, 공유 폴더는 `\\서버\공유` + 컴퓨터 계정(`PC이름$`) 권한이 필요해요. 경로 관련 안내에 늘 이 점을 적어요.
- 서버를 멈출 때는 자동 작업 고루틴이 끝난 뒤 DB를 닫아요(`app.Run`의 `WaitGroup`). 새 백그라운드 작업도 같은 방식으로.

## 5. 기술 규칙 — 화면(web/)
- React 19, Vite 7, TypeScript, Tailwind 4(`@theme`의 `--color-brand-*` = 쪽빛), react-router 7, TanStack Query 5, TipTap 3, Pretendard 글꼴, lucide-react 아이콘.
- 공용 부품은 `src/components/ui.tsx`(`Button`, `buttonClass`, `Card`, `Notice`, `Badge`, `Segmented`, `Avatar`, `inputClass`, `cx`)와 `PostBits.tsx`를 먼저 써요. 카드 바탕은 `surface` 클래스.
- **PC 위주**(사용자 요청: "대부분 모바일이 아닌 PC 에서만 사용"): 화면 최대 너비 `max-w-screen-2xl`, 넓은 화면은 2단(본문 + 오른쪽 정보). 휴대폰도 깨지지 않게만(아래쪽 탭, 표는 가로 스크롤).
- 문구는 쉬운 해요체("완료했어요", "고칠 수 있어요"). 개발 용어를 화면에 쓰지 않아요.
- 목록 행에는 **등록 시각을 항상** 보여요(사용자 요청). 짧은 형식은 `lib/due.ts`의 `formatShort`, 긴 형식은 `lib/format.ts`의 `formatTime`.
- 함정
  - `buttonClass(..., "hidden sm:inline-flex")`처럼 표시 클래스를 덧붙이면 충돌해 안 숨겨져요 → `<span className="hidden sm:contents">`로 감싸요.
  - 공유PC 주소는 `http://IP`(보안 연결 아님)라 `navigator.clipboard`가 없을 수 있어요 → `lib/clipboard.ts`의 `copyText` 사용.
  - 목록 쿼리는 `placeholderData: keepPreviousData`로 깜빡임을 막아요. 쿼리 키: `["posts", params]`, `["post", id]`, `["responses", id]`, `["dashboard", …]`, `["me"]`, `["members"]`, `["admin-backup"]`, `["admin-feedback", …]`.

## 6. 커밋 전 확인 (모두 통과해야 해요)
```bash
gofmt -l internal cmd          # 출력이 없어야 함 (있으면 gofmt -w)
go vet ./... && go test ./...
cd web && pnpm format && pnpm typecheck && pnpm test   # (lint 스크립트는 없어요)
```
새 기능에는 테스트를 붙여요: Go 단위(`internal/<패키지>/*_test.go`), API 통합(`internal/httpapi/*_test.go` — `newTestEnv`, `newClient`, `c.as = "<ID>"`로 사람 바꾸기), 화면 단위(vitest).

## 7. 로컬 실행·화면 확인
```bash
TARGETS=linux/amd64 ./scripts/build.sh                 # dist/alimi-linux-amd64 (웹 포함)
dist/alimi-linux-amd64 run --dev --data /tmp/alimi-data --port 8097
```
- `--dev`면 `X-Dev-As: <ID>` 헤더로 다른 사람인 척할 수 있어요. 첫 실행은 관리자가 없어 '첫 설정' 상태 → `POST /api/members`(헤더 `X-Alimi: 1`)로 명단을 만들고 시험 글을 API로 넣어요(가짜 이름만).
- 화면 확인은 Playwright(헤드리스 Chromium)로: 컨텍스트에 `extraHTTPHeaders: {'X-Dev-As': 'kimcs'}`, `locale: 'ko-KR'`, `timezoneId: 'Asia/Seoul'`. 사용자에게 보여 줄 캡처는 `deviceScaleFactor: 2`.
  - Playwright `setInputFiles`는 **한글 경로 파일을 못 올려요**(빈 목록이 됨) → ASCII 경로로 복사해서 올려요.
- 부하 시험: `dist/alimi-linux-amd64 loadtest --server localhost:8097 --id <ID> --clients 60 --duration 1m`
- 시험이 끝나면 띄운 서버를 꼭 멈춰요.

## 8. 결정 기록 (다시 묻지 않기)
- 사람 식별은 **IP → ID**(비밀번호 없음). 명단은 엑셀로 관리.
- 사내 엑셀은 **DRM**으로 암호화돼 서버가 못 열어요 → 명단 올리기는 **엑셀에서 복사·붙여넣기**가 기본. 그것도 막히면 **`alimi.exe excel`(엑셀 COM으로 읽기) + `엑셀명단보내기.bat` 더블클릭** 방식으로 유지(웹 버튼·`alimi://` 링크·전용 앱은 하지 않음). bat은 배포 zip에 함께 넣어요.
- 실행 파일 배포는 Actions "실행 파일 만들기" → Releases `build-latest`(사내망에서 로그인 없이 받게). 빌드 기본 브랜치 `main`.
- 실시간 시험(`POST /api/test/broadcast`)은 설치판에서도 부서원이면 쓸 수 있어요(시험 메시지는 관리 › 실시간 시험 화면에만 보임).
- 메일 붙여넣기: `data:` 이미지·바깥 이미지는 서버가 받아 `/uploads/<해시>`로 바꾸고, 못 받은 것(`cid:`, 사내 전용 주소 등)은 "이미지 복사해서 붙여 주세요"로 알려요.
- 디자인: 모던·세련(Pretendard, 쪽빛, 둥근 카드). 너무 옛날 느낌 금지.
- 백업 위치는 **관리 화면에서 폴더를 직접 고르기**(서버 PC 폴더 찾아보기, 쓰기 시험 후 저장).
- 시범 운영 의견은 앱 안 **의견 보내기**로 모으고 관리 › 의견에서 처리.

## 9. 단계 진행 방식
단계를 마칠 때마다:
1. `docs/구현계획.md` 그 단계 체크리스트를 ✅로, "8. 진행 기록"에 한 줄, "다음에 할 일" 갱신
2. `docs/공유PC-시험.md`에 그 단계 시험 장 추가(★ = 꼭 확인)
3. 설치·운영 방법이 바뀌면 `docs/배포-절차서.md`, README "지금 상태"
4. PR → 머지 → 빌드 → 사용자에게 한국어로 요약 + 시험 방법 + 스크린샷

남은 단계: 6단계 시범 사용(사용자 진행) → 1차 정식 오픈 → 7단계 merge-master 연동(`docs/구현계획.md` 7단계, 설계안 5.7) → 8단계 알림 발송(사내 API가 준비되면).
