//go:build !windows

package app

import (
	"os"
	"path/filepath"
)

// systemDownloadsDir is the user's Downloads folder.
func systemDownloadsDir() (string, error) {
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
