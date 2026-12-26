// Copyright 2026 MyDouyin Authors
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"net/http"
	"sync"
	"testing"

	"douyin/internal/plugin"
)

// fakeArticleGalleryPlugin serves one article as a gallery work whose detail
// reports the author and 点赞 / 投蕉 / 收藏 counts, and records each interact.
type fakeArticleGalleryPlugin struct {
	plugin.BaseInstance
	mu        sync.Mutex
	interacts []fakeVideoInteractCall
}

func (f *fakeArticleGalleryPlugin) MediaClient() *http.Client { return &http.Client{} }

func (f *fakeArticleGalleryPlugin) Detail(_ context.Context, variantID string) (plugin.WorkDetail, error) {
	return plugin.WorkDetail{
		Card: plugin.CatalogCard{
			ID:          variantID,
			WorkID:      variantID,
			Title:       "测试文章",
			ContentKind: plugin.ContentKindGallery,
			Description: "文章摘要",
			Actors:      []string{"文章作者"},
			AuthorID:    "999",
			AvatarURL:   "https://cdn.example.com/up.png",
		},
		Description: "正文内容",
		Social: &plugin.NoteSocial{
			AuthorID:     "999",
			AuthorName:   "文章作者",
			AuthorAvatar: "https://cdn.example.com/up.png",
			Likes:        31,
			Bananas:      22,
			Collects:     11,
		},
	}, nil
}

func (f *fakeArticleGalleryPlugin) Interact(_ context.Context, workID, action string, on bool) error {
	f.mu.Lock()
	f.interacts = append(f.interacts, fakeVideoInteractCall{workID: workID, action: action, on: on})
	f.mu.Unlock()
	return nil
}

func (f *fakeArticleGalleryPlugin) interactCalls() []fakeVideoInteractCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]fakeVideoInteractCall(nil), f.interacts...)
}

func TestPluginGalleryArticleShowsUpAndInteractionCounts(t *testing.T) {
	t.Parallel()
	env := newPluginTestEnv(t)
	t.Cleanup(env.a.pluginsClose)
	m := plugin.Manifest{
		ID:           "gart",
		Name:         "GalleryArticle",
		Label:        "GalleryArticle",
		Group:        plugin.GroupVideoCommunity,
		Capabilities: []string{plugin.CapHome, plugin.CapDetail, plugin.CapInteract},
	}
	fake := &fakeArticleGalleryPlugin{}
	reg := env.a.ensurePluginRegistry()
	reg.RegisterCustom(m, func(man plugin.Manifest, _ plugin.RuntimeConfig, hist *plugin.HistoryStore) (plugin.Instance, error) {
		fake.M = man
		fake.Hist = hist
		return fake, nil
	})
	internPluginManifest(m)
	env.a.switchMode(pluginMode("gart"))
	p := env.a.ensureActivePlugin()
	if p == nil {
		t.Fatal("plugin gart did not become active")
	}
	p.authInfo.SignedIn = true
	env.a.pluginOpenCardFor(p, plugin.CatalogCard{
		ID: "article:4001", Title: "测试文章", ContentKind: plugin.ContentKindGallery,
	})
	env.wait(t, "article author and actions", func() bool {
		return env.tt.HasText("文章作者") && env.tt.HasText("UID 999") &&
			env.tt.HasText("点赞") && env.tt.HasText("投蕉") && env.tt.HasText("收藏")
	})
	env.tt.Frame()
	shows := func(want string) bool {
		for _, s := range env.tt.Texts() {
			if s == want {
				return true
			}
		}
		return false
	}
	for _, want := range []string{"31", "22", "11"} {
		if !shows(want) {
			t.Fatalf("article counters missing %q: %q", want, env.tt.Texts())
		}
	}
	st := p.wf.notes["article:4001"]
	if st == nil {
		t.Fatal("article note state missing")
	}
	lastCall := func() fakeVideoInteractCall {
		t.Helper()
		calls := fake.interactCalls()
		if len(calls) == 0 {
			t.Fatal("no interact call recorded")
		}
		return calls[len(calls)-1]
	}

	// 点赞 toggles the article's like and moves its count.
	if err := env.tt.Click("点赞"); err != nil {
		t.Fatalf("click 点赞: %v", err)
	}
	env.wait(t, "article liked", func() bool {
		return st.social.Liked && st.social.Likes == 32 && !st.busy[plugin.InteractLike]
	})
	if !shows("32") || shows("31") {
		t.Errorf("article like counter did not move to 32: %q", env.tt.Texts())
	}
	if got := lastCall(); got != (fakeVideoInteractCall{workID: "article:4001", action: plugin.InteractLike, on: true}) {
		t.Errorf("like interact = %+v", got)
	}

	// 收藏 toggles the favorite and moves its count.
	if err := env.tt.Click("收藏"); err != nil {
		t.Fatalf("click 收藏: %v", err)
	}
	env.wait(t, "article collected", func() bool {
		return st.social.Collected && st.social.Collects == 12 && !st.busy[plugin.InteractCollect]
	})
	if !shows("12") || shows("11") {
		t.Errorf("article collect counter did not move to 12: %q", env.tt.Texts())
	}
	if got := lastCall(); got != (fakeVideoInteractCall{workID: "article:4001", action: plugin.InteractCollect, on: true}) {
		t.Errorf("collect interact = %+v", got)
	}

	// 投蕉 feeds one banana and moves its count, up to 5 a session.
	if err := env.tt.Click("投蕉"); err != nil {
		t.Fatalf("click 投蕉: %v", err)
	}
	env.wait(t, "article banana thrown", func() bool {
		return st.social.Bananaed && st.social.Bananas == 23 && !st.busy[plugin.InteractBanana]
	})
	if !shows("23") || shows("22") {
		t.Errorf("article banana counter did not move to 23: %q", env.tt.Texts())
	}
	if got := lastCall(); got != (fakeVideoInteractCall{workID: "article:4001", action: plugin.InteractBanana, on: true}) {
		t.Errorf("banana interact = %+v", got)
	}
	env.wait(t, "banana toast", func() bool { return env.tt.HasText("投蕉成功，喂了 1 根香蕉") })
	for st.bananaSent < pluginVideoBananaLimit {
		want := st.social.Bananas + 1
		if err := env.tt.Click("投蕉"); err != nil {
			t.Fatalf("click 投蕉 to the cap: %v", err)
		}
		env.wait(t, "banana to the cap", func() bool {
			return st.social.Bananas == want && !st.busy[plugin.InteractBanana]
		})
	}
	calls := len(fake.interactCalls())
	if err := env.tt.Click("投蕉"); err != nil {
		t.Fatalf("click 投蕉 past the cap: %v", err)
	}
	env.wait(t, "banana cap toast", func() bool { return env.tt.HasText("投蕉上限为 5 根") })
	if got := len(fake.interactCalls()); got != calls {
		t.Errorf("banana past the cap still called interact: %d -> %d", calls, got)
	}
}

