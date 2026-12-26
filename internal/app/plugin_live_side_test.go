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
	"time"

	"douyin/internal/plugin"
)

type fakeLiveGiftCall struct {
	workID string
	giftID int64
	count  int
}

// fakeLivePlugin serves one AcFun-style live room: its side rail asks
// liveSide for 观众 / 贡献 / 守护 / 礼物, its follow goes through interact
// and its 弹幕 posts through postComment.
type fakeLivePlugin struct {
	plugin.BaseInstance
	mu        sync.Mutex
	tabs      []string
	gifts     []fakeLiveGiftCall
	interacts []fakeVideoInteractCall
	comments  []plugin.CommentPostInput
}

func (f *fakeLivePlugin) MediaClient() *http.Client { return &http.Client{} }

func (f *fakeLivePlugin) Detail(_ context.Context, variantID string) (plugin.WorkDetail, error) {
	return plugin.WorkDetail{
		Card: plugin.CatalogCard{
			ID:          variantID,
			WorkID:      variantID,
			Title:       "直播间",
			ContentKind: "video",
			PosterURL:   "https://cdn.example.com/live.jpg",
			Playable:    true,
			Actors:      []string{"主播"},
			AuthorID:    "777",
			AvatarURL:   "https://cdn.example.com/a.png",
		},
		Social: &plugin.NoteSocial{
			AuthorID:     "777",
			AuthorName:   "主播",
			AuthorAvatar: "https://cdn.example.com/a.png",
		},
	}, nil
}

func (f *fakeLivePlugin) AllEpisodes(_ context.Context, _ string) ([]plugin.EpisodeItem, error) {
	return []plugin.EpisodeItem{{ID: "live:777", Number: 1, Title: "直播", Token: "live|777"}}, nil
}

func (f *fakeLivePlugin) Episodes(ctx context.Context, variantID string, _, limit int) (plugin.EpisodePage, error) {
	eps, err := f.AllEpisodes(ctx, variantID)
	if err != nil {
		return plugin.EpisodePage{}, err
	}
	return plugin.EpisodePage{Episodes: eps, Limit: limit, TotalCount: len(eps)}, nil
}

func (f *fakeLivePlugin) ResolveEpisode(_ context.Context, token string) (plugin.EpisodeResolve, error) {
	return plugin.EpisodeResolve{EpisodeID: "777", EpisodeToken: token, DisplayName: "直播"}, nil
}

func (f *fakeLivePlugin) ResolvePlayable(_ context.Context, token, _ string) (plugin.ResolvedStream, error) {
	return plugin.ResolvedStream{
		StreamURL:    "https://cdn.example.com/v.mp4",
		URLKind:      "mp4",
		ProviderID:   "p",
		Label:        "高清",
		EpisodeID:    "777",
		EpisodeToken: token,
	}, nil
}

func (f *fakeLivePlugin) Comments(_ context.Context, _, _, _, _ string) (plugin.CommentsPage, error) {
	return plugin.CommentsPage{}, nil
}

func (f *fakeLivePlugin) PostComment(_ context.Context, in plugin.CommentPostInput) (plugin.CommentItem, error) {
	f.mu.Lock()
	f.comments = append(f.comments, in)
	f.mu.Unlock()
	return plugin.CommentItem{Author: "我", Text: in.Text, TimeText: "刚刚"}, nil
}

func (f *fakeLivePlugin) Interact(_ context.Context, workID, action string, on bool) error {
	f.mu.Lock()
	f.interacts = append(f.interacts, fakeVideoInteractCall{workID: workID, action: action, on: on})
	f.mu.Unlock()
	return nil
}

func (f *fakeLivePlugin) LiveSide(_ context.Context, workID, tab string) (plugin.LiveSidePage, error) {
	f.mu.Lock()
	f.tabs = append(f.tabs, tab)
	f.mu.Unlock()
	switch tab {
	case "viewers":
		return plugin.LiveSidePage{Users: []plugin.LiveUser{{ID: "1001", Name: "观众甲", Avatar: "https://cdn.example.com/v.png", Note: "12AC币"}}}, nil
	case "contributors":
		return plugin.LiveSidePage{Users: []plugin.LiveUser{{ID: "1002", Name: "贡献甲", Note: "99AC币"}}}, nil
	case "guards":
		return plugin.LiveSidePage{Users: []plugin.LiveUser{{ID: "1003", Name: "守护甲", Friendship: 345, MedalLevel: 12}}}, nil
	case "gifts":
		return plugin.LiveSidePage{Gifts: []plugin.LiveGift{{ID: 11, Name: "香蕉礼物", Pic: "https://cdn.example.com/gift.png", Price: 10}}}, nil
	}
	return plugin.LiveSidePage{}, fmt.Errorf("unknown tab %q", tab)
}

