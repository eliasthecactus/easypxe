// Package fsutil has small file helpers shared by the services.
package fsutil

import (
	"os"
	"path"
	"path/filepath"
	"strings"
	"syscall"
)

// Resolve finds rel below dir, matching each path element case-insensitively
// (Windows media differ in case: boot/BCD vs Boot/bcd). It never leaves dir.
func Resolve(dir, rel string) (string, bool) {
	rel = path.Clean("/" + strings.ReplaceAll(rel, "\\", "/"))
	cur := dir
	for _, part := range strings.Split(strings.TrimPrefix(rel, "/"), "/") {
		if part == "" || part == "." || part == ".." {
			continue
		}
		exact := filepath.Join(cur, part)
		if _, err := os.Lstat(exact); err == nil {
			cur = exact
			continue
		}
		ents, err := os.ReadDir(cur)
		if err != nil {
			return "", false
		}
		found := false
		for _, e := range ents {
			if strings.EqualFold(e.Name(), part) {
				cur, found = filepath.Join(cur, e.Name()), true
				break
			}
		}
		if !found {
			return "", false
		}
	}
	// No symlinks out of dir.
	real, err := filepath.EvalSymlinks(cur)
	if err != nil {
		return "", false
	}
	base, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return "", false
	}
	if real != base && !strings.HasPrefix(real, base+string(filepath.Separator)) {
		return "", false
	}
	return cur, true
}

// Exists reports whether rel exists below dir (case-insensitive).
func Exists(dir, rel string) bool {
	_, ok := Resolve(dir, rel)
	return ok
}

// FreeBytes returns the free space of the file system holding dir.
func FreeBytes(dir string) (uint64, error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(dir, &st); err != nil {
		return 0, err
	}
	return uint64(st.Bavail) * uint64(st.Bsize), nil
}

// DirSize sums the sizes of all files below dir.
func DirSize(dir string) int64 {
	var n int64
	filepath.WalkDir(dir, func(_ string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			if fi, err := d.Info(); err == nil {
				n += fi.Size()
			}
		}
		return nil
	})
	return n
}
