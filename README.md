# 부서 알리미

부서 공지와 조사·작성 요청(Todo)을 한곳에 모아 마감일을 놓치지 않게 돕는 사내 웹 서비스예요.
공유PC 한 대에 실행 파일 하나(`alimi.exe`)를 Windows 서비스로 띄우면, 부서원은 브라우저로 `http://<공유PC IP>:8070`에 접속해요.

- **공유PC 설치·운영·업데이트·복구**: [`docs/배포-절차서.md`](docs/배포-절차서.md) ← 처음이면 여기부터
- 시범 운영 계획: [`docs/시범운영.md`](docs/시범운영.md)
- 새 버전 시험 방법: [`docs/공유PC-시험.md`](docs/공유PC-시험.md)
- 설계: [`docs/설계안.md`](docs/설계안.md) · 구현 계획·진행 상황: [`docs/구현계획.md`](docs/구현계획.md)
- 개발 규칙(다른 PC·세션에서 이어 갈 때): [`CLAUDE.md`](CLAUDE.md)

> **지금 상태: 6단계(시범 운영) 준비 완료** — 공지·Todo 쓰기(메일 붙여넣기), 목록·검색, 완료 응답·실시간 반영, 현황(대시보드)·미응답자 이름 복사·엑셀,
> 자동 완료·보관, 완료 글 파일 백업(폴더 고르기)·되살리기, 매일 DB 사본, 의견 보내기, 부하 시험, **투표 Todo**(익명·여러 개·기타)까지 됐어요.
> 다음: 시범 사용 1주 → 정식 오픈 → 7단계(merge-master 연동).

## 구조

```
cmd/alimi/          실행 파일 (run · install · uninstall · start · stop · restart · status · backup · excel · loadtest · version)
internal/
  app/              설정·DB·HTTP 서버·자동 작업을 묶어 띄우고 멈춤
  auth/             사람 알아보기(쿠키 → IP), 로그인 쿠키, 관리자 판단
  members/          부서원 명단 저장·값 검사, 엑셀 읽기·비교·반영·내보내기
  posts/            공지·Todo 저장·권한·목록·검색(FTS5)·응답·대시보드·자동 상태 전이
  content/          본문 HTML 소독·마크다운·이미지 주소 다루기
  uploads/          붙여넣은 이미지 저장·내주기·정리
  archive/          완료 글 파일 백업(post.json)·되살리기·백업 폴더 고르기·매일 DB 사본
  scheduler/        1분마다 자동 완료·보관, 휴지통·이미지 정리
  loadtest/         부하 시험(alimi loadtest)
  excelcom/         엑셀에 열린 명단 읽기(Windows COM, alimi excel)
  audit/            변경 기록(audit_log)
  config/           alimi.toml 읽기 (없으면 설명이 달린 기본 파일 생성)
  db/               SQLite(WAL) 열기, 마이그레이션(migrations/*.sql), VACUUM INTO 백업
  events/           SSE 허브 (/api/events — 서버 → 브라우저 알림)
  httpapi/          라우터·API·보안 헤더·내장 화면(SPA) 제공
  winsvc/           Windows 서비스 등록, 방화벽 규칙, 절전 막기
  webui/            빌드된 웹 화면을 실행 파일에 넣는 곳 (dist/app은 빌드 결과, git에 없음)
  logging/ netinfo/ buildinfo/
web/                React 19 + Vite + TypeScript + Tailwind 4 + TanStack Query + TipTap (화면)
scripts/build.sh    웹 빌드 → Windows·Linux 실행 파일
docs/               설계안·구현 계획·배포 절차서·시범 운영·공유PC 시험
```

## 개발

준비물: Go 1.26+, Node 22+, pnpm 10.

```bash
cd web && pnpm install
```

| 명령 | 내용 |
|---|---|
| `go run ./cmd/alimi run --dev` | 서버 실행 (8070, 데이터는 `./data`, 개발용 API 켬 — `X-Dev-As: <id>` 헤더로 다른 사람인 척 시험) |
| `cd web && pnpm dev` | 화면 개발 서버(5173) — `/api`는 8070으로 넘김 |
| `go test ./...` | Go 테스트 |
| `cd web && pnpm test` | 화면 단위 테스트 |
| `cd web && pnpm typecheck` | 타입 검사 |
| `cd web && pnpm format` | 화면 코드 형식 맞추기 (Go는 `gofmt -w .`) |
| `scripts/build.sh` | `dist/alimi.exe`, `dist/alimi-linux-amd64`, `dist/SHA256SUMS.txt` |

SQLite 드라이버가 CGO 없는 `modernc.org/sqlite`라서 Linux·macOS에서도 Windows용 `alimi.exe`를 바로 만들 수 있어요.

### 실행 파일 받기

- **버튼으로 만들기 (사내망에서 받을 때)**: GitHub → Actions → **실행 파일 만들기** → **Run workflow** → 만들 브랜치 확인 → **Run workflow**.
  3~4분 뒤 https://github.com/sapock/buseo-alimi/releases/tag/build-latest 에서 `alimi.exe`(막히면 `alimi-windows.zip`)를 받아요. 로그인 없이 받을 수 있고, 만들 때마다 같은 자리를 덮어써요.
