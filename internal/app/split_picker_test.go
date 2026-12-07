package app

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"douyin/internal/bili"
	"douyin/internal/hg"
	"douyin/internal/hub"
)

// newSplitPickerEnv is 抖音 in the main pane with 红果 beside it playing
// nothing: its home offers 推荐的剧, its log remembers 看过的剧, and a search
// finds 搜到的剧. dyCanceled reports whether 抖音's video was let go.
func newSplitPickerEnv(t *testing.T) (a *app, tt *ui.Tester, svc *playerStubHGService, streams func() []openedStreamRecord, dyCanceled func() bool) {
	t.Helper()
	const dur = 120 * time.Second
	svc = &playerStubHGService{
		stubHGService: stubHGService{
			discoverFn: func(context.Context, string, string) (hg.Page[hg.Series], error) {
				return hg.Page[hg.Series]{Items: []hg.Series{{ID: "ser-feed", Title: "推荐的剧"}}}, nil
			},
			searchFn: func(_ context.Context, q, _ string, _ hg.SearchFilter) (hg.Page[hg.Series], error) {
				return hg.Page[hg.Series]{Items: []hg.Series{{ID: "ser-found", Title: "搜到的剧"}}}, nil
			},
			episodesFn: func(_ context.Context, id string) ([]hg.Episode, error) {
				return []hg.Episode{{ID: id + "-1", Index: 1, Duration: dur}, {ID: id + "-2", Index: 2, Duration: dur}}, nil
			},
		},
		resolveFn: func(_ context.Context, epID string) (hg.Playback, error) {
			return hg.Playback{
				EpisodeID: epID, Duration: dur, ExpiresAt: time.Now().Add(10 * time.Minute),
				Streams: []hg.Stream{{Definition: "720p", Codec: "h264", URL: "https://cdn.example/" + epID + ".mp4", Height: 720}},
			}, nil
		},
	}
	a, tt, opened, mu := newHGPlayerTestEnv(t, svc, dur)
	a.openHubLog()
	a.recordItem(hub.Item{Source: hub.Hongguo, ID: "ser-seen", Title: "看过的剧", Episode: 2, Duration: dur, Progress: 30 * time.Second, WatchedAt: time.Now()})
	canceled := false
	a.pages[0].list[0].cancel = func() { canceled = true }
	streams = func() []openedStreamRecord {
		mu.Lock()
		defer mu.Unlock()
		return append([]openedStreamRecord(nil), *opened...)
	}
	tt.Frame()
	a.splitOpen()
	tt.Frame()
	if !a.split.on || a.split.side != modeHongguo || a.mode != modeDouyin {
		t.Fatalf("分屏 from 抖音: on %v, side %v, main %v", a.split.on, a.split.side, a.mode)
	}
	return a, tt, svc, streams, func() bool { return canceled }
}

func click(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	if err := tt.Click(label); err != nil {
		t.Fatalf("%s: %v; texts %q", label, err, tt.Texts())
	}
	tt.Frame()
}

// The idle side pane offers its own search, what was watched in its mode and
// what its home has, where it used to say only that nothing played.
func TestSplitPickerFillsTheIdleSide(t *testing.T) {
	t.Parallel()
	a, tt, _, _, _ := newSplitPickerEnv(t)
	waitUntil(t, a, tt, "红果's home beside", func() bool { return tt.HasText("推荐的剧") })
	for _, s := range []string{"副栏搜索框", "最近观看", "看过的剧", "副栏看 MyBili"} {
		if _, ok := tt.Find(s); !ok {
			t.Fatalf("the idle side lacks %q: %q", s, tt.Texts())
		}
	}
	shot(t, tt, "split-picker.png")
}

// Typing in the side's search box is the side's alone: the main pane's query
// and its shortcuts (⌘4 would open B站 there) stay out of it, and the search
// runs in the side's mode.
func TestSplitPickerSearchIsTheSides(t *testing.T) {
	t.Parallel()
	a, tt, _, _, _ := newSplitPickerEnv(t)
	click(t, tt, "副栏搜索")
	tt.Frame()
	if !tt.Focused("副栏搜索框") {
		t.Fatal("副栏搜索 left the side's search box unfocused")
	}
	tt.Type("tian")
	tt.Key(ui.Cmd, ui.Key4)
	tt.Frame()
	if a.split.picker.query != "tian" || a.query != "" || !a.split.on || a.mode != modeDouyin {
		t.Fatalf("typed into the side: its query %q, the main's %q, 分屏 on %v, main %v", a.split.picker.query, a.query, a.split.on, a.mode)
	}
	tt.Key(0, ui.KeyEnter)
	waitUntil(t, a, tt, "the side's results", func() bool { return tt.HasText("搜到的剧") })
	if a.mode != modeDouyin || a.query != "" {
		t.Fatalf("after the side's search: main %v, its query %q", a.mode, a.query)
	}
}

