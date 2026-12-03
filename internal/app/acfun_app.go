package app

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/orzogc/acfundanmu"

	"douyin/internal/acfun"
	"douyin/internal/media"
)

// acfunApp is the state of the MyAcFun mode: the rank feed, search results and
// the single video open in the built-in player.
type acfunApp struct {
	img         *images
	svc         acfun.Service
	searchBox   ui.Handle
	focusSearch bool
	section     int
	tab         int
	channel     string
	subChannel  string
	channels    []acfun.Channel
	chLoad      bool
	chLoading   bool
	feed        acfunList
	search      acfunList
	monkey      acfunList
	live        acfunLive
	theater     acfunTheater
	series      *acfunTheaterSeries
	searching   bool
	searchQuery string
	player      *acfunPlayer
	related     acfunList
	railTab     int
	user        *acfunUserPage

	cookiesLoaded  bool
	signedIn       bool
	authChecked    bool
	account        acfun.Account
	accountOpen    bool
	loginOpen      bool
	logoutBusy     bool
	webLogin       *mygo.WebView
	webLoginGen    int
	webLoginCancel context.CancelFunc
	webLoginStatus string
	webLoginErr    string
	webLoginSaving bool
}

type acfunList struct {
	items   []acfun.Video
	page    int
	hasMore bool
	loading bool
	loaded  bool
	err     string
	gen     int
	list    ui.ListState
}

// acfunLive is the 直播 section's room list.
type acfunLive struct {
	items   []acfun.LiveRoom
	loading bool
	loaded  bool
	err     string
	gen     int
	list    ui.ListState
}

// acfunTheater is the 剧场 section's series list.
type acfunTheater struct {
	kind    string
	items   []acfun.Theater
	page    int
	hasMore bool
	loading bool
	loaded  bool
	err     string
	gen     int
	list    ui.ListState
}

// acfunTheaterSeries is one 剧场 series with its episode list.
type acfunTheaterSeries struct {
	id       string
	title    string
	intro    string
	cover    string
	mkey     string
	episodes []acfun.TheaterEpisode
	loading  bool
	loaded   bool
	err      string
	gen      int
	list     ui.ListState
}

type acfunPlayer struct {
	video    acfun.Video
	author   acfunAuthor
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

	commentCount int
	comments     acfunComments
	danmaku      acfunDanmaku

	// 剧场 playback goes through the bangumi play-info API.
	bangumiID   string
	itemVideoID string
	mkey        string

	// 直播 playback resolves the room's pull address on open.
	live         bool
	liveAuthorID string
	liveSince    time.Time
	liveDmCancel context.CancelFunc
	liveDmSeq    int
	liveDmErr    string
	liveChat     []acfunLiveChat
	liveChatList ui.ListState
}

// acfunLiveChat is one live-room comment shown in the danmaku rail.
type acfunLiveChat struct {
	User string
	Text string
}

// acfunAuthor is the player's 上传者, carrying the follow state and page id.
type acfunAuthor struct {
	ID        string
	Name      string
	Avatar    string
	Fans      string
	Following bool
}

type acfunComments struct {
	items   []acfun.Comment
	page    int
	hasMore bool
	loading bool
	loaded  bool
	err     string
	gen     int
	list    ui.ListState
}

type acfunDanmaku struct {
	on      bool
	loading bool
	loaded  bool
	err     string
	videoID string
	items   []acfun.Danmaku
	gen     int
	stageW  float32
}

// acfunUserPage is 视频主主页: their newest videos under a profile header.
type acfunUserPage struct {
	id             string
	name           string
	avatar         string
	fans           string
	followingCount string
	bio            string
	following      bool
	list           acfunList
}

var acfunTabs = []struct {
	label  string
	period acfun.RankPeriod
}{
	{"日榜", acfun.RankDay},
	{"周榜", acfun.RankWeek},
	{"三日榜", acfun.RankThreeDays},
	{"全部", acfun.RankAll},
}

// acfunChannels are the partitions AcFun's own ranking rail filters by.
var acfunChannels = []struct {
	id, name string
}{
	{"0", "全站综合"},
	{"1", "动画"},
	{"60", "娱乐"},
	{"201", "生活"},
	{"58", "音乐"},
	{"123", "舞蹈·偶像"},
	{"59", "游戏"},
	{"70", "科技"},
	{"68", "影视"},
	{"69", "体育"},
	{"125", "鱼塘"},
	{"63", "文章"},
}

