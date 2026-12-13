#!/bin/sh
# aiasor-core derlemesi: evrensel macOS ikilisi (arm64 + amd64) ve Windows (amd64).
# Kullanım: sh core/build.sh   (çıktı: core/dist/aiasor-core, core/dist/aiasor-core.exe)
set -eu
cd "$(dirname "$0")"
GO="${GO:-$HOME/.local/bin/go}"
[ -x "$GO" ] || GO=go
LIPO=/Library/Developer/CommandLineTools/usr/bin/lipo
# Dış bağımlılık yok; GOPROXY yalnızca Go sürümünü indirmek için (GitHub Actions) açılabilir.
export CGO_ENABLED=0 GOFLAGS=-trimpath GOPROXY="${GOPROXY:-off}"
FLAGS="-s -w"
mkdir -p dist
GOOS=darwin GOARCH=arm64 "$GO" build -ldflags="$FLAGS" -o dist/aiasor-core-arm64 ./cmd/aiasor-core
if [ -x "$LIPO" ] && GOOS=darwin GOARCH=amd64 "$GO" build -ldflags="$FLAGS" -o dist/aiasor-core-amd64 ./cmd/aiasor-core; then
	"$LIPO" -create -output dist/aiasor-core dist/aiasor-core-arm64 dist/aiasor-core-amd64
	rm -f dist/aiasor-core-arm64 dist/aiasor-core-amd64
else
	echo "lipo yok: yalnızca arm64" >&2
	mv dist/aiasor-core-arm64 dist/aiasor-core
fi
GOOS=windows GOARCH=amd64 "$GO" build -ldflags="$FLAGS" -o dist/aiasor-core.exe ./cmd/aiasor-core
ls -l dist | awk 'NR>1 {printf "%s %.2f MB\n", $NF, $5/1048576}'
