package app

import (
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"

	"github.com/eliasthecactus/easypxe/internal/clients"
	"github.com/eliasthecactus/easypxe/internal/menu"
	"github.com/eliasthecactus/easypxe/internal/settings"
)

// bootMenu serves boot.ipxe: without client details the stub that asks
// again with them, with details the menu decided for that PC.
func (a *App) bootMenu(r *http.Request, ip string) (string, string, bool) {
	q := ipxeQuery(r)
	if !q.Has("mac") && !q.Has("platform") {
		return menu.Stub(a.bootURL()), "", false
	}
	c := menu.Client{
		IP: ip, Platform: q.Get("platform"), Arch: q.Get("arch"),
		UUID: clean(q.Get("uuid")), Serial: clean(q.Get("serial")), Asset: clean(q.Get("asset")),
		Manufacturer: clean(q.Get("manufacturer")), Product: clean(q.Get("product")),
	}
	if m, err := net.ParseMAC(q.Get("mac")); err == nil {
		c.MAC = m.String()
	}
	m := a.settings.Get().Menu
	d, note := a.decide(m, c)
	model := strings.TrimSpace(c.Manufacturer + " " + c.Product)
	a.clients.Describe(c.MAC, ip, model, c.Serial, note)
	return menu.Render(m, a.bootURL(), lookup{a}, d), note, true
}

// clean drops control characters and junk values firmware reports for
// unset SMBIOS fields.
func clean(s string) string {
	s = strings.TrimSpace(strings.Map(func(r rune) rune {
		if r < 32 || r == 127 {
			return -1
		}
		return r
	}, s))
	if len(s) > 120 {
		s = s[:120]
	}
	switch strings.ToLower(s) {
	case "", "none", "default string", "to be filled by o.e.m.", "system serial number", "not specified", "0", "00000000-0000-0000-0000-000000000000":
		return ""
	}
	return s
}

// decide picks the boot of one PC: installed or installing PCs boot from
// disk (when that is on), else the first matching rule, else the menu.
func (a *App) decide(m settings.Menu, c menu.Client) (menu.Decision, string) {
	if m.LocalAfterInstall && c.MAC != "" {
		if in, ok := a.st.GetInstalled(c.MAC); ok {
			return menu.Decision{
				Action:  settings.ActionLocal,
				Message: fmt.Sprintf("This PC was installed on %s: booting from the local disk.", in.Time.Local().Format("2006-01-02")),
			}, "installed: boots from disk"
		}
		if e, ok := a.clients.PendingInstall(c.MAC); ok {
			label := a.entryLabel(e)
			return menu.Decision{
				Action:  settings.ActionLocal,
				Message: fmt.Sprintf("Installing %s on this PC: booting from the local disk to continue.", label),
			}, "install running: boots from disk"
		}
	}
	r, ok := menu.MatchRule(m.Rules, c)
	if !ok {
		return menu.Decision{}, ""
	}
	d := menu.Decision{Action: r.Action, EntryID: r.EntryID, TimeoutSec: r.TimeoutSec}
	switch r.Action {
	case settings.ActionBoot:
		d.Message = fmt.Sprintf("Rule %q: starting %s.", r.Name, a.entryLabel(r.EntryID))
	case settings.ActionLocal:
		d.Message = fmt.Sprintf("Rule %q: booting from the local disk.", r.Name)
	}
	return d, fmt.Sprintf("rule %q", r.Name)
}

// entryChoice says what kind of entry id is, for the client tracker.
func (a *App) entryChoice(id string) clients.Choice {
	if id == menu.LocalEntry {
		return clients.ChoseAutoLocal
	}
	for _, e := range a.settings.Get().Menu.Entries {
		if e.ID != id {
			continue
		}
		switch {
		case e.Type == settings.EntryLocal:
			return clients.ChoseLocal
		case e.Type == settings.EntryImage && e.ProfileID != "":
			return clients.ChoseInstall
		}
		return clients.ChoseOther
	}
	return clients.ChoseOther
}

func (a *App) routesRules(api *http.ServeMux) {
	api.HandleFunc("GET /api/installed", func(w http.ResponseWriter, r *http.Request) {
		list, err := a.st.ListInstalled()
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"installed": list, "localAfterInstall": a.settings.Get().Menu.LocalAfterInstall})
	})
	// Reinstall: the PC gets the menu (or its rule) again on the next boot.
	api.HandleFunc("DELETE /api/installed/{mac}", func(w http.ResponseWriter, r *http.Request) {
		raw := r.PathValue("mac")
		mac := ""
		if raw != "all" {
			m, err := net.ParseMAC(raw)
			if err != nil {
				writeError(w, &settings.ValidationError{Field: "mac", Msg: "not a MAC address"})
				return
			}
			mac = m.String()
		}
		n, err := a.st.DeleteInstalled(mac)
		if err != nil {
			writeError(w, err)
			return
		}
		a.clients.ClearPending(mac)
		if mac == "" {
			a.hub.Info("system", "", remoteIP(r), "all PCs get the boot menu again on the next boot (%d removed)", n)
		} else {
			a.hub.Info("system", mac, remoteIP(r), "PC gets the boot menu again on the next boot")
		}
		writeJSON(w, http.StatusOK, map[string]int64{"removed": n})
	})
	// Test which rule a PC would get, against the (unsaved) menu.
	api.HandleFunc("POST /api/rules/test", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Menu   settings.Menu `json:"menu"`
			Client struct {
				MAC, IP, Firmware, Arch, Manufacturer, Product, Serial, UUID, Asset string
			} `json:"client"`
		}
		if err := readJSON(r, &req); err != nil {
			writeError(w, err)
			return
		}
		if err := req.Menu.Validate(); err != nil {
			writeError(w, err)
			return
		}
		in := req.Client
		c := menu.Client{IP: strings.TrimSpace(in.IP), Manufacturer: in.Manufacturer, Product: in.Product,
			Serial: in.Serial, UUID: in.UUID, Asset: in.Asset, Platform: map[string]string{"bios": "pcbios", "uefi": "efi"}[in.Firmware],
			Arch: map[string]string{"x86": "x86_64", "arm64": "arm64"}[in.Arch]}
		if m, err := net.ParseMAC(strings.TrimSpace(in.MAC)); err == nil {
			c.MAC = m.String()
		}
		d, note := a.decide(req.Menu, c)
		reason, rule := "", ""
		switch {
		case strings.HasPrefix(note, "installed"):
			reason = "installed"
		case strings.HasPrefix(note, "install running"):
			reason = "pending"
		case note != "":
			reason = "rule"
			if r, ok := menu.MatchRule(req.Menu.Rules, c); ok {
				rule = r.Name
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{"action": d.Action, "entryId": d.EntryID, "note": note,
			"reason": reason, "rule": rule, "entryLabel": a.entryLabelIn(req.Menu, d.EntryID)})
	})
}

func (a *App) entryLabelIn(m settings.Menu, id string) string {
	for _, e := range m.Entries {
		if e.ID == id {
			return e.Label
		}
	}
	return ""
}

// ipxeQuery parses the query of an iPXE request. iPXE's uristring leaves
// "+" as it is, so it is a plus here, not a space ("Q35 + ICH9").
func ipxeQuery(r *http.Request) url.Values {
	q, _ := url.ParseQuery(strings.ReplaceAll(r.URL.RawQuery, "+", "%2B"))
	return q
}