// acfunChannelID is the channel a mode has chosen, 0 (全站综合) before one is.
func acfunChannelID(d *acfunApp) string {
	if d == nil || d.channel == "" {
		return "0"
	}
	return d.channel
}

// acfunChannelName is the chosen channel's name, 全站综合 when none is.
func acfunChannelName(d *acfunApp) string {
	id := acfunChannelID(d)
	for _, ch := range acfunChannelList(d) {
		if ch.ID == id {
			return ch.Name
		}
	}
	return "全站综合"
}

// acfunChannelList is the live section tree, with the built-in list as a
// fallback before the section API answers. 全站综合 (channel 0) always leads.
func acfunChannelList(d *acfunApp) []acfun.Channel {
	var src []acfun.Channel
	if d != nil && len(d.channels) > 0 {
		src = d.channels
	} else {
		src = make([]acfun.Channel, 0, len(acfunChannels))
		for _, ch := range acfunChannels {
			src = append(src, acfun.Channel{ID: ch.id, Name: ch.name})
		}
	}
	out := []acfun.Channel{{ID: "0", Name: "全站综合"}}
	for _, ch := range src {
		if ch.ID != "0" {
			out = append(out, ch)
		}
	}
	return out
}

// acfunSubChannels lists the chosen channel's sub-sections.
func acfunSubChannels(d *acfunApp) []acfun.SubChannel {
	id := acfunChannelID(d)
	for _, ch := range acfunChannelList(d) {
		if ch.ID == id {
			return ch.Children
		}
	}
	return nil
}

// acfunSubChannelName is the chosen sub-section's name.
func acfunSubChannelName(d *acfunApp) string {
	if d == nil || d.subChannel == "" || d.subChannel == "0" {
		return ""
	}
	for _, sc := range acfunSubChannels(d) {
		if sc.ID == d.subChannel {
			return sc.Name
		}
	}
	return ""
}

func newAcfunApp(a *app) *acfunApp {
	d := &acfunApp{svc: acfun.New()}
	d.initImages(a)
	return d
}

