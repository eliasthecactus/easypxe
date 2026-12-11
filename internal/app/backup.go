package app

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/eliasthecactus/easypxe/internal/images"
	"github.com/eliasthecactus/easypxe/internal/profiles"
	"github.com/eliasthecactus/easypxe/internal/settings"
)

// backupFormat names the JSON file, so a wrong file is refused clearly.
const backupFormat = "easypxe-backup"

// Backup is the settings export: network, boot menu and profiles. Images
// are listed by name only (the ISOs themselves are not part of it), so
// that menu entries can be matched to the images on another server.
type Backup struct {
	Format   string             `json:"format"`
	Version  int                `json:"version"`
	Easypxe  string             `json:"easypxe"`
	Exported time.Time          `json:"exported"`
	Network  *settings.Network  `json:"network,omitempty"`
	Menu     *settings.Menu     `json:"menu,omitempty"`
	Profiles []profiles.Profile `json:"profiles"`
	Images   []backupImage      `json:"images"`
}

type backupImage struct {
	ID       string          `json:"id"`
	Name     string          `json:"name"`
	Kind     string          `json:"kind"`
	Version  string          `json:"version,omitempty"`
	Editions []backupEdition `json:"editions,omitempty"`
}

type backupEdition struct {
	Index int    `json:"index"`
	Name  string `json:"name"`
}

func (a *App) backup() Backup {
	s := a.settings.Get()
	b := Backup{
		Format: backupFormat, Version: 1, Easypxe: a.version, Exported: time.Now().UTC(),
		Network: &s.Network, Menu: &s.Menu, Profiles: a.profiles.List(), Images: []backupImage{},
	}
	for _, img := range a.images.List() {
		bi := backupImage{ID: img.ID, Name: img.Name, Kind: img.Kind, Version: img.Version}
		for _, e := range img.Editions {
			bi.Editions = append(bi.Editions, backupEdition{e.Index, e.Name})
		}
		b.Images = append(b.Images, bi)
	}
	return b
}

