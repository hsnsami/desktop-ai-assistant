#!/bin/zsh
# AI’a Sor — simgeleri shared/simge/buyutec.svg'den yeniden üretir (logo değişince çalıştır).
set -eu
mac_dir="${0:A:h:h}"
root="${mac_dir:h}"
work="$(mktemp -d "${TMPDIR:-/tmp}/aia-sor-simge.XXXXXXXX")"
trap 'rm -rf -- "$work"' EXIT
toolchain="/Library/Developer/CommandLineTools/usr/bin/swiftc"
sdk="/Library/Developer/CommandLineTools/SDKs/MacOSX.sdk"
if [[ -x "$toolchain" && -d "$sdk" ]]; then
    "$toolchain" -sdk "$sdk" -module-cache-path "$work/cache" -O "$mac_dir/scripts/simgeler.swift" -o "$work/simgeler"
else
    /usr/bin/swiftc -module-cache-path "$work/cache" -O "$mac_dir/scripts/simgeler.swift" -o "$work/simgeler"
fi
"$work/simgeler" "$root/shared/simge/buyutec.svg" "$mac_dir/src" "$root/shared/simge"