func (d *acfunApp) initImages(a *app) {
	if d.img != nil {
		return
	}
	d.img = newImages(func(raw string) ([]byte, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", "Mozilla/5.0")
		req.Header.Set("Referer", acfun.BaseURL+"/")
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

func (a *app) ensureAcfun() *acfunApp {
	if a.ac == nil {
		a.ac = newAcfunApp(a)
	}
	a.acfunLoadCookies(a.ac)
	return a.ac
}

func (a *app) acfunSuspend(d *acfunApp) {
	a.acfunCloseLogin(d)
	if d != nil {
		d.user = nil
		d.series = nil
	}
	a.acfunClosePlayer(d)
}

func (a *app) acfunClose(d *acfunApp) {
	a.acfunCloseLogin(d)
	a.acfunClosePlayer(d)
	a.ac = nil
}

func (a *app) acfunEnsureLoaded(d *acfunApp) {
	if d == nil {
		return
	}
	if !d.feed.loaded && !d.feed.loading && d.feed.err == "" {
		a.acfunLoadFeed(d, 1)
	}
}

func (a *app) acfunLoadFeed(d *acfunApp, page int) {
	if d == nil || d.feed.loading {
		return
	}
	a.acfunLoadChannels(d)
	d.feed.loading = true
	if page <= 1 {
		d.feed.err = ""
	}
	period := acfunTabs[d.tab].period
	channel := acfunChannelID(d)
	sub := d.subChannel
	gen := d.feed.gen
	all := period == acfun.RankAll
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		var p acfun.Page
		var err error
		if all {
			p, err = d.svc.ChannelVideos(ctx, channel, sub, page)
		} else {
			p, err = d.svc.Rank(ctx, channel, sub, period)
		}
		cancel()
		a.post(func() {
			if a.ac != d || d.feed.gen != gen {
				return
			}
			d.feed.loading = false
			if err != nil {
				d.feed.err = "加载失败：" + err.Error()
				return
			}
			d.feed.loaded, d.feed.err = true, ""
			d.feed.items = p.Items
			d.feed.page = page
			d.feed.hasMore = p.HasMore
		})
	}()
}

func (a *app) acfunSetTab(d *acfunApp, tab int) {
	if d == nil || tab < 0 || tab >= len(acfunTabs) || d.tab == tab {
		return
	}
	d.tab = tab
	d.searching = false
	d.feed.gen++
	d.feed.items, d.feed.page, d.feed.hasMore = nil, 0, false
	d.feed.loaded, d.feed.loading, d.feed.err = false, false, ""
	a.acfunLoadFeed(d, 1)
}

// acfunSetChannel filters the rank feed by an AcFun partition and reloads it.
func (a *app) acfunSetChannel(d *acfunApp, channel string) {
	if d == nil {
		return
	}
	if channel == "" {
		channel = "0"
	}
	if acfunChannelID(d) == channel {
		return
	}
	d.channel = channel
	d.subChannel = "0"
	a.acfunClosePlayer(d)
	d.user = nil
	d.searching = false
	d.feed.gen++
	d.feed.items, d.feed.page, d.feed.hasMore = nil, 0, false
	d.feed.loaded, d.feed.loading, d.feed.err = false, false, ""
	a.acfunLoadFeed(d, 1)
}

// acfunSetSubChannel filters the rank feed by a sub-section of the channel.
func (a *app) acfunSetSubChannel(d *acfunApp, sub string) {
	if d == nil {
		return
	}
	if sub == "" {
		sub = "0"
	}
	if d.subChannel == sub || (d.subChannel == "" && sub == "0") {
		return
	}
	d.subChannel = sub
	a.acfunClosePlayer(d)
	d.user = nil
	d.searching = false
	d.feed.gen++
	d.feed.items, d.feed.page, d.feed.hasMore = nil, 0, false
	d.feed.loaded, d.feed.loading, d.feed.err = false, false, ""
	a.acfunLoadFeed(d, 1)
}

// acfunLoadChannels fetches the 分区/子分区 tree once.
func (a *app) acfunLoadChannels(d *acfunApp) {
	if d == nil || d.chLoad || d.chLoading {
		return
	}
	d.chLoading = true
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		items, err := d.svc.Channels(ctx)
		cancel()
		a.post(func() {
			if a.ac != d {
				return
			}
			d.chLoading = false
			if err != nil || len(items) == 0 {
				return
			}
			d.channels = items
			d.chLoad = true
		})
	}()
}

// acfunSetSection switches the sidebar's 首页/直播/猴子推荐 sections.
func (a *app) acfunSetSection(d *acfunApp, section int) {
	if d == nil {
		return
	}
	a.acfunClosePlayer(d)
	d.user = nil
	d.series = nil
	d.searching = false
	d.focusSearch = false
	d.section = section
	switch section {
	case 1:
		a.acfunLoadLive(d, false)
	case 2:
		a.acfunLoadMonkey(d, false)
	case 3:
		a.acfunLoadTheater(d, 1)
	}
}

func (a *app) acfunLoadMonkey(d *acfunApp, force bool) {
	if d == nil || d.monkey.loading || (d.monkey.loaded && !force) {
		return
	}
	d.monkey.gen++
	gen := d.monkey.gen
	d.monkey.loading, d.monkey.err = true, ""
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		items, err := d.svc.MonkeyVideos(ctx)
		cancel()
		a.post(func() {
			if a.ac != d || d.monkey.gen != gen {
				return
			}
			d.monkey.loading = false
			if err != nil {
				d.monkey.err = "加载失败：" + err.Error()
				return
			}
			d.monkey.items, d.monkey.loaded = items, true
		})
	}()
}

func (a *app) acfunLoadLive(d *acfunApp, force bool) {
	if d == nil || d.live.loading || (d.live.loaded && !force) {
		return
	}
	d.live.gen++
	gen := d.live.gen
	d.live.loading, d.live.err = true, ""
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		items, err := d.svc.LiveRooms(ctx)
		cancel()
		a.post(func() {
			if a.ac != d || d.live.gen != gen {
				return
			}
			d.live.loading = false
			if err != nil {
				d.live.err = "加载失败：" + err.Error()
				return
			}
			d.live.items, d.live.loaded = items, true
		})
	}()
}

