package app

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"douyin/internal/acfun"
	"douyin/internal/dy"
	"douyin/internal/hg"
	"douyin/internal/media/mp4cenc"
	"github.com/egoist/mygo/ui"
)

// --- 人人视频 (rr) ---

func (a *app) rrDownload(rp *rrPlayer) {
	r := a.rr
	if r == nil || r.svc == nil || rp == nil {
		return
	}
	pb := rp.pb
	if strings.TrimSpace(pb.URL) == "" {
		a.toast = "没有可下载的视频地址"
		return
	}
	dir, err := downloadsDir()
	if err != nil {
		a.toast = "下载失败：" + err.Error()
		return
	}
	title := rrFirstNonEmpty(rp.detail.Drama.Title, rp.drama.Title)
	dst := filepath.Join(dir, fileName("人人", dy.Video{Author: title, ID: rp.drama.ID}))
	id := "rr-save:" + dst
	a.saveToasts = append(a.saveToasts, ui.Toast{ID: id, Title: tl("下载中…"), Timeout: -1})

	headers := rrPlayerMergeHeaders(r.svc.MediaHeaders(), pb.Headers)
	go func() {
		shown := ""
		err := downloadWithHeaders(r.svc.MediaClient(), headers, pb.URL, dst, func(done, total int64) {
			t := downloadProgress(done, total)
			if t != shown {
				shown = t
				a.post(func() {
					a.saveToasts = append(a.saveToasts, ui.Toast{ID: id, Title: tl(t), Timeout: -1})
				})
			}
		})
		a.post(func() {
			if err != nil {
				a.saveToasts = append(a.saveToasts, ui.Toast{ID: id, Title: tl("下载失败：" + err.Error())})
			} else {
				a.saveToasts = append(a.saveToasts, ui.Toast{ID: id, Title: tl("已存到 下载/" + filepath.Base(dst))})
			}
		})
	}()
}

// --- B站 (bili) ---

func (a *app) biliDownload(bp *biliPlayer) {
	b := a.bili
	if b == nil || b.svc == nil || bp == nil {
		return
	}
	pb := bp.pb
	// Prefer single-file durl when available (no demux needed).
	// Skip DASH-only videos because downloading just the video track loses audio.
	url := pb.DurlURL
	if url == "" && len(pb.DurlBackupURLs) > 0 {
		url = pb.DurlBackupURLs[0]
	}
	if url == "" {
		if pb.DASH != nil {
			a.toast = "B站分轨视频暂不支持直接下载（需合并音视频）"
			return
		}
		url = pb.URL
	}
	if strings.TrimSpace(url) == "" {
		a.toast = "没有可下载的视频地址"
		return
	}
	dir, err := downloadsDir()
	if err != nil {
		a.toast = "下载失败：" + err.Error()
		return
	}
	author := bp.video.Owner.Name
	if author == "" {
		author = bp.video.BVID
	}
	dst := filepath.Join(dir, fileName("B站", dy.Video{Author: author, ID: bp.video.BVID}))
	id := "bili-save:" + dst
	a.saveToasts = append(a.saveToasts, ui.Toast{ID: id, Title: tl("下载中…"), Timeout: -1})

	headers := map[string]string{
		"Referer":    "https://www.bilibili.com/",
		"User-Agent": "Mozilla/5.0",
	}
	for k, v := range pb.MediaHeaders {
		headers[k] = v
	}
	go func() {
		shown := ""
		err := downloadWithHeaders(b.svc.MediaClient(), headers, url, dst, func(done, total int64) {
			t := downloadProgress(done, total)
			if t != shown {
				shown = t
				a.post(func() {
					a.saveToasts = append(a.saveToasts, ui.Toast{ID: id, Title: tl(t), Timeout: -1})
				})
			}
		})
		a.post(func() {
			if err != nil {
				a.saveToasts = append(a.saveToasts, ui.Toast{ID: id, Title: tl("下载失败：" + err.Error())})
			} else {
				a.saveToasts = append(a.saveToasts, ui.Toast{ID: id, Title: tl("已存到 下载/" + filepath.Base(dst))})
			}
		})
	}()
}