- **PR·브랜치마다**: GitHub Actions의 CI 실행 결과 → Artifacts → `alimi-windows` (14일 보관, GitHub 로그인 필요·사내망에서 막힐 수 있음)
- **정식 버전**: `git tag v0.1.0 && git push origin v0.1.0` → Releases에 `alimi.exe`가 올라가요

## 공유PC에 설치하기

자세한 순서(준비 → 설치 → 처음 설정 → 확인 → 운영 → 업데이트 → 복구)는 **[`docs/배포-절차서.md`](docs/배포-절차서.md)** 에 있어요. 요약:

1. `alimi.exe`를 `C:\BuseoAlimi\`에 두고, 관리자 권한 명령 프롬프트에서 `alimi.exe install`
2. 공유PC에서 `http://localhost:8070` → 관리 › 부서원에 명단 올리기 → 관리자 지정
3. 관리 › 백업에서 글 백업 폴더·DB 사본 폴더 고르기
4. 다른 PC에서 `http://<공유PC IP>:8070` 접속 확인, 재부팅 뒤 자동 시작 확인, `alimi.exe loadtest --id <ID>`

데이터는 `C:\ProgramData\BuseoAlimi\`(`alimi.toml`, `alimi.db`, `uploads\`, `archive\`, `backups\`, `logs\alimi.log`).

## 처음 설정 (부서원 명단)

1. **공유PC에서** `http://localhost:8070` 을 열어요. 관리자가 아직 없으면 공유PC를 관리자로 보는 '첫 설정' 상태예요.
2. 엑셀에 `이름`, `ID`, `IP` 머리글과 명단을 준비해요(빈 양식은 **관리 › 부서원 › 빈 양식**).
   - 머리글만 맞으면 열 순서는 상관없어요. IP가 없는 사람(노트북 등)은 비워 두면 ID를 입력해 들어와요.
3. **관리 › 부서원 › 엑셀 올리기** → 엑셀에서 머리글부터 마지막 사람까지 선택해 **Ctrl+C** → 점선 칸에 **Ctrl+V**
   → 추가·변경·비활성·오류 미리보기를 확인하고 **반영하기**.
   - 사내 PC에서 저장한 엑셀은 보안 프로그램(DRM)으로 암호화돼 있어 서버가 파일을 열 수 없어요. 그래서 **복사·붙여넣기가 기본**이에요.
   - DRM이 없는 `.xlsx` 파일은 '파일 고르기'로 올려도 돼요(`.xls`·`.csv`는 안 받아요).
   - **DRM이 복사·붙여넣기까지 막으면 — 엑셀에서 바로 읽어 보내기** (merge-master와 같은 방식)
     1. 명단 파일을 **엑셀에서 열어 둬요**(DRM 문서도 엑셀 안에서는 열려요).
     2. 같은 PC에서 `alimi.exe excel` 을 실행해요(명령 프롬프트, 또는 `alimi.exe` 옆에 둔 `엑셀명단보내기.bat` 더블클릭).
     3. 처음 한 번 알리미 주소를 물어요(예: `10.1.2.3` → `http://10.1.2.3:8070`, 다음부터 기억). 문서·시트가 여러 개면 번호로 골라요.
     4. 실행 중인 엑셀에 붙어(COM) 값을 읽어 알리미로 보내고, 브라우저에 **미리보기 화면**이 열려요. 거기서 확인하고 **반영하기**(15분 안에).
     - 보내기만 해서는 명단이 바뀌지 않아요. 미리보기와 반영은 관리자만 할 수 있어요.
4. 명단에서 관리자를 한 명 이상 체크해요. 이때부터 공유PC는 관리자가 아니에요.
5. 위쪽 **ID로 들어가기**에서 관리자 ID를 넣으면 공유PC에서도 관리자로 쓸 수 있어요(그 브라우저에 30일 기억).

명단을 고쳐서 **다시 올려도 돼요**. 파일에 없는 사람은 지우지 않고 비활성으로 바꾸고, 관리자 지정과 그룹은 그대로 둬요.
명단이 바뀔 때는 **지금 명단 내려받기** → 고치기 → 올리기가 가장 편해요.

**사람을 알아보는 순서**: ① ID로 들어온 기록(브라우저 쿠키) → ② 접속 IP가 명단에 있음 → ③ 없으면 ID 입력 화면.
비밀번호는 없어요. 명단 밖 PC에서 ID로 들어온 기록은 **관리 › ID로 들어온 접속** 에서 볼 수 있어요.

> 같은 PC에서 `localhost`로 열면 IP가 `127.0.0.1`로 보여서 IP로는 알아보지 못해요. 자기 PC의 IP로 알아보는지 시험하려면
> 그 PC에서 `http://<자기 IP>:8070` 으로 열어요.

## 문제 해결

[`docs/배포-절차서.md` 8장](docs/배포-절차서.md#8-문제-해결)을 보세요. 원인을 모르겠으면 `C:\ProgramData\BuseoAlimi\logs\alimi.log` 끝부분과 화면 캡처를 함께 알려 주세요.
