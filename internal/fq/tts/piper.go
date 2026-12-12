// Copyright 2026 MyDouyin Authors
// SPDX-License-Identifier: Apache-2.0

package tts

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const (
	DefaultPiperMaxBytes = 64 << 20 // 64 MiB
	DefaultPiperTimeout  = 120 * time.Second
)

// errPiperMissing is user-facing: the reader bar shows it verbatim.
var errPiperMissing = errors.New("tts: 未找到 piper，请先安装（Arch/CachyOS: paru -S piper-tts；其他系统: pip install piper-tts）")

// PiperConfig configures a local Piper neural TTS voice.
type PiperConfig struct {
	Bin      string // optional executable; auto-detected when empty
	Model    string // voice name (with DataDir) or path to the .onnx model
	DataDir  string // optional --data-dir holding voice models
	MaxBytes int64
	Timeout  time.Duration
}

// PiperProvider implements Provider by running the piper CLI offline.
type PiperProvider struct {
	cfg PiperConfig
}

// NewPiperProvider builds a local Piper TTS provider.
func NewPiperProvider(cfg PiperConfig) *PiperProvider {
	return &PiperProvider{cfg: cfg}
}

func (p *PiperProvider) ID() string { return ProviderPiper }

// ListVoices returns nothing: Piper voices are model files the user installs,
// so the settings page takes a name or path instead of a picker.
func (p *PiperProvider) ListVoices(context.Context) ([]Voice, error) {
	return nil, nil
}

func (p *PiperProvider) command() ([]string, error) {
	if bin := expandHome(strings.TrimSpace(p.cfg.Bin)); bin != "" {
		return []string{bin}, nil
	}
	if path, err := exec.LookPath("piper"); err == nil {
		return []string{path}, nil
	}
	// pip installs the module even when the console script is not on PATH.
	if path, err := exec.LookPath("python3"); err == nil {
		return []string{path, "-m", "piper_tts"}, nil
	}
	return nil, errPiperMissing
}

func (p *PiperProvider) Synthesize(ctx context.Context, text string, voice string) (AudioClip, error) {
	norm := NormalizeText(text)
	if norm == "" {
		return AudioClip{}, ErrEmptyText
	}
	model := expandHome(strings.TrimSpace(p.cfg.Model))
	if model == "" {
		return AudioClip{}, fmt.Errorf("%w: Piper 模型未填写（推荐 %s）", ErrInvalidConfig, DefaultPiperVoice)
	}
	base, err := p.command()
	if err != nil {
		return AudioClip{}, err
	}
	tmp, err := os.CreateTemp("", "mydouyin-piper-*.wav")
	if err != nil {
		return AudioClip{}, fmt.Errorf("tts: create temp wav: %w", err)
	}
	tmpPath := tmp.Name()
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return AudioClip{}, err
	}
	defer func() { _ = os.Remove(tmpPath) }()

	args := append([]string{}, base[1:]...)
	args = append(args, "-m", model, "-f", tmpPath)
	if dir := expandHome(strings.TrimSpace(p.cfg.DataDir)); dir != "" {
		args = append(args, "--data-dir", dir)
		// Chinese voices fetch the g2pW model next to the voice, not in the
		// app's working directory (which may be read-only when launched from
		// a desktop menu).
		args = append(args, "--extra-models-dir", dir)
	}

	timeout := p.cfg.Timeout
	if timeout <= 0 {
		timeout = DefaultPiperTimeout
	}
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	var stderr bytes.Buffer
	cmd := exec.CommandContext(runCtx, base[0], args...)
	cmd.Stdin = strings.NewReader(norm)
	cmd.Stderr = &stderr
	// piper writes one WAV for the whole stdin stream, so one paragraph per run.
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return AudioClip{}, ctx.Err()
		}
		if runCtx.Err() != nil {
			return AudioClip{}, fmt.Errorf("tts: piper 合成超时（%s）", timeout)
		}
		detail := strings.TrimSpace(stderr.String())
		lower := strings.ToLower(detail)
		if strings.Contains(lower, "unable to find voice") || strings.Contains(lower, "no such file") {
			return AudioClip{}, fmt.Errorf("%w: %s", ErrVoiceNotFound, model)
		}
		if detail != "" {
			return AudioClip{}, fmt.Errorf("tts: piper failed: %s", detail)
		}
		return AudioClip{}, fmt.Errorf("tts: piper failed: %w", err)
	}
	data, err := os.ReadFile(tmpPath)
	if err != nil {
		return AudioClip{}, fmt.Errorf("tts: read synthesized wav: %w", err)
	}
	maxBytes := p.cfg.MaxBytes
	if maxBytes <= 0 {
		maxBytes = DefaultPiperMaxBytes
	}
	if int64(len(data)) > maxBytes {
		return AudioClip{}, ErrPayloadTooLarge
	}
	if len(data) <= 44 {
		return AudioClip{}, fmt.Errorf("tts: piper produced empty audio")
	}
	return AudioClip{Data: data, Format: FormatWAV}, nil
}

// expandHome resolves a leading "~" because config paths are passed to piper
// as argv, where the shell never expands them.
func expandHome(p string) string {
	if p != "~" && !strings.HasPrefix(p, "~/") {
		return p
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return p
	}
	if p == "~" {
		return home
	}
	return filepath.Join(home, p[2:])
}
