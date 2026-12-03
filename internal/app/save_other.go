package app

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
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
	a.saveToasts = append(a.saveToasts, ui.Toast{ID: id, Title: "下载中…", Timeout: -1})

	headers := rrPlayerMergeHeaders(r.svc.MediaHeaders(), pb.Headers)
	go func() {
		shown := ""
		err := downloadWithHeaders(r.svc.MediaClient(), headers, pb.URL, dst, func(done, total int64) {
			t := downloadProgress(done, total)
			if t != shown {
				shown = t
				a.post(func() {
					a.saveToasts = append(a.saveToasts, ui.Toast{ID: id, Title: t, Timeout: -1})
				})
			}
		})
		a.post(func() {
			if err != nil {
				a.saveToasts = append(a.saveToasts, ui.Toast{ID: id, Title: "下载失败：" + err.Error()})
			} else {
				a.saveToasts = append(a.saveToasts, ui.Toast{ID: id, Title: "已存到 下载/" + filepath.Base(dst)})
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
	a.saveToasts = append(a.saveToasts, ui.Toast{ID: id, Title: "下载中…", Timeout: -1})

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
					a.saveToasts = append(a.saveToasts, ui.Toast{ID: id, Title: t, Timeout: -1})
				})
			}
		})
		a.post(func() {
			if err != nil {
				a.saveToasts = append(a.saveToasts, ui.Toast{ID: id, Title: "下载失败：" + err.Error()})
			} else {
				a.saveToasts = append(a.saveToasts, ui.Toast{ID: id, Title: "已存到 下载/" + filepath.Base(dst)})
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
	a.saveToasts = append(a.saveToasts, ui.Toast{ID: id, Title: label, Timeout: -1})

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
					a.saveToasts = append(a.saveToasts, ui.Toast{ID: id, Title: t, Timeout: -1})
				})
			}
		})
		if err != nil {
			os.Remove(tmpDst)
			a.post(func() {
				a.saveToasts = append(a.saveToasts, ui.Toast{ID: id, Title: "下载失败：" + err.Error()})
			})
			return
		}
		// Optional AES-CTR + moov rebuild for Protected fMP4.
		if aesKey != nil {
			a.post(func() {
				a.saveToasts = append(a.saveToasts, ui.Toast{ID: id, Title: "解密中…", Timeout: -1})
			})
			raw, rerr := os.ReadFile(tmpDst)
			if rerr != nil {
				os.Remove(tmpDst)
				a.post(func() {
					a.saveToasts = append(a.saveToasts, ui.Toast{ID: id, Title: "读取下载文件失败：" + rerr.Error()})
				})
				return
			}
			plain, derr := mp4cenc.DecryptMP4(raw, aesKey)
			if derr != nil {
				os.Remove(tmpDst)
				a.post(func() {
					a.saveToasts = append(a.saveToasts, ui.Toast{ID: id, Title: "解密失败：" + derr.Error()})
				})
				return
			}
			if werr := os.WriteFile(dst, plain, 0o644); werr != nil {
				os.Remove(tmpDst)
				a.post(func() {
					a.saveToasts = append(a.saveToasts, ui.Toast{ID: id, Title: "写入失败：" + werr.Error()})
				})
				return
			}
			os.Remove(tmpDst)
			a.post(func() {
				a.saveToasts = append(a.saveToasts, ui.Toast{ID: id, Title: "已存到 下载/" + filepath.Base(dst)})
			})
			return
		}
		if rerr := os.Rename(tmpDst, dst); rerr != nil {
			os.Remove(tmpDst)
			a.post(func() {
				a.saveToasts = append(a.saveToasts, ui.Toast{ID: id, Title: "重命名失败：" + rerr.Error()})
			})
			return
		}
		a.post(func() {
			a.saveToasts = append(a.saveToasts, ui.Toast{ID: id, Title: "已存到 下载/" + filepath.Base(dst)})
		})
	}()
}

// --- AcFun ---

// acfunDownload saves d's playing video to Downloads as a .ts file. AcFun
// serves HLS, so the playlist is re-resolved for a fresh signed address and
// its segments are joined.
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
	name := strings.TrimSuffix(fileName("AcFun", dy.Video{Author: author, ID: dp.video.ID}), ".mp4") + ".ts"
	dst := filepath.Join(dir, name)
	id := "acfun-save:" + dst
	a.saveToasts = append(a.saveToasts, ui.Toast{ID: id, Title: "解析下载地址…", Timeout: -1})

	videoID := dp.video.ID
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		play, err := d.svc.Play(ctx, videoID)
		cancel()
		if err == nil && strings.TrimSpace(play.URL) == "" {
			err = errors.New("没有可下载的视频地址")
		}
		if err != nil {
			a.post(func() {
				a.saveToasts = append(a.saveToasts, ui.Toast{ID: id, Title: "下载失败：" + err.Error()})
			})
			return
		}
		a.post(func() {
			a.saveToasts = append(a.saveToasts, ui.Toast{ID: id, Title: "下载中…", Timeout: -1})
		})
		headers := map[string]string{
			"User-Agent": "Mozilla/5.0",
			"Referer":    acfun.BaseURL + "/",
		}
		shown := ""
		err = downloadHLS(http.DefaultClient, headers, play.URL, dst, func(done, total int64) {
			t := downloadProgress(done, total)
			if t != shown {
				shown = t
				a.post(func() {
					a.saveToasts = append(a.saveToasts, ui.Toast{ID: id, Title: t, Timeout: -1})
				})
			}
		})
		a.post(func() {
			if err != nil {
				a.saveToasts = append(a.saveToasts, ui.Toast{ID: id, Title: "下载失败：" + err.Error()})
			} else {
				a.saveToasts = append(a.saveToasts, ui.Toast{ID: id, Title: "已存到 下载/" + filepath.Base(dst)})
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
	url := tp.streamURL()
	if url == "" {
		a.toast = "没有可下载的视频地址"
		return
	}
	if strings.Contains(url, ".m3u8") {
		a.toast = "HLS 直播流暂不支持直接下载"
		return
	}
	dir, err := downloadsDir()
	if err != nil {
		a.toast = "下载失败：" + err.Error()
		return
	}
	dst := filepath.Join(dir, fileName("TvBox", dy.Video{Author: tp.title(), ID: tp.stageKey()}))
	id := "tv-save:" + dst
	a.saveToasts = append(a.saveToasts, ui.Toast{ID: id, Title: "下载中…", Timeout: -1})

	headers := tp.headers()
	go func() {
		shown := ""
		err := downloadWithHeaders(t.svc.MediaClient(), headers, url, dst, func(done, total int64) {
			t2 := downloadProgress(done, total)
			if t2 != shown {
				shown = t2
				a.post(func() {
					a.saveToasts = append(a.saveToasts, ui.Toast{ID: id, Title: t2, Timeout: -1})
				})
			}
		})
		a.post(func() {
			if err != nil {
				a.saveToasts = append(a.saveToasts, ui.Toast{ID: id, Title: "下载失败：" + err.Error()})
			} else {
				a.saveToasts = append(a.saveToasts, ui.Toast{ID: id, Title: "已存到 下载/" + filepath.Base(dst)})
			}
		})
	}()
}
