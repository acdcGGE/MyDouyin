package app

import (
	"context"
	"fmt"
	"douyin/internal/ks"
	"douyin/internal/media"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

// ksApp holds MyKs (快手) mode state: JustOneAPI client + feed cache.
type ksApp struct {
	a     *app
	svc   *ks.Client
	token string
	err   string

	words []ks.HotWord

	feedKeyword string
	feedPage    int
	feed        []ks.VideoSearchItem
	feedLoading bool
	feedError   string
	feedRev     int
}

func newKSApp() *ksApp { return &ksApp{} }

func (a *app) ensureKS() *ksApp {
	if a.ks != nil {
		return a.ks
	}
	k := newKSApp()
	k.a = a
	tok := strings.TrimSpace(a.ksToken)
	if tok != "" {
		k.token = tok
		k.svc = ks.New(ks.Config{Token: tok})
	} else {
		k.err = "快手需要 JustOneAPI token（设置 → 导入鉴权）"
	}
	a.ks = k
	a.ksLoadHot()
	return k
}

func (a *app) ksSuspend() {
	if a.ks != nil {
		a.ks.feedLoading = false
	}
	a.mainVideo.hide()
	a.mainVideo.player = nil
}

func (a *app) ksLoadHot() {
	k := a.ks
	if k == nil || k.svc == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		words, err := k.svc.HotList(ctx)
		a.post(func() {
			if a.ks != k {
				return
			}
			if err != nil {
				k.err = err.Error()
				return
			}
			k.words = words
			if k.feedKeyword == "" && len(words) > 0 {
				a.ksLoadFeed(words[0].Word, 1)
			}
		})
	}()
}

func (a *app) ksLoadFeed(keyword string, page int) {
	k := a.ensureKS()
	if k.svc == nil {
		return
	}
	k.feedLoading = true
	k.feedError = ""
	k.feedRev++
	gen := k.feedRev
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		items, err := k.svc.SearchVideos(ctx, keyword, page)
		a.post(func() {
			if gen != k.feedRev || a.ks != k {
				return
			}
			k.feedLoading = false
			if err != nil {
				k.feedError = err.Error()
				return
			}
			k.feedKeyword = keyword
			k.feedPage = page
			if page == 1 {
				k.feed = items
			} else {
				k.feed = append(k.feed, items...)
			}
		})
	}()
}

func (a *app) ksPlay(item ks.VideoSearchItem) {
	k := a.ensureKS()
	if k.svc == nil {
		a.toast = "快手未配置 token"
		return
	}
	a.toast = "加载视频详情…"
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		d, err := k.svc.VideoDetail(ctx, item.PhotoId)
		if err != nil {
			a.post(func() { a.toast = "快手视频详情加载失败：" + err.Error() })
			return
		}
		url := d.BestPlayURL()
		if url == "" {
			a.post(func() { a.toast = "这个快手视频没有可用播放地址" })
			return
		}
		a.post(func() { a.ksOpenPlayer(d, url) })
	}()
}

func (a *app) ksOpenPlayer(d *ks.VideoDetail, url string) {
	a.mainVideo.hide()
	a.mainVideo.player = nil
	a.orbit.hotOpen = false

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	live, err := media.OpenVideoWithOptions(ctx, url, media.StreamOptions{Client: &http.Client{}})
	if err != nil {
		a.toast = "播放失败：" + err.Error()
		return
	}
	sp, err := newStreamPlayer(live, false)
	if err != nil {
		a.toast = "播放器创建失败：" + err.Error()
		return
	}
	a.mainVideo.player = sp
	a.win.SetTitle("MyKs · " + truncate(d.Caption, 40))
	sp.Play()
	a.toast = ""
}

// --- UI ---