// --- 红果短剧 (hg) ---

func (a *app) hgDownload(hp *hgPlayer) {
	h := a.hg
	if h == nil || h.svc == nil || hp == nil {
		return
	}
	pb := hp.pb
	if strings.TrimSpace(pb.AudioURL) != "" {
		a.toast = "分轨视频需要 ffmpeg 合并音视频轨，暂不支持"
		return
	}
	_, candidates := hg.SelectStream(pb, hp.quality, true)
	url := ""
	for _, c := range candidates {
		if strings.Contains(c, ".m3u8") {
			continue
		}
		url = c
		break
	}
	if url == "" {
		a.toast = "这个视频是 HLS 直播流，暂不支持直接下载"
		return
	}
	var aesKey []byte
	if pb.Protected {
		k, err := hg.DecodeKeyHex(pb.KeyHex)
		if err != nil {
			a.toast = "加密视频密钥无效：" + err.Error()
			return
		}
		aesKey = k
	}
	dir, err := downloadsDir()
	if err != nil {
		a.toast = "下载失败：" + err.Error()
		return
	}
	epNum := fmt.Sprintf("第%d集", hp.epIdx+1)
	title := hgFirstNonEmpty(hp.series.Title, epNum)
	dst := filepath.Join(dir, fileName("红果短剧", dy.Video{Author: title, ID: hp.series.ID + "-" + epNum}))
	id := "hg-save:" + dst
	label := "下载中…"
	if aesKey != nil {
		label = "下载并解密中…"
	}
	a.saveToasts = append(a.saveToasts, ui.Toast{ID: id, Title: tl(label), Timeout: -1})

	go func() {
		// Download to a temp file first (or to a .part next to dst), then
		// optionally decrypt in-memory before the final rename.
		tmpDst := dst + ".part"
		shown := ""
		err := downloadWithHeaders(h.svc.MediaClient(), nil, url, tmpDst, func(done, total int64) {
			t := downloadProgress(done, total)
			if t != shown {
				shown = t
				a.post(func() {
					a.saveToasts = append(a.saveToasts, ui.Toast{ID: id, Title: tl(t), Timeout: -1})
				})
			}
		})
		if err != nil {
			os.Remove(tmpDst)
			a.post(func() {
				a.saveToasts = append(a.saveToasts, ui.Toast{ID: id, Title: tl("下载失败：" + err.Error())})
			})
			return
		}
		// Optional AES-CTR + moov rebuild for Protected fMP4.
		if aesKey != nil {
			a.post(func() {
				a.saveToasts = append(a.saveToasts, ui.Toast{ID: id, Title: tl("解密中…"), Timeout: -1})
			})
			raw, rerr := os.ReadFile(tmpDst)
			if rerr != nil {
				os.Remove(tmpDst)
				a.post(func() {
					a.saveToasts = append(a.saveToasts, ui.Toast{ID: id, Title: tl("读取下载文件失败：" + rerr.Error())})
				})
				return
			}
			plain, derr := mp4cenc.DecryptMP4(raw, aesKey)
			if derr != nil {
				os.Remove(tmpDst)
				a.post(func() {
					a.saveToasts = append(a.saveToasts, ui.Toast{ID: id, Title: tl("解密失败：" + derr.Error())})
				})
				return
			}
			if werr := os.WriteFile(dst, plain, 0o644); werr != nil {
				os.Remove(tmpDst)
				a.post(func() {
					a.saveToasts = append(a.saveToasts, ui.Toast{ID: id, Title: tl("写入失败：" + werr.Error())})
				})
				return
			}
			os.Remove(tmpDst)
			a.post(func() {
				a.saveToasts = append(a.saveToasts, ui.Toast{ID: id, Title: tl("已存到 下载/" + filepath.Base(dst))})
			})
			return
		}
		if rerr := os.Rename(tmpDst, dst); rerr != nil {
			os.Remove(tmpDst)
			a.post(func() {
				a.saveToasts = append(a.saveToasts, ui.Toast{ID: id, Title: tl("重命名失败：" + rerr.Error())})
			})
			return
		}
		a.post(func() {
			a.saveToasts = append(a.saveToasts, ui.Toast{ID: id, Title: tl("已存到 下载/" + filepath.Base(dst))})
		})
	}()
}

