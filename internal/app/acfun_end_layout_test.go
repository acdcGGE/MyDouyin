package app

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"douyin/internal/acfun"
	"douyin/internal/media"
)

// The end card is drawn over the picture, while the bottom HUD (stats line,
// composer, progress and buttons) sits above it in z-order. On a short window
// the thumbnails used to run into the stats line. They must stay above the
// HUD and sit centred in the picture left over by it.
func TestAcfunEndScreenClearsHudAndCentres(t *testing.T) {
	a := withRoots(&app{
		pages:        []*page{stub("推荐", 1)},
		posted:       make(chan func(), 64),
		settingsFile: filepath.Join(t.TempDir(), "settings.json"),
		volume:       1,
		speeds:       [modeCount]float64{modeAcfun: 1},
		mode:         modeAcfun,
		openAcfunStream: func(_ context.Context, rawURL string, opts media.StreamOptions, _, _ bool) (players, error) {
			return players{vp: &fakeHGVideoPlayer{url: rawURL, opts: opts, dur: 2 * time.Minute, volume: 1, speed: 1}}, nil
		},
	})
	d := &acfunApp{svc: &fakeAcfunService{}}
	a.ac = d
	tt := newTesterSized(a, 1280, 520)
	t.Cleanup(func() { a.acfunClose(d) })

	a.acfunPlay(d, acfun.Video{ID: "49040851", Title: "测试视频一"})
	if !drainDrama(a, tt, func() bool { return d.player != nil && d.player.pl.vp != nil }) {
		t.Fatalf("player did not open: %+v", d.player)
	}
	if !drainDrama(a, tt, func() bool { return len(d.related.items) > 0 }) {
		t.Fatalf("相关推荐 did not load: %+v", d.related)
	}
	items := make([]acfun.Video, 6)
	for i := range items {
		items[i] = acfun.Video{ID: fmt.Sprintf("31%02d", i), Title: fmt.Sprintf("推荐视频%d", i+1),
			Author: "推荐作者", Views: "1.2万", Duration: 61}
	}
	d.related.items = items
	d.related.loaded = true
	d.player.finished = true
	d.player.commentCount = 345
	d.player.stats = acfunStats{upload: "2021-07-10", views: 130000, danmakus: 20}
	for range 4 {
		tt.Frame()
	}

	head, ok := tt.Find("播放完毕")
	if !ok {
		t.Fatalf("end card header missing: %q", tt.Texts())
	}
	last, ok := tt.Find("推荐视频4")
	if !ok {
		t.Fatalf("second-row thumb missing: %q", tt.Texts())
	}
	stat, ok := tt.Find("2021-07-10")
	if !ok {
		t.Fatalf("stats line missing: %q", tt.Texts())
	}
	t.Logf("head=%+v last=%+v stat=%+v controlsH=%.1f", head, last, stat, d.player.controlsH)
	if last.Y+last.H > stat.Y {
		t.Fatalf("end card covers the stats line: last thumb bottom %.1f > stats top %.1f", last.Y+last.H, stat.Y)
	}
}

// Collapsing the rail widens the stage, so the 3×2 covers grow; the intro tags
// also make the HUD taller. The end card must still clear the stats line,
// the composer bar and the send button at common window sizes.
func TestAcfunEndScreenClearsComposerWhenRailClosed(t *testing.T) {
	for _, size := range [][2]int{{1263, 835}, {1091, 701}, {1010, 668}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			a := withRoots(&app{
				pages:        []*page{stub("推荐", 1)},
				posted:       make(chan func(), 64),
				settingsFile: filepath.Join(t.TempDir(), "settings.json"),
				volume:       1,
				speeds:       [modeCount]float64{modeAcfun: 1},
				mode:         modeAcfun,
				openAcfunStream: func(_ context.Context, rawURL string, opts media.StreamOptions, _, _ bool) (players, error) {
					return players{vp: &fakeHGVideoPlayer{url: rawURL, opts: opts, dur: 2 * time.Minute, volume: 1, speed: 1}}, nil
				},
			})
			d := &acfunApp{svc: &fakeAcfunService{}}
			a.ac = d
			tt := newTesterSized(a, size[0], size[1])
			t.Cleanup(func() { a.acfunClose(d) })

			a.acfunPlay(d, acfun.Video{ID: "49040851", Title: "广场的白玫瑰开花啦 - FLOWER"})
			if !drainDrama(a, tt, func() bool { return d.player != nil && d.player.pl.vp != nil }) {
				t.Fatalf("player did not open: %+v", d.player)
			}
			if !drainDrama(a, tt, func() bool { return len(d.related.items) > 0 }) {
				t.Fatalf("相关推荐 did not load: %+v", d.related)
			}
			items := []acfun.Video{
				{ID: "3100", Title: "【霜夜】T-ara - No.9★文艺复兴★战歌起！（2P一镜到底）", Views: "3.1万", Duration: 438},
				{ID: "3101", Title: "【破破本bo】好久不见心动吗 SM新女团 Black mamba", Views: "3.2万", Duration: 74},
				{ID: "3102", Title: "一镜到底! Psycho-Red Velvet-盛盛韩舞翻跳", Views: "1192", Duration: 209},
				{ID: "3103", Title: "【付子】Booo!", Views: "2.1万", Duration: 170},
				{ID: "3104", Title: "留下来喝一杯？Alcohol Free", Views: "8.6万", Duration: 97},
				{ID: "3105", Title: "门口尬舞-假期过得怎么样？盛盛跳跳火辣韩舞Brave Girls-Rollin", Views: "1824", Duration: 198},
			}
			d.related.items = items
			d.related.loaded = true
			d.player.finished = true
			d.player.railClosed = true
			d.player.commentCount = 30
			d.player.stats = acfunStats{upload: "2023-6-2", views: 9731, danmakus: 19}
			d.player.tags = []string{"UP学院新秀计划", "超A新生计划", "美少女", "明星舞蹈"}
			for range 4 {
				tt.Frame()
			}

			stat, ok := tt.Find("2023-6-2")
			if !ok {
				t.Fatalf("stats line missing: %q", tt.Texts())
			}
			send, ok := tt.Find("发送")
			if !ok {
				t.Fatalf("composer send button missing: %q", tt.Texts())
			}
			title, ok := tt.Find(items[4].Title)
			if !ok {
				t.Fatalf("second-row thumb missing: %q", tt.Texts())
			}
			t.Logf("controlsH=%.1f title=%.1f..%.1f stats=%.1f..%.1f send=%.1f..%.1f",
				d.player.controlsH, title.Y, title.Y+title.H, stat.Y, stat.Y+stat.H, send.Y, send.Y+send.H)
			if title.Y+title.H > stat.Y {
				t.Fatalf("end card covers the stats line: card bottom %.1f > stats top %.1f", title.Y+title.H, stat.Y)
			}
			if title.Y+title.H > send.Y {
				t.Fatalf("end card covers the composer: card bottom %.1f > composer top %.1f", title.Y+title.H, send.Y)
			}
		})
	}
}
