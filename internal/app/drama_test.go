package app

import (
	"context"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"douyin/internal/media"
	"douyin/internal/shortdrama"
)

type fakeDramaService struct {
	mu       sync.Mutex
	lastKind string
	lastArg  string
}

func (f *fakeDramaService) Genres(context.Context) ([]shortdrama.Genre, error) {
	return []shortdrama.Genre{{Slug: "g1", Label: "都市"}, {Slug: "g2", Label: "喜剧"}}, nil
}

func (f *fakeDramaService) Browse(_ context.Context, genre string, page int) (shortdrama.Page, error) {
	f.mu.Lock()
	f.lastKind, f.lastArg = "browse", genre
	f.mu.Unlock()
	if page > 1 {
		return shortdrama.Page{}, nil
	}
	return shortdrama.Page{Items: []shortdrama.Series{
		{ID: "xifan:src:1", Title: "测试剧一", Count: 12},
		{ID: "xifan:src:2", Title: "测试剧二", Count: 3},
	}}, nil
}

func (f *fakeDramaService) Search(_ context.Context, keyword string, page int) (shortdrama.Page, error) {
	f.mu.Lock()
	f.lastKind, f.lastArg = "search", keyword
	f.mu.Unlock()
	return shortdrama.Page{Items: []shortdrama.Series{{ID: "xifan:src:9", Title: "搜索结果剧"}}}, nil
}

func (f *fakeDramaService) Detail(_ context.Context, id string) (shortdrama.Detail, error) {
	return shortdrama.Detail{ID: id, Title: "测试剧一", Episodes: []shortdrama.Episode{
		{ID: id + ":e1", Title: "第 1 集", Index: 1},
		{ID: id + ":e2", Title: "第 2 集", Index: 2},
		{ID: id + ":e3", Title: "第 3 集", Index: 3, Locked: true},
	}}, nil
}

func (f *fakeDramaService) Play(context.Context, string) (shortdrama.Play, error) {
	return shortdrama.Play{URL: "https://example.invalid/v.mp4"}, nil
}

func drainDrama(a *app, tt *ui.Tester, cond func() bool) bool {
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
	drain:
		for {
			select {
			case fn := <-a.posted:
				fn()
			default:
				break drain
			}
		}
		if tt != nil {
			tt.Frame()
		}
		if cond() {
			return true
		}
		time.Sleep(5 * time.Millisecond)
	}
	return false
}

func TestDramaModeViewFlow(t *testing.T) {
	svc := &fakeDramaService{}
	a := withRoots(&app{
		pages:        []*page{stub("推荐", 1)},
		posted:       make(chan func(), 64),
		settingsFile: filepath.Join(t.TempDir(), "settings.json"),
		volume:       1,
		speed:        1,
		mode:         modeXifan,
		openDramaStream: func(_ context.Context, rawURL string, opts media.StreamOptions, _, _ bool) (players, error) {
			fp := &fakeHGVideoPlayer{url: rawURL, opts: opts, dur: time.Minute, volume: 1, speed: 1}
			return players{vp: fp}, nil
		},
	})
	d := newDramaApp(modeXifan, "西饭短剧", "搜索西饭短剧…", "", svc)
	a.xf = d
	tt := newTester(a)
	t.Cleanup(func() { a.xfClose() })

	if !drainDrama(a, tt, func() bool { return d.home.loaded && len(d.genres) > 0 }) {
		t.Fatalf("list did not load: %+v", d.home)
	}
	if !tt.HasText("测试剧一") || !tt.HasText("喜剧") {
		t.Fatalf("list view missing content: %q", tt.Texts())
	}

	if err := tt.Click("测试剧一"); err != nil {
		t.Fatalf("click card: %v", err)
	}
	if !drainDrama(a, tt, func() bool { return d.detail != nil }) {
		t.Fatalf("detail did not load: err=%q", d.detailErr)
	}
	tt.Frame()
	if !tt.HasText("选集") || !tt.HasText("第 1 集") {
		t.Fatalf("detail view missing episodes: %q", tt.Texts())
	}

	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if d.detailID != "" {
		t.Fatalf("escape did not leave detail: %q", d.detailID)
	}

	a.dramaSetGenre(d, "g2")
	if !drainDrama(a, tt, func() bool { return d.home.loaded && d.home.page == 1 }) {
		t.Fatal("genre reload did not finish")
	}
	svc.mu.Lock()
	kind, arg := svc.lastKind, svc.lastArg
	svc.mu.Unlock()
	if kind != "browse" || arg != "g2" {
		t.Fatalf("genre did not reach service: %s %s", kind, arg)
	}

	a.query = "热剧"
	a.dramaSearch(d, "热剧")
	if !drainDrama(a, tt, func() bool { return d.search.loaded }) {
		t.Fatal("search did not load")
	}
	tt.Frame()
	if !tt.HasText("搜索结果剧") {
		t.Fatalf("search view missing results: %q", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if d.searching {
		t.Fatal("escape did not leave search")
	}

	// Open the detail again and play its first episode through the fake stream.
	a.dramaOpenDetail(d, "xifan:src:1")
	if !drainDrama(a, tt, func() bool { return d.detail != nil }) {
		t.Fatal("detail did not load for playback")
	}
	a.dramaPlay(d, 0)
	if !drainDrama(a, tt, func() bool { return d.player != nil && d.player.pl.vp != nil }) {
		t.Fatalf("episode did not open: %+v", d.player)
	}
	tt.Frame()
	if !tt.HasText("暂停") {
		t.Fatalf("player controls missing: %q", tt.Texts())
	}
	a.dramaTogglePlay(d)
	if !d.player.paused {
		t.Fatal("toggle did not pause")
	}
	a.dramaStep(d, 1)
	if !drainDrama(a, tt, func() bool { return d.player != nil && d.player.idx == 1 && d.player.pl.vp != nil }) {
		t.Fatal("next episode did not open")
	}
	a.dramaStep(d, 1) // the third is locked
	if d.player.idx != 1 {
		t.Fatalf("locked episode opened: idx=%d", d.player.idx)
	}
	a.xfClose()
	if a.mainVideo.player != nil {
		t.Fatal("player not released on close")
	}
}