// --- AcFun ---

// acfunDownload saves d's playing video to Downloads as a .ts file (or .mp4
// via ffmpeg remux when the system has ffmpeg). It mirrors the resolution the
// player is currently showing — dp.sources + dp.quality — and only re-resolves
// the Play endpoint as a fallback when the player has no sources cached.
func (a *app) acfunDownload(d *acfunApp, dp *acfunPlayer) {
	if d == nil || dp == nil {
		return
	}
	dir, err := downloadsDir()
	if err != nil {
		a.toast = "下载失败：" + err.Error()
		return
	}
	author := strings.TrimSpace(dp.video.Author)
	if author == "" {
		author = "AcFun"
	}
	id := "acfun-save:" + fileName("AcFun", dy.Video{Author: author, ID: dp.video.ID})
	a.saveToasts = append(a.saveToasts, ui.Toast{ID: id, Title: tl("解析下载地址…"), Timeout: -1})

	// Pick the URL matching dp.quality from the already-cached sources the
	// player opened with. This keeps the download on the same resolution the
	// user chose in the UI.
	wantURL := ""
	quality := dp.quality
	for _, s := range dp.sources {
		if quality != "" && s.Label == quality {
			wantURL = s.URL
			break
		}
	}
	// Fallback: no cached sources (e.g. player errored before populating them);
	// re-resolve and let acfunPickSource prefer the matching label, defaulting
	// to the page's best.
	if wantURL == "" {
		videoID := dp.video.ID
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		play, perr := d.svc.Play(ctx, videoID)
		cancel()
		if perr != nil {
			a.post(func() {
				a.saveToasts = append(a.saveToasts, ui.Toast{ID: id, Title: tl("下载失败：" + perr.Error())})
			})
			return
		}
		wantURL = acfunPickSource(play, quality)
		if strings.TrimSpace(wantURL) == "" {
			a.post(func() {
				a.saveToasts = append(a.saveToasts, ui.Toast{ID: id, Title: tl("没有可下载的视频地址")})
			})
			return
		}
	}

	// Pick output file: ffmpeg → remux to .mp4; otherwise join HLS segments as .ts.
	ffmpegPath, _ := exec.LookPath("ffmpeg")
	ext := ".ts"
	if ffmpegPath != "" {
		ext = ".mp4"
	}
	dst := filepath.Join(dir, strings.TrimSuffix(fileName("AcFun", dy.Video{Author: author, ID: dp.video.ID}), ".mp4")+ext)

	a.post(func() {
		a.saveToasts = append(a.saveToasts, ui.Toast{ID: id, Title: tl("下载中…"), Timeout: -1})
	})
	headers := map[string]string{
		"User-Agent": "Mozilla/5.0",
		"Referer":    acfun.BaseURL + "/",
	}

	if ffmpegPath != "" {
		go a.runFFmpegHLS(ffmpegPath, headers, wantURL, dst, id)
		return
	}
	go func() {
		shown := ""
		err = downloadHLS(http.DefaultClient, headers, wantURL, dst, func(done, total int64) {
			t := downloadProgress(done, total)
			if t != shown {
				shown = t
				a.post(func() {
					a.saveToasts = append(a.saveToasts, ui.Toast{ID: id, Title: tl(t), Timeout: -1})
				})
			}
		})
		a.post(func() {
			if err != nil {
				a.saveToasts = append(a.saveToasts, ui.Toast{ID: id, Title: tl("下载失败：" + err.Error())})
			} else {
				a.saveToasts = append(a.saveToasts, ui.Toast{ID: id, Title: tl("已存到 下载/" + filepath.Base(dst))})
			}
		})
	}()
}

