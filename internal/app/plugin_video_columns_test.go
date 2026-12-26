// Copyright 2026 MyDouyin Authors
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"

	"douyin/internal/plugin"
)

type fakeVideoInteractCall struct {
	workID string
	action string
	on     bool
}

// fakeVideoColumnsPlugin is a plugin serving one video (or a series) whose
// side panel opts into videoColumns: its BrowseCatalog answers the UP's
// past videos and the recommendations lists the panel asks for, and its
// Interact records the rail's 点赞 / 投蕉 / 鼓励 presses.
type fakeVideoColumnsPlugin struct {
	plugin.BaseInstance
	mu        sync.Mutex
	lists     []string
	interacts []fakeVideoInteractCall
	episodes  int
	authorID  string
}

func (f *fakeVideoColumnsPlugin) MediaClient() *http.Client { return &http.Client{} }

func (f *fakeVideoColumnsPlugin) Detail(_ context.Context, variantID string) (plugin.WorkDetail, error) {
	return plugin.WorkDetail{
		Card: plugin.CatalogCard{
			ID:          variantID,
			WorkID:      variantID,
			Title:       "当前视频",
			ContentKind: "video",
			PosterURL:   "https://cdn.example.com/current.jpg",
			Playable:    true,
			Actors:      []string{"UP主"},
			AuthorID:    f.authorID,
			AvatarURL:   "https://cdn.example.com/avatar.png",
		},
		Social:            &plugin.NoteSocial{Likes: 31, Bananas: 22, Collects: 11, Reactions: true},
		TotalEpisodeCount: f.episodes,
	}, nil
}

func (f *fakeVideoColumnsPlugin) Interact(_ context.Context, workID, action string, on bool) error {
	f.mu.Lock()
	f.interacts = append(f.interacts, fakeVideoInteractCall{workID: workID, action: action, on: on})
	f.mu.Unlock()
	return nil
}

func (f *fakeVideoColumnsPlugin) interactCalls() []fakeVideoInteractCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]fakeVideoInteractCall(nil), f.interacts...)
}

func (f *fakeVideoColumnsPlugin) AllEpisodes(_ context.Context, _ string) ([]plugin.EpisodeItem, error) {
	n := max(1, f.episodes)
	eps := make([]plugin.EpisodeItem, n)
	for i := range n {
		eps[i] = plugin.EpisodeItem{
			ID:     fmt.Sprintf("ep%d", i+1),
			Number: i + 1,
			Title:  fmt.Sprintf("第%d集", i+1),
			Token:  fmt.Sprintf("tok%d", i+1),
		}
	}
	return eps, nil
}

func (f *fakeVideoColumnsPlugin) Episodes(ctx context.Context, variantID string, offset, limit int) (plugin.EpisodePage, error) {
	eps, err := f.AllEpisodes(ctx, variantID)
	if err != nil {
		return plugin.EpisodePage{}, err
	}
	return plugin.EpisodePage{Episodes: eps, Offset: 0, Limit: limit, TotalCount: len(eps)}, nil
}

func (f *fakeVideoColumnsPlugin) ResolveEpisode(_ context.Context, token string) (plugin.EpisodeResolve, error) {
	return plugin.EpisodeResolve{EpisodeID: "id-" + token, EpisodeToken: token, DisplayName: "正片"}, nil
}

func (f *fakeVideoColumnsPlugin) ResolvePlayable(_ context.Context, token, _ string) (plugin.ResolvedStream, error) {
	return plugin.ResolvedStream{
		StreamURL:    "https://cdn.example.com/v.mp4",
		URLKind:      "mp4",
		ProviderID:   "p",
		Label:        "1080P",
		EpisodeID:    "id-" + token,
		EpisodeToken: token,
	}, nil
}

func (f *fakeVideoColumnsPlugin) Comments(_ context.Context, workID, cursor, root, replyCursor string) (plugin.CommentsPage, error) {
	return plugin.CommentsPage{Comments: []plugin.CommentItem{
		{ID: "c1", Author: "路人", Text: "评论甲"},
	}}, nil
}