func (a *app) acfunLoadTheater(d *acfunApp, page int) {
	if d == nil || d.theater.loading {
		return
	}
	if page < 1 {
		page = 1
	}
	d.theater.loading = true
	if page <= 1 {
		d.theater.err = ""
	}
	d.theater.gen++
	gen := d.theater.gen
	kind := d.theater.kind
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		items, err := d.svc.Theaters(ctx, kind, page)
		cancel()
		a.post(func() {
			if a.ac != d || d.theater.gen != gen {
				return
			}
			d.theater.loading = false
			if err != nil {
				d.theater.err = "加载失败：" + err.Error()
				return
			}
			d.theater.loaded, d.theater.err = true, ""
			d.theater.items = items
			d.theater.page = page
			d.theater.hasMore = len(items) >= 42
		})
	}()
}

// acfunTheaterKinds are the 剧场 type filters, matching AcFun's catalog.
var acfunTheaterKinds = []struct{ id, name string }{
	{"60", "全部"},
	{"61", "番剧"},
	{"62", "电视剧"},
	{"63", "真人短剧"},
	{"64", "漫剧"},
	{"65", "AI剧"},
}

func acfunTheaterKind(d *acfunApp) string {
	if d == nil || d.theater.kind == "" {
		return "60"
	}
	return d.theater.kind
}

// acfunSetTheaterKind filters the 剧场 catalog by content type.
func (a *app) acfunSetTheaterKind(d *acfunApp, kind string) {
	if d == nil || kind == "" || kind == d.theater.kind {
		return
	}
	d.theater.kind = kind
	d.theater.gen++
	d.theater.items, d.theater.page, d.theater.hasMore = nil, 0, false
	d.theater.loaded, d.theater.loading, d.theater.err = false, false, ""
	a.acfunLoadTheater(d, 1)
}

// acfunOpenTheater opens one 剧场 series and loads its episodes.
func (a *app) acfunOpenTheater(d *acfunApp, t acfun.Theater) {
	if d == nil || t.ID == "" {
		return
	}
	a.acfunClosePlayer(d)
	d.user = nil
	d.searching = false
	s := &acfunTheaterSeries{id: t.ID, title: t.Title, cover: t.Cover}
	d.series = s
	a.acfunLoadTheaterSeries(d, s)
}

func (a *app) acfunLoadTheaterSeries(d *acfunApp, s *acfunTheaterSeries) {
	if d == nil || s == nil {
		return
	}
	s.gen++
	gen := s.gen
	s.loading, s.err = true, ""
	seriesID := s.id
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		info, err := d.svc.TheaterSeries(ctx, seriesID)
		cancel()
		a.post(func() {
			if d.series != s || s.gen != gen {
				return
			}
			s.loading = false
			if err != nil {
				s.err = "加载失败：" + err.Error()
				return
			}
			s.loaded = true
			if info.Title != "" {
				s.title = info.Title
			}
			if info.Cover != "" {
				s.cover = info.Cover
			}
			s.intro = info.Intro
			s.mkey = info.MKey
			s.episodes = info.Episodes
		})
	}()
}

// acfunPlayTheater plays one episode in the built-in player.
func (a *app) acfunPlayTheater(d *acfunApp, s *acfunTheaterSeries, ep acfun.TheaterEpisode) {
	if d == nil || s == nil || ep.VideoID == "" {
		return
	}
	a.acfunClosePlayer(d)
	title := s.title
	if ep.Name != "" {
		title += " · " + ep.Name
	} else if ep.Title != "" {
		title += " · " + ep.Title
	}
	d.player = &acfunPlayer{
		video:       acfun.Video{ID: ep.VideoID, Title: title, Cover: s.cover},
		bangumiID:   s.id,
		itemVideoID: ep.VideoID,
		mkey:        s.mkey,
		danmaku:     acfunDanmaku{on: true},
	}
	a.acfunOpenStream(d)
}

