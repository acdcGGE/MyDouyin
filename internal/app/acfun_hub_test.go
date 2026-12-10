package app

import (
	"testing"
	"time"

	"douyin/internal/acfun"
	"douyin/internal/hub"
)

// A played AcFun video reaches the cross-mode 观看历史 with its own id, the
// bangumi it belongs to (so 剧场 episodes reopen as episodes) and where it
// stopped.
func TestAcfunHubItemCarriesBangumiAndPosition(t *testing.T) {
	dp := &acfunPlayer{
		video:     acfun.Video{ID: "12345", Title: "某视频", Author: "某UP", Cover: "https://example/c.jpg"},
		bangumiID: "6789",
	}
	it := acfunHubItem(dp, 42*time.Second)
	if it.Source != hub.Acfun {
		t.Fatalf("source = %v, want acfun", it.Source)
	}
	if it.ID != "12345" || it.Ref != 6789 {
		t.Fatalf("id/ref = %q/%d, want 12345/6789", it.ID, it.Ref)
	}
	if it.Title != "某视频" || it.Author != "某UP" || it.Cover == "" {
		t.Fatalf("item = %+v", it)
	}
	if it.Progress != 42*time.Second {
		t.Fatalf("progress = %v, want 42s", it.Progress)
	}

	// A standalone video has no bangumi to reopen through.
	it = acfunHubItem(&acfunPlayer{video: acfun.Video{ID: "9"}}, 0)
	if it.Ref != 0 {
		t.Fatalf("standalone ref = %d, want 0", it.Ref)
	}
}

// The hub lists MyAcFun as its own source, so the panel can filter on it.
func TestAcfunIsAHubSource(t *testing.T) {
	found := false
	for _, src := range hub.Sources() {
		if src == hub.Acfun {
			found = true
		}
	}
	if !found {
		t.Fatalf("hub.Sources() lacks acfun: %v", hub.Sources())
	}
	if got := hub.Acfun.Label(); got != "A站" {
		t.Fatalf("label = %q, want A站", got)
	}
}

// The AcFun card shows its playback defaults in 设置 → 各模式专属, and search
// finds them by name.
func TestAcfunSettingsRowsAppear(t *testing.T) {
	a := withRoots(&app{pages: []*page{stub("推荐", 1)}})
	tt := newTester(a)
	a.openSettings(settingsModes)
	a.settingsQuery = "弹幕默认开启"
	tt.Frame()
	tt.Frame()
	if !tt.HasText("弹幕默认开启") {
		t.Fatalf("acfun danmaku setting missing: %q", tt.Texts())
	}
	a.settingsQuery = "本机观看历史"
	tt.Frame()
	tt.Frame()
	if !tt.HasText("本机观看历史 0 条") {
		t.Fatalf("acfun history row missing: %q", tt.Texts())
	}
}
