//go:build !windows

package app

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// downloadsDir is the user's Downloads folder. It honors XDG_DOWNLOAD_DIR
// first (freedesktop.org's per-user downloads folder, which many desktop
// environments set to ~/下载 on CJK locales), then falls back to ~/Downloads
// or ~/下载 whichever exists, and creates ~/Downloads if none do. A variable
// so tests can point it at a temp dir instead of the real one.
var downloadsDir = func() (string, error) {
	if d := os.Getenv("XDG_DOWNLOAD_DIR"); d != "" {
		if err := os.MkdirAll(d, 0o755); err == nil {
			return d, nil
		}
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	// Prefer whichever of ~/下载 or ~/Downloads already exists; do NOT
	// silently create ~/Downloads if the user already has a Chinese-named
	// downloads folder (# some locales create ~/下载 and never touch Downloads).
	for _, name := range []string{"下载", "Downloads"} {
		p := filepath.Join(home, name)
		if st, err := os.Stat(p); err == nil && st.IsDir() {
			return p, nil
		}
	}
	// Neither exists — fall back to ~/Downloads and create it.
	d := filepath.Join(home, "Downloads")
	if err := os.MkdirAll(d, 0o755); err != nil {
		return "", err
	}
	return d, nil
}

// downloadWithHeaders fetches url via client, writes it to dst, with headers
// applied and progress called periodically with (done bytes, total bytes;
// total is -1 when Content-Length is unknown). It overwrites dst only once
// the download completes, by writing to a .part sibling and renaming.
func downloadWithHeaders(client *http.Client, headers map[string]string, url, dst string, progress func(done, total int64)) error {
	if client == nil {
		client = http.DefaultClient
	}
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	for k, v := range headers {
		if strings.TrimSpace(k) != "" {
			req.Header.Set(k, v)
		}
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("download: HTTP %d %s", resp.StatusCode, resp.Status)
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	part := dst + ".part"
	f, err := os.Create(part)
	if err != nil {
		return err
	}
	var total int64 = -1
	if cl := resp.ContentLength; cl > 0 {
		total = cl
	}
	var done int64
	buf := make([]byte, 32*1024)
	lastProgress := int64(-1)
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if _, werr := f.Write(buf[:n]); werr != nil {
				f.Close()
				os.Remove(part)
				return werr
			}
			done += int64(n)
			if progress != nil {
				// throttle to ~100ms worth of data or 1% steps
				step := total / 100
				if step < 1024*1024 {
					step = 1024 * 256
				}
				if done-lastProgress >= step || total == -1 {
					lastProgress = done
					progress(done, total)
				}
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			f.Close()
			os.Remove(part)
			return rerr
		}
	}
	if err := f.Close(); err != nil {
		os.Remove(part)
		return err
	}
	return os.Rename(part, dst)
}
