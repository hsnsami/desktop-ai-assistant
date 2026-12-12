#!/bin/bash
# AI’a Sor — tek satırlık kurulum.
#
# Ne yapar (hepsi bu kadar):
#   1. Bu sürümün ZIP dosyasını GitHub'dan yalnızca HTTPS ile indirir.
#   2. Dosyanın SHA-256 özetini bu betiğe yazılı değerle karşılaştırır; tutmazsa hiçbir şey kurmaz.
#   3. Uygulamayı Uygulamalar klasörüne (yazılamıyorsa ~/Applications) koyar ve açar.
# Yönetici parolası (sudo) istemez, hiçbir yere veri göndermez, başka bir şey indirmez.
#
# Bu dosya depodaki şablondur. Sürüm sayfasındaki kur.sh, GitHub Actions'ta sürüm numarası,
# depo adı ve ZIP'in SHA-256 özeti doldurularak üretilir (mac/scripts/paketle.command).
set -euo pipefail

SURUM="__SURUM__"
DEPO="__DEPO__"
SHA256="__SHA256__"

hata() {
    printf '\n✗ %s\n' "$1" >&2
    exit 1
}

case "$SURUM$DEPO$SHA256" in
    *__*) hata "Bu betik depodaki şablon. Kurulum için README'deki tek satırı kullan." ;;
esac
[[ "$(uname -s)" == "Darwin" ]] || hata "AI’a Sor yalnızca Mac'te çalışır."
[[ "$(id -u)" -ne 0 ]] || hata "sudo ile çalıştırma; gerek yok."
macos="$(sw_vers -productVersion)"
[[ "${macos%%.*}" -ge 15 ]] || hata "macOS 15 ya da daha yenisi gerekir (bu Mac: $macos)."

dosya="AIaSor-${SURUM}.zip"
adres="https://github.com/${DEPO}/releases/download/${SURUM}/${dosya}"
gecici="$(mktemp -d "${TMPDIR:-/tmp}/aia-sor-kur.XXXXXXXX")"  # yalnızca sana açık (0700)
trap 'rm -rf -- "$gecici"' EXIT

echo "→ İndiriliyor: AI’a Sor ${SURUM}"
curl --fail --location --silent --show-error --proto '=https' --proto-redir '=https' --tlsv1.2 \
    --output "$gecici/$dosya" "$adres" || hata "İndirilemedi. İnternet bağlantını kontrol edip tekrar dene."

echo "→ Doğrulanıyor (SHA-256)"
bulunan="$(/usr/bin/shasum -a 256 "$gecici/$dosya" | awk '{print $1}')"
[[ "$bulunan" == "$SHA256" ]] || hata "Dosya doğrulanamadı, kurulum durduruldu. Beklenen: $SHA256 — bulunan: $bulunan"

/usr/bin/ditto -x -k "$gecici/$dosya" "$gecici/acilan"
uygulama="$gecici/acilan/AI’a Sor.app"
[[ -d "$uygulama" ]] || hata "Paketin içinde uygulama bulunamadı."

hedef="/Applications"
if [[ ! -w "$hedef" ]]; then
    hedef="$HOME/Applications"
    mkdir -p "$hedef"
fi
/usr/bin/pkill -x AIaSor 2>/dev/null || true  # güncelleme: açık olan eski sürümü kapat
rm -rf -- "$hedef/AI’a Sor.app"
/usr/bin/ditto "$uygulama" "$hedef/AI’a Sor.app"
echo "✓ Kuruldu: $hedef/AI’a Sor.app"

# Şimdilik yardımcı süreç Python 3 ile çalışıyor (ileride kalkacak).
if [[ ! -x /opt/homebrew/bin/python3 && ! -x /usr/local/bin/python3 ]] && ! /usr/bin/xcode-select -p >/dev/null 2>&1; then
    echo "ℹ︎ AI’a Sor, Apple'ın ücretsiz geliştirici araçlarındaki Python'u kullanıyor."
    echo "  Açılacak pencerede “Yükle”ye bas; bitince AI’a Sor'u yeniden aç."
    /usr/bin/xcode-select --install 2>/dev/null || true
fi

open "$hedef/AI’a Sor.app"
echo "✓ Menü çubuğunda “AI’a Sor” yazısını görürsün. Kısayollar: ⌃⌥A (sor), ⌃⌥S (ekrandan alan)."
