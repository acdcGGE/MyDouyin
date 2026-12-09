// Copyright 2026 MyDouyin Authors
// SPDX-License-Identifier: Apache-2.0

package tts

import (
	"bytes"
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"
)

const (
	DefaultAzureMaxBytes = 32 << 20 // 32 MiB
	DefaultAzureTimeout  = 60 * time.Second
	maxAzureErrorBytes   = 4 << 10
)

// azureRegionPattern keeps the endpoint host fixed: a region is a bare Azure
// region identifier such as "eastasia" or "chinaeast2", never a host name.
var azureRegionPattern = regexp.MustCompile(`^[a-z0-9]+$`)

// azureVoicePattern accepts Azure neural voice names such as
// "zh-CN-XiaoxiaoNeural" and "zh-CN-liaoning-XiaobeiNeural".
var azureVoicePattern = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

// azureVoices is the offline catalogue of common Azure neural voices. Azure
// has no public voice-list endpoint for the REST API, so the picker ships a
// curated list; any other voice name can still be typed in.
var azureVoices = []Voice{
	{ID: "zh-CN-XiaoxiaoNeural", Name: "晓晓（女声，通用）", Lang: "zh-CN"},
	{ID: "zh-CN-XiaoyiNeural", Name: "晓伊（女声，活泼）", Lang: "zh-CN"},
	{ID: "zh-CN-YunxiNeural", Name: "云希（男声，阳光）", Lang: "zh-CN"},
	{ID: "zh-CN-YunjianNeural", Name: "云健（男声，浑厚）", Lang: "zh-CN"},
	{ID: "zh-CN-YunxiaNeural", Name: "云夏（男声，少年）", Lang: "zh-CN"},
	{ID: "zh-CN-YunyangNeural", Name: "云扬（男声，新闻）", Lang: "zh-CN"},
	{ID: "zh-CN-liaoning-XiaobeiNeural", Name: "晓北（女声，东北）", Lang: "zh-CN"},
	{ID: "zh-CN-shaanxi-XiaoniNeural", Name: "晓妮（女声，陕西）", Lang: "zh-CN"},
	{ID: "zh-HK-HiuGaaiNeural", Name: "曉佳（女声，粤语）", Lang: "zh-HK"},
	{ID: "zh-HK-HiuMaanNeural", Name: "曉曼（女声，粤语）", Lang: "zh-HK"},
	{ID: "zh-HK-WanLungNeural", Name: "雲龍（男声，粤语）", Lang: "zh-HK"},
	{ID: "zh-TW-HsiaoChenNeural", Name: "曉臻（女声，台湾）", Lang: "zh-TW"},
	{ID: "zh-TW-HsiaoYuNeural", Name: "曉雨（女声，台湾）", Lang: "zh-TW"},
	{ID: "zh-TW-YunJheNeural", Name: "雲哲（男声，台湾）", Lang: "zh-TW"},
	{ID: "en-US-JennyNeural", Name: "Jenny（女声）", Lang: "en-US"},
	{ID: "en-US-AriaNeural", Name: "Aria（女声）", Lang: "en-US"},
	{ID: "en-US-GuyNeural", Name: "Guy（男声）", Lang: "en-US"},
	{ID: "ja-JP-NanamiNeural", Name: "七海（女声）", Lang: "ja-JP"},
	{ID: "ko-KR-SunHiNeural", Name: "善熙（女声）", Lang: "ko-KR"},
}

// AzureVoices returns the curated Azure voice catalogue, Chinese first.
func AzureVoices() []Voice {
	out := make([]Voice, len(azureVoices))
	copy(out, azureVoices)
	SortVoices(out)
	return out
}

// AzureConfig configures Microsoft Azure Speech (Cognitive Services) TTS.
type AzureConfig struct {
	Region     string
	Key        string `json:"-"` // never serialize into settings.json
	Voice      string
	Format     string // "mp3" (default) or "wav"
	MaxBytes   int64
	Timeout    time.Duration
	HTTPClient *http.Client
}

// AzureProvider implements Provider against the Azure Speech REST endpoint.
type AzureProvider struct {
	cfg AzureConfig
}

// NewAzureProvider builds an Azure Speech TTS provider.
func NewAzureProvider(cfg AzureConfig) *AzureProvider {
	return &AzureProvider{cfg: cfg}
}

func (p *AzureProvider) ID() string { return ProviderAzure }

func (p *AzureProvider) ListVoices(context.Context) ([]Voice, error) {
	return AzureVoices(), nil
}

func (p *AzureProvider) format() string {
	if strings.EqualFold(strings.TrimSpace(p.cfg.Format), FormatWAV) {
		return FormatWAV
	}
	return DefaultAzureFormat
}

