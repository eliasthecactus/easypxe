package images

import (
	"bufio"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

// detection is what the file list of an ISO tells us.
type detection struct {
	kind    string
	extract []string // nil = everything; only for kinds that extract
	keepISO bool
	note    string
	kernel  string // live: lower-case paths of kernel and initrd
	initrd  string
}

func has(set map[string]bool, p string) bool { return set[strings.ToLower(p)] }

func detect(paths []string) detection {
	set := map[string]bool{}
	repo := false
	for _, p := range paths {
		lp := strings.ToLower(strings.TrimPrefix(p, "./"))
		set[lp] = true
		if strings.HasSuffix(lp, "repodata/repomd.xml") {
			repo = true
		}
	}
	switch {
	case has(set, "sources/boot.wim") && (has(set, "sources/install.wim") || has(set, "sources/install.esd") || has(set, "sources/install.swm")):
		return detection{kind: KindWindows}
	case has(set, "casper/vmlinuz") && has(set, "casper/initrd"):
		return detection{kind: KindUbuntu, keepISO: true, extract: []string{"casper/vmlinuz", "casper/initrd", ".disk/info", "efi/boot/bootx64.efi"}}
	case has(set, "images/pxeboot/vmlinuz") && has(set, "images/pxeboot/initrd.img"):
		d := detection{kind: KindRHEL}
		if !repo {
			d.note = "no package repository on this ISO (netinstall image): use the DVD ISO for installs without internet"
		}
		return d
	case has(set, "live/filesystem.squashfs"):
		if k, i := liveBoot(set); k != "" && i != "" {
			return detection{kind: KindLive, kernel: k, initrd: i,
				extract: []string{k, i, "live/filesystem.squashfs", ".disk/info", "efi/boot/bootx64.efi"}}
		}
	}
	switch {
	case has(set, "install.amd/vmlinuz") || has(set, "install.a64/vmlinux"):
		return detection{kind: KindISO, keepISO: true, note: "Debian ISOs boot as a plain ISO; for automatic installs add Debian netboot instead"}
	}
	return detection{kind: KindISO, keepISO: true}
}

// liveBoot picks kernel and initrd in live/ (live/vmlinuz, live/vmlinuz-6.1.0-amd64, ...).
// The plain names win; else the first in sort order, skipping 32-bit variants.
func liveBoot(set map[string]bool) (kernel, initrd string) {
	var ks, is []string
	for p := range set {
		dir, name := path.Split(p)
		if dir != "live/" || strings.Contains(name, "686") || strings.Contains(name, "486") {
			continue
		}
		switch {
		case strings.HasPrefix(name, "vmlinuz"):
			ks = append(ks, p)
		case strings.HasPrefix(name, "initrd"):
			is = append(is, p)
		}
	}
	pick := func(l []string, plain ...string) string {
		for _, p := range plain {
			if set[p] {
				return p
			}
		}
		sort.Strings(l)
		if len(l) > 0 {
			return l[0]
		}
		return ""
	}
	return pick(ks, "live/vmlinuz"), pick(is, "live/initrd.img", "live/initrd")
}

// readINI reads a .treeinfo-style file into section.key -> value.
func readINI(path string) map[string]string {
	out := map[string]string{}
	f, err := os.Open(path)
	if err != nil {
		return out
	}
	defer f.Close()
	sec := ""
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		l := strings.TrimSpace(sc.Text())
		if strings.HasPrefix(l, "[") && strings.HasSuffix(l, "]") {
			sec = strings.ToLower(strings.Trim(l, "[]"))
			continue
		}
		if k, v, ok := strings.Cut(l, "="); ok {
			out[sec+"."+strings.ToLower(strings.TrimSpace(k))] = strings.TrimSpace(v)
		}
	}
	return out
}

func normArch(s string) string {
	s = strings.ToLower(s)
	switch {
	case strings.Contains(s, "arm64"), strings.Contains(s, "aarch64"):
		return "arm64"
	case strings.Contains(s, "x86_64"), strings.Contains(s, "amd64"), strings.Contains(s, "x64"):
		return "x64"
	}
	return ""
}

// windowsRelease names common builds; unknown builds show the number.
func windowsRelease(build string) string {
	parts := strings.Split(build, ".")
	if len(parts) < 3 {
		return build
	}
	known := map[string]string{
		"19044": "Windows 10 21H2", "19045": "Windows 10 22H2",
		"22000": "Windows 11 21H2", "22621": "Windows 11 22H2", "22631": "Windows 11 23H2",
		"26100": "Windows 11 24H2", "26200": "Windows 11 25H2",
		"17763": "Windows Server 2019", "20348": "Windows Server 2022",
	}
	if n, ok := known[parts[2]]; ok {
		return n
	}
	return "Windows build " + parts[2]
}

// describe fills name, arch, version and editions after extraction.
func describe(img *Image, dir string) error {
	switch img.Kind {
	case KindWindows:
		wim := ""
		for _, n := range []string{"sources/install.wim", "sources/install.esd", "sources/install.swm"} {
			if p, ok := resolveIn(dir, n); ok {
				wim = p
				break
			}
		}
		if wim == "" {
			return fmt.Errorf("install.wim not found")
		}
		eds, err := ReadEditions(wim)
		if err != nil {
			return err
		}
		img.Editions = eds
		img.Arch = eds[0].Arch
		img.Version = eds[0].Build
		lang := eds[0].Default
		if lang == "" && len(eds[0].Languages) > 0 {
			lang = eds[0].Languages[0]
		}
		img.autoName = strings.TrimSpace(windowsRelease(img.Version) + " " + lang)
		if img.Arch != "x64" {
			img.Note = "only x64 Windows can be booted (wimboot)"
		}
	case KindUbuntu:
		img.Arch = "x64"
		if b, err := os.ReadFile(filepath.Join(dir, ".disk", "info")); err == nil {
			info := strings.TrimSpace(strings.SplitN(string(b), "\n", 2)[0])
			name := info
			if i := strings.Index(name, " - "); i > 0 {
				name = name[:i]
			}
			img.autoName = strings.Replace(name, "-", " ", 1)
			if a := normArch(info); a != "" {
				img.Arch = a
			}
		}
		img.Note = "Ubuntu loads the whole ISO into RAM: clients need about 2.5 times the ISO size in memory"
	case KindLive:
		img.Arch = "x64"
		if b, err := os.ReadFile(filepath.Join(dir, ".disk", "info")); err == nil {
			name := strings.TrimSpace(strings.SplitN(string(b), "\n", 2)[0])
			if i := strings.Index(name, " - "); i > 0 {
				name = name[:i]
			}
			if !strings.Contains(name, " none ") { // live-build placeholder (GParted, Clonezilla)
				img.autoName = name
			}
		}
	case KindRHEL:
		ini := readINI(filepath.Join(dir, ".treeinfo"))
		name := firstNonEmpty(ini["release.name"], ini["general.family"])
		ver := firstNonEmpty(ini["release.version"], ini["general.version"])
		img.Version = ver
		img.autoName = strings.TrimSpace(name + " " + ver)
		img.Arch = firstNonEmpty(normArch(firstNonEmpty(ini["tree.arch"], ini["general.arch"])), "x64")
	}
	return nil
}

func firstNonEmpty(v ...string) string {
	for _, s := range v {
		if s != "" {
			return s
		}
	}
	return ""
}
