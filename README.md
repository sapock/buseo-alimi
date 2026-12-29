# 부서 알리미

부서 공지와 조사·작성 요청(Todo)을 한곳에 모아 마감일을 놓치지 않게 돕는 사내 웹 서비스예요.
공유PC 한 대에 실행 파일 하나(`alimi.exe`)를 Windows 서비스로 띄우면, 부서원은 브라우저로 `http://<공유PC IP>:8070`에 접속해요.

- 설계: [`docs/설계안.md`](docs/설계안.md)
- 구현 계획·진행 상황: [`docs/구현계획.md`](docs/구현계획.md)

> **지금 상태: 1단계(부서원 명단·로그인)** — 명단 엑셀 올리기, IP·ID로 사람 알아보기, 관리자 지정까지 됐어요. 글 기능은 2단계에서.
> [처음 설정](#처음-설정-부서원-명단) → [0단계 확인](#공유pc에서-0단계-확인하기) 순서로 해 주세요.

## 구조

```
cmd/alimi/          실행 파일 (run · install · uninstall · start · stop · restart · status · backup · version)
internal/
  app/              설정·DB·HTTP 서버를 묶어 띄우고 멈춤
  auth/             사람 알아보기(쿠키 → IP), 로그인 쿠키, 관리자 판단
  members/          부서원 명단 저장·값 검사, 엑셀 읽기·비교·반영·내보내기
  audit/            변경 기록(audit_log)
  config/           alimi.toml 읽기 (없으면 설명이 달린 기본 파일 생성)
  db/               SQLite(WAL) 열기, 마이그레이션(migrations/*.sql), VACUUM INTO 백업
  events/           SSE 허브 (/api/events — 서버 → 브라우저 알림)
  httpapi/          라우터·API·보안 헤더·내장 화면(SPA) 제공
  winsvc/           Windows 서비스 등록, 방화벽 규칙, 절전 막기
  webui/            빌드된 웹 화면을 실행 파일에 넣는 곳 (dist/app은 빌드 결과, git에 없음)
  logging/ netinfo/ buildinfo/
web/                React + Vite + TypeScript + Tailwind (화면)
scripts/build.sh    웹 빌드 → Windows·Linux 실행 파일
docs/               설계안·구현 계획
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

1. `alimi.exe`를 고정 폴더에 둬요. 예: `C:\BuseoAlimi\alimi.exe`
   (방화벽 허용은 실행 파일 경로 기준이라, 업데이트할 때도 같은 자리에 같은 이름으로 바꿔 넣어요.)
2. 시작 메뉴에서 **명령 프롬프트를 오른쪽 클릭 → 관리자 권한으로 실행**한 뒤:

   ```bat
   cd C:\BuseoAlimi
   alimi.exe install
   ```

   서비스 등록 → 방화벽 허용(TCP 8070) → 서비스 시작까지 한 번에 하고, 접속 주소를 보여 줘요.
3. 데이터는 `C:\ProgramData\BuseoAlimi\`에 생겨요: `alimi.toml`(설정), `alimi.db`, `logs\alimi.log`, `backups\`.

| 명령 (관리자 권한) | 내용 |
|---|---|
| `alimi.exe status` | 서비스 상태와 접속 주소 |
| `alimi.exe restart` | 설정(`alimi.toml`)을 고친 뒤 다시 시작 |
| `alimi.exe stop` / `start` | 멈춤 / 시작 |
| `alimi.exe backup` | DB 사본을 `backups\`에 만들기 |
| `alimi.exe uninstall` | 서비스·방화벽 규칙 제거 (데이터 폴더는 남김) |

**업데이트**: `alimi.exe stop` → 파일 교체 → `alimi.exe start`. DB 구조가 바뀌는 버전이면 시작할 때 `backups\alimi-before-v*.db` 사본을 먼저 만들어요.

**시험 순서**: 새 버전을 올린 뒤 무엇을 어떻게 확인하는지는 [`docs/공유PC-시험.md`](docs/공유PC-시험.md)에 있어요.

**공유PC 운영 시 주의**
- 전원 옵션에서 **절전 안 함**으로 두세요. 서비스도 실행 중에는 유휴 절전을 막지만, 전원 설정이 가장 확실해요.
- 서비스 계정(LocalSystem)은 **네트워크 드라이브에 쓸 수 없어요.** 백업 폴더는 로컬에 두는 것을 권장해요.
- 보안 프로그램이 서명 없는 실행 파일·서비스 등록을 막으면 IT에 예외를 요청해야 해요.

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

## 공유PC에서 0단계 확인하기

### A. 포트 확인 (설치 전)
```bat
netstat -ano | findstr :8070
```
아무것도 안 나오면 비어 있어요. 사용 중이면 `C:\ProgramData\BuseoAlimi\alimi.toml`의 `port`를 바꾸세요.

### B. 먼저 콘솔로 실행해 보기 (서비스 등록 없이)
```bat
alimi.exe run --dev
```
- 창에 찍히는 `접속 주소(다른 PC)`를 확인해요. 처음 실행하면 Windows 방화벽이 허용할지 물어요 → **허용**.
- 공유PC 브라우저: `http://localhost:8070` → 관리 › 설치 확인 화면, 상태 **정상**
- **다른 PC 브라우저**: `http://<공유PC IP>:8070` → 명단에 있으면 자기 이름이, 없으면 ID 입력 화면(이 PC의 IP 표시)이 떠요. `http://<공유PC IP>:8070/api/whoami` 의 IP가 **그 PC의 실제 IP**와 같아야 해요(부서원 식별이 IP 기준이에요).
- Ctrl+C로 멈춰요.

### C. 실시간 알림 (B 상태에서)
- 다른 PC 두 대(또는 한 PC의 두 창)에서 **관리 › 실시간 시험** 화면을 열어요.
- 한쪽에서 메시지를 보내면 다른 쪽에 새로 고침 없이 바로 떠야 해요.

### D. 메일 붙여넣기
- **관리 › 붙여넣기 시험** 화면에서 표·이미지가 들어간 사내 메일 본문을 복사해 붙여요.
- '판정'을 확인하고 **요약 복사**(또는 보고서 내려받기) 결과를 공유해 주세요. 이 결과로 2단계 편집기에서 이미지를 어떻게 다룰지 정해요.
- 붙여넣은 내용은 브라우저 안에만 있고 서버로 보내지 않아요.

### E. 서비스로 설치
- 관리자 권한 명령 프롬프트에서 `alimi.exe install`
- 다른 PC에서 `http://<공유PC IP>:8070/api/health` → `"status":"ok"`
- **공유PC를 재부팅**한 뒤(로그인하지 않아도) 다시 열리는지 확인해요.

## 문제 해결

| 증상 | 확인할 것 |
|---|---|
| `8070 포트를 이미 다른 프로그램이 쓰고 있어요` | `netstat -ano \| findstr :8070` → `tasklist /FI "PID eq <번호>"`로 프로그램 확인, 또는 `port` 변경 |
| 공유PC에서는 열리는데 다른 PC에서 안 열림 | 방화벽: `netsh advfirewall firewall show rule name=BuseoAlimi`. 규칙이 없으면 `alimi.exe restart`(서비스가 시작할 때 규칙을 다시 만들어요) |
| '내 접속 IP'가 모든 PC에서 같음 | 중간에 프록시·NAT가 있어요 — IP 식별을 쓸 수 없으니 알려 주세요 |
| 서비스가 시작되지 않음 | `C:\ProgramData\BuseoAlimi\logs\alimi.log` 마지막 줄 |
| `관리자 권한이 필요해요` | 명령 프롬프트를 '관리자 권한으로 실행'해서 다시 |
| 관리자를 모두 해제해 관리 화면에 못 들어감 | 공유PC에서 `localhost`로 열면 다시 '첫 설정'이 돼요. 또는 `alimi.toml`의 `admins`에 ID를 넣고 `alimi.exe restart` |
| 내 PC인데 ID를 물어봄 | 관리 › 부서원에서 그 사람의 IP가 지금 PC의 IP(관리 › 설치 확인의 '내 접속 IP')와 같은지 확인 |