// acfunPlayLive opens a live room in the built-in player.
func (a *app) acfunPlayLive(d *acfunApp, r acfun.LiveRoom) {
	if d == nil || r.AuthorID == "" {
		return
	}
	a.acfunClosePlayer(d)
	d.player = &acfunPlayer{
		video:        acfun.Video{ID: r.ID, Title: r.Title, Cover: r.Cover, Author: r.User},
		live:         true,
		liveAuthorID: r.AuthorID,
		liveSince:    time.Now(),
		danmaku:      acfunDanmaku{on: true, loaded: true},
	}
	a.acfunOpenStream(d)
}

// acfunStepTheater plays the episode delta places from the one on screen.
func (a *app) acfunStepTheater(d *acfunApp, delta int) {
	if d == nil || d.player == nil || d.series == nil {
		return
	}
	eps := d.series.episodes
	idx := -1
	for i, ep := range eps {
		if ep.VideoID != "" && ep.VideoID == d.player.itemVideoID {
			idx = i
			break
		}
	}
	if idx < 0 {
		return
	}
	next := idx + delta
	if next < 0 || next >= len(eps) {
		return
	}
	a.acfunPlayTheater(d, d.series, eps[next])
}

func (a *app) acfunSearch(d *acfunApp, query string) {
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
	a.acfunLoadSearch(d, 1)
}

func (a *app) acfunLoadSearch(d *acfunApp, page int) {
	if d == nil || d.search.loading {
		return
	}
	d.search.loading = true
	if page <= 1 {
		d.search.err = ""
	}
	query := d.searchQuery
	gen := d.search.gen
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		p, err := d.svc.Search(ctx, query, page)
		cancel()
		a.post(func() {
			if a.ac != d || d.search.gen != gen {
				return
			}
			d.search.loading = false
			if err != nil {
				d.search.err = "加载失败：" + err.Error()
				return
			}
			d.search.loaded, d.search.err = true, ""
			if page <= 1 {
				d.search.items = p.Items
			} else {
				d.search.items = append(d.search.items, p.Items...)
			}
			d.search.page = page
			d.search.hasMore = p.HasMore
		})
	}()
}

func (a *app) acfunPlay(d *acfunApp, v acfun.Video) {
	if d == nil {
		return
	}
	a.acfunClosePlayer(d)
	d.player = &acfunPlayer{video: v, danmaku: acfunDanmaku{on: true}}
	a.acfunOpenStream(d)
	a.acfunLoadRelated(d, v.ID)
	if d.railTab == 1 {
		a.acfunEnsureComments(d)
	}
}

// acfunLoadRelated fills the 为你推荐 rail beside the player for videoID.
func (a *app) acfunLoadRelated(d *acfunApp, videoID string) {
	if d == nil {
		return
	}
	d.related.gen++
	gen := d.related.gen
	d.related.items, d.related.err = nil, ""
	d.related.loaded, d.related.loading = false, true
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		items, err := d.svc.Related(ctx, videoID)
		cancel()
		a.post(func() {
			if a.ac != d || d.related.gen != gen || d.player == nil || d.player.video.ID != videoID {
				return
			}
			d.related.loading, d.related.loaded = false, true
			if err != nil {
				d.related.err = "加载推荐失败：" + err.Error()
				return
			}
			d.related.items = items
		})
	}()
}

// acfunToggleDanmaku switches the bullet comments in the player on or off.
func (a *app) acfunToggleDanmaku(d *acfunApp) {
	dp := d.player
	if dp == nil {
		return
	}
	dp.danmaku.on = !dp.danmaku.on
	if dp.danmaku.on && !dp.danmaku.loaded && !dp.danmaku.loading && dp.danmaku.videoID != "" {
		a.acfunLoadDanmaku(d, dp, dp.danmaku.videoID)
	}
}

func (a *app) acfunLoadDanmaku(d *acfunApp, dp *acfunPlayer, videoID string) {
	if d == nil || dp == nil || videoID == "" || dp.danmaku.loading {
		return
	}
	dp.danmaku.gen++
	gen := dp.danmaku.gen
	dp.danmaku.videoID = videoID
	dp.danmaku.loading, dp.danmaku.loaded, dp.danmaku.err = true, false, ""
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		items, err := d.svc.Danmakus(ctx, videoID)
		cancel()
		a.post(func() {
			if d.player != dp || dp.danmaku.gen != gen {
				return
			}
			dp.danmaku.loading, dp.danmaku.loaded = false, true
			if err != nil {
				dp.danmaku.err = "弹幕加载失败：" + err.Error()
				return
			}
			dp.danmaku.items = items
		})
	}()
}

