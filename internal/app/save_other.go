package app

import (
	"fmt"
	"path/filepath"
	"strings"

	"douyin/internal/dy"
	"douyin/internal/hg"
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
	// Pick the same stream hgLoadEpisodeStream would play, but skip HLS m3u8
	// because a plain HTTP GET only fetches the playlist, not the segments.
	// We don't bail on pb.Protected here — some "protected" streams are URL
	// signed (CDN serves plain bytes after auth), so we try the download and
	// let the user know it may fail to play if the content is truly encrypted.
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
		if pb.AudioURL != "" {
			a.toast = "这个视频是分轨 DASH，需要合音视频轨才能保存"
		} else {
			a.toast = "这个视频是 HLS 直播流，暂不支持直接下载"
		}
		return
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
	prefix := onOff(pb.Protected, "下载中（加密视频可能无法播放）…", "下载中…")
	a.saveToasts = append(a.saveToasts, ui.Toast{ID: id, Title: prefix, Timeout: -1})

	go func() {
		shown := ""
		err := downloadWithHeaders(h.svc.MediaClient(), nil, url, dst, func(done, total int64) {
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


