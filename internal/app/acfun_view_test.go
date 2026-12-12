package app

import "testing"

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
