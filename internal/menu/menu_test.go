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
	out := Render(m, "http://10.0.0.2:8080", nil, Decision{})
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
	if out := Render(m, "http://x", nil, Decision{}); strings.Contains(out, "choose --default e-local --timeout") {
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
	if out := Render(m, "http://x", sbLookup{true}, Decision{}); !strings.Contains(out, shim) || strings.Count(out, "shim ") != 1 {
		t.Errorf("Secure Boot: shim line missing or also on Windows:\n%s", out)
	}
	if out := Render(m, "http://x", sbLookup{false}, Decision{}); strings.Contains(out, "shim ") {
		t.Error("shim line without Secure Boot")
	}
}

func TestRules(t *testing.T) {
	rules := []settings.BootRule{
		{ID: "off", Name: "off", Enabled: false, Action: settings.ActionLocal},
		{ID: "hp", Name: "HP notebooks", Enabled: true, Action: settings.ActionBoot, EntryID: "win",
			Match: []settings.RuleMatch{{Field: "manufacturer", Value: "HP, Hewlett-Packard"}, {Field: "product", Value: "HP EliteBook 8*"}}},
		{ID: "lab", Name: "Lab net", Enabled: true, Action: settings.ActionDefault, EntryID: "ubu",
			Match: []settings.RuleMatch{{Field: "ip", Value: "10.1.0.0/24, 10.2.0.10-10.2.0.20"}, {Field: "firmware", Value: "uefi"}}},
		{ID: "vm", Name: "VMs", Enabled: true, Action: settings.ActionMenu,
			Match: []settings.RuleMatch{{Field: "mac", Value: "52-54-00"}}},
	}
	cases := []struct {
		c    Client
		want string
	}{
		{Client{Manufacturer: "hp", Product: "HP EliteBook 840 G9"}, "hp"},
		{Client{Manufacturer: "HP", Product: "HP ProBook 450"}, ""},
		{Client{IP: "10.1.0.77", Platform: "efi"}, "lab"},
		{Client{IP: "10.1.0.77", Platform: "pcbios"}, ""},
		{Client{IP: "10.2.0.15", Platform: "efi"}, "lab"},
		{Client{IP: "10.2.0.21", Platform: "efi"}, ""},
		{Client{MAC: "52:54:00:aa:bb:cc"}, "vm"},
		{Client{MAC: "52:55:00:aa:bb:cc"}, ""},
	}
	for _, c := range cases {
		r, ok := MatchRule(rules, c.c)
		if got := map[bool]string{true: r.ID}[ok]; got != c.want {
			t.Errorf("%+v: got rule %q, want %q", c.c, got, c.want)
		}
	}
	if !Matches(settings.BootRule{}, Client{}) {
		t.Error("a rule without conditions matches every PC")
	}
}

func TestRenderDecisions(t *testing.T) {
	m := settings.Defaults().Menu
	m.Entries = append(m.Entries, settings.MenuEntry{ID: "nb", Label: "netboot", Type: settings.EntryCustom, Enabled: true, Script: "chain x"})
	out := Render(m, "http://x", nil, Decision{Action: settings.ActionBoot, EntryID: "nb", Message: "Rule \"a\": starting netboot."})
	for _, want := range []string{"set target e-nb\necho Rule \"a\": starting netboot.\nprompt --timeout 4000", "goto chosen", ":chosen\nimgfetch --name hello",
		"choose --default e-local target", ":easypxe-local\niseq ${platform} efi && exit 1 ||"} {
		if !strings.Contains(out, want) {
			t.Errorf("boot decision: missing %q in\n%s", want, out)
		}
	}
	out = Render(m, "http://x", nil, Decision{Action: settings.ActionLocal})
	if !strings.Contains(out, "set target easypxe-local") {
		t.Errorf("local decision:\n%s", out)
	}
	out = Render(m, "http://x", nil, Decision{Action: settings.ActionDefault, EntryID: "nb", TimeoutSec: 5})
	if !strings.Contains(out, "choose --default e-nb --timeout 5000 target") || strings.Contains(out, "prompt") {
		t.Errorf("default decision:\n%s", out)
	}
	if s := Stub("http://x:8080"); !strings.Contains(s, "imgfetch --name easypxe-menu http://x:8080/boot.ipxe?mac=${netX/mac}&platform=${platform}") || !strings.Contains(s, "${product:uristring}") {
		t.Errorf("stub:\n%s", s)
	}
}
