package images

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFindShimAndGeneration(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "EFI", "BOOT"), 0o755)
	sbat := "sbat,1,SBAT Version,sbat,1,https://github.com/rhboot/shim/blob/main/SBAT.md\nshim,2,UEFI shim,shim,1,https://github.com/rhboot/shim\n"
	os.WriteFile(filepath.Join(dir, "EFI", "BOOT", "BOOTX64.EFI"), []byte("MZ...."+sbat), 0o644)
	got := findShim(dir)
	if got != "EFI/BOOT/BOOTX64.EFI" {
		t.Fatalf("findShim: %q", got)
	}
	if g := shimGeneration(filepath.Join(dir, got)); g != 2 {
		t.Fatalf("generation %d", g)
	}
	os.WriteFile(filepath.Join(dir, "bootnetx64.efi"), []byte("no sbat"), 0o644)
	if g := shimGeneration(filepath.Join(dir, "bootnetx64.efi")); g != 0 {
		t.Fatalf("unknown generation should be 0, got %d", g)
	}
	if findShim(t.TempDir()) != "" {
		t.Fatal("empty dir has no shim")
	}
}