// --- TvBox (tv) ---

func (a *app) tvDownload(tp *tvPlayer) {
	t := a.tv
	if t == nil || t.svc == nil || tp == nil || tp.live {
		a.toast = "直播没有终点，下载不了"
		return
	}
	u := tp.streamURL()
	if u == "" {
		a.toast = "没有可下载的视频地址"
		return
	}
	headers := tp.headers()
	dir, err := downloadsDir()
	if err != nil {
		a.toast = "下载失败：" + err.Error()
		return
	}
	dst := filepath.Join(dir, fileName("TvBox", dy.Video{Author: tp.title(), ID: tp.stageKey()}))
	id := "tv-save:" + dst

	// HLS (.m3u8) — fetch playlist first to tell VOD from live.
	if strings.Contains(u, ".m3u8") {
		playlist, vod, err := probeHLSPlaylist(t.svc.MediaClient(), headers, u)
		if err != nil {
			a.toast = "无法解析 HLS 播放列表：" + err.Error()
			return
		}
		if !vod {
			a.toast = "HLS 直播流暂不支持直接下载"
			return
		}
		// Prefer ffmpeg if available (remuxes cleanly to .mp4).
		ffmpegPath, ferr := exec.LookPath("ffmpeg")
		out := dst
		if !strings.HasSuffix(strings.ToLower(out), ".mp4") {
			out += ".mp4"
		}
		if ferr == nil {
			a.saveToasts = append(a.saveToasts, ui.Toast{ID: id, Title: tl("ffmpeg 下载 HLS 到 MP4…"), Timeout: -1})
			go a.runFFmpegHLS(ffmpegPath, headers, u, out, id)
			return
		}
		// Fallback: download each segment from the playlist and concat via ffmpeg-less join.
		a.saveToasts = append(a.saveToasts, ui.Toast{ID: id, Title: tl("ffmpeg 未安装，尝试直接下载分段…"), Timeout: -1})
		go a.downloadHLSSegments(t.svc.MediaClient(), headers, u, playlist, out, id)
		return
	}

	a.saveToasts = append(a.saveToasts, ui.Toast{ID: id, Title: tl("下载中…"), Timeout: -1})
	go func() {
		shown := ""
		err := downloadWithHeaders(t.svc.MediaClient(), headers, u, dst, func(done, total int64) {
			t2 := downloadProgress(done, total)
			if t2 != shown {
				shown = t2
				a.post(func() {
					a.saveToasts = append(a.saveToasts, ui.Toast{ID: id, Title: tl(t2), Timeout: -1})
				})
			}
		})
		a.post(func() {
			if err != nil {
				a.saveToasts = append(a.saveToasts, ui.Toast{ID: id, Title: tl("下载失败：" + err.Error())})
			} else {
				a.saveToasts = append(a.saveToasts, ui.Toast{ID: id, Title: tl("已存到 下载/" + filepath.Base(dst))})
			}
		})
	}()
}

// probeHLSPlaylist fetches the .m3u8 playlist, returns (effectivePlaylist,
// isVOD, error).  It follows up to 3 levels of master-playlist nesting
// (where the top playlist only contains #EXT-X-STREAM-INF entries and no
// #EXT-X-ENDLIST).  isVOD == true means the effective playlist has
// #EXT-X-ENDLIST — all segments known up-front, safe to download.
func probeHLSPlaylist(client *http.Client, headers map[string]string, rawURL string) (string, bool, error) {
	return probeHLSPlaylistDepth(client, headers, rawURL, 0)
}

