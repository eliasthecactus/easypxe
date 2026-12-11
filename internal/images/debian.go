package images

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// DebianMirror is where netboot files come from.
var DebianMirror = "https://deb.debian.org/debian"

// fetchDebian downloads linux + initrd.gz of the netboot installer and checks
// them against the release's SHA256SUMS.
func (m *Manager) fetchDebian(ctx context.Context, id, release, dir string) error {
	files := []string{"netboot/debian-installer/amd64/linux", "netboot/debian-installer/amd64/initrd.gz", debianShim}
	return m.fetchDebianFiles(ctx, id, release, dir, files)
}

// fetchDebianFiles downloads files of the netboot installer into dir.
func (m *Manager) fetchDebianFiles(ctx context.Context, id, release, dir string, files []string) error {
	base := fmt.Sprintf("%s/dists/%s/main/installer-amd64/current/images/", DebianMirror, release)
	m.setProgress(id, "download", 0)
	sums, err := m.get(ctx, base+"SHA256SUMS")
	if err != nil {
		return err
	}
	want := map[string]string{}
	sc := bufio.NewScanner(strings.NewReader(string(sums)))
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) == 2 {
			want[strings.TrimPrefix(f[1], "./")] = f[0]
		}
	}
	for n, f := range files {
		b, err := m.get(ctx, base+f)
		if err != nil {
			return err
		}
		if w := want[f]; w == "" || w != sha256Hex(b) {
			return fmt.Errorf("checksum mismatch for %s", f)
		}
		if err := os.WriteFile(filepath.Join(dir, filepath.Base(f)), b, 0o644); err != nil {
			return err
		}
		m.setProgress(id, "download", float64(n+1)*100/float64(len(files)))
	}
	return nil
}

func (m *Manager) get(ctx context.Context, u string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "easypxe")
	resp, err := m.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("download: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download %s: %s", u, resp.Status)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 512<<20))
}
