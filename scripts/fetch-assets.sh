#!/bin/sh
# Downloads the pinned iPXE and wimboot binaries that easypxe embeds, verifies
# their checksums and copies them to internal/assets/files. Run before
# "go build" (the Dockerfile does this too).
set -eu

IPXE_VERSION=v2.0.0
IPXE_SHA256=01a526d4cc791fc30362259c609d6c506cc64a7bdff51b9a5eb788354e17eee1
WIMBOOT_VERSION=v2.9.0
WIMBOOT_SHA256=5f067ccdc4d084d5bf77b6c853bd0f8402dfc2b4cd1b103d358993ae97fae8e3

root=$(cd "$(dirname "$0")/.." && pwd)
out="$root/internal/assets/files"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

sha() { if command -v sha256sum >/dev/null; then sha256sum "$1" | cut -d' ' -f1; else shasum -a 256 "$1" | cut -d' ' -f1; fi; }
get() { # url file sha
	curl -fsSL -o "$tmp/$2" "$1"
	got=$(sha "$tmp/$2")
	[ "$got" = "$3" ] || { echo "checksum mismatch for $2: $got" >&2; exit 1; }
}

get "https://github.com/ipxe/ipxe/releases/download/$IPXE_VERSION/ipxeboot.tar.gz" ipxeboot.tar.gz "$IPXE_SHA256"
get "https://github.com/ipxe/wimboot/releases/download/$WIMBOOT_VERSION/wimboot" wimboot "$WIMBOOT_SHA256"
tar xzf "$tmp/ipxeboot.tar.gz" -C "$tmp"

mkdir -p "$out/arm64/sb" "$out/sb"
cp "$tmp/ipxeboot/undionly.kpxe"        "$out/undionly.kpxe"
cp "$tmp/ipxeboot/x86_64/ipxe.efi"      "$out/ipxe.efi"
cp "$tmp/ipxeboot/x86_64/snponly.efi"   "$out/snponly.efi"
cp "$tmp/ipxeboot/arm64/ipxe.efi"       "$out/arm64/ipxe.efi"
cp "$tmp/ipxeboot/arm64/snponly.efi"    "$out/arm64/snponly.efi"
# Secure Boot: Microsoft-signed shim (it loads the signed iPXE of the same
# name, ipxe-shim.efi -> ipxe.efi) and the signed iPXE builds.
for a in x86_64:sb arm64:arm64/sb; do
	src="$tmp/ipxeboot/${a%%:*}-sb"; dst="$out/${a#*:}"
	cp -L "$src/ipxe-shim.efi"    "$dst/ipxe-shim.efi"
	cp -L "$src/snponly-shim.efi" "$dst/snponly-shim.efi"
	cp "$src/ipxe.efi"            "$dst/ipxe.efi"
	cp "$src/snponly.efi"         "$dst/snponly.efi"
done
cp "$tmp/wimboot"                       "$out/wimboot"
printf 'ipxe %s\nwimboot %s\n' "$IPXE_VERSION" "$WIMBOOT_VERSION" > "$out/VERSIONS"
echo "assets ready in $out"
