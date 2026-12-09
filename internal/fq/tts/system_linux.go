// Copyright 2026 MyDouyin Authors
// SPDX-License-Identifier: Apache-2.0

//go:build linux

package tts

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"unicode"
)

// errEspeakMissing is returned when no offline synthesizer is installed. The
// message is user-facing because the reader bar shows it verbatim.
var errEspeakMissing = errors.New("tts: 未找到离线语音引擎，请先安装 espeak-ng（Arch/CachyOS: sudo pacman -S espeak-ng，Debian/Ubuntu: sudo apt install espeak-ng）")

// SystemProvider synthesizes speech offline on Linux through espeak-ng (or the
// legacy espeak binary).
type SystemProvider struct{}

// NewSystemProvider returns the Linux offline system TTS provider.
func NewSystemProvider() *SystemProvider {
	return &SystemProvider{}
}

func (p *SystemProvider) ID() string { return ProviderSystem }

func espeakBin() (string, error) {
	for _, name := range []string{"espeak-ng", "espeak"} {
		if path, err := exec.LookPath(name); err == nil {
			return path, nil
		}
	}
	// Desktop-launched apps do not always inherit ~/.local/bin, where a
	// user-level install lands.
	var dirs []string
	if home, err := os.UserHomeDir(); err == nil {
		dirs = append(dirs, home+"/.local/bin")
	}
	dirs = append(dirs, "/usr/local/bin", "/usr/bin")
	for _, dir := range dirs {
		for _, name := range []string{"espeak-ng", "espeak"} {
			path := dir + "/" + name
			if info, err := os.Stat(path); err == nil && !info.IsDir() && info.Mode()&0o111 != 0 {
				return path, nil
			}
		}
	}
	return "", errEspeakMissing
}

func (p *SystemProvider) ListVoices(ctx context.Context) ([]Voice, error) {
	bin, err := espeakBin()
	if err != nil {
		return nil, err
	}
	var stdout, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, bin, "--voices")
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		detail := strings.TrimSpace(stderr.String())
		if detail != "" {
			return nil, fmt.Errorf("tts: list espeak voices: %s", detail)
		}
		return nil, fmt.Errorf("tts: list espeak voices: %w", err)
	}
	return parseEspeakVoices(stdout.String()), nil
}

func (p *SystemProvider) Synthesize(ctx context.Context, text string, voice string) (AudioClip, error) {
	norm := NormalizeText(text)
	if norm == "" {
		return AudioClip{}, ErrEmptyText
	}
	bin, err := espeakBin()
	if err != nil {
		return AudioClip{}, err
	}
	tmp, err := os.CreateTemp("", "mydouyin-tts-*.wav")
	if err != nil {
		return AudioClip{}, fmt.Errorf("tts: create temp wav: %w", err)
	}
	tmpPath := tmp.Name()
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return AudioClip{}, err
	}
	defer func() { _ = os.Remove(tmpPath) }()

	v := strings.TrimSpace(voice)
	if v == "" {
		// espeak-ng defaults to English; pick Mandarin for Chinese paragraphs so
		// the "follow system default" option stays usable for Chinese books.
		if containsHan(norm) {
			v = "cmn"
		}
	}
	args := make([]string, 0, 6)
	if v != "" {
		args = append(args, "-v", v)
	}
	// Read the whole text from stdin (`--stdin`) so punctuation, quotes or
	// length never hit argv limits or shell parsing.
	args = append(args, "-w", tmpPath, "--stdin")

	var stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Stdin = strings.NewReader(norm)
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return AudioClip{}, ctx.Err()
		}
		detail := strings.TrimSpace(stderr.String())
		lower := strings.ToLower(detail)
		if strings.Contains(lower, "voice") &&
			(strings.Contains(lower, "not found") || strings.Contains(lower, "not exist") || strings.Contains(lower, "unknown")) {
			return AudioClip{}, fmt.Errorf("%w: %s", ErrVoiceNotFound, v)
		}
		if detail != "" {
			return AudioClip{}, fmt.Errorf("tts: espeak failed: %s", detail)
		}
		return AudioClip{}, fmt.Errorf("tts: espeak failed: %w", err)
	}
	data, err := os.ReadFile(tmpPath)
	if err != nil {
		return AudioClip{}, fmt.Errorf("tts: read synthesized wav: %w", err)
	}
	if len(data) == 0 {
		return AudioClip{}, fmt.Errorf("tts: espeak produced empty audio")
	}
	return AudioClip{Data: data, Format: FormatWAV}, nil
}

// parseEspeakVoices parses `espeak-ng --voices` output. Each data line looks
// like ` 5  cmn            M  Mandarin (Chinese)   zh`; only the language code
// column is stable, and it doubles as the value accepted by `-v`.
func parseEspeakVoices(raw string) []Voice {
	lines := strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n")
	seen := make(map[string]bool, len(lines))
	out := make([]Voice, 0, len(lines))
	for _, line := range lines {
		fields := strings.Fields(line)
		if len(fields) < 2 || fields[0] == "Pty" {
			continue
		}
		code := fields[1]
		if code == "" || code == "Language" || strings.HasPrefix(code, "-") {
			continue
		}
		if seen[code] {
			continue
		}
		seen[code] = true
		out = append(out, Voice{
			ID:   code,
			Name: espeakVoiceName(code),
			Lang: espeakVoiceLang(code),
		})
	}
	SortVoices(out)
	return out
}

func espeakVoiceName(code string) string {
	switch {
	case code == "cmn":
		return "普通话"
	case strings.HasPrefix(code, "cmn-"):
		return "普通话（变体）"
	case code == "yue":
		return "粤语"
	case code == "zh":
		return "中文"
	case code == "en":
		return "英语"
	case code == "ja":
		return "日语"
	case code == "ko":
		return "韩语"
	case code == "ru":
		return "俄语"
	case code == "fr":
		return "法语"
	case code == "de":
		return "德语"
	case code == "es":
		return "西班牙语"
	default:
		return code
	}
}

// espeakVoiceLang normalizes espeak language codes into BCP-47-ish tags so
// SortVoices keeps Chinese voices at the top of the picker.
func espeakVoiceLang(code string) string {
	switch {
	case code == "cmn" || code == "zh":
		return "zh-CN"
	case strings.HasPrefix(code, "cmn-"):
		return "zh-CN"
	case code == "yue":
		return "zh-HK"
	case strings.HasPrefix(code, "zh-"):
		return code
	default:
		return code
	}
}

func containsHan(s string) bool {
	for _, r := range s {
		if unicode.Is(unicode.Han, r) {
			return true
		}
	}
	return false
}
