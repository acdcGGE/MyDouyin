// Copyright 2026 MyDouyin Authors
// SPDX-License-Identifier: Apache-2.0

package tts

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAzureProviderSSMLHeadersAndErrors(t *testing.T) {
	audio := []byte("ID3\x04\x00\x00fake-mp3")
	var gotPath, gotKey, gotOutFmt, gotAccept string
	var gotBody []byte

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotKey = r.Header.Get("Ocp-Apim-Subscription-Key")
		gotOutFmt = r.Header.Get("X-Microsoft-OutputFormat")
		gotAccept = r.Header.Get("Content-Type")
		gotBody, _ = io.ReadAll(r.Body)
		if strings.Contains(string(gotBody), "fail") {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "audio/mpeg")
		_, _ = w.Write(audio)
	}))
	defer srv.Close()

	// Point the provider at the test server by swapping the scheme+host: the
	// provider builds the endpoint from the region, so redirect with a client.
	p := NewAzureProvider(AzureConfig{
		Region:     "eastasia",
		Key:        "secret-key",
		Voice:      DefaultAzureVoice,
		Format:     FormatMP3,
		HTTPClient: rewriteTo(t, srv.URL),
	})

	clip, err := p.Synthesize(context.Background(), "你好 & <世界>", "zh-CN-YunxiNeural")
	if err != nil {
		t.Fatalf("Synthesize: %v", err)
	}
	if gotPath != "/cognitiveservices/v1" {
		t.Errorf("path = %q", gotPath)
	}
	if gotKey != "secret-key" {
		t.Errorf("key header = %q", gotKey)
	}
	if !strings.HasPrefix(gotAccept, "application/ssml+xml") {
		t.Errorf("content type = %q", gotAccept)
	}
	if gotOutFmt != "audio-24khz-48kbitrate-mono-mp3" {
		t.Errorf("output format = %q", gotOutFmt)
	}
	body := string(gotBody)
	if !strings.Contains(body, `name="zh-CN-YunxiNeural"`) {
		t.Errorf("ssml voice missing: %s", body)
	}
	if !strings.Contains(body, "你好 &amp; &lt;世界&gt;") {
		t.Errorf("ssml text not escaped: %s", body)
	}
	if clip.Format != FormatMP3 || !bytes.Equal(clip.Data, audio) {
		t.Errorf("clip fmt=%q len=%d", clip.Format, len(clip.Data))
	}

	// 401 is reported with a hint about the subscription key.
	if _, err := p.Synthesize(context.Background(), "fail", ""); err == nil || !strings.Contains(err.Error(), "401") {
		t.Fatalf("401 mapping: %v", err)
	}

	// Missing key is a config error, not an HTTP call.
	noKey := NewAzureProvider(AzureConfig{Region: "eastasia", HTTPClient: rewriteTo(t, srv.URL)})
	if _, err := noKey.Synthesize(context.Background(), "hi", ""); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("missing key: %v", err)
	}

	// A region that is not a bare identifier never reaches the network.
	badRegion := NewAzureProvider(AzureConfig{Region: "evil.example.com", Key: "k", HTTPClient: rewriteTo(t, srv.URL)})
	if _, err := badRegion.Synthesize(context.Background(), "hi", ""); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("bad region: %v", err)
	}
}

func TestAzureProviderVoicesChineseFirst(t *testing.T) {
	voices, err := NewAzureProvider(AzureConfig{}).ListVoices(context.Background())
	if err != nil {
		t.Fatalf("ListVoices: %v", err)
	}
	if len(voices) == 0 || voices[0].Lang != "zh-CN" {
		t.Fatalf("first voice = %+v, want zh-CN", voices[0])
	}
}

// rewriteTo returns a client that sends every request to the test server while
// keeping the original Host-independent path, so the provider's real endpoint
// construction is still exercised.
func rewriteTo(t *testing.T, target string) *http.Client {
	t.Helper()
	return &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		u, err := http.NewRequest(r.Method, target+r.URL.Path, r.Body)
		if err != nil {
			return nil, err
		}
		u.Header = r.Header.Clone()
		return http.DefaultTransport.RoundTrip(u)
	})}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
