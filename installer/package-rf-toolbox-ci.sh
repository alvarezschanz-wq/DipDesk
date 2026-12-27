#!/usr/bin/env bash
# Finish the installer from the Windows job's portable and source archives.
# Do not recompile the executable: the installer must contain the same exe.
set -euo pipefail
export LC_ALL=C
cd "$(dirname "$0")/.."

git diff --quiet HEAD || { echo "Tracked sources must match HEAD." >&2; exit 1; }
shopt -s nullglob
portable=(dist/DipDesk-RF-Toolbox-*-Windows.zip)
[[ ${#portable[@]} -eq 1 ]] || { echo "Expected exactly one Windows archive." >&2; exit 1; }
stem=$(basename "${portable[0]}" -Windows.zip)
version=${stem#DipDesk-RF-Toolbox-}
[[ "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+(-[a-zA-Z0-9.]+)?$ ]] || {
    echo "Invalid RF Toolbox package version: $version" >&2; exit 1;
}
source_zip="dist/$stem-Source.zip"
setup="dist/$stem-Setup.exe"
manifest=dist/SHA256SUMS.txt

# The Windows script writes precisely these two hashes, in this order.
# Normalize CRLF only; reject stale, additional, or mismatched inputs.
(
    cd dist
    sha256sum -- "$stem-Windows.zip" "$stem-Source.zip"
) | cmp - <(tr -d '\r' < "$manifest") || {
    echo "Windows input checksum manifest does not match the expected archives." >&2; exit 1;
}
unzip -tq "${portable[0]}"
unzip -tq "$source_zip"
# git archive writes the commit SHA into the ZIP comment. Match this checkout.
[[ "$(unzip -z "$source_zip" | tail -n 1 | tr -d '\r')" == "$(git rev-parse HEAD)" ]] || {
    echo "Source ZIP was not built from the current Git commit." >&2; exit 1;
}

# Use the exact executable from the verified portable archive. Never rebuild.
exe=dist/DipDesk-RF-Toolbox.exe
[[ "$(unzip -Z1 "${portable[0]}" | grep -Fxc 'DipDesk-RF-Toolbox.exe')" == 1 ]] || {
    echo "Expected exactly one DipDesk executable inside the portable archive." >&2; exit 1;
}
unzip -p "${portable[0]}" DipDesk-RF-Toolbox.exe > "$exe"
require_amd64_pe() {
    local desc
    desc=$(file -b "$1")
    echo "$1: $desc"
    [[ "$desc" == *PE32+* && "$desc" == *x86-64* ]] || {
        echo "Expected native Windows AMD64 executable: $1" >&2; exit 1;
    }
}
require_amd64_pe "$exe"

# Debian NSIS includes the x64 engine, stubs and plugins required by the
# unchanged installer/rf-toolbox.nsi. No x86 fallback or skipped installer.
nsis=${MAKENSIS:-makensis}
"$nsis" -VERSION
rm -f -- "$setup"
"$nsis" "-DVERSION=$version" installer/rf-toolbox.nsi
require_amd64_pe "$setup"

# Replace the intermediate manifest only after all three outputs exist.
(
    cd dist
    sha256sum -- "$stem-Windows.zip" "$stem-Source.zip" "$stem-Setup.exe" > SHA256SUMS.txt.new
    mv -- SHA256SUMS.txt.new SHA256SUMS.txt
    sha256sum -c --strict SHA256SUMS.txt
)
