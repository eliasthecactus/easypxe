package app

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/eliasthecactus/easypxe/internal/fsutil"
	"github.com/eliasthecactus/easypxe/internal/images"
	"github.com/eliasthecactus/easypxe/internal/profiles"
	"github.com/eliasthecactus/easypxe/internal/settings"
)

func (a *App) diskStatus() map[string]any {
	free, _ := fsutil.FreeBytes(a.cfg.DataDir)
	var used int64
	for _, i := range a.images.List() {
		used += i.Size
	}
	return map[string]any{"free": free, "images": used}
}

// usedBy lists the menu entries that use an image or profile.
func (a *App) usedBy(imageID, profileID string) []string {
	var out []string
	for _, e := range a.settings.Get().Menu.Entries {
		if e.Type == settings.EntryImage && ((imageID != "" && e.ImageID == imageID) || (profileID != "" && e.ProfileID == profileID)) {
			out = append(out, e.Label)
		}
	}
	return out
}

func conflict(w http.ResponseWriter, what string, entries []string) {
	writeJSON(w, http.StatusConflict, map[string]any{
		"error":   fmt.Sprintf("%s is used by menu entries: %s", what, strings.Join(entries, ", ")),
		"entries": entries,
	})
}

type keyboardInfo struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

func (a *App) imageRoutes(api *http.ServeMux) {
	api.HandleFunc("GET /api/images", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"images": a.images.List(), "folder": a.images.FolderFiles(), "has7z": a.images.Has7z(),
			"secureBoot": a.settings.Get().Network.SecureBoot, "minShimGen": images.MinShimGen,
			"importDir": a.images.ImportDir(), "disk": a.diskStatus(),
		})
	})
	api.HandleFunc("POST /api/images", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Source  string `json:"source"`
			URL     string `json:"url"`
			File    string `json:"file"`
			Upload  string `json:"upload"`
			Release string `json:"release"`
			Name    string `json:"name"`
		}
		if err := readJSON(r, &body); err != nil {
			writeError(w, err)
			return
		}
		var img images.Image
		var err error
		switch body.Source {
		case "url":
			img, err = a.images.ImportURL(body.URL, body.Name)
		case "folder":
			img, err = a.images.ImportFolder(body.File, body.Name)
		case "upload":
			img, err = a.images.ImportUpload(body.Upload, body.Name)
		case "debian":
			img, err = a.images.AddDebian(body.Release, body.Name)
		default:
			err = &images.ValidationError{Field: "source", Msg: "unknown source"}
		}
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusAccepted, img)
	})
	api.HandleFunc("PATCH /api/images/{id}", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Name string `json:"name"`
		}
		if err := readJSON(r, &body); err != nil {
			writeError(w, err)
			return
		}
		if err := a.images.Rename(r.PathValue("id"), body.Name); err != nil {
			writeError(w, err)
			return
		}
		img, _ := a.images.Get(r.PathValue("id"))
		writeJSON(w, http.StatusOK, img)
	})
	api.HandleFunc("DELETE /api/images/{id}", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		if used := a.usedBy(id, ""); len(used) > 0 {
			conflict(w, "the image", used)
			return
		}
		if err := a.images.Delete(id); err != nil {
			writeError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})

	api.HandleFunc("POST /api/uploads", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Name string `json:"name"`
			Size int64  `json:"size"`
		}
		if err := readJSON(r, &body); err != nil {
			writeError(w, err)
			return
		}
		id, err := a.images.CreateUpload(body.Name, body.Size)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{"id": id, "size": 0})
	})
	api.HandleFunc("GET /api/uploads/{id}", func(w http.ResponseWriter, r *http.Request) {
		size, want, err := a.images.UploadSize(r.PathValue("id"))
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"size": size, "total": want})
	})
	api.HandleFunc("PUT /api/uploads/{id}", func(w http.ResponseWriter, r *http.Request) {
		offset, err := strconv.ParseInt(r.URL.Query().Get("offset"), 10, 64)
		if err != nil || offset < 0 {
			writeError(w, &images.ValidationError{Field: "offset", Msg: "invalid offset"})
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 128<<20)
		size, err := a.images.AppendUpload(r.PathValue("id"), offset, r.Body)
		if errors.Is(err, images.ErrOffset) {
			writeJSON(w, http.StatusConflict, map[string]any{"error": err.Error(), "size": size})
			return
		}
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error(), "size": size})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"size": size})
	})
	api.HandleFunc("DELETE /api/uploads/{id}", func(w http.ResponseWriter, r *http.Request) {
		if err := a.images.CancelUpload(r.PathValue("id")); err != nil {
			writeError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})

	api.HandleFunc("GET /api/profiles", func(w http.ResponseWriter, r *http.Request) {
		kbs := []keyboardInfo{}
		for _, k := range profiles.Keyboards {
			kbs = append(kbs, keyboardInfo{k.ID, k.Label})
		}
		list := a.profiles.List()
		for i := range list {
			if w := list[i].Windows; w != nil { // profiles from before v0.3 in today's form
				c := *w
				c.Upgrade()
				list[i].Windows = &c
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"profiles": list, "keyboards": kbs,
			"defaults":     map[string]any{"windows": profiles.DefaultWindows(), "linux": profiles.DefaultLinux()},
			"windowsLists": profiles.Lists(), "linuxLocales": profiles.LinuxLocales, "linuxTimeZones": profiles.LinuxTimeZones,
		})
	})
	save := func(w http.ResponseWriter, r *http.Request, id string) {
		var p profiles.Profile
		if err := readJSON(r, &p); err != nil {
			writeError(w, err)
			return
		}
		p.ID = id
		saved, err := a.profiles.Save(p)
		if err != nil {
			writeError(w, err)
			return
		}
		a.hub.Info("system", "", remoteIP(r), "profile saved: %s", saved.Name)
		writeJSON(w, http.StatusOK, saved)
	}
	api.HandleFunc("POST /api/profiles", func(w http.ResponseWriter, r *http.Request) { save(w, r, "") })
	api.HandleFunc("PUT /api/profiles/{id}", func(w http.ResponseWriter, r *http.Request) { save(w, r, r.PathValue("id")) })
	api.HandleFunc("DELETE /api/profiles/{id}", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		if used := a.usedBy("", id); len(used) > 0 {
			conflict(w, "the profile", used)
			return
		}
		if err := a.profiles.Delete(id); err != nil {
			writeError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	api.HandleFunc("POST /api/profiles/preview", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Profile profiles.Profile `json:"profile"`
			Format  string           `json:"format"`
			ImageID string           `json:"imageId"`
			Edition int              `json:"edition"`
		}
		if err := readJSON(r, &body); err != nil {
			writeError(w, err)
			return
		}
		p := body.Profile
		if err := a.profiles.Prepare(&p); err != nil {
			writeError(w, err)
			return
		}
		img, _ := a.images.Get(body.ImageID)
		out, err := a.preview(p, body.Format, img, body.Edition)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"text": out})
	})
}
