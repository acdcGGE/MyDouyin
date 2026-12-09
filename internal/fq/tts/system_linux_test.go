// Copyright 2026 MyDouyin Authors
// SPDX-License-Identifier: Apache-2.0

//go:build linux

package tts

import (
	"context"
	"testing"
	"time"
)

func TestParseEspeakVoices(t *testing.T) {
	raw := "" +
		"Pty Language       Age/Gender VoiceName          File                 Other Languages\n" +
		" 5  af              --/M      Afrikaans          gmw/af\n" +
		" 5  cmn             --/M      Mandarin (Chinese) zii/cmn\n" +
		" 5  cmn-latn-pinyin --/M      Mandarin (Pinyin)  zii/cmn-latn-pinyin\n" +
		" 5  yue             --/M      Cantonese          zii/yue\n" +
		" 5  en              --/M      English            gmw/en\n"
	voices := parseEspeakVoices(raw)
	if len(voices) != 5 {
		t.Fatalf("got %d voices, want 5: %+v", len(voices), voices)
	}
	if voices[0].ID != "cmn" || voices[0].Lang != "zh-CN" {
		t.Fatalf("first voice = %+v, want cmn/zh-CN", voices[0])
	}
	if voices[1].ID != "cmn-latn-pinyin" {
		t.Fatalf("second voice = %+v, want cmn-latn-pinyin", voices[1])
	}
	if voices[2].ID != "yue" {
		t.Fatalf("third voice = %+v, want yue", voices[2])
	}
}

func TestSystemProviderSynthesize(t *testing.T) {
	if _, err := espeakBin(); err != nil {
		t.Skip(err)
	}
	prov := NewSystemProvider()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	clip, err := prov.Synthesize(ctx, "你好，世界。", "cmn")
	if err != nil {
		t.Fatalf("synthesize: %v", err)
	}
	if clip.Format != FormatWAV {
		t.Fatalf("format = %q, want %q", clip.Format, FormatWAV)
	}
	if len(clip.Data) <= 44 {
		t.Fatalf("audio = %d bytes, want more than a bare wav header", len(clip.Data))
	}
}