// acfunEnsureComments loads the first comment page when the rail asks for it.
func (a *app) acfunEnsureComments(d *acfunApp) {
	if d == nil {
		return
	}
	dp := d.player
	if dp == nil || dp.comments.loaded || dp.comments.loading {
		return
	}
	a.acfunLoadComments(d, 1)
}

func (a *app) acfunLoadComments(d *acfunApp, page int) {
	if d == nil {
		return
	}
	dp := d.player
	if dp == nil || dp.comments.loading {
		return
	}
	dp.comments.err = ""
	dp.comments.gen++
	gen := dp.comments.gen
	dp.comments.loading = true
	videoID := dp.video.ID
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		p, err := d.svc.Comments(ctx, videoID, page)
		cancel()
		a.post(func() {
			if d.player != dp || dp.comments.gen != gen {
				return
			}
			dp.comments.loading = false
			if err != nil {
				dp.comments.err = "加载评论失败：" + err.Error()
				return
			}
			dp.comments.loaded, dp.comments.err = true, ""
			if page <= 1 {
				dp.comments.items = p.Items
			} else {
				dp.comments.items = append(dp.comments.items, p.Items...)
			}
			dp.comments.page = page
			dp.comments.hasMore = p.HasMore
		})
	}()
}

// acfunToggleFollow follows or unfollows the author; following needs a login.
func (a *app) acfunToggleFollow(d *acfunApp, author acfunAuthor) {
	if d == nil || author.ID == "" {
		return
	}
	if !d.signedIn {
		a.toast = "请先登录后再关注"
		a.acfunOpenLogin(d)
		return
	}
	follow := !author.Following
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		err := d.svc.Follow(ctx, author.ID, follow)
		cancel()
		a.post(func() {
			if a.ac != d {
				return
			}
			if err != nil {
				a.toast = "操作失败：" + err.Error()
				return
			}
			if dp := d.player; dp != nil && dp.author.ID == author.ID {
				dp.author.Following = follow
			}
			if u := d.user; u != nil && u.id == author.ID {
				u.following = follow
			}
			a.toast = onOff(follow, "已关注 "+author.Name, "已取消关注")
		})
	}()
}

// acfunOpenUser leaves the player for the author's space page.
func (a *app) acfunOpenUser(d *acfunApp, author acfunAuthor) {
	if d == nil || author.ID == "" {
		return
	}
	a.acfunClosePlayer(d)
	d.user = &acfunUserPage{
		id:        author.ID,
		name:      author.Name,
		avatar:    author.Avatar,
		fans:      author.Fans,
		following: author.Following,
	}
	a.acfunLoadUserVideos(d, 1)
	a.acfunLoadUserInfo(d)
}

// acfunLoadUserInfo fills the space header's counts and signature.
func (a *app) acfunLoadUserInfo(d *acfunApp) {
	if d == nil {
		return
	}
	u := d.user
	if u == nil {
		return
	}
	userID := u.id
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		p, err := d.svc.UserInfo(ctx, userID)
		cancel()
		if err != nil {
			return
		}
		a.post(func() {
			if d.user != u {
				return
			}
			if p.Name != "" {
				u.name = p.Name
			}
			if p.Avatar != "" {
				u.avatar = p.Avatar
			}
			if p.Fans != "" {
				u.fans = p.Fans
			}
			u.followingCount = p.Following
			u.bio = p.Bio
		})
	}()
}

func (a *app) acfunLoadUserVideos(d *acfunApp, page int) {
	if d == nil {
		return
	}
	u := d.user
	if u == nil || u.list.loading {
		return
	}
	u.list.loading = true
	if page <= 1 {
		u.list.err = ""
	}
	u.list.gen++
	gen := u.list.gen
	userID := u.id
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		p, err := d.svc.UserVideos(ctx, userID, page)
		cancel()
		a.post(func() {
			if d.user != u || u.list.gen != gen {
				return
			}
			u.list.loading = false
			if err != nil {
				u.list.err = "加载失败：" + err.Error()
				return
			}
			u.list.loaded, u.list.err = true, ""
			if page <= 1 {
				u.list.items = p.Items
			} else {
				u.list.items = append(u.list.items, p.Items...)
			}
			u.list.page = page
			u.list.hasMore = p.HasMore
		})
	}()
}