// TestPluginGalleryFillsMaximizedWindow guards article (gallery) pages against
// the old 1500px centered column, which left black bands on both sides of the
// page when the window was maximized.
func TestPluginGalleryFillsMaximizedWindow(t *testing.T) {
	t.Parallel()
	env := newPluginTestEnv(t)
	t.Cleanup(env.a.pluginsClose)
	m := plugin.Manifest{
		ID:           "gartwide",
		Name:         "GalleryArticleWide",
		Label:        "GalleryArticleWide",
		Group:        plugin.GroupVideoCommunity,
		Capabilities: []string{plugin.CapHome, plugin.CapDetail, plugin.CapInteract},
	}
	fake := &fakeArticleGalleryPlugin{}
	reg := env.a.ensurePluginRegistry()
	reg.RegisterCustom(m, func(man plugin.Manifest, _ plugin.RuntimeConfig, hist *plugin.HistoryStore) (plugin.Instance, error) {
		fake.M = man
		fake.Hist = hist
		return fake, nil
	})
	internPluginManifest(m)
	env.a.switchMode(pluginMode("gartwide"))
	p := env.a.ensureActivePlugin()
	if p == nil {
		t.Fatal("plugin gartwide did not become active")
	}
	p.authInfo.SignedIn = true
	env.a.pluginOpenCardFor(p, plugin.CatalogCard{
		ID: "article:4001", Title: "测试文章", ContentKind: plugin.ContentKindGallery,
	})
	env.wait(t, "article author and actions", func() bool {
		return env.tt.HasText("文章作者") && env.tt.HasText("点赞")
	})
	env.tt.SetSize(2600, 1300)
	env.tt.Frame()
	// The info column holding the author and the actions sits at the right
	// edge of the page; under the old 1500px column it sat far inside it.
	r, ok := env.tt.Find("点赞")
	if !ok {
		t.Fatalf("article actions not found; texts=%q", env.tt.Texts())
	}
	avail := float32(2600) - contentLeft
	newInset := biliFeedMargin(avail)
	oldInset := pageMargin(avail)
	newW := avail - 2*newInset
	oldW := avail - 2*oldInset
	newX := contentLeft + newInset + newW - min(380, newW*0.34)
	oldX := contentLeft + oldInset + oldW - min(380, oldW*0.34)
	if r.X < newX-30 || r.X > newX+30 {
		t.Errorf("article panel x = %.0f, want about %.0f (the old 1500px column sat at %.0f)",
			r.X, newX, oldX)
	}
}
