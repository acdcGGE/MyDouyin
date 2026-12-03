package core

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"time"

	"douyin/internal/netproxy"
)

// imageReferer is the Referer each site's image CDN wants.
var imageReferer = map[Mode]string{
	ModeBili:   "https://www.bilibili.com/",
	ModeDouyin: "https://www.douyin.com/",
	ModeTikTok: "https://www.tiktok.com/",
}

const maxImageBytes = 12 << 20

var imageProxy netproxy.Resolver

// imageClient fetches covers the modes leave to the plain fetch, through
// the TV's overseas proxy for YouTube and TikTok.
var imageClient = &http.Client{Timeout: 20 * time.Second, Transport: netproxy.NewTransport(imageProxy.Proxy)}

// image is GET /api/v1/image: the mode fetches a cover it guards, else a
// plain GET with its site's Referer. Bytes pass through as they are (HEIC
// too: the TV decodes it); the TV's image loader caches them on disk.
func (c *Core) image(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	raw := q.Get("url")
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		writeError(w, errBadRequest("图片地址无效"))
		return
	}
	m, _ := parseMode(q.Get("source"))
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	if m != "" {
		if a, err := c.mode(m); err == nil {
			data, ct, ok, err := a.Image(ctx, raw)
			if err != nil {
				writeError(w, asError(err))
				return
			}
			if ok {
				writeImage(w, ct, data)
				return
			}
		}
	}
	_ = imageProxy.Set(c.env.settings.Get().ProxyURL)
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	req.Header.Set("User-Agent", "Mozilla/5.0 (Linux; Android 12) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36")
	if ref := imageReferer[m]; ref != "" {
		req.Header.Set("Referer", ref)
	}
	resp, err := imageClient.Do(req)
	if err != nil {
		writeError(w, ErrUpstream(err))
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		writeError(w, &Error{Status: http.StatusBadGateway, Code: "upstream", Message: "图片加载失败：" + resp.Status, Action: ActionRetry})
		return
	}
	w.Header().Set("Content-Type", resp.Header.Get("Content-Type"))
	w.Header().Set("Cache-Control", "private, max-age=86400")
	_, _ = io.Copy(w, io.LimitReader(resp.Body, maxImageBytes))
}

func writeImage(w http.ResponseWriter, ct string, data []byte) {
	if ct == "" {
		ct = http.DetectContentType(data)
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Cache-Control", "private, max-age=86400")
	_, _ = w.Write(data)
}