func (f *fakeVideoColumnsPlugin) BrowseCatalog(_ context.Context, q plugin.BrowseQuery) (plugin.BrowsePage, error) {
	list := q.Filters["list"]
	f.mu.Lock()
	f.lists = append(f.lists, list)
	f.mu.Unlock()
	switch list {
	case "user:999:videos":
		return plugin.BrowsePage{Page: 1, Cards: []plugin.CatalogCard{
			{ID: "ac12345", Title: "当前视频", ContentKind: "video", PosterURL: "https://cdn.example.com/current.jpg", DurationSec: 120},
			{ID: "ac555", Title: "往期视频甲", ContentKind: "video", PosterURL: "https://cdn.example.com/past.jpg", DurationSec: 65, MetaItems: []string{"1.2万 播放"}},
		}}, nil
	case "related:ac12345":
		return plugin.BrowsePage{Page: 1, Cards: []plugin.CatalogCard{
			{ID: "ac777", Title: "为你推荐甲", ContentKind: "video", PosterURL: "https://cdn.example.com/rec.jpg", DurationSec: 200, MetaItems: []string{"3 万 播放"}},
		}}, nil
	}
	return plugin.BrowsePage{}, plugin.ErrUnsupported
}

func (f *fakeVideoColumnsPlugin) listsAsked() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.lists...)
}

// openVideoColumnsPlayer opens a single video of a fake plugin that opts in
// (or not) to the videoColumns side panel.
func openVideoColumnsPlayer(t *testing.T, videoColumns bool, episodes int, authorID string) (*pluginTestEnv, *pluginApp, *fakeVideoColumnsPlugin) {
	return openVideoColumnsWork(t, videoColumns, episodes, authorID, "ac12345", "当前视频")
}

func openVideoColumnsWork(t *testing.T, videoColumns bool, episodes int, authorID, id, title string) (*pluginTestEnv, *pluginApp, *fakeVideoColumnsPlugin) {
	t.Helper()
	env := newPluginTestEnv(t)
	t.Cleanup(env.a.pluginsClose)
	m := plugin.Manifest{
		ID:           "vcols",
		Name:         "VideoCols",
		Label:        "VideoCols",
		Group:        plugin.GroupVideoCommunity,
		VideoColumns: videoColumns,
		Capabilities: []string{
			plugin.CapHome, plugin.CapCatalog, plugin.CapDetail, plugin.CapComments, plugin.CapInteract,
		},
		Channels: []plugin.ChannelSpec{{ID: "all", Title: "全部", Kind: "grid"}},
	}
	fake := &fakeVideoColumnsPlugin{episodes: episodes, authorID: authorID}
	reg := env.a.ensurePluginRegistry()
	reg.RegisterCustom(m, func(man plugin.Manifest, _ plugin.RuntimeConfig, hist *plugin.HistoryStore) (plugin.Instance, error) {
		fake.M = man
		fake.Hist = hist
		return fake, nil
	})
	internPluginManifest(m)
	env.a.switchMode(pluginMode("vcols"))
	p := env.a.ensureActivePlugin()
	if p == nil {
		t.Fatal("plugin vcols did not become active")
	}

	env.a.pluginOpenCardFor(p, plugin.CatalogCard{
		ID: id, Title: title, ContentKind: "video", Playable: true,
		AuthorID: authorID, Actors: []string{"UP主"},
	})
	env.wait(t, "the video to play", func() bool {
		pl := p.player
		return pl != nil && pl.detailLoaded && !pl.detailLoading && len(pl.episodes) > 0 && pl.pl.vp != nil
	})
	return env, p, fake
}

