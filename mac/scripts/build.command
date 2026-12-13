#!/bin/zsh
# AI'a Sor — Mac uygulamasını derler: mac/src + shared → mac/dist/AI’a Sor.app
set -eu
mac_dir="${0:A:h:h}"
root="${mac_dir:h}"
cd -- "$mac_dir"
app="dist/AI’a Sor.app"
contents="$app/Contents"
mkdir -p "$contents/MacOS" "$contents/Resources"
module_cache="$(mktemp -d "${TMPDIR:-/tmp}/aia-sor-swift.XXXXXXXX")"
trap 'rm -rf -- "$module_cache"' EXIT
cp src/Info.plist "$contents/Info.plist"
rm -f "$contents/Resources/ask.py" "$contents/Resources/helper.py"
# Sağlayıcı köprüsü: Go çekirdeği (evrensel ikili). Kaynak değiştiyse ya da ikili yoksa yeniden derlenir.
core_bin="$root/core/dist/aiasor-core"
if [[ ! -x "$core_bin" || -n "$(find "$root/core" -name '*.go' -newer "$core_bin" -print -quit)" ]]; then
    sh "$root/core/build.sh" >/dev/null
fi
cp "$core_bin" "$contents/MacOS/aiasor-core"
cp "$root/shared/yanit-kurali.txt" "$contents/Resources/"
cp src/AppIcon.icns src/MenuIconTemplate.png src/MenuIconTemplate@2x.png "$contents/Resources/"
cp "$root/shared/yanit-kurali-mac.txt" "$contents/Resources/"
toolchain="/Library/Developer/CommandLineTools/usr/bin/swiftc"
sdk="/Library/Developer/CommandLineTools/SDKs/MacOSX.sdk"
sources=(src/Panel.swift src/Answer.swift src/Math.swift src/Settings.swift)
compile() {  # compile çıktı [hedef]
    local target=()
    [[ -n "${2:-}" ]] && target=(-target "$2")
    if [[ -x "$toolchain" && -d "$sdk" ]]; then
        "$toolchain" -sdk "$sdk" -module-cache-path "$module_cache" -parse-as-library -O "${target[@]}" "${sources[@]}" -o "$1"
    else
        /usr/bin/swiftc -module-cache-path "$module_cache" -parse-as-library -O "${target[@]}" "${sources[@]}" -o "$1"
    fi
}
if [[ "${AIA_SOR_UNIVERSAL:-}" == 1 ]]; then
    # Sürüm derlemesi: Apple Silicon + Intel tek dosyada.
    minimum="$(/usr/libexec/PlistBuddy -c 'Print :LSMinimumSystemVersion' src/Info.plist)"
    compile "$module_cache/AIaSor-arm64" "arm64-apple-macos$minimum"
    compile "$module_cache/AIaSor-x86_64" "x86_64-apple-macos$minimum"
    lipo=/Library/Developer/CommandLineTools/usr/bin/lipo
    [[ -x "$lipo" ]] || lipo=/usr/bin/lipo
    "$lipo" -create "$module_cache/AIaSor-arm64" "$module_cache/AIaSor-x86_64" -output "$contents/MacOS/AIaSor"
else
    compile "$contents/MacOS/AIaSor"
fi
/usr/bin/codesign --force --sign - -i local.aia-sor.core "$contents/MacOS/aiasor-core"
# Sabit tanım: izinler (Ekran Kaydı) yeniden derlemede kaybolmasın diye imza yalnızca paket kimliğine bağlanır.
/usr/bin/codesign --force --sign - -r='designated => identifier "local.aia-sor.panel"' "$app"
echo "Derlendi: $mac_dir/$app"