func probeHLSPlaylistDepth(client *http.Client, headers map[string]string, rawURL string, depth int) (string, bool, error) {
	if depth > 3 {
		return "", false, fmt.Errorf("HLS 播放列表嵌套超过 3 层")
	}
	if client == nil {
		client = http.DefaultClient
	}
	req, err := http.NewRequest(http.MethodGet, rawURL, nil)
	if err != nil {
		return "", false, err
	}
	for k, v := range headers {
		if strings.TrimSpace(k) != "" {
			req.Header.Set(k, v)
		}
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", false, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", false, fmt.Errorf("HTTP %d %s", resp.StatusCode, resp.Status)
	}
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", false, err
	}
	text := string(b)
	if strings.Contains(text, "#EXT-X-ENDLIST") {
		return text, true, nil
	}
	// Master playlist: find first media-playlist URL and recurse.
	mediaURL, ok := firstMediaPlaylistURL(rawURL, text)
	if !ok {
		return text, false, nil // no ENDLIST, no stream entries — real live
	}
	return probeHLSPlaylistDepth(client, headers, mediaURL, depth+1)
}

// firstMediaPlaylistURL scans a master-playlist body and returns the URL of
// the first child media playlist referenced after any #EXT-X-STREAM-INF.
// Relative URLs are resolved against base.
func firstMediaPlaylistURL(base, body string) (string, bool) {
	baseURL, _ := url.Parse(base)
	lines := strings.Split(body, "\n")
	for i := 0; i < len(lines); i++ {
		ln := strings.TrimSpace(lines[i])
		if strings.HasPrefix(ln, "#EXT-X-STREAM-INF:") {
			// Next non-empty, non-comment line should be the URL.
			for j := i + 1; j < len(lines); j++ {
				nxt := strings.TrimSpace(lines[j])
				if nxt == "" || strings.HasPrefix(nxt, "#") {
					continue
				}
				return resolveURL(baseURL, nxt), true
			}
		}
		// Also tolerate #EXT-X-MEDIA:TYPE=SUBTITLES,URI="..." — skip those,
		// we only want video+audio renditions.
	}
	return "", false
}

func resolveURL(base *url.URL, ref string) string {
	if base == nil {
		return ref
	}
	u, err := url.Parse(ref)
	if err != nil {
		return ref
	}
	return base.ResolveReference(u).String()
}

// runFFmpegHLS runs ffmpeg to download all HLS segments and remux to .mp4.
func (a *app) runFFmpegHLS(ffmpeg string, headers map[string]string, rawURL, out, toastID string) {
	var hdr strings.Builder
	for k, v := range headers {
		if strings.TrimSpace(k) != "" {
			hdr.WriteString(k)
			hdr.WriteString(": ")
			hdr.WriteString(v)
			hdr.WriteString("\r\n")
		}
	}
	args := []string{"-y", "-hide_banner", "-loglevel", "error"}
	if hdr.Len() > 0 {
		args = append(args, "-headers", hdr.String())
	}
	args = append(args, "-i", rawURL, "-c", "copy", "-bsf:a", "aac_adtstoasc", "-movflags", "+faststart", out)
	cmd := exec.Command(ffmpeg, args...)
	stderr, err := cmd.CombinedOutput()
	a.post(func() {
		if err != nil {
			msg := strings.TrimSpace(string(stderr))
			if msg == "" {
				msg = err.Error()
			}
			a.saveToasts = append(a.saveToasts, ui.Toast{ID: toastID, Title: tl("下载失败：ffmpeg — " + msg)})
			return
		}
		a.saveToasts = append(a.saveToasts, ui.Toast{ID: toastID, Title: tl("已存到 下载/" + filepath.Base(out))})
	})
}

