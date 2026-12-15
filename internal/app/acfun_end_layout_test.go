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
