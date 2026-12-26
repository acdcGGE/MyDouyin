// Copyright 2026 MyDouyin Authors
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"sync"
	"testing"

	"douyin/internal/plugin"
)

type fakeTabPlugin struct {
	plugin.BaseInstance
	mu     sync.Mutex
	browse []plugin.BrowseQuery
}

func (f *fakeTabPlugin) HomeFeed(context.Context, string) (plugin.HomeFeed, error) {
	return plugin.HomeFeed{
		Sections: []plugin.FeedSection{{
			ID:    "sec_home",
			Title: "首页推荐位",
			Type:  "grid",
			Cards: []plugin.CatalogCard{{ID: "home_card_1", Title: "测试卡片一", ContentKind: "video", Playable: true}},
		}},
	}, nil
}

func (f *fakeTabPlugin) BrowseCatalog(_ context.Context, q plugin.BrowseQuery) (plugin.BrowsePage, error) {
	f.mu.Lock()
	f.browse = append(f.browse, q)
	f.mu.Unlock()
	return plugin.BrowsePage{Cards: []plugin.CatalogCard{{
		ID:          "card_" + q.Kind,
		Title:       "结果 " + q.Kind,
		ContentKind: "video",
		Playable:    true,
	}}}, nil
}

func (f *fakeTabPlugin) lastBrowse() plugin.BrowseQuery {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.browse) == 0 {
		return plugin.BrowseQuery{}
	}
	return f.browse[len(f.browse)-1]
}

func tabTestManifest() plugin.Manifest {
	return plugin.Manifest{
		ID:      "tabtester",
		Version: "1.0.0",
		Name:    "TabTester",
		Label:   "标签测试",
		Group:   plugin.GroupVideoCommunity,
		Capabilities: []string{
			plugin.CapHome, plugin.CapCatalog, plugin.CapDetail, plugin.CapSearch,
		},
		CatalogTabs: []plugin.CatalogTabSpec{
			{ID: "video", Title: "视频", Icon: "video", Filters: map[string]string{"kind": "video"}, ShowFilters: []string{"kind", "sort"}},
			{ID: "article", Title: "文章", Icon: "article", Filters: map[string]string{"kind": "article"}},
			{ID: "live", Title: "直播", Icon: "live", Filters: map[string]string{"kind": "live"}, ShowFilters: []string{"liveTab"}},
			{ID: "theater", Title: "剧场", Icon: "theater", Filters: map[string]string{"kind": "theater"}, ShowFilters: []string{"theaterKind"}},
			{ID: "mine", Title: "我的", Icon: "mine", Filters: map[string]string{"kind": "mine", "mineTab": "dynamic"}, ShowFilters: []string{"mineTab"}},
		},
		CatalogFilters: []plugin.FilterGroup{
			{Key: "kind", Label: "版块", Options: []plugin.FilterOption{{Value: "video", Label: "全部视频"}, {Value: "rank", Label: "排行榜"}}},
			{Key: "sort", Label: "排序", Options: []plugin.FilterOption{{Value: "newest", Label: "最新发布"}, {Value: "hot", Label: "最多播放"}}},
			{Key: "liveTab", Label: "直播", Options: []plugin.FilterOption{{Value: "all", Label: "所有直播"}, {Value: "follow", Label: "关注主播"}}},
			{Key: "theaterKind", Label: "剧场类型", Options: []plugin.FilterOption{{Value: "60", Label: "全部剧集"}, {Value: "61", Label: "番剧"}}},
			{Key: "mineTab", Label: "我的", Options: []plugin.FilterOption{{Value: "dynamic", Label: "关注动态"}, {Value: "favorites", Label: "我的收藏"}}},
		},
	}
}

