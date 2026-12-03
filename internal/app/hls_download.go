package app

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// downloadHLS saves an HLS playlist's media to dst as one file: its segments
// are fetched in order and joined, which plays back as a plain .ts stream.
// progress hears bytes written so far; a playlist states no total, so total
// is always -1.
func downloadHLS(client *http.Client, headers map[string]string, playlistURL, dst string, progress func(done, total int64)) error {
	if client == nil {
		client = http.DefaultClient
	}
	segments, err := hlsSegments(client, headers, playlistURL, 0)
	if err != nil {
		return err
	}
	if len(segments) == 0 {
		return errors.New("播放列表里没有可下载的分片")
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	part := dst + ".part"
	f, err := os.Create(part)
	if err != nil {
		return err
	}
	fail := func(err error) error {
		f.Close()
		os.Remove(part)
		return err
	}
	buf := make([]byte, 64*1024)
	var done, last int64 = 0, -1
	for _, seg := range segments {
		req, err := http.NewRequest(http.MethodGet, seg, nil)
		if err != nil {
			return fail(err)
		}
		for k, v := range headers {
			if strings.TrimSpace(k) != "" {
				req.Header.Set(k, v)
			}
		}
		resp, err := client.Do(req)
		if err != nil {
			return fail(err)
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			resp.Body.Close()
			return fail(fmt.Errorf("download: HTTP %d %s", resp.StatusCode, resp.Status))
		}
		for {
			n, rerr := resp.Body.Read(buf)
			if n > 0 {
				if _, werr := f.Write(buf[:n]); werr != nil {
					resp.Body.Close()
					return fail(werr)
				}
				done += int64(n)
				if progress != nil && (last < 0 || done-last >= 512*1024) {
					last = done
					progress(done, -1)
				}
			}
			if rerr == io.EOF {
				break
			}
			if rerr != nil {
				resp.Body.Close()
				return fail(rerr)
			}
		}
		resp.Body.Close()
	}
	if err := f.Close(); err != nil {
		os.Remove(part)
		return err
	}
	return os.Rename(part, dst)
}

// hlsSegments returns a media playlist's segment URLs, following a master
// playlist's first variant.
func hlsSegments(client *http.Client, headers map[string]string, playlistURL string, depth int) ([]string, error) {
	if depth > 3 {
		return nil, errors.New("m3u8 播放列表嵌套过深")
	}
	raw, err := hlsGet(client, headers, playlistURL)
	if err != nil {
		return nil, err
	}
	text := string(raw)
	if !strings.Contains(text, "#EXTM3U") {
		return nil, errors.New("不是 m3u8 播放列表")
	}
	base, err := url.Parse(playlistURL)
	if err != nil {
		return nil, err
	}
	var segments []string
	variant, expectVariant := "", false
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "#") {
			if strings.HasPrefix(line, "#EXT-X-STREAM-INF") {
				expectVariant = true
			}
			continue
		}
		ref, err := url.Parse(line)
		if err != nil {
			continue
		}
		full := base.ResolveReference(ref).String()
		if expectVariant {
			variant, expectVariant = full, false
			continue
		}
		segments = append(segments, full)
	}
	if variant != "" {
		return hlsSegments(client, headers, variant, depth+1)
	}
	return segments, nil
}

func hlsGet(client *http.Client, headers map[string]string, rawURL string) ([]byte, error) {
	req, err := http.NewRequest(http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	for k, v := range headers {
		if strings.TrimSpace(k) != "" {
			req.Header.Set(k, v)
		}
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("playlist: HTTP %d %s", resp.StatusCode, resp.Status)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 8<<20))
}
