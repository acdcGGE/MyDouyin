package app

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"douyin/internal/hema"
	"douyin/internal/media"
	"douyin/internal/shortdrama"
	"douyin/internal/xifan"
)

func newXifanService() shortdrama.Service { return xifan.New() }

func newHemaService() shortdrama.Service { return hema.New() }

// dramaApp is the state of one short-drama mode (西饭 or 河马): its catalog,
// the list shown, the detail page, and what it plays.
type dramaApp struct {
	mode        appMode
	label       string
	placeholder string
	referer     string
	svc         shortdrama.Service
	img         *images

	searchBox   ui.Handle
	focusSearch bool
	genre       string
	genres      []shortdrama.Genre
	genresBusy  bool

	home        dramaList
	search      dramaList
	searching   bool
	searchQuery string

	detail     *shortdrama.Detail
	detailID   string
	detailBusy bool
	detailErr  string
	detailGen  int

	player *dramaPlayer
}

// dramaList is one paged list: the browse feed or the search results.
type dramaList struct {
	items   []shortdrama.Series
	page    int
	hasMore bool
	loading bool
	loaded  bool
	err     string
	gen     int
	list    ui.ListState
}

// dramaPlayer is the episode open in the built-in player.
type dramaPlayer struct {
	series   *shortdrama.Detail
	idx      int
	pl       players
	loading  bool
	err      string
	paused   bool
	finished bool
	gen      int
	cancel   context.CancelFunc
	dragging bool
	dragAt   float32
	seekTo   time.Duration
}

func newDramaApp(mode appMode, label, placeholder, referer string, svc shortdrama.Service) *dramaApp {
	return &dramaApp{mode: mode, label: label, placeholder: placeholder, referer: referer, svc: svc}
}

// initImages wires the cover cache to the app's goroutine tunnel.
func (d *dramaApp) initImages(a *app) {
	if d == nil || d.img != nil {
		return
	}
	referer := d.referer
	d.img = newImages(func(raw string) ([]byte, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", "Mozilla/5.0")
		if referer != "" {
			req.Header.Set("Referer", referer)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("cover: HTTP %d", resp.StatusCode)
		}
		return io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	}, a.post)
	d.img.cacheDir = a.coverCacheDir()
	if a.win != nil {
		d.img.releasePixels = true
	}
}

// dramaFor returns the state of the given short-drama mode, nil for others.
func (a *app) dramaFor(mode appMode) *dramaApp {
	switch mode {
	case modeXifan:
		return a.xf
	case modeHema:
		return a.hm
	}
	return nil
}

// ensureXifan lazily creates the 西饭 mode on first entry.
func (a *app) ensureXifan() *dramaApp {
	if a.xf != nil {
		return a.xf
	}
	d := newDramaApp(modeXifan, "西饭短剧", "搜索西饭短剧…", "", newXifanService())
	d.initImages(a)
	a.xf = d
	return d
}

// ensureHema lazily creates the 河马 mode on first entry.
func (a *app) ensureHema() *dramaApp {
	if a.hm != nil {
		return a.hm
	}
	d := newDramaApp(modeHema, "河马剧场", "搜索河马短剧…", "https://www.kuaikaw.cn/", newHemaService())
	d.initImages(a)
	a.hm = d
	return d
}

// dramaEnsureActiveLoaded starts the active short-drama mode's first requests.
func (a *app) dramaEnsureActiveLoaded() {
	a.dramaEnsureLoaded(a.dramaFor(a.mode))
}

func (a *app) dramaEnsureLoaded(d *dramaApp) {
	if d == nil || d.svc == nil {
		return
	}
	if len(d.genres) == 0 && !d.genresBusy {
		a.dramaLoadGenres(d)
	}
	if !d.home.loaded && !d.home.loading && d.home.err == "" {
		a.dramaLoadHome(d, 1)
	}
}

func (a *app) dramaLoadGenres(d *dramaApp) {
	d.genresBusy = true
	svc := d.svc
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		genres, err := svc.Genres(ctx)
		cancel()
		a.post(func() {
			d.genresBusy = false
			if err == nil && len(genres) > 0 {
				d.genres = genres
			}
		})
	}()
}

// dramaLoadHome loads page 1 of the current genre, or the next page when page > 1.
func (a *app) dramaLoadHome(d *dramaApp, page int) {
	genre := d.genre
	a.dramaLoad(d, &d.home, page, func(ctx context.Context, page int) (shortdrama.Page, error) {
		return d.svc.Browse(ctx, genre, page)
	})
}

func (a *app) dramaLoadSearch(d *dramaApp, page int) {
	query := d.searchQuery
	a.dramaLoad(d, &d.search, page, func(ctx context.Context, page int) (shortdrama.Page, error) {
		return d.svc.Search(ctx, query, page)
	})
}

