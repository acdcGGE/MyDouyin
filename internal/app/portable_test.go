package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo"
)

func TestPortablePathsBootstrapAndRedirects(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("WEBVIEW2_USER_DATA_FOLDER", "")

	exeDir := t.TempDir()
	if resolved, err := filepath.EvalSymlinks(exeDir); err == nil {
		exeDir = resolved
	}
	fakeExe := filepath.Join(exeDir, "MyDouyin")
	if err := os.WriteFile(fakeExe, []byte("bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	flagPath := filepath.Join(exeDir, portableFlagFileName)
	if err := os.WriteFile(flagPath, []byte("portable=1\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	origExe := portableExecutablePath
	origSetPath := portableSetMygoPath
	origState := portableState.Load()
	t.Cleanup(func() {
		portableExecutablePath = origExe
		portableSetMygoPath = origSetPath
		portableState.Store(origState)
	})

	portableExecutablePath = func() (string, error) { return fakeExe, nil }
	setPaths := map[mygo.PathName]string{}
	portableSetMygoPath = func(name mygo.PathName, path string) {
		setPaths[name] = path
	}

	st := initPortablePaths()
	if !st.active {
		t.Fatalf("expected portable mode active, got %+v", st)
	}
	wantData := filepath.Join(exeDir, portableDataDirName)
	if st.dataDir != wantData {
		t.Fatalf("dataDir = %q, want %q", st.dataDir, wantData)
	}
	if got := settingsFile(); got != filepath.Join(wantData, "config", "Douyin", "settings.json") {
		t.Fatalf("settingsFile() = %q", got)
	}
	if got, err := appUserCacheDir(); err != nil || got != filepath.Join(wantData, "cache") {
		t.Fatalf("appUserCacheDir() = %q, %v", got, err)
	}
	if setPaths[mygo.PathUserData] != filepath.Join(wantData, "userdata") {
		t.Fatalf("PathUserData = %q", setPaths[mygo.PathUserData])
	}
	if setPaths[mygo.PathCache] != filepath.Join(wantData, "cache") {
		t.Fatalf("PathCache = %q", setPaths[mygo.PathCache])
	}
	if setPaths[mygo.PathLogs] != filepath.Join(wantData, "logs") {
		t.Fatalf("PathLogs = %q", setPaths[mygo.PathLogs])
	}
	if got := os.Getenv("WEBVIEW2_USER_DATA_FOLDER"); got != filepath.Join(wantData, "WebView2") {
		t.Fatalf("WEBVIEW2_USER_DATA_FOLDER = %q", got)
	}
}

func TestPortableMacAppBundleAnchorAndReadOnlyGuard(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	parent := t.TempDir()
	if resolved, err := filepath.EvalSymlinks(parent); err == nil {
		parent = resolved
	}
	bundleExe := filepath.Join(parent, "MyDouyin.app", "Contents", "MacOS", "MyDouyin")
	if err := os.MkdirAll(filepath.Dir(bundleExe), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bundleExe, []byte("bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := portableAnchorDir(bundleExe); got != parent {
		t.Fatalf("portableAnchorDir(macOS bundle) = %q, want %q", got, parent)
	}

	for _, ro := range []string{
		"/Applications",
		"/Applications/MyDouyin",
		"/usr/local/bin",
		`C:\Program Files\MyDouyin`,
		`C:\Program Files (x86)\MyDouyin`,
	} {
		if !isReadOnlyInstallDir(ro) {
			t.Fatalf("expected %q to be treated as read-only install dir", ro)
		}
	}

	origExe := portableExecutablePath
	origState := portableState.Load()
	t.Cleanup(func() {
		portableExecutablePath = origExe
		portableState.Store(origState)
	})
	portableExecutablePath = func() (string, error) {
		return "/Applications/MyDouyin.app/Contents/MacOS/MyDouyin", nil
	}
	if st := initPortablePaths(); st.active {
		t.Fatalf("portable mode must not activate under /Applications: %+v", st)
	}
	if msg, err := setPortableModeFlag(true); err == nil || !strings.Contains(msg, "只读目录") {
		t.Fatalf("expected read-only refusal, got msg=%q err=%v", msg, err)
	}
}

func TestPortableModeFlagToggle(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	exeDir := t.TempDir()
	if resolved, err := filepath.EvalSymlinks(exeDir); err == nil {
		exeDir = resolved
	}
	fakeExe := filepath.Join(exeDir, "MyDouyin")
	if err := os.WriteFile(fakeExe, []byte("bin"), 0o755); err != nil {
		t.Fatal(err)
	}

	origExe := portableExecutablePath
	origState := portableState.Load()
	t.Cleanup(func() {
		portableExecutablePath = origExe
		portableState.Store(origState)
	})
	portableExecutablePath = func() (string, error) { return fakeExe, nil }
	portableState.Store(nil)

	msg, err := setPortableModeFlag(true)
	if err != nil {
		t.Fatalf("enable portable mode: %v (%s)", err, msg)
	}
	if !onDiskFile(filepath.Join(exeDir, portableFlagFileName)) {
		t.Fatal("expected portable.flag created")
	}
	msg, err = setPortableModeFlag(false)
	if err != nil {
		t.Fatalf("disable portable mode: %v (%s)", err, msg)
	}
	if onDiskFile(filepath.Join(exeDir, portableFlagFileName)) {
		t.Fatal("expected portable.flag removed")
	}
}
