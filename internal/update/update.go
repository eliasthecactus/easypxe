// Package update asks GitHub once a day whether a newer easypxe release
// exists, for a hint in the web UI. It sends nothing but the request
// itself (User-Agent "easypxe/<version>") and never installs anything.
package update

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// URL is GitHub's "latest release" API for easypxe.
const URL = "https://api.github.com/repos/eliasthecactus/easypxe/releases/latest"

type Status struct {
	Enabled   bool      `json:"enabled"`
	Current   string    `json:"current"`
	Latest    string    `json:"latest,omitempty"`
	URL       string    `json:"url,omitempty"`
	Available bool      `json:"available"`
	Checked   time.Time `json:"checked,omitempty"`
	Error     string    `json:"error,omitempty"`
}

type Checker struct {
	current string
	url     string
	client  *http.Client

	mu sync.Mutex
	st Status
}

// New returns a checker for the running version. enabled=false (or a
// development build) turns the check off.
func New(current string, enabled bool) *Checker {
	_, ok := parse(current)
	return &Checker{
		current: current, url: URL, client: &http.Client{Timeout: 15 * time.Second},
		st: Status{Enabled: enabled && ok, Current: current},
	}
}

func (c *Checker) Status() Status {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.st
}

// Run checks after a minute and then once a day until ctx ends.
func (c *Checker) Run(ctx context.Context) {
	if !c.Status().Enabled {
		return
	}
	wait := time.Minute
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
		c.Check(ctx)
		wait = 24 * time.Hour
	}
}

// Check asks GitHub now.
func (c *Checker) Check(ctx context.Context) {
	latest, page, err := c.fetch(ctx)
	c.mu.Lock()
	defer c.mu.Unlock()
	c.st.Checked = time.Now()
	if err != nil {
		c.st.Error = err.Error()
		return
	}
	c.st.Error = ""
	c.st.Latest, c.st.URL = latest, page
	c.st.Available = Newer(latest, c.current)
}

func (c *Checker) fetch(ctx context.Context) (string, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.url, nil)
	if err != nil {
		return "", "", err
	}
	req.Header.Set("User-Agent", "easypxe/"+c.current)
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := c.client.Do(req)
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", "", fmt.Errorf("GitHub answered %s", resp.Status)
	}
	var r struct {
		Tag  string `json:"tag_name"`
		Page string `json:"html_url"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&r); err != nil {
		return "", "", err
	}
	if _, ok := parse(r.Tag); !ok {
		return "", "", fmt.Errorf("unexpected release tag %q", r.Tag)
	}
	if !strings.HasPrefix(r.Page, "https://github.com/") {
		r.Page = "https://github.com/eliasthecactus/easypxe/releases"
	}
	return r.Tag, r.Page, nil
}

// version is vMAJOR.MINOR.PATCH with an optional -pre suffix.
type version struct {
	n   [3]int
	pre string
}

func parse(s string) (version, bool) {
	s = strings.TrimPrefix(strings.TrimSpace(s), "v")
	var v version
	if i := strings.IndexByte(s, '-'); i >= 0 {
		s, v.pre = s[:i], s[i+1:]
	}
	parts := strings.Split(s, ".")
	if len(parts) != 3 {
		return v, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return v, false
		}
		v.n[i] = n
	}
	return v, true
}

// Newer reports whether release a is newer than b (a pre-release is older
// than its final release).
func Newer(a, b string) bool {
	va, ok1 := parse(a)
	vb, ok2 := parse(b)
	if !ok1 || !ok2 {
		return false
	}
	for i := range va.n {
		if va.n[i] != vb.n[i] {
			return va.n[i] > vb.n[i]
		}
	}
	switch {
	case va.pre == vb.pre:
		return false
	case va.pre == "":
		return true
	case vb.pre == "":
		return false
	}
	return va.pre > vb.pre
}
