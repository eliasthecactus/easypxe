package profiles

import (
	_ "embed"
	"encoding/json"
	"sync"
)

// The Windows lists (locales, keyboards, time zones, languages, removable
// apps) come from Christoph Schneegans' unattend generator (MIT), see
// THIRD_PARTY.md.
//
//go:embed winlists/windows.json
var winListsJSON []byte

type WinLocale struct {
	ID       string `json:"id"`   // de-CH
	Name     string `json:"name"` // German (Switzerland)
	LCID     string `json:"lcid"` // 0807
	Keyboard string `json:"kb"`   // default keyboard layout id, 00000807
	Geo      string `json:"geo"`  // GeoID of the home location, 223
}

type WinOption struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// AppStep removes one part of an app: an Appx package, a capability, an
// optional feature, or OneDrive's per-user setup.
type AppStep struct {
	Kind string `json:"kind"` // appx, capability, feature, onedrive
	Name string `json:"name"`
}

type WinApp struct {
	ID    string    `json:"id"`
	Name  string    `json:"name"`
	Steps []AppStep `json:"steps"`
}

// WinLists is what the profile form offers for Windows.
type WinLists struct {
	Locales   []WinLocale `json:"locales"`
	Keyboards []WinOption `json:"keyboards"`
	TimeZones []WinOption `json:"timeZones"`
	Languages []WinOption `json:"languages"`
	Apps      []WinApp    `json:"apps"`
}

var winLists = sync.OnceValue(func() *WinLists {
	var l WinLists
	if err := json.Unmarshal(winListsJSON, &l); err != nil {
		panic("profiles: bad embedded Windows lists: " + err.Error())
	}
	return &l
})

// Lists returns the Windows lists.
func Lists() *WinLists { return winLists() }

func winLocale(id string) (WinLocale, bool) {
	for _, l := range winLists().Locales {
		if l.ID == id {
			return l, true
		}
	}
	return WinLocale{}, false
}

func hasOption(list []WinOption, id string) bool {
	for _, o := range list {
		if o.ID == id {
			return true
		}
	}
	return false
}

func winApp(id string) (WinApp, bool) {
	for _, a := range winLists().Apps {
		if a.ID == id {
			return a, true
		}
	}
	return WinApp{}, false
}
