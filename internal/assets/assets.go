// Package assets embeds the pinned iPXE and wimboot binaries that
// scripts/fetch-assets.sh puts into files/.
package assets

import (
	"embed"
	"io/fs"
	"path"
	"strings"
)

//go:embed all:files
var raw embed.FS

// FS holds the boot binaries at their served paths (ipxe.efi, arm64/ipxe.efi, ...).
var FS fs.FS

func init() {
	sub, err := fs.Sub(raw, "files")
	if err != nil {
		panic(err)
	}
	FS = sub
}

// Required lists every file easypxe serves from the embedded assets.
var Required = []string{
	"undionly.kpxe",
	"ipxe.efi",
	"snponly.efi",
	"arm64/ipxe.efi",
	"arm64/snponly.efi",
	"wimboot",
	// Secure Boot: signed shim and signed iPXE
	"sb/ipxe-shim.efi",
	"sb/ipxe.efi",
	"sb/snponly-shim.efi",
	"sb/snponly.efi",
	"arm64/sb/ipxe-shim.efi",
	"arm64/sb/ipxe.efi",
	"arm64/sb/snponly-shim.efi",
	"arm64/sb/snponly.efi",
}

// Missing returns the required files that were not embedded at build time.
func Missing() []string {
	out := []string{}
	for _, f := range Required {
		if _, err := fs.Stat(FS, f); err != nil {
			out = append(out, f)
		}
	}
	return out
}

// Versions returns "ipxe v2.0.0, wimboot v2.9.0" or "" when unknown.
func Versions() string {
	b, err := fs.ReadFile(FS, "VERSIONS")
	if err != nil {
		return ""
	}
	return strings.Join(strings.Fields(strings.ReplaceAll(strings.TrimSpace(string(b)), "\n", ", ")), " ")
}

// Optional reports whether a missing file p is normal: iPXE asks for
// autoexec.ipxe on every boot, and the shim for files it can do without
// (revocation lists, an extra certificate). Not worth a log line.
func Optional(p string) bool {
	b := path.Base(p)
	return b == "autoexec.ipxe" || strings.HasPrefix(b, "revocations_") || strings.HasPrefix(b, "shim_certificate")
}