func TestPluginVideoSideColumnsForSingleVideo(t *testing.T) {
	env, p, fake := openVideoColumnsPlayer(t, true, 1, "999")
	env.wait(t, "the UP's videos and recommendations", func() bool {
		pl := p.player
		return pl != nil && pl.side.upLoaded && pl.side.relLoaded
	})
	env.tt.Frame()

	// The side panel is the UP's avatar and ID over tabs for 往期视频, 评论
	// and 为你推荐 — not 选集与季数 — with one list showing at a time.
	if env.tt.HasText("选集与季数") {
		t.Errorf("single video still shows 选集与季数: %q", env.tt.Texts())
	}
	for _, want := range []string{"UP主", "UID 999", "往期视频", "评论", "为你推荐"} {
		if !env.tt.HasText(want) {
			t.Errorf("video side panel missing %q: %q", want, env.tt.Texts())
		}
	}
	if !env.tt.HasText("往期视频甲") {
		t.Errorf("default tab should show the UP's videos: %q", env.tt.Texts())
	}
	if env.tt.HasText("评论甲") || env.tt.HasText("为你推荐甲") {
		t.Errorf("inactive tabs should not show their content: %q", env.tt.Texts())
	}

	pl := p.player
	if pl.side.upErr != "" || pl.side.relErr != "" {
		t.Fatalf("video side lists errored: up=%q rel=%q", pl.side.upErr, pl.side.relErr)
	}
	// The video playing is left out of its own 往期视频; the lists came from
	// the plugin's BrowseCatalog list filter.
	if len(pl.side.upVideos) != 1 || pl.side.upVideos[0].ID != "ac555" {
		t.Errorf("upVideos = %+v, want only ac555", pl.side.upVideos)
	}
	if len(pl.side.related) != 1 || pl.side.related[0].ID != "ac777" {
		t.Errorf("related = %+v, want only ac777", pl.side.related)
	}
	asked := fake.listsAsked()
	for _, list := range []string{"user:999:videos", "related:ac12345"} {
		if !strings.Contains(strings.Join(asked, ","), list) {
			t.Errorf("BrowseCatalog lists = %v, missing %s", asked, list)
		}
	}

	if err := env.tt.Click("评论"); err != nil {
		t.Fatalf("click 评论 tab: %v", err)
	}
	env.wait(t, "the comments tab", func() bool {
		return env.tt.HasText("评论甲")
	})
	if env.tt.HasText("往期视频甲") || env.tt.HasText("为你推荐甲") {
		t.Errorf("评论 tab should replace the other lists: %q", env.tt.Texts())
	}

	if err := env.tt.Click("为你推荐"); err != nil {
		t.Fatalf("click 为你推荐 tab: %v", err)
	}
	env.wait(t, "the recommendations tab", func() bool {
		return env.tt.HasText("为你推荐甲")
	})
	if env.tt.HasText("评论甲") || env.tt.HasText("往期视频甲") {
		t.Errorf("为你推荐 tab should replace the other lists: %q", env.tt.Texts())
	}

	if err := env.tt.Click("往期视频"); err != nil {
		t.Fatalf("click 往期视频 tab: %v", err)
	}
	env.wait(t, "back on the 往期视频 tab", func() bool {
		return env.tt.HasText("往期视频甲")
	})
}

func TestPluginDrawerSocialReactionsForSeries(t *testing.T) {
	// A multi-episode work (AcFun's 剧场) has no single-video rail; its
	// 选集与季数 drawer carries 点赞 / 投蕉 with the series' counts instead.
	env, p, fake := openVideoColumnsPlayer(t, true, 2, "999")
	env.tt.Frame()
	for _, want := range []string{"选集与季数", "点赞", "投蕉", "31", "22"} {
		if !env.tt.HasText(want) {
			t.Fatalf("series drawer missing %q: %q", want, env.tt.Texts())
		}
	}
	if env.tt.HasText("往期视频") {
		t.Errorf("series drawer should not show the video side tabs: %q", env.tt.Texts())
	}
	pl := p.player
	lastCall := func() fakeVideoInteractCall {
		t.Helper()
		calls := fake.interactCalls()
		if len(calls) == 0 {
			t.Fatal("no interact call recorded")
		}
		return calls[len(calls)-1]
	}

	if err := env.tt.Click("点赞"); err != nil {
		t.Fatalf("click 点赞: %v", err)
	}
	env.wait(t, "series liked", func() bool {
		return pl.detail.Social != nil && pl.detail.Social.Liked && pl.detail.Social.Likes == 32
	})
	if got := lastCall(); got != (fakeVideoInteractCall{workID: "ac12345", action: plugin.InteractLike, on: true}) {
		t.Errorf("like interact = %+v", got)
	}
	// 标记已看 must neither read nor clear the series' like.
	if err := env.tt.Click("标记已看"); err != nil {
		t.Fatalf("click 标记已看: %v", err)
	}
	env.wait(t, "series watched without touching the like", func() bool {
		return pl.detail.Card.Watched && pl.detail.Social.Liked && pl.detail.Social.Likes == 32
	})
	if err := env.tt.Click("投蕉"); err != nil {
		t.Fatalf("click 投蕉: %v", err)
	}
	env.wait(t, "series banana thrown", func() bool {
		return pl.detail.Social != nil && pl.detail.Social.Bananaed && pl.detail.Social.Bananas == 23
	})
	if got := lastCall(); got != (fakeVideoInteractCall{workID: "ac12345", action: plugin.InteractBanana, on: true}) {
		t.Errorf("banana interact = %+v", got)
	}
	env.wait(t, "banana toast", func() bool {
		return env.tt.HasText("投蕉成功，喂了 1 根香蕉")
	})
}

