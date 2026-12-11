package images

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
)

// find7z returns the 7-Zip binary (7zz from 7-zip.org, 7z from distro packages).
func find7z() string {
	for _, n := range []string{"7zz", "7z"} {
		if p, err := exec.LookPath(n); err == nil {
			return p
		}
	}
	return ""
}

// list returns all paths inside an archive or ISO. typ forces a format
// ("udf"): Windows ISOs are UDF with an ISO9660 stub that only has a README,
// and 7-Zip picks the view by file extension.
func list(ctx context.Context, sz, iso, typ string) ([]string, error) {
	args := []string{"l", "-slt", "-ba"}
	if typ != "" {
		args = append(args, "-t"+typ)
	}
	out, err := exec.CommandContext(ctx, sz, append(args, iso)...).Output()
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			return nil, fmt.Errorf("7-Zip cannot read the file (%s)", lastLine(string(ee.Stderr)))
		}
		return nil, err
	}
	var paths []string
	sc := bufio.NewScanner(bytes.NewReader(out))
	sc.Buffer(make([]byte, 64*1024), 1<<20)
	for sc.Scan() {
		if p, ok := strings.CutPrefix(sc.Text(), "Path = "); ok {
			paths = append(paths, strings.ReplaceAll(p, "\\", "/"))
		}
	}
	if len(paths) == 0 {
		return nil, errors.New("no files found in the image")
	}
	return paths, nil
}

var pctRe = regexp.MustCompile(`(\d{1,3})%`)

// extract unpacks iso into dir (only the given files, if any) and reports
// progress (0..100).
func extract(ctx context.Context, sz, iso, typ, dir string, files []string, progress func(float64)) error {
	args := []string{"x", "-y", "-bsp1", "-bso0", "-bse2", "-o" + dir}
	if typ != "" {
		args = append(args, "-t"+typ)
	}
	args = append(append(args, iso), files...)
	cmd := exec.CommandContext(ctx, sz, args...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return err
	}
	buf := make([]byte, 4096)
	for {
		n, rerr := stdout.Read(buf)
		if n > 0 {
			if m := pctRe.FindAllSubmatch(buf[:n], -1); len(m) > 0 {
				if v, err := strconv.Atoi(string(m[len(m)-1][1])); err == nil && progress != nil {
					progress(float64(v))
				}
			}
		}
		if rerr != nil {
			if rerr != io.EOF {
				_ = cmd.Process.Kill()
			}
			break
		}
	}
	if err := cmd.Wait(); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("7-Zip: %s", lastLine(stderr.String()))
	}
	return nil
}

func lastLine(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if l := strings.TrimSpace(lines[i]); l != "" {
			return l
		}
	}
	return "unknown error"
}