func (p *AzureProvider) outputFormat() string {
	if p.format() == FormatWAV {
		return "riff-24khz-16bit-mono-pcm"
	}
	return "audio-24khz-48kbitrate-mono-mp3"
}

func (p *AzureProvider) endpoint() (string, error) {
	region := strings.ToLower(strings.TrimSpace(p.cfg.Region))
	if !azureRegionPattern.MatchString(region) {
		return "", fmt.Errorf("%w: invalid Azure region %q (expected e.g. eastasia)", ErrInvalidConfig, p.cfg.Region)
	}
	return fmt.Sprintf("https://%s.tts.speech.microsoft.com/cognitiveservices/v1", region), nil
}

func (p *AzureProvider) voice(override string) (string, error) {
	v := strings.TrimSpace(override)
	if v == "" {
		v = strings.TrimSpace(p.cfg.Voice)
	}
	if v == "" {
		v = DefaultAzureVoice
	}
	if !azureVoicePattern.MatchString(v) {
		return "", fmt.Errorf("%w: invalid Azure voice %q", ErrInvalidConfig, v)
	}
	return v, nil
}

func azureLang(voice string) string {
	parts := strings.Split(voice, "-")
	if len(parts) >= 2 {
		return parts[0] + "-" + parts[1]
	}
	return "zh-CN"
}

func buildAzureSSML(voice, text string) []byte {
	var body bytes.Buffer
	body.WriteString(`<speak version="1.0" xmlns="http://www.w3.org/2001/10/synthesis" xml:lang="`)
	_ = xml.EscapeText(&body, []byte(azureLang(voice)))
	body.WriteString(`"><voice name="`)
	_ = xml.EscapeText(&body, []byte(voice))
	body.WriteString(`">`)
	_ = xml.EscapeText(&body, []byte(text))
	body.WriteString(`</voice></speak>`)
	return body.Bytes()
}

func (p *AzureProvider) Synthesize(ctx context.Context, text string, voice string) (AudioClip, error) {
	norm := NormalizeText(text)
	if norm == "" {
		return AudioClip{}, ErrEmptyText
	}
	key := strings.TrimSpace(p.cfg.Key)
	if key == "" {
		return AudioClip{}, fmt.Errorf("%w: Azure subscription key is empty", ErrInvalidConfig)
	}
	endpoint, err := p.endpoint()
	if err != nil {
		return AudioClip{}, err
	}
	v, err := p.voice(voice)
	if err != nil {
		return AudioClip{}, err
	}

	maxBytes := p.cfg.MaxBytes
	if maxBytes <= 0 {
		maxBytes = DefaultAzureMaxBytes
	}
	timeout := p.cfg.Timeout
	if timeout <= 0 {
		timeout = DefaultAzureTimeout
	}
	client := p.cfg.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: timeout}
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(buildAzureSSML(v, norm)))
	if err != nil {
		return AudioClip{}, fmt.Errorf("tts: build azure request: %w", err)
	}
	req.Header.Set("Ocp-Apim-Subscription-Key", key)
	req.Header.Set("Content-Type", "application/ssml+xml; charset=utf-8")
	req.Header.Set("X-Microsoft-OutputFormat", p.outputFormat())
	req.Header.Set("User-Agent", "MyDouyin-TTS/1.0")

	resp, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return AudioClip{}, ctx.Err()
		}
		return AudioClip{}, fmt.Errorf("tts: azure request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		detail, _ := io.ReadAll(io.LimitReader(resp.Body, maxAzureErrorBytes))
		msg := strings.TrimSpace(string(detail))
		switch resp.StatusCode {
		case http.StatusUnauthorized:
			return AudioClip{}, fmt.Errorf("tts: Azure 订阅 Key 无效或已过期（HTTP 401）")
		case http.StatusForbidden:
			return AudioClip{}, fmt.Errorf("tts: Azure 区域与 Key 不匹配，或未开通语音服务（HTTP 403）")
		case http.StatusTooManyRequests:
			return AudioClip{}, fmt.Errorf("tts: Azure 请求过于频繁，请稍后再试（HTTP 429）")
		}
		if msg != "" {
			return AudioClip{}, fmt.Errorf("tts: azure speech failed: HTTP %d: %s", resp.StatusCode, msg)
		}
		return AudioClip{}, fmt.Errorf("tts: azure speech failed: HTTP %d", resp.StatusCode)
	}

	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		return AudioClip{}, fmt.Errorf("tts: read azure audio: %w", err)
	}
	if int64(len(data)) > maxBytes {
		return AudioClip{}, ErrPayloadTooLarge
	}
	if len(data) == 0 {
		return AudioClip{}, fmt.Errorf("tts: azure produced empty audio")
	}
	return AudioClip{Data: data, Format: p.format()}, nil
}