func (a *app) acfunOpenStream(d *acfunApp) {
	dp := d.player
	if dp == nil {
		return
	}
	dp.release()
	dp.loading, dp.err, dp.paused, dp.finished = true, "", false, false
	dp.seekTo = 0
	dp.gen++
	gen := dp.gen
	ctx, cancel := context.WithCancel(context.Background())
	dp.cancel = cancel
	native := a.win != nil && media.NativeAvailable
	opts := media.StreamOptions{Headers: map[string]string{
		"User-Agent": "Mozilla/5.0",
		"Referer":    acfun.BaseURL + "/",
	}}
	id := dp.video.ID
	bangumiID, itemVideoID, mkey := dp.bangumiID, dp.itemVideoID, dp.mkey
	go func() {
		pctx, pcancel := context.WithTimeout(ctx, 25*time.Second)
		var play acfun.Play
		var err error
		if bangumiID != "" {
			play, err = d.svc.TheaterPlay(pctx, itemVideoID, bangumiID, mkey)
		} else if dp.live {
			play, err = d.svc.LivePlay(pctx, dp.liveAuthorID)
		} else {
			play, err = d.svc.Play(pctx, id)
		}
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
		a.post(func() {
			if d.player != dp || dp.gen != gen {
				return
			}
			if t := strings.TrimSpace(play.Title); t != "" {
				dp.video.Title = t
			}
			if play.Author != "" {
				dp.video.Author = play.Author
				dp.author = acfunAuthor{
					ID:        play.AuthorID,
					Name:      play.Author,
					Avatar:    play.AuthorAvatar,
					Fans:      play.AuthorFans,
					Following: play.AuthorFollowing,
				}
			}
			dp.commentCount = play.CommentCount
			if play.VideoID != "" {
				dp.danmaku.videoID = play.VideoID
				if dp.danmaku.on && !dp.danmaku.loaded && !dp.danmaku.loading {
					a.acfunLoadDanmaku(d, dp, play.VideoID)
				}
			}
		})
		openFn := a.openAcfunStream
		if openFn == nil {
			openFn = openStreamPlayers
		}
		pl, err := openFn(ctx, play.URL, opts, native, !dp.live)
		a.post(func() { a.acfunFinishStream(d, dp, gen, cancel, pl, err) })
	}()
}