func TestPluginTheaterFollowReplacesCollect(t *testing.T) {
	// A 剧场 series' 收藏 is really 追剧: the header labels it so and its
	// state follows the series, not a saved video.
	env, p, fake := openVideoColumnsWork(t, false, 2, "999", "theater:12345", "剧场剧名")
	env.tt.Frame()
	shows := func(want string) bool {
		for _, s := range env.tt.Texts() {
			if s == want {
				return true
			}
		}
		return false
	}
	for _, gone := range []string{"收藏", "已收藏"} {
		if shows(gone) {
			t.Errorf("theater header still shows %q: %q", gone, env.tt.Texts())
		}
	}
	if !shows("追剧") {
		t.Fatalf("theater header missing 追剧: %q", env.tt.Texts())
	}
	pl := p.player
	if err := env.tt.Click("追剧"); err != nil {
		t.Fatalf("click 追剧: %v", err)
	}
	env.wait(t, "series followed", func() bool {
		return pl.detail.Social != nil && pl.detail.Social.Collected
	})
	calls := fake.interactCalls()
	if len(calls) == 0 || calls[len(calls)-1] != (fakeVideoInteractCall{workID: "theater:12345", action: plugin.InteractCollect, on: true}) {
		t.Errorf("follow interact = %+v", calls)
	}
	env.wait(t, "follow toast and label", func() bool {
		return shows("已追剧") && shows("已加入追剧")
	})
	if err := env.tt.Click("已追剧"); err != nil {
		t.Fatalf("click 已追剧: %v", err)
	}
	env.wait(t, "series unfollowed", func() bool {
		return pl.detail.Social != nil && !pl.detail.Social.Collected
	})
	calls = fake.interactCalls()
	if len(calls) < 2 || calls[len(calls)-1] != (fakeVideoInteractCall{workID: "theater:12345", action: plugin.InteractCollect, on: false}) {
		t.Errorf("unfollow interact = %+v", calls)
	}
	env.wait(t, "unfollow toast and label", func() bool {
		return shows("追剧") && shows("已取消追剧")
	})
}

func TestPluginVideoSideColumnsInTheater(t *testing.T) {
	env, p, _ := openVideoColumnsPlayer(t, true, 1, "999")
	env.a.theater = true
	env.tt.Frame()
	// 网页全屏 starts with the panel shut; 展开栏 opens it.
	p.player.drawerOpen = true
	env.wait(t, "the video side tabs in theater mode", func() bool {
		return env.tt.HasText("往期视频甲")
	})
	for _, want := range []string{"UID 999", "往期视频", "评论", "为你推荐"} {
		if !env.tt.HasText(want) {
			t.Errorf("theater video side panel missing %q: %q", want, env.tt.Texts())
		}
	}
	if env.tt.HasText("选集与季数") {
		t.Errorf("theater single video still shows 选集与季数: %q", env.tt.Texts())
	}
	if err := env.tt.Click("为你推荐"); err != nil {
		t.Fatalf("click 为你推荐 tab in theater: %v", err)
	}
	env.wait(t, "the recommendations tab in theater", func() bool {
		return env.tt.HasText("为你推荐甲")
	})
}

