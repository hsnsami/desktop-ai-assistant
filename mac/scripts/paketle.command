#!/bin/zsh
# AI’a Sor — sürüm paketleri (GitHub Actions'ta, derlemeden sonra çalışır).
# Girdi: mac/dist/AI’a Sor.app   Çıktı: cikti/ altında ZIP, DMG, kur.sh, SHA256SUMS.txt, NOTLAR.md
# Kullanım: zsh mac/scripts/paketle.command v1.0 kullanici/depo
set -eu
surum="${1:-}"
depo="${2:-}"
[[ "$surum" =~ '^v[0-9]+(\.[0-9]+){0,2}$' ]] || { echo "Sürüm v1.0 biçiminde olmalı." >&2; exit 1; }
[[ "$depo" =~ '^[A-Za-z0-9-]+/[A-Za-z0-9._-]+$' ]] || { echo "Depo kullanici/depo biçiminde olmalı." >&2; exit 1; }

root="${0:A:h:h:h}"
app="$root/mac/dist/AI’a Sor.app"
out="$root/cikti"
[[ -d "$app" ]] || { echo "Önce derle: zsh mac/scripts/build.command" >&2; exit 1; }
rm -rf -- "$out"
mkdir -p "$out"
staging="$(mktemp -d "${TMPDIR:-/tmp}/aia-sor-paket.XXXXXXXX")"
trap 'rm -rf -- "$staging"' EXIT

zip="AIaSor-$surum.zip"
dmg="AIaSor-$surum.dmg"
/usr/bin/ditto -c -k --norsrc --noextattr --keepParent "$app" "$out/$zip"

/usr/bin/ditto --norsrc --noextattr "$app" "$staging/AI’a Sor.app"
ln -s /Applications "$staging/Applications"
/usr/bin/hdiutil create -quiet -volname "AI’a Sor" -srcfolder "$staging" -format UDZO -ov "$out/$dmg"

sha="$(/usr/bin/shasum -a 256 "$out/$zip" | awk '{print $1}')"
sed -e "s|__SURUM__|$surum|g" -e "s|__DEPO__|$depo|g" -e "s|__SHA256__|$sha|g" "$root/mac/scripts/kur.sh" > "$out/kur.sh"
chmod 755 "$out/kur.sh"
(cd "$out" && /usr/bin/shasum -a 256 "$zip" "$dmg" kur.sh > SHA256SUMS.txt)

cat > "$out/NOTLAR.md" <<EOF
## Kurulum

**Tek satır** — Terminal'e yapıştır, Enter'a bas:

\`\`\`bash
/bin/bash -c "\$(curl -fsSL https://github.com/$depo/releases/download/$surum/kur.sh)"
\`\`\`

**DMG** — \`$dmg\` dosyasını indir, AI’a Sor'u Uygulamalar'a sürükle. İlk açılışta:
Sistem Ayarları › Gizlilik ve Güvenlik › **Yine de Aç**.

## Doğrulama

Bu dosyalar GitHub Actions'ta \`$surum\` etiketindeki koddan derlendi. SHA-256:

\`\`\`
$(cat "$out/SHA256SUMS.txt")
\`\`\`

Derleme kaynağı kanıtı: \`gh attestation verify $zip --repo $depo\`
EOF
ls -l "$out"