// acfunStartLiveDanmaku connects to AcFun's live chat and feeds both the
// flying overlay and the rail beside the player.
func (a *app) acfunStartLiveDanmaku(d *acfunApp, dp *acfunPlayer) {
	if d == nil || dp == nil || dp.liveDmCancel != nil {
		return
	}
	if a.win == nil { // a test's view has no network chat to show
		return
	}
	uid, err := strconv.ParseInt(dp.liveAuthorID, 10, 64)
	if err != nil || uid <= 0 {
		dp.liveDmErr = "弹幕连接失败"
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	dp.liveDmCancel = cancel
	go func() {
		for ctx.Err() == nil {
			ended := make(chan struct{}, 1)
			ac, err := acfundanmu.NewAcFunLive(acfundanmu.SetLiverUID(uid))
			if err != nil {
				a.post(func() {
					if d.player == dp {
						dp.liveDmErr = "弹幕连接失败"
					}
				})
				return
			}
			a.post(func() {
				if d.player == dp {
					dp.liveDmErr = ""
				}
			})
			ac.OnComment(func(_ *acfundanmu.AcFunLive, cm *acfundanmu.Comment) {
				if cm == nil {
					return
				}
				user := strings.TrimSpace(cm.Nickname)
				text := strings.TrimSpace(cm.Content)
				if text == "" {
					return
				}
				a.post(func() {
					if d.player != dp || ctx.Err() != nil {
						return
					}
					dp.liveChat = append(dp.liveChat, acfunLiveChat{User: user, Text: text})
					if len(dp.liveChat) > 300 {
						dp.liveChat = dp.liveChat[len(dp.liveChat)-300:]
					}
					dp.liveDmSeq++
					dp.danmaku.items = append(dp.danmaku.items, acfun.Danmaku{
						ID:       int64(dp.liveDmSeq),
						Body:     user + "：" + text,
						Position: time.Since(dp.liveSince),
					})
					if len(dp.danmaku.items) > 300 {
						dp.danmaku.items = dp.danmaku.items[len(dp.danmaku.items)-300:]
					}
				})
			})
			ac.OnDanmuStop(func(_ *acfundanmu.AcFunLive, err error) {
				a.post(func() {
					if d.player == dp && err != nil {
						dp.liveDmErr = "弹幕已断开"
					}
				})
				if err == nil { // the room ended; no point reconnecting
					select {
					case ended <- struct{}{}:
					default:
					}
				}
			})
			ch := ac.StartDanmu(ctx, true)
			select {
			case <-ctx.Done():
				return
			case <-ended:
				return
			case <-ch:
			}
			// The chat socket dropped (EOF and the like): reconnect shortly.
			select {
			case <-ctx.Done():
				return
			case <-time.After(3 * time.Second):
			}
		}
	}()
}

func (a *app) acfunFinishStream(d *acfunApp, dp *acfunPlayer, gen int, cancel context.CancelFunc, pl players, err error) {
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
	if dp.live {
		a.acfunStartLiveDanmaku(d, dp)
	}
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
}

func (dp *acfunPlayer) release() {
	if dp == nil {
		return
	}
	if dp.cancel != nil {
		dp.cancel()
		dp.cancel = nil
	}
	dp.gen++
	if dp.liveDmCancel != nil {
		dp.liveDmCancel()
		dp.liveDmCancel = nil
	}
	dp.pl.close()
	dp.pl = players{}
	dp.loading = false
}

func (a *app) acfunClosePlayer(d *acfunApp) {
	if d != nil && d.player != nil {
		d.player.release()
		d.player = nil
	}
	a.mainVideo.hide()
	a.mainVideo.player = nil
}

func (a *app) acfunSeek(d *acfunApp, t time.Duration) {
	if d == nil {
		return
	}
	a.acfunSeekPlayer(d.player, t)
}

func (a *app) acfunSeekPlayer(dp *acfunPlayer, t time.Duration) {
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

func (a *app) acfunTogglePlay(d *acfunApp) {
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

func (a *app) acfunSkip(d *acfunApp, delta time.Duration) {
	dp := d.player
	if dp == nil || dp.pl.vp == nil {
		return
	}
	at, dur := dp.position(), dp.duration()
	next := at + delta
	if next < 0 {
		next = 0
	}
	if dur > 0 && next > dur {
		next = dur
	}
	a.acfunSeek(d, next)
}

func (a *app) acfunPlaying(d *acfunApp) bool {
	return d != nil && d.player != nil && d.player.pl.vp != nil
}

func (dp *acfunPlayer) position() time.Duration {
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

func (dp *acfunPlayer) duration() time.Duration {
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

func (a *app) acfunEscape(d *acfunApp) {
	if d == nil {
		return
	}
	if d.loginOpen {
		a.acfunCloseLogin(d)
		return
	}
	if d.accountOpen {
		d.accountOpen = false
		return
	}
	if a.theater || a.fullScreen() {
		a.setFullScreen(false)
		return
	}
	switch {
	case d.player != nil:
		a.acfunClosePlayer(d)
	case d.user != nil:
		d.user = nil
	case d.searching:
		d.searching = false
	case d.series != nil:
		d.series = nil
	}
}

func (a *app) acfunBack(d *acfunApp) {
	a.acfunEscape(d)
}

func (a *app) acfunCanBack(d *acfunApp) bool {
	return d != nil && (d.player != nil || d.user != nil || d.series != nil || d.searching)
}

func (a *app) acfunTitle(d *acfunApp) string {
	switch {
	case d == nil:
		return ""
	case d.player != nil:
		return d.player.video.Title
	case d.user != nil:
		return d.user.name
	case d.searching:
		return "搜索：" + d.searchQuery
	case d.series != nil:
		return d.series.title
	case d.section == 1:
		return "直播"
	case d.section == 2:
		return "猴子推荐"
	case d.section == 3:
		return "剧场"
	}
	return "AcFun"
}
