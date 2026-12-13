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

# DMG: arka planda "sürükle" oku ve "Açılmazsa" kartı (mac/src/dmg-arka-plan.tiff, simgeler.command üretir).
# Yerleşim Finder'a AppleScript ile yazdırılır; olmazsa (ör. Finder erişimi yok) düz DMG yine üretilir.
source_dir="$staging/kaynak"
mkdir -p "$source_dir/.background"
/usr/bin/ditto --norsrc --noextattr "$app" "$source_dir/AI’a Sor.app"
ln -s /Applications "$source_dir/Applications"
cp "$root/mac/src/dmg-arka-plan.tiff" "$source_dir/.background/arka-plan.tiff"
cp "$root/mac/src/AppIcon.icns" "$source_dir/.VolumeIcon.icns"
/usr/bin/hdiutil create -quiet -volname "AI’a Sor" -srcfolder "$source_dir" -fs HFS+ -format UDRW -ov "$staging/rw.dmg"
attached="$(/usr/bin/hdiutil attach -readwrite -noverify -noautoopen "$staging/rw.dmg")"
device="$(print -r -- "$attached" | awk '/Apple_HFS/ {print $1}')"
mount="$(print -r -- "$attached" | awk -F '\t' '/Apple_HFS/ {print $NF}')"
setfile=/Library/Developer/CommandLineTools/usr/bin/SetFile
[[ -x "$setfile" ]] && "$setfile" -a C "$mount" || true
if [[ "${AIA_SOR_DMG_YERLESIM:-1}" != 1 ]]; then
    echo "DMG yerleşimi atlandı (AIA_SOR_DMG_YERLESIM=0)." >&2
elif ! /usr/bin/osascript - "${mount:t}" <<'APPLESCRIPT' >/dev/null
on run argv
    tell application "Finder"
        tell disk (item 1 of argv)
            open
            set current view of container window to icon view
            set toolbar visible of container window to false
            set statusbar visible of container window to false
            set the bounds of container window to {200, 120, 860, 548}
            set options to the icon view options of container window
            set arrangement of options to not arranged
            set icon size of options to 112
            set text size of options to 13
            set background picture of options to file ".background:arka-plan.tiff"
            set position of item "AI’a Sor.app" of container window to {170, 170}
            set position of item "Applications" of container window to {490, 170}
            close
            open
            update without registering applications
            delay 1
            close
        end tell
    end tell
end run
APPLESCRIPT
then
    echo "Uyarı: DMG yerleşimi yazılamadı (Finder); düz DMG üretiliyor." >&2
fi
sync
/usr/bin/hdiutil detach -quiet "$device" || /usr/bin/hdiutil detach -quiet -force "$device"
/usr/bin/hdiutil convert -quiet "$staging/rw.dmg" -format UDZO -imagekey zlib-level=9 -ov -o "$out/$dmg"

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

**DMG** — \`$dmg\` dosyasını indir, AI’a Sor'u Uygulamalar'a sürükle. İlk açılışta "doğrulanamadı"
uyarısı çıkarsa: uyarıyı kapat › Sistem Ayarları › Gizlilik ve Güvenlik › en altta **Yine de Aç**
(macOS 14'te: uygulamaya sağ tık › Aç). Tek satırlık kurulumda bu uyarı çıkmaz.

## Doğrulama

Bu dosyalar GitHub Actions'ta \`$surum\` etiketindeki koddan derlendi. SHA-256:

\`\`\`
$(cat "$out/SHA256SUMS.txt")
\`\`\`

Derleme kaynağı kanıtı: \`gh attestation verify $zip --repo $depo\`
EOF
ls -l "$out"
