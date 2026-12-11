package app

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/eliasthecactus/easypxe/internal/images"
	"github.com/eliasthecactus/easypxe/internal/menu"
	"github.com/eliasthecactus/easypxe/internal/profiles"
	"github.com/eliasthecactus/easypxe/internal/settings"
	"github.com/eliasthecactus/easypxe/internal/smb"
)

// lookup implements menu.Lookup.
type lookup struct{ a *App }

func (l lookup) Image(id string) (images.Image, bool)       { return l.a.images.Get(id) }
func (l lookup) Profile(id string) (profiles.Profile, bool) { return l.a.profiles.Get(id) }
func (l lookup) SecureBoot() bool                           { return l.a.settings.Get().Network.SecureBoot }

func (a *App) renderMenu() string {
	return menu.Render(a.settings.Get().Menu, a.bootURL(), lookup{a})
}

func (a *App) serverIP() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.net.IP != nil {
		return a.net.IP.String()
	}
	return "0.0.0.0"
}

// checkMenu validates the image and profile references of menu entries.
func (a *App) checkMenu(m settings.Menu) error {
	for i, e := range m.Entries {
		if e.Type != settings.EntryImage {
			continue
		}
		f := fmt.Sprintf("entries.%d", i)
		img, ok := a.images.Get(e.ImageID)
		if !ok {
			return &settings.ValidationError{Field: f + ".imageId", Msg: "image not found"}
		}
		if img.Kind == images.KindWindows && img.Status == images.StatusReady {
			if _, ok := img.Edition(e.Edition); !ok {
				return &settings.ValidationError{Field: f + ".edition", Msg: "choose an edition"}
			}
		}
		if e.ProfileID == "" {
			continue
		}
		p, ok := a.profiles.Get(e.ProfileID)
		if !ok {
			return &settings.ValidationError{Field: f + ".profileId", Msg: "profile not found"}
		}
		switch {
		case img.Kind == images.KindWindows && p.Kind != profiles.KindWindows,
			img.Kind != images.KindWindows && p.Kind != profiles.KindLinux,
			img.Kind == images.KindISO, img.Kind == images.KindLive:
			return &settings.ValidationError{Field: f + ".profileId", Msg: "this profile does not fit the image"}
		}
	}
	return nil
}

// entryFor finds an enabled image entry and its image and profile.
func (a *App) entryFor(id string) (settings.MenuEntry, images.Image, *profiles.Profile, bool) {
	for _, e := range a.settings.Get().Menu.Entries {
		if e.ID != id || e.Type != settings.EntryImage {
			continue
		}
		img, ok := a.images.Get(e.ImageID)
		if !ok || img.Status != images.StatusReady {
			return e, img, nil, false
		}
		var prof *profiles.Profile
		if e.ProfileID != "" {
			p, ok := a.profiles.Get(e.ProfileID)
			if !ok {
				return e, img, nil, false
			}
			prof = &p
		}
		return e, img, prof, true
	}
	return settings.MenuEntry{}, images.Image{}, nil, false
}

const textPlain = "text/plain; charset=utf-8"

