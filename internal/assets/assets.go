// Package assets embeds the pinned iPXE and wimboot binaries that
// scripts/fetch-assets.sh puts into files/.
package assets

import (
	"embed"
	"io/fs"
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
