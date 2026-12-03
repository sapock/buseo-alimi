#!/usr/bin/env bash
# 웹 화면을 빌드해 실행 파일에 넣고, Windows·Linux용 alimi를 만든다.
#
#   scripts/build.sh                    # dist/alimi.exe, dist/alimi-linux-amd64, dist/SHA256SUMS.txt
#   VERSION=v0.1.0 scripts/build.sh     # 버전 지정 (기본: git describe)
#   SKIP_WEB=1 scripts/build.sh         # 웹 빌드 건너뛰기(이미 빌드했을 때)
#   TARGETS="windows/amd64" scripts/build.sh
set -euo pipefail
cd "$(dirname "$0")/.."

VERSION="${VERSION:-$(git describe --tags --always --dirty 2>/dev/null || echo dev)}"
COMMIT="$(git rev-parse --short HEAD 2>/dev/null || echo "")"
TARGETS="${TARGETS:-windows/amd64 linux/amd64}"
PKG="github.com/sapock/buseo-alimi/internal/buildinfo"

if [ "${SKIP_WEB:-0}" != "1" ]; then
  echo "▶ 웹 화면 빌드"
  (cd web && pnpm install --frozen-lockfile && pnpm build)
fi
if [ ! -f internal/webui/dist/app/index.html ]; then
  echo "⚠ 웹 화면이 없어요(internal/webui/dist/app). 화면 없는 실행 파일이 만들어져요." >&2
fi

mkdir -p dist
rm -f dist/SHA256SUMS.txt
outputs=()
for t in $TARGETS; do
  os="${t%/*}"; arch="${t#*/}"
  if [ "$os" = "windows" ] && [ "$arch" = "amd64" ]; then
    out="dist/alimi.exe"
  elif [ "$os" = "windows" ]; then
    out="dist/alimi-$arch.exe"
  else
    out="dist/alimi-$os-$arch"
  fi
  echo "▶ $t → $out ($VERSION)"
  GOOS="$os" GOARCH="$arch" CGO_ENABLED=0 go build -trimpath \
    -ldflags "-s -w -X $PKG.Version=$VERSION -X $PKG.Commit=$COMMIT" \
    -o "$out" ./cmd/alimi
  outputs+=("$out")
done

(cd dist && sha256sum "${outputs[@]#dist/}" > SHA256SUMS.txt)
echo "✔ 완료"
cat dist/SHA256SUMS.txt