// A plugin whose manifest declares catalogTabs gets one dock entry per tab
// instead of a single 影视库 item; selecting a tab starts the catalog on the
// tab's filters and shows only the filter groups that tab names.
func TestPluginCatalogTabsSplitDockAndFilterBar(t *testing.T) {
	env := newPluginTestEnv(t)
	fake := &fakeTabPlugin{}
	m := tabTestManifest()
	reg := env.a.ensurePluginRegistry()
	reg.RegisterCustom(m, func(man plugin.Manifest, _ plugin.RuntimeConfig, hist *plugin.HistoryStore) (plugin.Instance, error) {
		fake.BaseInstance = plugin.BaseInstance{M: man, Hist: hist}
		return fake, nil
	})
	internPluginManifest(m)

	mode := pluginMode("tabtester")
	env.a.switchMode(mode)
	env.wait(t, "tab plugin home loaded", func() bool {
		p := env.a.activePlugin()
		return p != nil && p.id == "tabtester" && p.homeLoaded
	})
	p := env.a.activePlugin()
	for _, want := range []string{"推荐", "视频", "文章", "直播", "剧场", "我的"} {
		if !env.tt.HasText(want) {
			t.Fatalf("tabbed plugin dock missing %q: %q", want, env.tt.Texts())
		}
	}
	if env.tt.HasText("影视库") {
		t.Fatalf("tabbed plugin should replace 影视库 with its tabs: %q", env.tt.Texts())
	}
	// The catalog starts on the first tab, 视频.
	if p.catTab != "video" || p.catFilters["kind"] != "video" || p.catFilters["sort"] != "newest" {
		t.Fatalf("initial tab state = tab %q filters %v, want video/newest", p.catTab, p.catFilters)
	}

	// 1. 视频 tab: kind=video, sort default; 版块 + 排序 pills only.
	if err := env.tt.Click("视频"); err != nil {
		t.Fatal(err)
	}
	env.wait(t, "video tab loaded", func() bool {
		q := fake.lastBrowse()
		return p.root == pluginRootCatalog && p.catalog.loaded && q.Kind == "video" && q.Sort == "newest"
	})
	if got := p.catalog.items[0].ID; got != "card_video" {
		t.Fatalf("video tab first card = %q, want card_video", got)
	}
	for _, want := range []string{"版块", "全部视频", "排行榜", "排序", "最新发布", "最多播放"} {
		if !env.tt.HasText(want) {
			t.Fatalf("video tab missing filter %q: %q", want, env.tt.Texts())
		}
	}
	for _, hidden := range []string{"所有直播", "关注主播", "全部剧集", "番剧"} {
		if env.tt.HasText(hidden) {
			t.Fatalf("video tab shows unrelated filter %q: %q", hidden, env.tt.Texts())
		}
	}

	// Picking another 版块 stays inside the 视频 tab.
	if err := env.tt.Click("排行榜"); err != nil {
		t.Fatal(err)
	}
	env.wait(t, "rank pill reload", func() bool {
		return p.catalog.loaded && fake.lastBrowse().Kind == "rank" && p.catalog.items[0].ID == "card_rank"
	})
	if p.catTab != "video" {
		t.Fatalf("catTab = %q after picking 排行榜, want video", p.catTab)
	}

	// 2. 文章 tab: kind=article, no filter bar at all.
	if err := env.tt.Click("文章"); err != nil {
		t.Fatal(err)
	}
	env.wait(t, "article tab loaded", func() bool {
		return p.catalog.loaded && p.catTab == "article" && fake.lastBrowse().Kind == "article"
	})
	for _, hidden := range []string{"版块", "全部视频", "排行榜", "最新发布", "所有直播", "全部剧集"} {
		if env.tt.HasText(hidden) {
			t.Fatalf("article tab shows filter bar %q: %q", hidden, env.tt.Texts())
		}
	}

	// 3. 直播 tab: kind=live with liveTab=all; only the 直播 filter group.
	if err := env.tt.Click("直播"); err != nil {
		t.Fatal(err)
	}
	env.wait(t, "live tab loaded", func() bool {
		q := fake.lastBrowse()
		return p.catalog.loaded && p.catTab == "live" && q.Kind == "live" && q.Filters["liveTab"] == "all"
	})
	for _, want := range []string{"所有直播", "关注主播"} {
		if !env.tt.HasText(want) {
			t.Fatalf("live tab missing filter %q: %q", want, env.tt.Texts())
		}
	}
	if env.tt.HasText("全部视频") || env.tt.HasText("番剧") {
		t.Fatalf("live tab shows unrelated filters: %q", env.tt.Texts())
	}
	if err := env.tt.Click("关注主播"); err != nil {
		t.Fatal(err)
	}
	env.wait(t, "live follow reload", func() bool {
		q := fake.lastBrowse()
		return p.catalog.loaded && q.Kind == "live" && q.Filters["liveTab"] == "follow"
	})

	// 4. 剧场 tab: kind=theater with theaterKind=60; only the 剧场类型 group.
	if err := env.tt.Click("剧场"); err != nil {
		t.Fatal(err)
	}
	env.wait(t, "theater tab loaded", func() bool {
		q := fake.lastBrowse()
		return p.catalog.loaded && p.catTab == "theater" && q.Kind == "theater" && q.Filters["theaterKind"] == "60"
	})
	for _, want := range []string{"剧场类型", "全部剧集", "番剧"} {
		if !env.tt.HasText(want) {
			t.Fatalf("theater tab missing filter %q: %q", want, env.tt.Texts())
		}
	}
	if env.tt.HasText("所有直播") || env.tt.HasText("全部视频") {
		t.Fatalf("theater tab shows unrelated filters: %q", env.tt.Texts())
	}
	if err := env.tt.Click("番剧"); err != nil {
		t.Fatal(err)
	}
	env.wait(t, "theater kind reload", func() bool {
		q := fake.lastBrowse()
		return p.catalog.loaded && q.Kind == "theater" && q.Filters["theaterKind"] == "61"
	})

	// 5. 我的 tab: kind=mine with mineTab=dynamic; only the 我的 group.
	if err := env.tt.Click("我的"); err != nil {
		t.Fatal(err)
	}
	env.wait(t, "mine tab loaded", func() bool {
		q := fake.lastBrowse()
		return p.catalog.loaded && p.catTab == "mine" && q.Kind == "mine" && q.Filters["mineTab"] == "dynamic"
	})
	for _, want := range []string{"关注动态", "我的收藏"} {
		if !env.tt.HasText(want) {
			t.Fatalf("mine tab missing filter %q: %q", want, env.tt.Texts())
		}
	}
	if env.tt.HasText("全部视频") || env.tt.HasText("番剧") || env.tt.HasText("所有直播") {
		t.Fatalf("mine tab shows unrelated filters: %q", env.tt.Texts())
	}

	// 6. Back to 视频: the tab filters reset to its own defaults.
	if err := env.tt.Click("视频"); err != nil {
		t.Fatal(err)
	}
	env.wait(t, "video tab reload", func() bool {
		q := fake.lastBrowse()
		return p.catalog.loaded && p.catTab == "video" && q.Kind == "video" && q.Sort == "newest" && q.Filters["liveTab"] == "all"
	})
	if p.catFilters["theaterKind"] != "60" {
		t.Fatalf("theaterKind = %q after returning to 视频, want default 60", p.catFilters["theaterKind"])
	}
}
