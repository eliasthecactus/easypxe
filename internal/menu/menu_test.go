package menu

import (
	"strings"
	"testing"

	"github.com/eliasthecactus/easypxe/internal/images"
	"github.com/eliasthecactus/easypxe/internal/profiles"
	"github.com/eliasthecactus/easypxe/internal/settings"
)

func TestRender(t *testing.T) {
	m := settings.Defaults().Menu
	m.Entries = append(m.Entries, settings.MenuEntry{ID: "nb", Label: "netboot.xyz", Type: settings.EntryCustom, Enabled: true, Script: "chain --autofree https://boot.netboot.xyz"})
	m.Entries[1].Enabled = false // shell off
	out := Render(m, "http://10.0.0.2:8080", nil)
	for _, want := range []string{
		"#!ipxe", "set easypxe http://10.0.0.2:8080", "menu easypxe",
		"item e-local Boot from local disk", "item e-nb netboot.xyz",
		"choose --default e-local --timeout 20000 target || goto start",
		"imgfetch --name hello --timeout 2000 ${easypxe}/hello?mac=${netX/mac}&entry=${target} && imgfree hello ||",
		"goto ${target}",
		":e-nb\nchain --autofree https://boot.netboot.xyz\ngoto failed",
		"sanboot --no-describe --drive 0x80",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in\n%s", want, out)
		}
	}
	if strings.Contains(out, "e-shell") {
		t.Error("disabled entry rendered")
	}
}

func TestRenderNoTimeout(t *testing.T) {
	m := settings.Defaults().Menu
	m.TimeoutSec = 0
	if out := Render(m, "http://x", nil); strings.Contains(out, "choose --default e-local --timeout") {
		t.Error("timeout 0 must wait forever")
	}
}

type sbLookup struct{ sb bool }

func (sbLookup) Image(id string) (images.Image, bool) {
	switch id {
	case "aaaaaaaa":
		return images.Image{ID: id, Kind: images.KindUbuntu, Status: images.StatusReady, Shim: "EFI/boot/bootx64.efi"}, true
	case "bbbbbbbb":
		return images.Image{ID: id, Kind: images.KindWindows, Status: images.StatusReady}, true
	}
	return images.Image{}, false
}
func (sbLookup) Profile(string) (profiles.Profile, bool) { return profiles.Profile{}, false }
func (l sbLookup) SecureBoot() bool                      { return l.sb }

func TestRenderSecureBoot(t *testing.T) {
	m := settings.Defaults().Menu
	m.Entries = append(m.Entries,
		settings.MenuEntry{ID: "ubu", Label: "Ubuntu", Type: settings.EntryImage, Enabled: true, ImageID: "aaaaaaaa"},
		settings.MenuEntry{ID: "win", Label: "Windows", Type: settings.EntryImage, Enabled: true, ImageID: "bbbbbbbb", Edition: 1})
	shim := "iseq ${platform} pcbios || shim ${easypxe}/img/aaaaaaaa/EFI/boot/bootx64.efi || goto failed\nboot || goto failed"
	if out := Render(m, "http://x", sbLookup{true}); !strings.Contains(out, shim) || strings.Count(out, "shim ") != 1 {
		t.Errorf("Secure Boot: shim line missing or also on Windows:\n%s", out)
	}
	if out := Render(m, "http://x", sbLookup{false}); strings.Contains(out, "shim ") {
		t.Error("shim line without Secure Boot")
	}
}