func TestPluginVideoSideColumnsUpActions(t *testing.T) {
	env, p, fake := openVideoColumnsPlayer(t, true, 1, "999")
	env.wait(t, "the UP's videos and recommendations", func() bool {
		pl := p.player
		return pl != nil && pl.side.upLoaded && pl.side.relLoaded
	})
	env.tt.Frame()
	for _, want := range []string{"点赞", "投蕉", "鼓励"} {
		if !env.tt.HasText(want) {
			t.Fatalf("UP header missing %q: %q", want, env.tt.Texts())
		}
	}
	pl := p.player
	lastCall := func() fakeVideoInteractCall {
		t.Helper()
		calls := fake.interactCalls()
		if len(calls) == 0 {
			t.Fatal("no interact call recorded")
		}
		return calls[len(calls)-1]
	}
	shows := func(want string) bool {
		for _, s := range env.tt.Texts() {
			if s == want {
				return true
			}
		}
		return false
	}
	// The counters sit next to their buttons: 31 likes, 22 bananas and 11 collects.
	for _, want := range []string{"31", "22", "11"} {
		if !shows(want) {
			t.Fatalf("header counters missing %q: %q", want, env.tt.Texts())
		}
	}

	// 点赞 toggles the video's like and moves its count.
	if err := env.tt.Click("点赞"); err != nil {
		t.Fatalf("click 点赞: %v", err)
	}
	env.wait(t, "like on", func() bool {
		return pl.detail.Social != nil && pl.detail.Social.Liked && pl.detail.Social.Likes == 32
	})
	if !shows("32") || shows("31") {
		t.Errorf("like counter did not move to 32: %q", env.tt.Texts())
	}
	if got := lastCall(); got != (fakeVideoInteractCall{workID: "ac12345", action: plugin.InteractLike, on: true}) {
		t.Errorf("like interact = %+v", got)
	}
	// 标记已看 must neither read nor clear the video's like.
	if err := env.tt.Click("标记已看"); err != nil {
		t.Fatalf("click 标记已看: %v", err)
	}
	env.wait(t, "watched marked without touching the like", func() bool {
		return pl.detail.Card.Watched && pl.detail.Social.Liked && pl.detail.Social.Likes == 32
	})
	if got := lastCall(); got.action != plugin.InteractWatched || !got.on {
		t.Errorf("watched interact = %+v", got)
	}
	if err := env.tt.Click("点赞"); err != nil {
		t.Fatalf("click 点赞 again: %v", err)
	}
	env.wait(t, "like off", func() bool {
		return pl.detail.Social != nil && !pl.detail.Social.Liked && pl.detail.Social.Likes == 31
	})
	if got := lastCall(); got.action != plugin.InteractLike || got.on {
		t.Errorf("unlike interact = %+v", got)
	}

	// 收藏 toggles the favorite and moves its count too.
	if err := env.tt.Click("收藏"); err != nil {
		t.Fatalf("click 收藏: %v", err)
	}
	env.wait(t, "collect on", func() bool {
		return pl.detail.Social != nil && pl.detail.Social.Collected && pl.detail.Social.Collects == 12
	})
	if !shows("12") || shows("11") {
		t.Errorf("collect counter did not move to 12: %q", env.tt.Texts())
	}
	if got := lastCall(); got != (fakeVideoInteractCall{workID: "ac12345", action: plugin.InteractCollect, on: true}) {
		t.Errorf("collect interact = %+v", got)
	}
	if err := env.tt.Click("已收藏"); err != nil {
		t.Fatalf("click 已收藏: %v", err)
	}
	env.wait(t, "collect off", func() bool {
		return pl.detail.Social != nil && !pl.detail.Social.Collected && pl.detail.Social.Collects == 11
	})
	if got := lastCall(); got.action != plugin.InteractCollect || got.on {
		t.Errorf("uncollect interact = %+v", got)
	}

	// 投蕉 and 鼓励 each hand the video one banana, up to 5 a session.
	if err := env.tt.Click("投蕉"); err != nil {
		t.Fatalf("click 投蕉: %v", err)
	}
	env.wait(t, "banana thrown", func() bool {
		return pl.detail.Social != nil && pl.detail.Social.Bananaed && pl.detail.Social.Bananas == 23
	})
	if !shows("23") || shows("22") {
		t.Errorf("banana counter did not move to 23: %q", env.tt.Texts())
	}
	if got := lastCall(); got != (fakeVideoInteractCall{workID: "ac12345", action: plugin.InteractBanana, on: true}) {
		t.Errorf("banana interact = %+v", got)
	}
	env.wait(t, "banana toast", func() bool {
		return env.tt.HasText("投蕉成功，喂了 1 根香蕉")
	})
	if err := env.tt.Click("鼓励"); err != nil {
		t.Fatalf("click 鼓励: %v", err)
	}
	env.wait(t, "encouraged", func() bool {
		return pl.detail.Social != nil && pl.detail.Social.Bananas == 24
	})
	if !shows("24") {
		t.Errorf("encourage did not add to the banana counter: %q", env.tt.Texts())
	}
	if got := lastCall(); got != (fakeVideoInteractCall{workID: "ac12345", action: plugin.InteractEncourage, on: true}) {
		t.Errorf("encourage interact = %+v", got)
	}
	env.wait(t, "encourage toast", func() bool {
		return env.tt.HasText("已鼓励 UP 主")
	})
	calls := len(fake.interactCalls())
	pl.side.bananaSent = pluginVideoBananaLimit
	if err := env.tt.Click("投蕉"); err != nil {
		t.Fatalf("click 投蕉 at the cap: %v", err)
	}
	env.wait(t, "banana cap toast", func() bool {
		return env.tt.HasText("投蕉上限为 5 根")
	})
	if got := len(fake.interactCalls()); got != calls {
		t.Errorf("banana past the cap still called interact: %d -> %d", calls, got)
	}
}

