package images

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Secure Boot: Linux installers boot through the distribution's own
// Microsoft-signed shim (iPXE's "shim" command), which then checks the
// distribution's signed kernel. Each Linux image keeps that shim.

// shimPaths are where the x86_64 shim sits in an extracted image.
var shimPaths = []string{"efi/boot/bootx64.efi", "bootnetx64.efi"}

// findShim returns the real spelling of the image's shim, "" if none.
func findShim(dir string) string {
	for _, want := range shimPaths {
		cur, rel := dir, []string{}
		ok := true
		for _, part := range strings.Split(want, "/") {
			ents, err := os.ReadDir(cur)
			if err != nil {
				ok = false
				break
			}
			found := ""
			for _, e := range ents {
				if strings.EqualFold(e.Name(), part) {
					found = e.Name()
					break
				}
			}
			if found == "" {
				ok = false
				break
			}
			cur = filepath.Join(cur, found)
			rel = append(rel, found)
		}
		if ok {
			if st, err := os.Stat(cur); err == nil && st.Mode().IsRegular() && st.Size() > 0 {
				return strings.Join(rel, "/")
			}
		}
	}
	return ""
}

// MinShimGen is the lowest shim SBAT generation that current firmware and
// shims still accept: older ones (shim 15.7 and before) are revoked.
const MinShimGen = 4

var sbatShimRe = regexp.MustCompile(`\nshim,(\d+),UEFI shim,`)

// shimGeneration reads the SBAT generation of a shim, 0 if unknown.
func shimGeneration(file string) int {
	st, err := os.Stat(file)
	if err != nil || st.Size() > 16<<20 {
		return 0
	}
	b, err := os.ReadFile(file)
	if err != nil {
		return 0
	}
	if m := sbatShimRe.FindSubmatch(b); m != nil && bytes.Count(b, []byte("UEFI shim,")) > 0 {
		n, _ := strconv.Atoi(string(m[1]))
		return n
	}
	return 0
}

// linuxKind reports whether images of kind boot a Linux kernel (and so
// need a shim under Secure Boot).
func linuxKind(kind string) bool {
	switch kind {
	case KindUbuntu, KindRHEL, KindDebian, KindLive:
		return true
	}
	return false
}

// addShims gives images imported before Secure Boot support their shim:
// found on disk (RHEL family), unpacked from the kept ISO (Ubuntu) or
// downloaded (Debian netboot). Live images need a new import.
func (m *Manager) addShims() {
	for _, img := range m.List() {
		if img.Status != StatusReady || !linuxKind(img.Kind) {
			continue
		}
		dir := filepath.Join(m.dir, img.ID)
		if img.Shim != "" {
			if img.ShimGen == 0 {
				if g := shimGeneration(filepath.Join(dir, img.Shim)); g > 0 {
					m.update(img.ID, func(i *Image) { i.ShimGen = g })
					m.mu.Lock()
					m.save()
					m.mu.Unlock()
				}
			}
			continue
		}
		shim := findShim(dir)
		var err error
		if shim == "" {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
			switch img.Kind {
			case KindUbuntu:
				err = m.shimFromISO(ctx, img.ID, dir)
			case KindDebian:
				if rel := debianRelease(img); rel != "" {
					err = m.fetchDebianFiles(ctx, img.ID, rel, dir, []string{debianShim})
				}
			}
			cancel()
			shim = findShim(dir)
		}
		if err != nil {
			m.hub.Warn("images", "", "", "%s: Secure Boot file not added: %v", img.Name, err)
			continue
		}
		if shim != "" {
			gen := shimGeneration(filepath.Join(dir, shim))
			m.update(img.ID, func(i *Image) { i.Shim, i.ShimGen = shim, gen })
			m.mu.Lock()
			m.save()
			m.mu.Unlock()
			m.hub.Info("images", "", "", "%s: Secure Boot file added (%s)", img.Name, shim)
		}
	}
}

func (m *Manager) shimFromISO(ctx context.Context, id, dir string) error {
	iso := filepath.Join(dir, "image.iso")
	if m.sz == "" {
		return fmt.Errorf("7-Zip is not installed")
	}
	paths, err := list(ctx, m.sz, iso, "")
	if err != nil {
		return err
	}
	for _, p := range paths {
		if strings.EqualFold(strings.TrimPrefix(p, "./"), shimPaths[0]) {
			return extract(ctx, m.sz, iso, "", dir, []string{p}, nil)
		}
	}
	return fmt.Errorf("no %s on the ISO", shimPaths[0])
}

// debianShim is the signed shim of the Debian netboot installer.
const debianShim = "netboot/debian-installer/amd64/bootnetx64.efi"

func debianRelease(img Image) string {
	for name, ver := range debianReleases {
		if img.Version == ver || strings.Contains(img.Source, name) {
			return name
		}
	}
	return ""
}

func sha256Hex(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}