// A pick plays in the side pane while 抖音 plays on in the main pane: no mode
// switches, and its video is not let go.
func TestSplitPickerPlaysBesideDouyin(t *testing.T) {
	t.Parallel()
	a, tt, _, streams, dyCanceled := newSplitPickerEnv(t)
	prev := a.split.prev
	waitUntil(t, a, tt, "红果's home beside", func() bool { return tt.HasText("推荐的剧") })
	click(t, tt, "推荐的剧")
	waitUntil(t, a, tt, "the pick playing beside", func() bool {
		return a.hg.player != nil && a.hg.player.pl.vp != nil && !a.hg.player.loading
	})
	tt.Frame()
	if a.mode != modeDouyin || a.split.side != modeHongguo || a.split.prev != prev || dyCanceled() {
		t.Fatalf("the pick: main %v, side %v, prev %v→%v, 抖音 let go %v", a.mode, a.split.side, prev, a.split.prev, dyCanceled())
	}
	if s := streams(); len(s) != 1 || !s[0].player.Playing() || !tt.HasText("推荐的剧 · 第1集") || tt.HasText("副栏搜索框") {
		t.Fatalf("the side after the pick: %d streams, texts %q", len(s), tt.Texts())
	}
}

// 副栏搜索 over a side that plays opens the picker there and closes it again;
// the side's stream and 抖音 in the main pane play on throughout.
func TestSplitSearchTogglesThePickerOverPlayback(t *testing.T) {
	t.Parallel()
	a, tt, _, streams, dyCanceled := newSplitPickerEnv(t)
	a.splitPlay(hub.Item{Source: hub.Hongguo, ID: "ser-feed", Title: "推荐的剧"})
	waitUntil(t, a, tt, "playing beside", func() bool { return a.hg.player != nil && a.hg.player.pl.vp != nil })
	ep := streams()[0].player
	click(t, tt, "副栏搜索")
	if !tt.HasText("副栏搜索框") || !tt.HasText("返回播放") {
		t.Fatalf("副栏搜索 over playback shows %q", tt.Texts())
	}
	click(t, tt, "返回播放")
	if tt.HasText("副栏搜索框") {
		t.Fatalf("返回播放 left the picker: %q", tt.Texts())
	}
	click(t, tt, "副栏搜索")
	click(t, tt, "副栏搜索")
	if tt.HasText("副栏搜索框") {
		t.Fatal("副栏搜索 twice left the picker open")
	}
	if a.mode != modeDouyin || a.split.side != modeHongguo || ep.closed || !ep.Playing() || dyCanceled() {
		t.Fatalf("after the picker: main %v, side %v, side closed %v, playing %v, 抖音 let go %v", a.mode, a.split.side, ep.closed, ep.Playing(), dyCanceled())
	}
}

// A 番剧 that does not open beside (B站 says -404) shows why there and offers
// 重新选片, which opens the side's picker, where it used to say 正在打开… forever.
func TestSplitSideShowsWhyItDidNotOpen(t *testing.T) {
	t.Parallel()
	const why = "该视频或剧集不存在，或暂未开放观看"
	svc := &stubBiliService{pgcDetailFn: func(context.Context, int64, int64) (bili.PGCSeason, error) {
		return bili.PGCSeason{}, errors.New(why)
	}}
	a, tt, _ := newBiliTestApp(t, svc)
	tt.Frame()
	a.splitOpen()
	a.splitSetSide(modeBili)
	tt.Frame()
	a.splitPlay(hub.Item{Source: hub.Bili, ID: "ss1905711884", Ref: 785544, Title: "凡人修仙传"})
	waitUntil(t, a, tt, "the season's error beside", func() bool {
		return a.bili.player != nil && a.bili.player.detailErr != ""
	})
	tt.Frame()
	if a.mode != modeDouyin || a.split.side != modeBili || tt.HasText("正在打开…") || !tt.HasText("播放出错："+why) {
		t.Fatalf("the side after a failed open: main %v, side %v, texts %q", a.mode, a.split.side, tt.Texts())
	}
	click(t, tt, "重新选片")
	if !tt.HasText("副栏搜索框") {
		t.Fatalf("重新选片 left the picker shut: %q", tt.Texts())
	}
}

// A click a quarter along the side's progress bar seeks its player there.
func TestSplitSideSeekBarSeeks(t *testing.T) {
	t.Parallel()
	a, tt, _, streams, _ := newSplitPickerEnv(t)
	a.splitPlay(hub.Item{Source: hub.Hongguo, ID: "ser-feed", Title: "推荐的剧"})
	waitUntil(t, a, tt, "playing beside", func() bool {
		return a.hg.player != nil && a.hg.player.pl.vp != nil && !a.hg.player.loading
	})
	tt.Frame()
	shot(t, tt, "split-side-seek.png")
	r, ok := tt.Find("副栏进度")
	if !ok {
		t.Fatalf("no progress bar beside: %q", tt.Texts())
	}
	tt.ClickAt(r.X+r.W/4, r.Y+r.H/2)
	tt.Frame()
	fp := streams()[0].player
	fp.mu.Lock()
	seeks := append([]time.Duration(nil), fp.seeks...)
	fp.mu.Unlock()
	if len(seeks) != 1 || seeks[0] < 29*time.Second || seeks[0] > 31*time.Second {
		t.Fatalf("a click a quarter along 2:00 seeked %v", seeks)
	}
}