func (a *app) dramaLoad(d *dramaApp, l *dramaList, page int, fetch func(context.Context, int) (shortdrama.Page, error)) {
	if d == nil || l == nil || l.loading {
		return
	}
	l.loading = true
	if page <= 1 {
		l.err = ""
	}
	gen := l.gen
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		p, err := fetch(ctx, page)
		cancel()
		a.post(func() {
			if a.dramaFor(d.mode) != d || l.gen != gen {
				return
			}
			l.loading = false
			if err != nil {
				l.err = "加载失败：" + err.Error()
				return
			}
			l.err = ""
			l.loaded = true
			if page <= 1 {
				l.items = p.Items
			} else {
				l.items = append(l.items, p.Items...)
			}
			l.page = page
			l.hasMore = p.HasMore
			if len(p.Genres) > 0 && len(d.genres) == 0 {
				d.genres = p.Genres
			}
		})
	}()
}

// dramaSetGenre shows another genre's first page.
func (a *app) dramaSetGenre(d *dramaApp, slug string) {
	if d == nil || d.genre == slug {
		return
	}
	d.genre = slug
	d.searching = false
	d.home.gen++
	d.home.items, d.home.page, d.home.hasMore = nil, 0, false
	d.home.loaded, d.home.loading, d.home.err = false, false, ""
	a.dramaLoadHome(d, 1)
}

// dramaSearch runs a keyword search over the active source.
func (a *app) dramaSearch(d *dramaApp, query string) {
	query = strings.TrimSpace(query)
	if d == nil {
		return
	}
	if query == "" {
		d.searching = false
		return
	}
	d.searchQuery, d.searching = query, true
	d.search.gen++
	d.search.items, d.search.page, d.search.hasMore = nil, 0, false
	d.search.loaded, d.search.loading, d.search.err = false, false, ""
	a.dramaLoadSearch(d, 1)
}

func (a *app) dramaOpenDetail(d *dramaApp, id string) {
	if d == nil || id == "" {
		return
	}
	d.detailID = id
	d.detail = nil
	d.detailErr = ""
	d.detailBusy = true
	d.detailGen++
	gen := d.detailGen
	svc := d.svc
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		det, err := svc.Detail(ctx, id)
		cancel()
		a.post(func() {
			if a.dramaFor(d.mode) != d || d.detailGen != gen {
				return
			}
			d.detailBusy = false
			if err != nil {
				d.detailErr = "加载失败：" + err.Error()
				return
			}
			d.detail = &det
		})
	}()
}

// dramaPlay opens episode idx of the detail page in the built-in player.
func (a *app) dramaPlay(d *dramaApp, idx int) {
	if d == nil || d.detail == nil || idx < 0 || idx >= len(d.detail.Episodes) {
		return
	}
	ep := d.detail.Episodes[idx]
	if ep.Locked {
		a.toast = ep.Title + " 当前锁定，请在官方平台观看"
		return
	}
	if d.player == nil || d.player.series.ID != d.detail.ID {
		d.player = &dramaPlayer{series: d.detail}
	}
	a.dramaOpenEpisode(d, idx, 0)
}

func (a *app) dramaOpenEpisode(d *dramaApp, idx int, resume time.Duration) {
	dp := d.player
	if dp == nil || idx < 0 || idx >= len(dp.series.Episodes) {
		return
	}
	ep := dp.series.Episodes[idx]
	if ep.Locked {
		a.toast = ep.Title + " 当前锁定，请在官方平台观看"
		return
	}
	dp.release()
	dp.idx = idx
	dp.loading, dp.err, dp.paused, dp.finished = true, "", false, false
	dp.seekTo = resume
	dp.gen++
	gen := dp.gen
	ctx, cancel := context.WithCancel(context.Background())
	dp.cancel = cancel
	svc := d.svc
	native := a.win != nil && media.NativeAvailable
	opts := media.StreamOptions{Headers: d.streamHeaders()}
	go func() {
		pctx, pcancel := context.WithTimeout(ctx, 20*time.Second)
		play, err := svc.Play(pctx, ep.ID)
		pcancel()
		if err != nil {
			a.post(func() {
				if d.player != dp || dp.gen != gen {
					return
				}
				dp.loading, dp.cancel = false, nil
				cancel()
				dp.err = "播放地址解析失败：" + err.Error()
			})
			return
		}
		if play.Locked {
			a.post(func() {
				if d.player != dp || dp.gen != gen {
					return
				}
				dp.loading, dp.cancel = false, nil
				cancel()
				dp.err = play.Reason
			})
			return
		}
		openFn := a.openDramaStream
		if openFn == nil {
			openFn = openStreamPlayers
		}
		pl, err := openFn(ctx, play.URL, opts, native, true)
		a.post(func() { a.dramaFinishStream(d, dp, gen, cancel, pl, err) })
	}()
}

func (d *dramaApp) streamHeaders() map[string]string {
	h := map[string]string{"User-Agent": "Mozilla/5.0"}
	if d.referer != "" {
		h["Referer"] = d.referer
	}
	return h
}

