package app

import (
	"context"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"douyin/internal/bili"
)

func TestBiliWatchImmersiveToggleAndDockHide(t *testing.T) {
	t.Parallel()
	var (
		mu        sync.Mutex
		laterBVID string
	)
	svc := &stubBiliService{
		loggedIn: true,
		account:  bili.Account{MID: 1, Name: "测试号"},
		addWatchLaterFn: func(_ context.Context, bvid string) error {
			mu.Lock()
			laterBVID = bvid
			mu.Unlock()
			return nil
		},
	}

	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "settings.json")
	a, tt := newBiliPlayingApp(t, svc)
	a.settingsFile = cfgPath
	svc.detailFn = func(_ context.Context, bvid string) (bili.VideoDetail, error) {
		v := bili.Video{
			AID: 300, BVID: bvid, CID: 3001,
			Title:    "沉浸布局测试片",
			Desc:     "这是第一行简介\n这是第二行简介\n这是第三行简介\n这是第四行简介\n这是第五行简介",
			Duration: 10 * time.Minute,
			Owner:    bili.Author{MID: 9, Name: "央视新闻"},
			Stat:     bili.Stat{View: 202000, Danmaku: 947, Like: 10000, Coin: 573, Favorite: 1709},
		}
		return bili.VideoDetail{
			Video: v,
			Pages: []bili.Page{{CID: 3001, Index: 1, Duration: 10 * time.Minute}},
			Tags:  []string{"世界周刊", "国际观察"},
		}, nil
	}
	a.biliLoadDetail(a.bili.player)
	waitUntil(t, a, tt, "detail loaded", func() bool { return tt.HasText("沉浸布局测试片") && tt.HasText("世界周刊") })

	// Wide 1920x1080 in default classic mode keeps dock visible and uses wide watch inset
	// (no legacy 1500px centered wings), while leaving biliPageInset untouched.
	if got := biliPageInset(2560); got <= 400 {
		t.Fatalf("biliPageInset(2560) = %v, expected legacy cap preserved", got)
	}
	tt.SetSize(1920, 1080)
	tt.Frame()
	tt.Frame()
	if _, ok := tt.Access("首页"); !ok {
		t.Fatalf("expected left dock visible in classic watch mode")
	}
	classicDm, ok := tt.Access("弹幕输入框")
	if !ok {
		t.Fatalf("classic danmaku input missing")
	}
	if classicDm.Bounds.X > 320 {
		t.Fatalf("classic watch mode still overly inset at X=%v", classicDm.Bounds.X)
	}

	// Switch to immersive layout via top-bar segmented pill.
	if err := tt.Click("沉浸布局"); err != nil {
		t.Fatalf("click 沉浸布局: %v", err)
	}
	tt.Frame()
	tt.Frame()
	if !a.biliImmersiveWatch() {
		t.Fatalf("biliWatchLayout = %q, want immersive", a.biliWatchLayout)
	}
	// Left dock is auto-hidden in immersive watch mode, letting the stage & danmaku bar
	// reclaim the left edge and stretch taller down to the bottom of the window.
	if _, ok := tt.Access("首页"); ok {
		t.Fatalf("left dock should hide in immersive watch mode")
	}
	immDm, ok := tt.Access("弹幕输入框")
	if !ok {
		t.Fatalf("immersive danmaku input missing")
	}
	if immDm.Bounds.X >= classicDm.Bounds.X {
		t.Fatalf("immersive mode should reclaim left dock space: immX=%v classicX=%v", immDm.Bounds.X, classicDm.Bounds.X)
	}
	if immDm.Bounds.Y <= classicDm.Bounds.Y+40 {
		t.Fatalf("immersive stage should sit taller above bottom danmaku bar: immY=%v classicY=%v", immDm.Bounds.Y, classicDm.Bounds.Y)
	}

	// Right sidebar integrates title (shown once), compact actions, selectable synopsis (#215), and clickable tags.
	titles := 0
	for _, s := range tt.Texts() {
		if s == "沉浸布局测试片" {
			titles++
		}
	}
	if titles != 1 {
		t.Fatalf("immersive title shown %d times, want 1: %q", titles, tt.Texts())
	}
	if err := tt.Click("稍后再看"); err != nil {
		t.Fatalf("immersive sidebar 稍后再看 click failed: %v", err)
	}
	waitUntil(t, a, tt, "watch later added from immersive sidebar", func() bool {
		mu.Lock()
		defer mu.Unlock()
		return laterBVID != ""
	})
	if err := tt.Click("展开"); err != nil {
		t.Fatalf("immersive 展开 click failed: %v", err)
	}
	tt.Frame()
	if !a.bili.player.descOpen {
		t.Fatalf("expected immersive 简介 to expand on click")
	}

	// Portrait / commentsBelow (#207) hides the layout toggle and preserves the left dock.
	a.commentsBelow = true
	tt.Frame()
	tt.Frame()
	if _, ok := tt.Access("沉浸布局"); ok {
		t.Fatalf("expected layout toggle hidden when commentsBelow is enabled")
	}
	if _, ok := tt.Access("首页"); !ok {
		t.Fatalf("expected left dock kept visible when commentsBelow is enabled")
	}
	a.commentsBelow = false
	tt.Frame()
	tt.Frame()

	// Closing the sidebar keeps the title accessible in the top bar and exposes 展开侧栏 in the danmaku bar.
	if err := tt.Click("收起侧栏"); err != nil {
		t.Fatalf("收起侧栏 failed: %v", err)
	}
	tt.Frame()
	tt.Frame()
	if a.bili.player.drawerOpen {
		t.Fatalf("expected sidebar closed")
	}
	if !tt.HasText("沉浸布局测试片") {
		t.Fatalf("expected top bar fallback title when immersive sidebar is closed")
	}
	if err := tt.Click("展开侧栏"); err != nil {
		t.Fatalf("展开侧栏 from danmaku bar failed: %v", err)
	}
	tt.Frame()
	if !a.bili.player.drawerOpen {
		t.Fatalf("expected sidebar reopened")
	}

	// Layout choice persists through settings save/reload.
	if err := a.flushSettings(); err != nil {
		t.Fatalf("flushSettings: %v", err)
	}
	reloaded := withRoots(&app{pages: []*page{stub("推荐", 1)}, posted: make(chan func(), 16)})
	reloaded.loadSettings(cfgPath)
	if !reloaded.biliImmersiveWatch() {
		t.Fatalf("reloaded biliWatchLayout = %q, want immersive", reloaded.biliWatchLayout)
	}

	// Clicking 经典布局 restores classic mode and brings back the left dock.
	if err := tt.Click("经典布局"); err != nil {
		t.Fatalf("click 经典布局: %v", err)
	}
	tt.Frame()
	tt.Frame()
	if a.biliImmersiveWatch() {
		t.Fatalf("expected classic layout restored")
	}
	if _, ok := tt.Access("首页"); !ok {
		t.Fatalf("expected left dock restored in classic mode")
	}
}
