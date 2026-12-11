package settings

import (
	"encoding/json"
	"testing"
)

func TestDefaultsValid(t *testing.T) {
	d := Defaults()
	if err := d.Network.Validate(); err != nil {
		t.Fatal(err)
	}
	if err := d.Menu.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestFullValidation(t *testing.T) {
	base := func() Network {
		n := Defaults().Network
		n.Mode = ModeFull
		n.Full = FullDHCP{RangeStart: "192.168.1.100", RangeEnd: "192.168.1.200", Netmask: "255.255.255.0", LeaseMinutes: 60}
		return n
	}
	ok := base()
	if err := ok.Validate(); err != nil {
		t.Fatalf("valid config rejected: %v", err)
	}
	bad := map[string]func(*Network){
		"full.rangeEnd":     func(n *Network) { n.Full.RangeEnd = "192.168.1.50" },
		"full.netmask":      func(n *Network) { n.Full.Netmask = "255.0.255.0" },
		"full.dns":          func(n *Network) { n.Full.DNS = []string{"nope"} },
		"full.leaseMinutes": func(n *Network) { n.Full.LeaseMinutes = 1 },
		"full.gateway":      func(n *Network) { n.Full.Gateway = "x" },
	}
	for field, mut := range bad {
		n := base()
		mut(&n)
		err := n.Validate()
		v, isV := IsValidation(err)
		if !isV || v.Field != field {
			t.Errorf("%s: got %v", field, err)
		}
	}
	other := base()
	other.Full.RangeEnd = "192.168.2.10"
	if err := other.Validate(); err == nil {
		t.Error("range across subnets accepted")
	}
}

func TestMenuValidation(t *testing.T) {
	m := Defaults().Menu
	m.Entries = append(m.Entries, MenuEntry{ID: "local", Label: "dup", Type: EntryLocal, Enabled: true})
	if err := m.Validate(); err == nil {
		t.Error("duplicate id accepted")
	}
	m = Defaults().Menu
	m.DefaultID = "shell"
	m.Entries[1].Enabled = false
	if err := m.Validate(); err == nil {
		t.Error("disabled default accepted")
	}
	m = Defaults().Menu
	m.Entries[0].Label = "two\nlines"
	if err := m.Validate(); err == nil {
		t.Error("multi-line label accepted")
	}
}

func TestMenuLocalAfterInstallDefault(t *testing.T) {
	var m Menu
	if err := json.Unmarshal([]byte(`{"title":"x","entries":[]}`), &m); err != nil || !m.LocalAfterInstall {
		t.Fatalf("missing key: %v %v", m.LocalAfterInstall, err)
	}
	if err := json.Unmarshal([]byte(`{"localAfterInstall":false}`), &m); err != nil || m.LocalAfterInstall {
		t.Fatalf("explicit false: %v %v", m.LocalAfterInstall, err)
	}
	if m.Title != "x" {
		t.Fatalf("decoding onto a value must keep other fields, got %q", m.Title)
	}
}
