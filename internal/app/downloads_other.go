//go:build !windows

package app

import (
	"os"
	"path/filepath"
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
	for _, name := range []string{"Downloads", "下载"} {
		p := filepath.Join(home, name)
		if st, err := os.Stat(p); err == nil && st.IsDir() {
			return p, nil
		}
	}
	d := filepath.Join(home, "Downloads")
	if err := os.MkdirAll(d, 0o755); err != nil {
		return "", err
	}
	return d, nil
}