// downloadHLSSegments is a best-effort fallback when ffmpeg is missing.
// It parses the playlist, resolves relative segment URLs, downloads them
// via downloadWithHeaders into a temp directory, and concatenates all
// .ts/.m4s/.mp4/.jpg/.aac/.mp3 parts.  No remuxing — the joined file is
// playable as-is only when all segments share the same container.
func (a *app) downloadHLSSegments(client *http.Client, headers map[string]string, rawURL, playlist, out, toastID string) {
	base, _ := url.Parse(rawURL)

	type seg struct {
		url string
		ext string
	}
	var segs []seg
	lines := strings.Split(playlist, "\n")
	for _, ln := range lines {
		ln = strings.TrimSpace(ln)
		if ln == "" || strings.HasPrefix(ln, "#") {
			continue
		}
		abs := ln
		if !strings.HasPrefix(abs, "http://") && !strings.HasPrefix(abs, "https://") {
			if base != nil {
				ref, err := url.Parse(ln)
				if err == nil {
					abs = base.ResolveReference(ref).String()
				}
			}
		}
		e := filepath.Ext(ln)
		if e == "" {
			e = ".ts"
		}
		segs = append(segs, seg{url: abs, ext: e})
	}
	if len(segs) == 0 {
		a.post(func() {
			a.saveToasts = append(a.saveToasts, ui.Toast{ID: toastID, Title: tl("下载失败：HLS 播放列表里没有分段")})
		})
		return
	}
	tmpDir, err := os.MkdirTemp("", "tvbox-hls-*")
	if err != nil {
		a.post(func() {
			a.saveToasts = append(a.saveToasts, ui.Toast{ID: toastID, Title: tl("下载失败：无法创建临时目录")})
		})
		return
	}
	defer os.RemoveAll(tmpDir)

	a.post(func() {
		a.saveToasts = append(a.saveToasts, ui.Toast{ID: toastID, Title: tl(fmt.Sprintf("下载分段 0/%d…", len(segs))), Timeout: -1})
	})
	for i, s := range segs {
		dst := filepath.Join(tmpDir, fmt.Sprintf("%06d%s", i, s.ext))
		if err := downloadWithHeaders(client, headers, s.url, dst, nil); err != nil {
			a.post(func() {
				a.saveToasts = append(a.saveToasts, ui.Toast{ID: toastID, Title: tl(fmt.Sprintf("下载失败：分段 %d — %s", i+1, err.Error()))})
			})
			return
		}
		a.post(func() {
			a.saveToasts = append(a.saveToasts, ui.Toast{ID: toastID, Title: tl(fmt.Sprintf("下载分段 %d/%d…", i+1, len(segs))), Timeout: -1})
		})
	}
	// Concat.
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		a.post(func() {
			a.saveToasts = append(a.saveToasts, ui.Toast{ID: toastID, Title: tl("下载失败：" + err.Error())})
		})
		return
	}
	part := out + ".part"
	w, err := os.Create(part)
	if err != nil {
		a.post(func() {
			a.saveToasts = append(a.saveToasts, ui.Toast{ID: toastID, Title: tl("下载失败：" + err.Error())})
		})
		return
	}
	for i := range segs {
		p := filepath.Join(tmpDir, fmt.Sprintf("%06d%s", i, segs[i].ext))
		b, rerr := os.ReadFile(p)
		if rerr != nil {
			w.Close()
			os.Remove(part)
			a.post(func() {
				a.saveToasts = append(a.saveToasts, ui.Toast{ID: toastID, Title: tl("下载失败：读取分段")})
			})
			return
		}
		if _, werr := w.Write(b); werr != nil {
			w.Close()
			os.Remove(part)
			a.post(func() {
				a.saveToasts = append(a.saveToasts, ui.Toast{ID: toastID, Title: tl("下载失败：写入")})
			})
			return
		}
	}
	if err := w.Close(); err != nil {
		os.Remove(part)
		a.post(func() {
			a.saveToasts = append(a.saveToasts, ui.Toast{ID: toastID, Title: tl("下载失败：" + err.Error())})
		})
		return
	}
	if err := os.Rename(part, out); err != nil {
		a.post(func() {
			a.saveToasts = append(a.saveToasts, ui.Toast{ID: toastID, Title: tl("下载失败：" + err.Error())})
		})
		return
	}
	a.post(func() {
		a.saveToasts = append(a.saveToasts, ui.Toast{ID: toastID, Title: tl("已存到 下载/" + filepath.Base(out))})
	})
}