func (a *App) handleBackupExport(w http.ResponseWriter, r *http.Request) {
	b := a.backup()
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="easypxe-backup-%s.json"`, time.Now().Format("2006-01-02")))
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(b)
	a.hub.Info("system", "", remoteIP(r), "settings exported")
}

// importRequest says which parts of a backup to take over. With dryRun
// nothing is changed: the answer shows what would happen.
type importRequest struct {
	Backup   Backup `json:"backup"`
	Network  bool   `json:"network"`
	Menu     bool   `json:"menu"`
	Profiles bool   `json:"profiles"`
	DryRun   bool   `json:"dryRun"`
}

type importResult struct {
	Profiles int      `json:"profiles"`           // profiles added or replaced
	Entries  int      `json:"entries"`            // menu entries taken over
	Dropped  []string `json:"dropped"`            // menu entries left out, with the reason
	Network  bool     `json:"network"`            // network settings taken over
	Applied  bool     `json:"applied"`            // false for a dry run
	Warning  string   `json:"warning,omitempty"`  // e.g. older or newer format
	Error    string   `json:"error,omitempty"`    // validation error, nothing changed
	Field    string   `json:"field,omitempty"`    // field of the error
	Default  string   `json:"default,omitempty"`  // default entry after mapping
	Source   string   `json:"source,omitempty"`   // easypxe version of the backup
	Exported string   `json:"exported,omitempty"` // when the backup was made
}

func (a *App) handleBackupImport(w http.ResponseWriter, r *http.Request) {
	var req importRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 8<<20)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "not a valid backup file: " + err.Error()})
		return
	}
	b := req.Backup
	if b.Format != backupFormat {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "this is not an easypxe backup file"})
		return
	}
	res := importResult{Dropped: []string{}, Source: b.Easypxe, Exported: b.Exported.Format(time.RFC3339)}
	if b.Version > 1 {
		res.Warning = fmt.Sprintf("the backup comes from a newer easypxe (%s): unknown settings are left out", b.Easypxe)
	}

	// Profiles first: menu entries refer to them.
	profileIDs := map[string]string{}
	if req.Profiles {
		if _, err := a.profiles.CheckImport(b.Profiles); err != nil {
			res.Error = err.Error()
			writeJSON(w, http.StatusOK, res)
			return
		}
		for _, p := range b.Profiles {
			profileIDs[p.ID] = p.ID
		}
		res.Profiles = len(b.Profiles)
	}

	var menu *settings.Menu
	if req.Menu && b.Menu != nil {
		m, dropped := a.mapMenu(*b.Menu, b.Images, profileIDs, req.Profiles)
		menu, res.Dropped = &m, dropped
		res.Entries = len(m.Entries)
		res.Default = m.DefaultID
		if err := m.Validate(); err != nil {
			res.Error, res.Field = "boot menu: "+err.Error(), "menu"
			writeJSON(w, http.StatusOK, res)
			return
		}
	}
	if req.Network && b.Network != nil {
		n := *b.Network
		if err := n.Validate(); err != nil {
			res.Error, res.Field = "network: "+err.Error(), "network"
			writeJSON(w, http.StatusOK, res)
			return
		}
		res.Network = true
	}
	if req.DryRun {
		writeJSON(w, http.StatusOK, res)
		return
	}

	if req.Profiles {
		ids, err := a.profiles.Import(b.Profiles)
		if err != nil {
			res.Error = err.Error()
			writeJSON(w, http.StatusOK, res)
			return
		}
		res.Profiles = len(b.Profiles)
		if menu != nil { // profiles of another kind may have got new IDs
			for i, e := range menu.Entries {
				if e.ProfileID != "" {
					if id, ok := ids[e.ProfileID]; ok {
						menu.Entries[i].ProfileID = id
					}
				}
			}
		}
	}
	if menu != nil {
		if err := a.settings.SetMenu(*menu); err != nil {
			res.Error = "boot menu: " + err.Error()
			writeJSON(w, http.StatusOK, res)
			return
		}
	}
	if res.Network {
		if err := a.settings.SetNetwork(*b.Network); err != nil {
			res.Error = "network: " + err.Error()
			writeJSON(w, http.StatusOK, res)
			return
		}
	}
	res.Applied = true
	parts := []string{}
	if req.Profiles {
		parts = append(parts, fmt.Sprintf("%d profiles", res.Profiles))
	}
	if menu != nil {
		parts = append(parts, fmt.Sprintf("boot menu (%d entries)", res.Entries))
	}
	if res.Network {
		parts = append(parts, "network")
	}
	a.hub.Info("system", "", remoteIP(r), "settings imported: %s", strings.Join(parts, ", "))
	writeJSON(w, http.StatusOK, res)
}

// mapMenu fits a menu from another server to the images and profiles here.
// Image entries point to the image with the same ID, else to one with the
// same kind and name. Entries that cannot be matched are left out.
func (a *App) mapMenu(m settings.Menu, from []backupImage, profileIDs map[string]string, withProfiles bool) (settings.Menu, []string) {
	byID := map[string]backupImage{}
	for _, bi := range from {
		byID[bi.ID] = bi
	}
	here := a.images.List()
	find := func(id string) (images.Image, bool) {
		for _, img := range here {
			if img.ID == id {
				return img, true
			}
		}
		bi, ok := byID[id]
		if !ok {
			return images.Image{}, false
		}
		for _, img := range here {
			if img.Kind == bi.Kind && strings.EqualFold(img.Name, bi.Name) {
				return img, true
			}
		}
		return images.Image{}, false
	}
	dropped := []string{}
	out := m
	out.Entries = []settings.MenuEntry{}
	for _, e := range m.Entries {
		if e.Type == settings.EntryImage {
			img, ok := find(e.ImageID)
			if !ok {
				name := e.ImageID
				if bi, ok := byID[e.ImageID]; ok {
					name = bi.Name
				}
				dropped = append(dropped, fmt.Sprintf("%s: image %q is not on this server", e.Label, name))
				continue
			}
			if img.Kind == images.KindWindows && e.Edition > 0 {
				want := ""
				for _, ed := range byID[e.ImageID].Editions {
					if ed.Index == e.Edition {
						want = ed.Name
					}
				}
				idx := 0
				for _, ed := range img.Editions {
					if (want != "" && ed.Name == want) || (want == "" && ed.Index == e.Edition) {
						idx = ed.Index
					}
				}
				if idx == 0 {
					dropped = append(dropped, fmt.Sprintf("%s: edition not in image %q", e.Label, img.Name))
					continue
				}
				e.Edition = idx
			}
			e.ImageID = img.ID
			if e.ProfileID != "" {
				_, here := a.profiles.Get(e.ProfileID)
				_, imported := profileIDs[e.ProfileID]
				if !here && !(withProfiles && imported) {
					dropped = append(dropped, fmt.Sprintf("%s: profile not on this server (import the profiles too)", e.Label))
					continue
				}
			}
		}
		out.Entries = append(out.Entries, e)
	}
	// The default must still exist; else fall back to "local disk".
	ok := false
	for _, e := range out.Entries {
		if e.ID == out.DefaultID && e.Enabled {
			ok = true
		}
	}
	if !ok {
		out.DefaultID = ""
		for _, e := range out.Entries {
			if e.Type == settings.EntryLocal && e.Enabled {
				out.DefaultID = e.ID
				break
			}
		}
	}
	if len(out.Entries) == 0 {
		out.Entries = settings.Defaults().Menu.Entries
		out.DefaultID = settings.Defaults().Menu.DefaultID
	}
	// Rules that start or preselect a dropped entry go too.
	kept := map[string]bool{}
	for _, e := range out.Entries {
		if e.Enabled && e.Type != settings.EntryHeader {
			kept[e.ID] = true
		}
	}
	out.Rules = []settings.BootRule{}
	for _, r := range m.Rules {
		if (r.Action == settings.ActionBoot || r.Action == settings.ActionDefault) && !kept[r.EntryID] {
			dropped = append(dropped, fmt.Sprintf("rule %s: its menu entry was left out", r.Name))
			continue
		}
		out.Rules = append(out.Rules, r)
	}
	return out, dropped
}
