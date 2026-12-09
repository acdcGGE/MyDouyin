// Copyright 2026 MyDouyin Authors
// SPDX-License-Identifier: Apache-2.0

//go:build linux || darwin

package tts

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPiperProviderRunsCLIWithModelAndDataDir(t *testing.T) {
	dir := t.TempDir()
	argsFile := filepath.Join(dir, "args.txt")
	bin := filepath.Join(dir, "piper")
	script := `#!/bin/sh
: > "$PIPER_TEST_ARGS"
for a in "$@"; do printf '%s\n' "$a" >> "$PIPER_TEST_ARGS"; done
out=""
prev=""
for a in "$@"; do
  if [ "$prev" = "-f" ]; then out="$a"; fi
  prev="$a"
done
cat >/dev/null
printf 'RIFFxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxWAVE' > "$out"
`
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatalf("write fake piper: %v", err)
	}
	t.Setenv("PIPER_TEST_ARGS", argsFile)

	p := NewPiperProvider(PiperConfig{Bin: bin, Model: "zh_CN-huayan-medium", DataDir: "/tmp/voices"})
	clip, err := p.Synthesize(context.Background(), "  你好，  世界。 ", "")
	if err != nil {
		t.Fatalf("Synthesize: %v", err)
	}
	if clip.Format != FormatWAV || len(clip.Data) <= 44 || !strings.HasPrefix(string(clip.Data), "RIFF") {
		t.Fatalf("unexpected clip: fmt=%q len=%d", clip.Format, len(clip.Data))
	}
	raw, err := os.ReadFile(argsFile)
	if err != nil {
		t.Fatalf("read args: %v", err)
	}
	args := strings.Split(strings.TrimSpace(string(raw)), "\n")
	joined := strings.Join(args, " ")
	if !strings.Contains(joined, "-m zh_CN-huayan-medium") {
		t.Errorf("model arg missing: %q", joined)
	}
	if !strings.Contains(joined, "--data-dir /tmp/voices") {
		t.Errorf("data-dir arg missing: %q", joined)
	}
	if !strings.Contains(joined, "--extra-models-dir /tmp/voices") {
		t.Errorf("extra-models-dir arg missing: %q", joined)
	}
	if !strings.Contains(joined, "-f ") {
		t.Errorf("output arg missing: %q", joined)
	}
}

func TestPiperProviderRequiresModel(t *testing.T) {
	p := NewPiperProvider(PiperConfig{Bin: "/bin/false"})
	if _, err := p.Synthesize(context.Background(), "hi", ""); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("empty model: %v", err)
	}
}

func TestExpandHome(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip(err)
	}
	if got := expandHome("~/piper"); got != filepath.Join(home, "piper") {
		t.Fatalf("expandHome = %q", got)
	}
	if got := expandHome("~"); got != home {
		t.Fatalf("expandHome(~) = %q", got)
	}
	if got := expandHome("/abs/path"); got != "/abs/path" {
		t.Fatalf("expandHome(abs) = %q", got)
	}
}