func (f *fakeLivePlugin) SendLiveGift(_ context.Context, workID string, giftID int64, count int) error {
	f.mu.Lock()
	f.gifts = append(f.gifts, fakeLiveGiftCall{workID: workID, giftID: giftID, count: count})
	f.mu.Unlock()
	return nil
}

func (f *fakeLivePlugin) askedTabs() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.tabs...)
}

func (f *fakeLivePlugin) sentGifts() []fakeLiveGiftCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]fakeLiveGiftCall(nil), f.gifts...)
}

func (f *fakeLivePlugin) postedComments() []plugin.CommentPostInput {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]plugin.CommentPostInput(nil), f.comments...)
}

func openLiveRoomPlayer(t *testing.T) (*pluginTestEnv, *pluginApp, *fakeLivePlugin) {
	t.Helper()
	env := newPluginTestEnv(t)
	t.Cleanup(env.a.pluginsClose)
	m := plugin.Manifest{
		ID:           "liveapp",
		Name:         "LiveApp",
		Label:        "LiveApp",
		Group:        plugin.GroupVideoCommunity,
		VideoColumns: true,
		Capabilities: []string{
			plugin.CapHome, plugin.CapCatalog, plugin.CapDetail, plugin.CapComments,
			plugin.CapCommentPost, plugin.CapInteract, plugin.CapDanmaku,
		},
		Channels: []plugin.ChannelSpec{{ID: "all", Title: "全部", Kind: "grid"}},
	}
	fake := &fakeLivePlugin{}
	reg := env.a.ensurePluginRegistry()
	reg.RegisterCustom(m, func(man plugin.Manifest, _ plugin.RuntimeConfig, hist *plugin.HistoryStore) (plugin.Instance, error) {
		fake.M = man
		fake.Hist = hist
		return fake, nil
	})
	internPluginManifest(m)
	env.a.switchMode(pluginMode("liveapp"))
	p := env.a.ensureActivePlugin()
	if p == nil {
		t.Fatal("plugin liveapp did not become active")
	}
	env.a.pluginOpenCardFor(p, plugin.CatalogCard{
		ID: "live:777", Title: "直播间", ContentKind: "video", Playable: true,
		AuthorID: "777", Actors: []string{"主播"},
	})
	env.wait(t, "the live room to play", func() bool {
		pl := p.player
		return pl != nil && pl.detailLoaded && !pl.detailLoading && len(pl.episodes) > 0 && pl.pl.vp != nil
	})
	return env, p, fake
}

func TestPluginLiveDrawerTabsAndDanmaku(t *testing.T) {
	t.Parallel()
	env, p, fake := openLiveRoomPlayer(t)
	env.wait(t, "the live side drawer", func() bool {
		return env.tt.HasText("弹幕") && env.tt.HasText("观众") && env.tt.HasText("礼物")
	})
	env.tt.Frame()
	for _, want := range []string{"主播", "UID 777", "弹幕", "观众", "贡献", "守护", "礼物", "等待弹幕…"} {
		if !env.tt.HasText(want) {
			t.Errorf("live drawer missing %q: %q", want, env.tt.Texts())
		}
	}
	exact := func(want string) bool {
		for _, s := range env.tt.Texts() {
			if s == want {
				return true
			}
		}
		return false
	}
	for _, gone := range []string{"往期视频", "为你推荐", "选集与季数", "评论", "收藏", "标记已看"} {
		if exact(gone) {
			t.Errorf("live drawer still shows %q: %q", gone, env.tt.Texts())
		}
	}

	// The 弹幕 tab posts through the plugin's postComment as a danmaku.
	pl := p.player
	if pl.comments == nil || !pl.comments.live {
		t.Fatal("live chat state missing")
	}
	pl.comments.draft = "弹幕一"
	env.tt.Frame()
	if err := env.tt.Click("发送"); err != nil {
		t.Fatalf("click 发送: %v", err)
	}
	env.wait(t, "the danmaku posted", func() bool {
		return env.tt.HasText("弹幕一") && len(fake.postedComments()) == 1
	})
	posts := fake.postedComments()
	if posts[0].WorkID != "live:777" || posts[0].Text != "弹幕一" {
		t.Errorf("postComment = %+v", posts[0])
	}

	// 关注 toggles through interact.
	if err := env.tt.Click("关注"); err != nil {
		t.Fatalf("click 关注: %v", err)
	}
	env.wait(t, "the host followed", func() bool {
		return pl.detail.Social != nil && pl.detail.Social.Following && env.tt.HasText("已关注")
	})
	// The follow button text now reads 已关注; the tab with 观众 still switches.
	if err := env.tt.Click("观众"); err != nil {
		t.Fatalf("click 观众: %v", err)
	}
	env.wait(t, "the viewers list", func() bool {
		return env.tt.HasText("观众甲") && env.tt.HasText("12AC币")
	})
	if env.tt.HasText("弹幕一") {
		t.Errorf("switching to 观众 kept the danmaku list: %q", env.tt.Texts())
	}

	if err := env.tt.Click("贡献"); err != nil {
		t.Fatalf("click 贡献: %v", err)
	}
	env.wait(t, "the contributors list", func() bool { return env.tt.HasText("贡献甲") })

	if err := env.tt.Click("守护"); err != nil {
		t.Fatalf("click 守护: %v", err)
	}
	env.wait(t, "the guards list", func() bool {
		return env.tt.HasText("守护甲") && env.tt.HasText("亲密度 345")
	})

	if err := env.tt.Click("礼物"); err != nil {
		t.Fatalf("click 礼物: %v", err)
	}
	env.wait(t, "the gifts list", func() bool {
		return env.tt.HasText("香蕉礼物") && env.tt.HasText("10 AC币")
	})
	if err := env.tt.Click("香蕉礼物"); err != nil {
		t.Fatalf("click gift: %v", err)
	}
	env.wait(t, "the gift sent", func() bool {
		gifts := fake.sentGifts()
		return len(gifts) == 1 && gifts[0] == (fakeLiveGiftCall{workID: "live:777", giftID: 11, count: 1})
	})
	env.wait(t, "the gift toast", func() bool {
		return env.tt.HasText("已送出 香蕉礼物")
	})

	tabs := strings.Join(fake.askedTabs(), ",")
	for _, want := range []string{"viewers", "contributors", "guards", "gifts"} {
		if !strings.Contains(tabs, want) {
			t.Errorf("liveSide tabs asked = %s, missing %s", tabs, want)
		}
	}
	// Revisiting a loaded tab must not ask the plugin again.
	before := len(fake.askedTabs())
	if err := env.tt.Click("观众"); err != nil {
		t.Fatalf("click 观众 again: %v", err)
	}
	env.wait(t, "the cached viewers list", func() bool { return env.tt.HasText("观众甲") })
	if after := len(fake.askedTabs()); after != before {
		t.Errorf("liveSide asked %d times again for a loaded tab (%d -> %d)", after-before, before, after)
	}
}