func (a *app) ksUI(c *ui.Context) {
	k := a.ensureKS()
	errRed := ui.Hex("#FF4D4F")

	ui.Column(c.Key("ks-root")).Fill().Children(func() {
		ui.Row(c.Key("ks-title-row")).Padding(20, 20, 0, 12).Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "🔥 MyKs 快手").FontSize(22).FontWeight(700).TextColor(pal.strong)
			if k.svc != nil {
				ui.Text(c, "就绪").FontSize(12).TextColor(pal.accent)
			} else {
				ui.Text(c, "需要 JustOneAPI token（设置 → 导入鉴权）").FontSize(12).TextColor(pal.muted)
			}
		})

		if len(k.words) > 0 {
			ui.Scroll(c.Key("ks-hot-scroll")).Height(40).PaddingX(18).Children(func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).PaddingRight(10).Children(func() {
					for _, w := range k.words {
						active := k.feedKeyword == w.Word
						b := ui.ButtonBase(c.Key("ks-tab:" + w.Word)).Row().Height(30).PaddingX(14).Gap(6).Radius(15).
							AlignItems(ui.Center).FocusRing(false)
						switch {
						case active:
							b.Background(pal.accent).Label(w.Word)
						case b.Hovered():
							b.Background(pal.hover).Label(w.Word)
						default:
							b.Background(pal.hairline).Label(w.Word)
						}
						if b.Clicked() {
							a.ksLoadFeed(w.Word, 1)
						}
					}
				})
			})
		} else if k.err != "" {
			ui.Text(c, "加载热榜失败："+k.err).TextColor(errRed).Padding(20)
		} else {
			ui.Text(c, "加载热榜中…").TextColor(pal.muted).Padding(20)
		}

		ui.Scroll(c.Key("ks-feed")).Grow(1).MinHeight(0).Padding(18).Children(func() {
			if k.feedLoading {
				ui.Column(c).Center().Height(200).Children(func() {
					ui.Text(c, "加载视频中…").TextColor(pal.muted)
				})
			} else if k.feedError != "" {
				ui.Column(c).Center().Height(200).Children(func() {
					ui.Text(c, "加载失败："+k.feedError).TextColor(errRed)
				})
			} else if len(k.feed) > 0 {
				ui.Row(c).Wrap().Gap(14).Children(func() {
					for _, it := range k.feed {
						a.ksCard(c, it)
					}
				})
			} else if k.feedKeyword != "" {
				ui.Column(c).Center().Height(200).Children(func() {
					ui.Text(c, "没有找到关于「"+k.feedKeyword+"」的视频").TextColor(pal.muted)
				})
			} else {
				ui.Column(c).Center().Height(200).Children(func() {
					ui.Text(c, "选择一个热榜话题开始浏览").TextColor(pal.muted)
				})
			}
		})
	})
}

func (a *app) ksCard(c *ui.Context, it ks.VideoSearchItem) {
	cover := it.CoverURL
	if cover == "" && len(it.MainURLs) > 0 {
		cover = it.MainURLs[0].URL
	}
	b := ui.ButtonBase(c.Key("ks-card:" + it.PhotoId)).Column().Width(240).Radius(12).Clip().Gap(8).
		Padding(0).AlignItems(ui.Stretch).FocusRing(false).Label(it.Caption)
	switch {
	case b.Hovered():
		b.Background(pal.hover)
	default:
		b.Background(pal.hairline)
	}
	b.Children(func() {
		if cover != "" {
			// mygo ui.Image accepts a pre-decoded Bitmap; we download lazily.
			// Show a colored placeholder for now; Clip on the parent card
			// takes care of the top corners so this box just fills the top.
			ui.Box(c).Height(160).Background(pal.accent.Alpha(0.2))
		} else {
			ui.Box(c).Height(160).Background(pal.hairline)
		}
		ui.Column(c).Padding(10).Gap(4).Children(func() {
			ui.Text(c, truncate(it.Caption, 30)).FontSize(13).FontWeight(500).TextColor(pal.strong).MaxLines(2)
			ui.Row(c).Gap(6).Children(func() {
				ui.Text(c, truncate(it.UserName, 12)).FontSize(11).TextColor(pal.muted)
				ui.Text(c, "· "+formatCount(it.LikeCount)+" 赞").FontSize(10).TextColor(pal.faint)
			})
		})
	})
	if b.Clicked() {
		a.ksPlay(it)
	}
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

func formatCount(n int64) string {
	if n >= 10000000 {
		return fmt.Sprintf("%.1fM", float64(n)/1000000)
	}
	if n >= 10000 {
		return fmt.Sprintf("%.1fW", float64(n)/10000)
	}
	return strconv.FormatInt(n, 10)
}