func TestPluginVideoSideColumnsKeepsSeriesEpisodes(t *testing.T) {
	env, p, fake := openVideoColumnsPlayer(t, true, 3, "")
	pl := p.player
	if env.tt.HasText("往期视频") || env.tt.HasText("为你推荐") {
		t.Errorf("a series should keep 选集与季数: %q", env.tt.Texts())
	}
	if !env.tt.HasText("选集与季数") {
		t.Errorf("series missing 选集与季数: %q", env.tt.Texts())
	}
	if pl.side.upLoaded || pl.side.relLoaded || len(fake.listsAsked()) != 0 {
		t.Errorf("a series should not ask for Past videos / recommendations: lists=%v", fake.listsAsked())
	}
}

func TestPluginVideoSideColumnsRequiresManifestOptIn(t *testing.T) {
	env, p, fake := openVideoColumnsPlayer(t, false, 1, "999")
	if !env.tt.HasText("选集与季数") {
		t.Errorf("plugin without videoColumns missing 选集与季数: %q", env.tt.Texts())
	}
	if env.tt.HasText("往期视频") || env.tt.HasText("为你推荐") {
		t.Errorf("plugin without videoColumns got the video side columns: %q", env.tt.Texts())
	}
	if p.player.side.upLoaded || len(fake.listsAsked()) != 0 {
		t.Errorf("plugin without videoColumns should not ask for side lists: %v", fake.listsAsked())
	}
}

// TestPluginWatchFillsMaximizedWindow guards the watch page against falling
// back to the 1500px reading column: in a maximized window that left black
// bands on both sides of the player and its drawer.
func TestPluginWatchFillsMaximizedWindow(t *testing.T) {
	env, _, _ := openVideoColumnsWork(t, true, 1, "9001", "ac777", "宽屏视频")
	env.tt.SetSize(2600, 1300)
	env.tt.Frame()
	r, ok := env.tt.Find("当前视频")
	if !ok {
		t.Fatalf("watch title not found; texts=%v", env.tt.Texts())
	}
	want := contentLeft + biliFeedMargin(2600-contentLeft)
	if r.X < want-12 || r.X > want+12 {
		t.Errorf("title x = %.0f, want about %.0f (the old 1500px column sat at %.0f)",
			r.X, want, contentLeft+pageMargin(2600-contentLeft))
	}
}
