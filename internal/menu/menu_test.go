package menu

import (
	"strings"
	"testing"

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