// renderBoot serves the generated files under /w/ and /l/.
func (a *App) renderBoot(p string, r *http.Request) (string, string, bool) {
	if p == "w/winpeshl.ini" {
		return profiles.WinPEShl, textPlain, true
	}
	parts := strings.Split(p, "/")
	if len(parts) != 3 || (parts[0] != "w" && parts[0] != "l") {
		return "", "", false
	}
	e, img, prof, ok := a.entryFor(parts[1])
	if !ok {
		return "", "", false
	}
	boot := a.bootURL()
	if parts[0] == "w" {
		if img.Kind != images.KindWindows {
			return "", "", false
		}
		switch parts[2] {
		case "install.cmd":
			user, pass := a.smb.Credentials()
			c := profiles.InstallCmd{
				Label: e.Label, ServerIP: a.serverIP(), Share: smb.Share, User: user, Pass: pass,
				ImageID: img.ID, Unattend: prof != nil, Bypass: prof != nil && prof.Windows != nil && prof.Windows.Win11Bypass,
			}
			return c.Render(), textPlain, true
		case "unattend.xml":
			if prof == nil || prof.Windows == nil {
				return "", "", false
			}
			ed, _ := img.Edition(e.Edition)
			t := profiles.WinTarget{
				UEFI: r.URL.Query().Get("fw") != "pcbios", EditionIndex: e.Edition, EditionID: ed.EditionID,
				ImageLang: img.DefaultLanguage(e.Edition), BootURL: boot, ComputerName: prof.Windows.ComputerName(),
			}
			return prof.Windows.Unattend(t), "application/xml; charset=utf-8", true
		}
		return "", "", false
	}
	if prof == nil || prof.Linux == nil {
		return "", "", false
	}
	l := prof.Linux
	t := profiles.LinuxTarget{BootURL: boot, EntryURL: boot + "/l/" + e.ID, RepoURL: boot + "/img/" + img.ID + "/"}
	switch {
	case img.Kind == images.KindUbuntu && parts[2] == "user-data":
		t.Hostname = l.Hostname("ubuntu")
		return l.Autoinstall(t), textPlain, true
	case img.Kind == images.KindUbuntu && parts[2] == "meta-data":
		return profiles.MetaData("ubuntu"), textPlain, true
	case img.Kind == images.KindUbuntu && parts[2] == "vendor-data":
		return "", textPlain, true
	case img.Kind == images.KindDebian && parts[2] == "preseed.cfg":
		return l.Preseed(t), textPlain, true
	case img.Kind == images.KindRHEL && parts[2] == "ks.cfg":
		t.Hostname = l.Hostname("linux")
		return l.Kickstart(t), textPlain, true
	case parts[2] == "post.sh":
		return l.PostScript(img.Kind), textPlain, true
	}
	return "", "", false
}

// diskFile maps /img/<id>/<path> and /iso/<id>.iso to image files.
func (a *App) diskFile(p string) (string, bool) {
	if rest, ok := strings.CutPrefix(p, "iso/"); ok {
		return a.images.ISO(strings.TrimSuffix(rest, ".iso"))
	}
	rest, ok := strings.CutPrefix(p, "img/")
	if !ok {
		return "", false
	}
	id, rel, _ := strings.Cut(rest, "/")
	if rel == "" || strings.EqualFold(rel, "image.iso") {
		return "", false
	}
	return a.images.File(id, rel)
}

// Preview renders an answer file for the UI without a menu entry.
func (a *App) preview(p profiles.Profile, format string, img images.Image, edition int) (string, error) {
	boot := a.bootURL()
	switch p.Kind {
	case profiles.KindWindows:
		ed, _ := img.Edition(edition)
		t := profiles.WinTarget{UEFI: format != "bios", EditionIndex: edition, EditionID: ed.EditionID,
			ImageLang: img.DefaultLanguage(edition), BootURL: boot, ComputerName: p.Windows.ComputerName()}
		if t.EditionIndex == 0 {
			t.EditionIndex = 1
		}
		return p.Windows.Unattend(t), nil
	case profiles.KindLinux:
		t := profiles.LinuxTarget{BootURL: boot, EntryURL: boot + "/l/<entry>", RepoURL: boot + "/img/<image>/"}
		switch format {
		case "autoinstall":
			t.Hostname = p.Linux.Hostname("ubuntu")
			return p.Linux.Autoinstall(t), nil
		case "preseed":
			return p.Linux.Preseed(t), nil
		case "kickstart":
			t.Hostname = p.Linux.Hostname("linux")
			return p.Linux.Kickstart(t), nil
		}
	}
	return "", &settings.ValidationError{Field: "format", Msg: "unknown format"}
}
