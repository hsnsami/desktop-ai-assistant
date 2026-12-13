#!/bin/sh
# AI’a Sor Windows derlemesi (Mac'te, Linux'ta ya da Windows'ta Git Bash ile çalışır; dış bağımlılık yok).
# Çıktı: windows/dist/ (AIaSor.exe, aiasor-core.exe, yanit-kurali-mac.txt, AIaSor.ico)
# Kullanım: sh windows/build.sh [sürüm]
set -eu
cd "$(dirname "$0")"
GO="${GO:-$HOME/.local/bin/go}"
[ -x "$GO" ] || GO=go
VERSION="${1:-${AIA_SOR_VERSION:-0.1.0}}"
VERSION="${VERSION#v}"
export CGO_ENABLED=0 GOFLAGS=-trimpath GOPROXY="${GOPROXY:-off}"
rm -rf dist
mkdir -p dist
# Simge, manifest (ortak denetimler v6, ekran başına DPI) ve sürüm bilgisi exe'nin içine gömülür.
"$GO" run ./tools/rsrc -ico ../shared/simge/aiasor.ico -manifest AIaSor.manifest -version "$VERSION" -o rsrc_windows_amd64.syso
GOOS=windows GOARCH=amd64 "$GO" build -ldflags="-s -w -H windowsgui -X main.version=$VERSION" -o dist/AIaSor.exe .
(cd ../core && GOOS=windows GOARCH=amd64 "$GO" build -ldflags="-s -w" -o ../windows/dist/aiasor-core.exe ./cmd/aiasor-core)
cp ../shared/yanit-kurali-mac.txt dist/yanit-kurali-mac.txt
cp ../shared/simge/aiasor.ico dist/AIaSor.ico
ls -l dist | awk 'NR>1 {printf "%s %.2f MB\n", $NF, $5/1048576}'
