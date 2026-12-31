package app

import (
	"testing"

	"douyin/internal/acfun"
)

// The feed's covers are swept once a frame, like every other mode's cache.
// Sweeping them a second time in the view itself advanced the cache's frame
// counter twice, and the second sweep released a cover's CPU pixels before the
// GPU had uploaded them: the grid's thumbnails blinked black.
func TestAcfunViewSweepsCoversOncePerFrame(t *testing.T) {
	a := withRoots(&app{pages: []*page{stub("推荐", 1)}})
	a.ensureAcfun()
	if a.ac == nil || a.ac.img == nil {
		t.Fatal("no acfun image cache")
	}
	a.switchMode(modeAcfun)
	tt := newTester(a)
	tt.Frame()
	before := a.ac.img.frame
	tt.Frame()
	if got := a.ac.img.frame - before; got != 1 {
		t.Fatalf("acfun covers swept %d times in one frame, want 1", got)
	}
}

// Switching from the upstream acfun plugin to the built-in MyAcFun mode must
// create its state and load the feed. enterMode had no modeAcfun case, so a.ac
// stayed nil when the app started in the plugin: acfunView returned early and
// the window went black.
func TestSwitchFromAcfunPluginToBuiltinInitializesState(t *testing.T) {
	a := withRoots(&app{
		pages:           []*page{stub("推荐", 1)},
		mode:            pluginMode("acfun"),
		activePluginID:  "acfun",
		newAcfunService: func() acfun.Service { return &fakeAcfunService{} },
	})
	a.switchMode(modeAcfun)
	if a.mode != modeAcfun || a.activePluginID != "" {
		t.Fatalf("mode = %v, activePluginID = %q, want modeAcfun and empty", a.mode, a.activePluginID)
	}
	if a.ac == nil {
		t.Fatal("built-in AcFun state was not created on switch")
	}
	if !a.ac.feed.loading && !a.ac.feed.loaded {
		t.Fatal("built-in AcFun feed did not start loading")
	}
	if a.refreshFunc() == nil {
		t.Fatal("built-in AcFun has no refresh action")
	}
	newTester(a).Frame()

	// Leaving for the plugin suspends AcFun's session; coming back restarts it.
	a.switchMode(pluginMode("acfun"))
	if a.ac.session == nil || a.ac.session.Err() == nil {
		t.Fatal("built-in AcFun session was not suspended on leaving")
	}
	a.switchMode(modeAcfun)
	if a.ac == nil || a.ac.session == nil || a.ac.session.Err() != nil {
		t.Fatal("built-in AcFun session was not restarted on return")
	}
}