// TestPluginLiveChatStreamsIntoDanmakuTab checks that a live room's pushed chat
// feed fills the 弹幕 tab, flies chat lines with the overlay on, folds the
// composer's own echo, and stops when the player closes.
func TestPluginLiveChatStreamsIntoDanmakuTab(t *testing.T) {
	t.Parallel()
	env, p, _ := openLiveRoomPlayer(t)
	pl := p.player
	type feed struct {
		ctx  context.Context
		emit func(pluginLiveChatEvent)
	}
	started := make(chan feed, 1)
	env.a.pluginLiveChatOpen = func(ctx context.Context, uid int64, emit func(pluginLiveChatEvent), setState func(bool, string)) error {
		started <- feed{ctx: ctx, emit: emit}
		setState(true, "")
		emit(pluginLiveChatEvent{Author: "观众甲", Text: "你好弹幕", Fly: true})
		emit(pluginLiveChatEvent{Author: "观众乙", Text: "进入直播间"})
		<-ctx.Done()
		return nil
	}
	env.wait(t, "the live chat feed lines", func() bool {
		return env.tt.HasText("你好弹幕") && env.tt.HasText("观众甲") && env.tt.HasText("进入直播间")
	})
	f := <-started

	// Only the chat message flies; the room notice stays in the rail.
	if len(pl.danmaku) != 1 || !strings.Contains(pl.danmaku[0].Text, "你好弹幕") {
		t.Errorf("flying live danmaku = %+v, want one 你好弹幕 line", pl.danmaku)
	}
	// Live chat lines have no reply button and no 没有更多评论了 footer.
	if env.tt.HasText("回复") || env.tt.HasText("没有更多评论了") {
		t.Errorf("live chat shows comment-only affordances: %q", env.tt.Texts())
	}

	// Sending appends at the bottom; its feed echo is folded, not shown twice.
	pl.comments.draft = "我发的弹幕"
	env.tt.Frame()
	if err := env.tt.Click("发送"); err != nil {
		t.Fatalf("click 发送: %v", err)
	}
	env.wait(t, "the sent live danmaku", func() bool { return env.tt.HasText("我发的弹幕") })
	f.emit(pluginLiveChatEvent{Author: "我", Text: "我发的弹幕", Fly: true})
	f.emit(pluginLiveChatEvent{Author: "观众丙", Text: "结束标记"})
	env.wait(t, "the feed to drain", func() bool { return env.tt.HasText("结束标记") })
	seen := 0
	for _, it := range pl.comments.items {
		if it.Text == "我发的弹幕" {
			seen++
		}
	}
	if seen != 1 {
		t.Errorf("own danmaku shown %d times, want once: %+v", seen, pl.comments.items)
	}

	env.a.pluginStopPlayerFor(p)
	select {
	case <-f.ctx.Done():
	case <-time.After(time.Second):
		t.Error("closing the live player left the chat feed running")
	}
}
