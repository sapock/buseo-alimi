# 부서 알리미

부서 공지와 조사·작성 요청(Todo)을 한곳에 모아 마감일을 놓치지 않게 돕는 사내 웹 서비스예요.
공유PC 한 대에 실행 파일 하나(`alimi.exe`)를 Windows 서비스로 띄우면, 부서원은 브라우저로 `http://<공유PC IP>:8070`에 접속해요.

- 설계: [`docs/설계안.md`](docs/설계안.md)
- 구현 계획·진행 상황: [`docs/구현계획.md`](docs/구현계획.md)

> **지금 상태: 0단계(골격·배포 경로)** — 서버·DB·서비스 등록·웹 화면 내장까지 됐고, 글 기능은 아직 없어요.
> 공유PC에 설치해 [0단계 확인](#공유pc에서-0단계-확인하기)을 해 주세요.

## 구조

```
cmd/alimi/          실행 파일 (run · install · uninstall · start · stop · restart · status · backup · version)
internal/
  app/              설정·DB·HTTP 서버를 묶어 띄우고 멈춤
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
| `go run ./cmd/alimi run --dev` | 서버 실행 (8070, 데이터는 `./data`, 개발용 API 켬) |
| `cd web && pnpm dev` | 화면 개발 서버(5173) — `/api`는 8070으로 넘김 |
| `go test ./...` | Go 테스트 |
| `cd web && pnpm test` | 화면 단위 테스트 |
| `cd web && pnpm typecheck` | 타입 검사 |
| `cd web && pnpm format` | 화면 코드 형식 맞추기 (Go는 `gofmt -w .`) |
| `scripts/build.sh` | `dist/alimi.exe`, `dist/alimi-linux-amd64`, `dist/SHA256SUMS.txt` |

SQLite 드라이버가 CGO 없는 `modernc.org/sqlite`라서 Linux·macOS에서도 Windows용 `alimi.exe`를 바로 만들 수 있어요.

### 실행 파일 받기

- **PR·브랜치마다**: GitHub Actions의 CI 실행 결과 → Artifacts → `alimi-windows` (14일 보관)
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

**공유PC 운영 시 주의**
- 전원 옵션에서 **절전 안 함**으로 두세요. 서비스도 실행 중에는 유휴 절전을 막지만, 전원 설정이 가장 확실해요.
- 서비스 계정(LocalSystem)은 **네트워크 드라이브에 쓸 수 없어요.** 백업 폴더는 로컬에 두는 것을 권장해요.
- 보안 프로그램이 서명 없는 실행 파일·서비스 등록을 막으면 IT에 예외를 요청해야 해요.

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
- 공유PC 브라우저: `http://localhost:8070` → '0단계 — 설치 확인' 화면, 상태 **정상**
- **다른 PC 브라우저**: `http://<공유PC IP>:8070` → 같은 화면이 열리고, **'내 접속 IP'가 그 PC의 실제 IP**와 같아야 해요(부서원 식별이 IP 기준이에요).
- Ctrl+C로 멈춰요.

### C. 실시간 알림 (B 상태에서)
- 다른 PC 두 대(또는 한 PC의 두 창)에서 **실시간 시험** 화면을 열어요.
- 한쪽에서 메시지를 보내면 다른 쪽에 새로 고침 없이 바로 떠야 해요.

### D. 메일 붙여넣기
- **붙여넣기 시험** 화면에서 표·이미지가 들어간 사내 메일 본문을 복사해 붙여요.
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