func (a *app) dramaFinishStream(d *dramaApp, dp *dramaPlayer, gen int, cancel context.CancelFunc, pl players, err error) {
	if d == nil || d.player != dp || dp.gen != gen {
		pl.close()
		cancel()
		return
	}
	cancel()
	dp.loading, dp.cancel = false, nil
	if err != nil {
		pl.close()
		dp.err = "播放失败：" + err.Error()
		return
	}
	dp.pl, dp.err = pl, ""
	if pl.vp != nil {
		pl.vp.Play()
		if pl.live != nil {
			pl.live.Play()
		}
	}
	gain := a.loudness()
	if pl.live != nil {
		pl.live.SetVolume(gain)
		pl.live.SetMuted(a.muted)
	}
	if cp, ok := pl.vp.(hgClockPlayer); ok {
		cp.SetVolume(gain)
		cp.SetMuted(a.muted)
	}
	if dp.seekTo > 0 {
		a.dramaSeek(d, dp.seekTo)
		dp.seekTo = 0
	}
}

// release stops and lets go of the player's stream.
func (dp *dramaPlayer) release() {
	if dp == nil {
		return
	}
	if dp.cancel != nil {
		dp.cancel()
		dp.cancel = nil
	}
	dp.gen++
	dp.pl.close()
	dp.pl = players{}
	dp.loading = false
}

func (a *app) dramaClosePlayer(d *dramaApp) {
	if d != nil && d.player != nil {
		d.player.release()
		d.player = nil
	}
	a.mainVideo.hide()
	a.mainVideo.player = nil
}

func (a *app) dramaSuspend(d *dramaApp) {
	a.dramaClosePlayer(d)
}

func (a *app) xfClose() {
	a.dramaSuspend(a.xf)
	a.xf = nil
}

func (a *app) hmClose() {
	a.dramaSuspend(a.hm)
	a.hm = nil
}

func (a *app) dramaSeek(d *dramaApp, t time.Duration) {
	dp := d.player
	if dp == nil {
		return
	}
	if dp.pl.live != nil {
		dp.pl.live.Seek(t)
	}
	if cp, ok := dp.pl.vp.(hgClockPlayer); ok {
		cp.Seek(t)
	}
	dp.finished = false
}

func (a *app) dramaTogglePlay(d *dramaApp) {
	dp := d.player
	if dp == nil || dp.pl.vp == nil || dp.loading {
		return
	}
	if dp.paused {
		dp.pl.vp.Play()
		if dp.pl.live != nil {
			dp.pl.live.Play()
		}
		dp.paused = false
		return
	}
	dp.pl.vp.Pause()
	if dp.pl.live != nil {
		dp.pl.live.Pause()
	}
	dp.paused = true
}

func (a *app) dramaStep(d *dramaApp, dir int) {
	dp := d.player
	if dp == nil {
		return
	}
	next := dp.idx + dir
	if next < 0 || next >= len(dp.series.Episodes) {
		if dir > 0 {
			a.toast = "已是最后一集"
		} else {
			a.toast = "已是第一集"
		}
		return
	}
	a.dramaOpenEpisode(d, next, 0)
}

func (a *app) dramaPlaying(d *dramaApp) bool {
	return d != nil && d.player != nil && d.player.pl.vp != nil
}

func (dp *dramaPlayer) position() time.Duration {
	if dp == nil {
		return 0
	}
	switch {
	case dp.pl.live != nil:
		if sp, ok := dp.pl.vp.(*streamPlayer); ok {
			sp.update()
		}
		return dp.pl.live.Position()
	case dp.pl.vp != nil:
		if cp, ok := dp.pl.vp.(hgClockPlayer); ok {
			return cp.Position()
		}
	}
	return 0
}

func (dp *dramaPlayer) duration() time.Duration {
	if dp == nil || dp.pl.vp == nil {
		return 0
	}
	if dp.pl.live != nil {
		if d := dp.pl.live.Duration(); d > 0 {
			return d
		}
	}
	if sp, ok := dp.pl.vp.(*streamPlayer); ok && sp.engine != nil && sp.engine.Duration() > 0 {
		return sp.engine.Duration()
	}
	if cp, ok := dp.pl.vp.(hgClockPlayer); ok {
		return cp.Duration()
	}
	return 0
}

func (a *app) dramaCanBack(d *dramaApp) bool {
	return d != nil && (d.player != nil || d.detailID != "" || d.searching)
}

func (a *app) dramaEscape(d *dramaApp) {
	if d == nil {
		return
	}
	if a.theater || a.fullScreen() {
		a.setFullScreen(false)
		return
	}
	switch {
	case d.player != nil:
		a.dramaClosePlayer(d)
	case d.detailID != "":
		d.detailID, d.detail, d.detailErr = "", nil, ""
		d.detailGen++
	case d.searching:
		d.searching = false
	}
}

func (a *app) dramaBack(d *dramaApp) {
	a.dramaEscape(d)
}

func (a *app) dramaTitle(d *dramaApp) string {
	switch {
	case d == nil:
		return ""
	case d.player != nil:
		return d.player.series.Title
	case d.detail != nil:
		return d.detail.Title
	case d.detailID != "":
		return "载入中…"
	case d.searching:
		return "搜索：" + d.searchQuery
	}
	return d.label
}
