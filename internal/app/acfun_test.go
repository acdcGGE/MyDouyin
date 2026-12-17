package app

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"douyin/internal/acfun"
	"douyin/internal/media"
)

// drainDrama pumps posted work and frames until cond holds; it lived in the
// deleted drama_test.go and AcFun's tests still use it.
func drainDrama(a *app, tt *ui.Tester, cond func() bool) bool {
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
	drain:
		for {
			select {
			case fn := <-a.posted:
				fn()
			default:
				break drain
			}
		}
		if tt != nil {
			tt.Frame()
		}
		if cond() {
			return true
		}
		time.Sleep(5 * time.Millisecond)
	}
	return false
}

type fakeAcfunService struct {
	mu          sync.Mutex
	period      acfun.RankPeriod
	channel     string
	sub         string
	query       string
	cookies     map[string]string
	playURL     string
	followed    bool
	allPage     int
	allSub      string
	allChannel  string
	allSort     acfun.VideoSort
	theaterKind string
}

func (f *fakeAcfunService) SetCookies(cookies map[string]string) {
	f.mu.Lock()
	f.cookies = cookies
	f.mu.Unlock()
}

func (f *fakeAcfunService) LoggedIn() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.cookies["acPasstoken"] != ""
}

func (f *fakeAcfunService) Profile(context.Context) (acfun.Account, error) {
	return acfun.Account{Name: "测试A站用户"}, nil
}

func (f *fakeAcfunService) Rank(_ context.Context, channel, sub string, period acfun.RankPeriod) (acfun.Page, error) {
	f.mu.Lock()
	f.period = period
	f.channel = channel
	f.sub = sub
	f.mu.Unlock()
	return acfun.Page{Items: []acfun.Video{
		{ID: "1001", Title: "测试视频一", Author: "阿婆主甲", Views: "12.3万", Duration: 8 * time.Minute},
		{ID: "1002", Title: "测试视频二", Author: "阿婆主乙", Views: "9876", Duration: 90 * time.Second},
	}}, nil
}

func (f *fakeAcfunService) ChannelVideos(_ context.Context, channelID, subChannelID string, page int, sort acfun.VideoSort) (acfun.Page, error) {
	f.mu.Lock()
	f.allPage, f.allSub, f.allChannel, f.allSort = page, subChannelID, channelID, sort
	f.mu.Unlock()
	title := "分区全部视频"
	switch sort {
	case acfun.VideoSortViews:
		title = "最多播放视频"
	case acfun.VideoSortComments:
		title = "最多评论视频"
	case acfun.VideoSortDanmaku:
		title = "最多弹幕视频"
	}
	return acfun.Page{Items: []acfun.Video{
		{ID: "6001", Title: title, Author: "阿婆主丁"},
	}, HasMore: page == 1, PageNum: page}, nil
}

func (f *fakeAcfunService) Channels(context.Context) ([]acfun.Channel, error) {
	return []acfun.Channel{
		{ID: "0", Name: "全部"},
		{ID: "1", Name: "动画", Children: []acfun.SubChannel{{ID: "190", Name: "短片·手书·配音"}}},
		{ID: "59", Name: "游戏", Children: []acfun.SubChannel{
			{ID: "85", Name: "英雄联盟"},
			{ID: "84", Name: "主机单机"},
		}},
		{ID: "70", Name: "科技"},
	}, nil
}

func (f *fakeAcfunService) Search(_ context.Context, keyword string, page int) (acfun.Page, error) {
	f.mu.Lock()
	f.query = keyword
	f.mu.Unlock()
	return acfun.Page{Items: []acfun.Video{{ID: "2001", Title: "搜索结果视频", Author: "阿婆主丙"}}}, nil
}

func (f *fakeAcfunService) SearchArticles(_ context.Context, keyword string, page int) ([]acfun.Article, bool, error) {
	return []acfun.Article{{ID: "2002", Title: "搜索结果文章", Author: "阿婆主丙"}}, false, nil
}

func (f *fakeAcfunService) SearchUsers(_ context.Context, keyword string, page int) ([]acfun.UserBrief, bool, error) {
	return []acfun.UserBrief{{ID: "2003", Name: "搜索结果UP主", Fans: "88", Videos: "12"}}, false, nil
}

func (f *fakeAcfunService) SearchTheaters(_ context.Context, keyword string) ([]acfun.Theater, error) {
	return []acfun.Theater{{ID: "2004", Title: "搜索结果剧集", Followers: "9"}}, nil
}

func (f *fakeAcfunService) SignIn(context.Context) error { return nil }

func (f *fakeAcfunService) History(_ context.Context, page int) ([]acfun.HistoryItem, bool, error) {
	return []acfun.HistoryItem{{Kind: 2, ID: "3001", Title: "历史视频", Played: 61, Browsed: 1796380236414}}, false, nil
}

func (f *fakeAcfunService) FollowFeed(_ context.Context, cursor string) ([]acfun.UserDynamic, string, error) {
	return []acfun.UserDynamic{{Kind: 2, ID: "3101", Title: "关注动态视频", UserID: "3102", UserName: "关注UP"}}, "", nil
}

func (f *fakeAcfunService) Favorites(context.Context) ([]acfun.Video, error) {
	return []acfun.Video{{ID: "3201", Title: "收藏视频"}}, nil
}

func (f *fakeAcfunService) FavoriteArticles(context.Context) ([]acfun.Article, error) {
	return []acfun.Article{{ID: "3202", Title: "收藏文章"}}, nil
}

func (f *fakeAcfunService) FollowedShows(context.Context) ([]acfun.Theater, error) {
	return []acfun.Theater{{ID: "3301", Title: "追剧"}}, nil
}

func (f *fakeAcfunService) SetTheaterShow(context.Context, string, bool) error {
	return nil
}

func (f *fakeAcfunService) Unread(context.Context) (acfun.Notices, error) {
	return acfun.Notices{Comments: 2}, nil
}

func (f *fakeAcfunService) Messages(_ context.Context, kind int) ([]acfun.Message, error) {
	return []acfun.Message{{
		Name: "消息UP", Time: "2026-12-06", Intro: "评论了你的视频",
		Text: "说得好", Title: "测试视频一", TargetID: "3301", TargetKind: 2, CommentID: 3302,
	}}, nil
}

func (f *fakeAcfunService) ReplyComment(context.Context, string, string, string, int64) error {
	return nil
}

func (f *fakeAcfunService) SetCommentLike(context.Context, string, string, int64, bool) error {
	return nil
}

func (f *fakeAcfunService) Play(_ context.Context, id string) (acfun.Play, error) {
	url := f.playURL
	if url == "" {
		url = "https://example.invalid/" + id + ".m3u8"
	}
	return acfun.Play{
		URL: url, Quality: "1080P", Title: "测试视频一", Author: "阿婆主甲",
		VideoID: "5001", AuthorID: "9001", AuthorAvatar: "https://example.invalid/up.png",
		AuthorFans: "1.2万", CommentCount: 7,
	}, nil
}

func (f *fakeAcfunService) Danmakus(_ context.Context, id string) ([]acfun.Danmaku, error) {
	return []acfun.Danmaku{{ID: 1, Body: "测试弹幕", Position: time.Second, Color: 16777215, Mode: 1}}, nil
}

func (f *fakeAcfunService) BananaRank(_ context.Context, kind int, period acfun.RankPeriod) ([]acfun.BananaItem, error) {
	if kind == 3 {
		return []acfun.BananaItem{
			{Kind: 3, ID: "49070001", Title: "香蕉榜文章甲", Author: "文章作者甲", Views: "1.2万", Bananas: 12, Date: "2026-12-12"},
			{Kind: 3, ID: "49070003", Title: "香蕉榜文章乙", Author: "文章作者乙", Views: "8888", Bananas: 80, Date: "2026-12-12"},
		}, nil
	}
	return []acfun.BananaItem{
		{Kind: 2, ID: "49070002", Title: "香蕉榜视频乙", Author: "视频作者", Views: "8888", Bananas: 1525, Duration: time.Minute},
	}, nil
}

func (f *fakeAcfunService) Comments(_ context.Context, id string, page int) (acfun.CommentPage, error) {
	return acfun.CommentPage{Items: []acfun.Comment{
		{ID: 11, User: "评论者甲", Text: "测试评论内容", Date: "刚刚", Likes: 3},
	}}, nil
}

func (f *fakeAcfunService) CommentsWithSource(_ context.Context, sourceID, sourceType string, page int) (acfun.CommentPage, error) {
	return acfun.CommentPage{Items: []acfun.Comment{
		{ID: 11, User: "评论者甲", Text: "测试评论内容", Date: "刚刚", Likes: 3, ReplyCount: 1},
	}}, nil
}

func (f *fakeAcfunService) CommentReplies(_ context.Context, sourceID, sourceType string, commentID int64, page int) (acfun.CommentPage, error) {
	return acfun.CommentPage{Items: []acfun.Comment{
		{ID: 12, User: "回复者乙", Text: "测试回复内容", Date: "刚刚", ReplyTo: "评论者甲"},
	}}, nil
}

func (f *fakeAcfunService) UserVideos(_ context.Context, userID string, page int) (acfun.Page, error) {
	return acfun.Page{Items: []acfun.Video{
		{ID: "4001", Title: "UP主作品", Author: "阿婆主甲"},
	}}, nil
}

func (f *fakeAcfunService) UserInfo(_ context.Context, userID string) (acfun.Profile, error) {
	return acfun.Profile{
		ID: userID, Name: "阿婆主甲", Fans: "1.2万",
		Following: "130", Bio: "这里是 UP 主简介",
	}, nil
}

func (f *fakeAcfunService) UserDynamics(_ context.Context, userID, cursor string) ([]acfun.UserDynamic, string, error) {
	return []acfun.UserDynamic{{ID: "4001", Title: "UP主动态视频", Time: "22小时前"}}, "", nil
}

func (f *fakeAcfunService) UserFollows(_ context.Context, userID, kind string, page int) ([]acfun.UserBrief, error) {
	return []acfun.UserBrief{{ID: "4002", Name: "被关注的UP", Fans: "486", Following: "24", Videos: "8"}}, nil
}

func (f *fakeAcfunService) ArticleFeed(_ context.Context, cursor string) ([]acfun.Article, string, error) {
	return []acfun.Article{{ID: "4201", Title: "文章频道最新文章", Author: "文章作者", Channel: "生活", Time: "2026-12-06"}}, "", nil
}

func (f *fakeAcfunService) Article(_ context.Context, articleID string) (acfun.Article, error) {
	return acfun.Article{ID: articleID, Title: "文章频道最新文章", Author: "文章作者", Body: "<p>正文</p>",
		Tags: []string{"测试标签A", "测试标签B"}}, nil
}

func (f *fakeAcfunService) VideoDuration(_ context.Context, videoID string) (time.Duration, error) {
	return 90 * time.Second, nil
}

func (f *fakeAcfunService) UserArticles(_ context.Context, userID string) ([]acfun.Article, error) {
	return []acfun.Article{{ID: "4301", Title: "UP 的最新投稿", Views: "120", Comments: "3"}}, nil
}

func (f *fakeAcfunService) SetArticleLike(_ context.Context, articleID string, like bool) error {
	return nil
}

func (f *fakeAcfunService) SetArticleFavorite(_ context.Context, articleID string, favorite bool) error {
	return nil
}

func (f *fakeAcfunService) ThrowArticleBanana(_ context.Context, articleID string, count int) (int, error) {
	return count, nil
}

func (f *fakeAcfunService) Emotions(_ context.Context) (map[string]string, error) {
	return map[string]string{"2187": "https://example.invalid/2187.gif"}, nil
}

func (f *fakeAcfunService) MonkeyVideos(_ context.Context) ([]acfun.Video, error) {
	return []acfun.Video{{ID: "4101", Title: "猴子推荐视频", Author: "猴子编辑"}}, nil
}

func (f *fakeAcfunService) LiveRooms(_ context.Context) ([]acfun.LiveRoom, error) {
	return []acfun.LiveRoom{{ID: "live1", Title: "测试直播间", User: "主播甲", Online: "12", AuthorID: "40740702"}}, nil
}

func (f *fakeAcfunService) FollowedLiveRooms(_ context.Context) ([]acfun.LiveRoom, error) {
	return []acfun.LiveRoom{{ID: "live2", Title: "关注直播间", User: "主播乙", Online: "8", AuthorID: "40740703"}}, nil
}

func (f *fakeAcfunService) LivePlay(_ context.Context, authorID string) (acfun.Play, error) {
	return acfun.Play{URL: "https://example.invalid/live-" + authorID + ".flv"}, nil
}

func (f *fakeAcfunService) Theaters(_ context.Context, kind string, page int) ([]acfun.Theater, error) {
	f.mu.Lock()
	f.theaterKind = kind
	f.mu.Unlock()
	return []acfun.Theater{{
		ID: "6147910", Title: "测试剧场", Cover: "https://example.invalid/t.jpg",
		Status: "全12话", Followers: "88",
	}}, nil
}

func (f *fakeAcfunService) TheaterSeries(_ context.Context, bangumiID string) (acfun.TheaterSeries, error) {
	return acfun.TheaterSeries{
		ID: bangumiID, Title: "测试剧场", Intro: "剧场简介", MKey: "mk",
		Episodes: []acfun.TheaterEpisode{
			{ItemID: "11", VideoID: "5001", Title: "01", Name: "第1集"},
			{ItemID: "12", VideoID: "5002", Title: "02", Name: "第2集"},
		},
	}, nil
}

func (f *fakeAcfunService) TheaterPlay(_ context.Context, videoID, bangumiID, mkey string) (acfun.Play, error) {
	return acfun.Play{URL: "https://example.invalid/theater.m3u8", Quality: "1080P", VideoID: videoID}, nil
}

func (f *fakeAcfunService) BangumiEpisodeInfo(_ context.Context, bangumiID, videoID string) (acfun.Play, error) {
	return acfun.Play{
		VideoID: videoID, Views: 12345, Danmakus: 67, CommentCount: 42,
		Favorites: 333, Bananas: 88, Title: "第1集",
	}, nil
}

func (f *fakeAcfunService) Follow(_ context.Context, userID string, follow bool) error {
	f.mu.Lock()
	f.followed = follow
	f.mu.Unlock()
	return nil
}

func (f *fakeAcfunService) SetLike(context.Context, string, bool) error { return nil }

func (f *fakeAcfunService) SetFavorite(context.Context, string, bool) error { return nil }

func (f *fakeAcfunService) ThrowBanana(context.Context, string, int) (int, error) { return 1, nil }

func (f *fakeAcfunService) SendComment(context.Context, string, string) error { return nil }

func (f *fakeAcfunService) SendLiveComment(context.Context, string, string) error { return nil }

func (f *fakeAcfunService) SendDanmaku(context.Context, acfun.DanmakuPost) error { return nil }

func (f *fakeAcfunService) LikeLive(context.Context, string, int) error { return nil }

func (f *fakeAcfunService) LiveGifts(context.Context, string) ([]acfun.LiveGift, error) {
	return nil, nil
}

func (f *fakeAcfunService) SendGift(context.Context, string, int64, int) error { return nil }

func (f *fakeAcfunService) LiveProfile(context.Context, string) (acfun.LiveProfile, error) {
	return acfun.LiveProfile{}, nil
}

func (f *fakeAcfunService) LiveCategory(context.Context, string) (string, error) {
	return "", nil
}

func (f *fakeAcfunService) Related(_ context.Context, id string) ([]acfun.Video, error) {
	return []acfun.Video{
		{ID: "3001", Title: "推荐视频A", Author: "推荐作者", Views: "1.2万"},
		{ID: "3002", Title: "推荐视频B", Author: "推荐作者", Views: "8888"},
	}, nil
}

func TestAcfunLoginFlow(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	svc := &fakeAcfunService{}
	a := withRoots(&app{
		pages:        []*page{stub("推荐", 1)},
		posted:       make(chan func(), 64),
		settingsFile: filepath.Join(t.TempDir(), "settings.json"),
		volume:       1,
		speeds:       [modeCount]float64{modeAcfun: 1},
		mode:         modeAcfun,
	})
	d := &acfunApp{svc: svc}
	a.ac = d
	tt := newTester(a)
	t.Cleanup(func() { a.acfunClose(d) })

	tt.Frame()
	if !tt.HasText("登录") {
		t.Fatalf("login pill missing: %q", tt.Texts())
	}

	a.acfunOpenLogin(d)
	if !d.loginOpen {
		t.Fatal("login dialog did not open")
	}
	if d.webLoginErr == "" {
		t.Fatal("expected the headless window to reject the web login")
	}
	tt.Frame()
	if !tt.HasText("登录 AcFun") {
		t.Fatalf("login dialog missing: %q", tt.Texts())
	}

	a.acfunCloseLogin(d)
	cookies := map[string]string{"acPasstoken": "tok", "ac_username": "测试A站用户"}
	a.acfunOnLogin(d, cookies, acfun.Account{Name: "测试A站用户"})
	if !d.signedIn || d.loginOpen {
		t.Fatalf("login not applied: signedIn=%v open=%v", d.signedIn, d.loginOpen)
	}
	if _, err := os.Stat(acfunCookiesPath()); err != nil {
		t.Fatalf("cookies not saved: %v", err)
	}
	tt.Frame()
	if !tt.HasText("测试A站用户") {
		t.Fatalf("account pill missing: %q", tt.Texts())
	}

	// A fresh mode restores the saved session.
	d2 := &acfunApp{svc: &fakeAcfunService{}}
	a.ac = d2
	a.acfunLoadCookies(d2)
	if !d2.signedIn {
		t.Fatal("saved session was not restored")
	}
	d2.account = acfun.Account{Name: "测试A站用户"}

	a.acfunLogout(d2)
	if d2.signedIn {
		t.Fatal("logout did not clear the session")
	}
	if _, err := os.Stat(acfunCookiesPath()); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("cookie file still there: %v", err)
	}
}

func TestAcfunDownload(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "index.m3u8"):
			io.WriteString(w, "#EXTM3U\n#EXT-X-TARGETDURATION:5\n#EXTINF:5,\nseg0.ts\n#EXTINF:5,\nseg1.ts\n")
		case strings.HasSuffix(r.URL.Path, "seg0.ts"):
			io.WriteString(w, "AAA")
		case strings.HasSuffix(r.URL.Path, "seg1.ts"):
			io.WriteString(w, "BBB")
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)

	svc := &fakeAcfunService{playURL: srv.URL + "/index.m3u8"}
	a := withRoots(&app{
		pages:        []*page{stub("推荐", 1)},
		posted:       make(chan func(), 64),
		settingsFile: filepath.Join(t.TempDir(), "settings.json"),
		volume:       1,
		speeds:       [modeCount]float64{modeAcfun: 1},
		mode:         modeAcfun,
	})
	d := &acfunApp{svc: svc}
	a.ac = d
	tt := newTester(a)
	t.Cleanup(func() { a.acfunClose(d) })
	dir := t.TempDir()
	useDownloads(t, dir)
	// The fake playlist is not real TS data, and with ffmpeg installed the
	// download remuxes to .mp4 through ffmpeg; hide it so this exercises the
	// built-in segment joiner that writes .ts.
	t.Setenv("PATH", "")

	dp := &acfunPlayer{video: acfun.Video{ID: "1001", Title: "测试视频一", Author: "阿婆主甲"}}
	a.acfunDownload(d, dp)

	dst := filepath.Join(dir, "AcFun-阿婆主甲-1001.ts")
	if !drainDrama(a, tt, func() bool { _, err := os.Stat(dst); return err == nil }) {
		t.Fatalf("download did not finish: %+v", a.saveToasts)
	}
	got, err := os.ReadFile(dst)
	if err != nil || string(got) != "AAABBB" {
		t.Fatalf("saved bytes = %q, %v", got, err)
	}
}

// TestAcfunAuthorClick guards the player closing mid-frame when the author is
// clicked: the rest of that frame still paints the old controls.
func TestAcfunAuthorClick(t *testing.T) {
	a := withRoots(&app{
		pages:        []*page{stub("推荐", 1)},
		posted:       make(chan func(), 64),
		settingsFile: filepath.Join(t.TempDir(), "settings.json"),
		volume:       1,
		speeds:       [modeCount]float64{modeAcfun: 1},
		mode:         modeAcfun,
		openAcfunStream: func(_ context.Context, rawURL string, opts media.StreamOptions, _, _ bool) (players, error) {
			return players{vp: &fakeHGVideoPlayer{url: rawURL, opts: opts, dur: 2 * time.Minute, volume: 1, speed: 1}}, nil
		},
	})
	d := &acfunApp{svc: &fakeAcfunService{}}
	a.ac = d
	tt := newTester(a)
	t.Cleanup(func() { a.acfunClose(d) })

	a.acfunPlay(d, acfun.Video{ID: "49040851", Title: "测试视频一"})
	if !drainDrama(a, tt, func() bool { return d.player != nil && d.player.pl.vp != nil }) {
		t.Fatalf("player did not open: %+v", d.player)
	}
	tt.Frame()
	if err := tt.Click("阿婆主甲"); err != nil {
		t.Fatalf("click author: %v", err)
	}
	if !drainDrama(a, tt, func() bool { return d.user != nil && d.user.list.loaded }) {
		t.Fatal("user page did not open")
	}
	for range 3 {
		tt.Frame()
	}
	if d.user == nil || d.player != nil {
		t.Fatalf("author click left player=%v user=%v", d.player != nil, d.user != nil)
	}
}

func TestAcfunReportLinks(t *testing.T) {
	video := acfunReportURL(2, "标题 A", "12345", "9001", "https://www.acfun.cn/v/ac12345")
	for _, want := range []string{"type=2", "proof=%E6%A0%87%E9%A2%98+A", "rid=12345", "duid=9001"} {
		if !strings.Contains(video, want) {
			t.Fatalf("video report url %q missing %q", video, want)
		}
	}
	article := acfunReportURL(3, "文章", "888", "9001", "https://www.acfun.cn/a/ac888")
	if !strings.Contains(article, "type=3") || !strings.Contains(article, "rid=888") {
		t.Fatalf("article report url: %s", article)
	}
	user := acfunReportURL(5, "", "4537972", "4537972", "https://www.acfun.cn/u/4537972")
	if !strings.Contains(user, "type=5") || !strings.Contains(user, "rid=4537972") {
		t.Fatalf("user report url: %s", user)
	}
	comment := acfunCommentReportURL(acfun.Comment{ID: 77, UserID: "9002", Text: "第一行\n第二行 内容"},
		"https://www.acfun.cn/v/ac12345")
	if !strings.Contains(comment, "type=6") || !strings.Contains(comment, "rid=77") ||
		!strings.Contains(comment, "duid=9002") || strings.Contains(comment, "%0A") {
		t.Fatalf("comment report url: %s", comment)
	}
	if got := acfunMessageURL("9001"); got != "https://message.acfun.cn/im?targetId=9001" {
		t.Fatalf("message url: %s", got)
	}
}

func TestAcfunCommentReplyTarget(t *testing.T) {
	a := &app{posted: make(chan func(), 16), mode: modeAcfun}
	d := &acfunApp{svc: &fakeAcfunService{}, signedIn: true}
	a.ac = d
	list := &acfunComments{sourceID: "12345", sourceType: "3"}
	a.acfunReplyToComment(d, acfun.Comment{ID: 77, User: "路人甲"}, list)
	if list.replyTo != 77 || list.replyToUser != "路人甲" {
		t.Fatalf("reply target not set: %+v", list)
	}
	if got := acfunCommentPlaceholder(list); got != "回复 @路人甲" {
		t.Fatalf("placeholder: %q", got)
	}
	a.acfunCancelReply(list)
	if list.replyTo != 0 || acfunCommentPlaceholder(list) != "发一条评论吧" {
		t.Fatalf("reply target not cleared: %+v", list)
	}
}

func TestAcfunDanmakuRail(t *testing.T) {
	items := []acfun.Danmaku{
		{ID: 2, Position: 5 * time.Second, Body: "后一条"},
		{ID: 1, Position: 2 * time.Second, Body: "先一条"},
	}
	dmc := acfunDanmaku{items: items}
	got := dmc.ordered()
	if len(got) != 2 || got[0].Body != "先一条" || got[1].Body != "后一条" {
		t.Fatalf("danmaku not sorted by time: %+v", got)
	}
	if items[0].Body != "后一条" {
		t.Fatal("ordering mutated the source slice")
	}
	if again := dmc.ordered(); len(again) != 2 || again[0].Body != "先一条" {
		t.Fatalf("cached order lost: %+v", again)
	}
	full := &acfunPlayer{stats: acfunStats{danmakus: 12}, danmaku: acfunDanmaku{items: items}}
	if n := acfunDanmakuCount(full); n != 12 {
		t.Fatalf("count should follow the page total, got %d", n)
	}
	partial := &acfunPlayer{danmaku: acfunDanmaku{items: items, loaded: true}}
	if n := acfunDanmakuCount(partial); n != 2 {
		t.Fatalf("count should fall back to the loaded list, got %d", n)
	}
}

func TestAcfunDanmakuRailJump(t *testing.T) {
	a := withRoots(&app{
		pages:        []*page{stub("推荐", 1)},
		posted:       make(chan func(), 64),
		settingsFile: filepath.Join(t.TempDir(), "settings.json"),
		volume:       1,
		speeds:       [modeCount]float64{modeAcfun: 1},
		mode:         modeAcfun,
		openAcfunStream: func(_ context.Context, rawURL string, opts media.StreamOptions, _, _ bool) (players, error) {
			return players{vp: &fakeHGVideoPlayer{url: rawURL, opts: opts, dur: 2 * time.Minute, volume: 1, speed: 1}}, nil
		},
	})
	d := &acfunApp{svc: &fakeAcfunService{}}
	a.ac = d
	tt := newTester(a)
	t.Cleanup(func() { a.acfunClose(d) })

	a.acfunPlay(d, acfun.Video{ID: "49040851", Title: "测试视频一"})
	if !drainDrama(a, tt, func() bool { return d.player != nil && d.player.pl.vp != nil }) {
		t.Fatalf("player did not open: %+v", d.player)
	}
	tt.Frame()
	if err := tt.Click("弹幕"); err != nil {
		t.Fatalf("open danmaku tab: %v", err)
	}
	if !drainDrama(a, tt, func() bool { return d.player.danmaku.loaded }) {
		t.Fatal("danmaku list did not load")
	}
	tt.Frame()
	if !tt.HasText("00:01 测试弹幕") {
		t.Fatalf("danmaku row missing: %q", tt.Texts())
	}
	if err := tt.Click("00:01 测试弹幕"); err != nil {
		t.Fatalf("click danmaku: %v", err)
	}
	vp, ok := d.player.pl.vp.(*fakeHGVideoPlayer)
	if !ok {
		t.Fatalf("unexpected player %T", d.player.pl.vp)
	}
	vp.mu.Lock()
	seeks := append([]time.Duration(nil), vp.seeks...)
	vp.mu.Unlock()
	if len(seeks) == 0 || seeks[len(seeks)-1] != time.Second {
		t.Fatalf("danmaku click did not seek to its timecode: %v", seeks)
	}
}

func TestAcfunBananaRank(t *testing.T) {
	a := withRoots(&app{
		pages:        []*page{stub("推荐", 1)},
		posted:       make(chan func(), 64),
		settingsFile: filepath.Join(t.TempDir(), "settings.json"),
		volume:       1,
		speeds:       [modeCount]float64{modeAcfun: 1},
		mode:         modeAcfun,
		openAcfunStream: func(_ context.Context, rawURL string, opts media.StreamOptions, _, _ bool) (players, error) {
			return players{vp: &fakeHGVideoPlayer{url: rawURL, opts: opts, dur: 2 * time.Minute, volume: 1, speed: 1}}, nil
		},
	})
	d := &acfunApp{svc: &fakeAcfunService{}}
	a.ac = d
	tt := newTester(a)
	t.Cleanup(func() { a.acfunClose(d) })

	a.acfunSetSection(d, 2)
	tt.Frame()
	if err := tt.Click("香蕉榜"); err != nil {
		t.Fatalf("open 香蕉榜: %v", err)
	}
	if !drainDrama(a, tt, func() bool { return d.banana[0].loaded }) {
		t.Fatalf("banana videos did not load: %+v", d.banana[0])
	}
	tt.Frame()
	if !tt.HasText("香蕉榜视频乙") || !tt.HasText("1525") {
		t.Fatalf("video rank missing: %q", tt.Texts())
	}

	if err := tt.Click("文章"); err != nil {
		t.Fatalf("switch to 文章: %v", err)
	}
	if !drainDrama(a, tt, func() bool { return d.banana[1].loaded }) {
		t.Fatalf("banana articles did not load: %+v", d.banana[1])
	}
	tt.Frame()
	if !tt.HasText("香蕉榜文章甲") || !tt.HasText("80") {
		t.Fatalf("article rank missing: %q", tt.Texts())
	}
	// AcFun's article rank is by reads; the list re-sorts it by bananas.
	if items := d.banana[1].items; len(items) != 2 || items[0].Bananas != 80 {
		t.Fatalf("article rank not sorted by bananas: %+v", items)
	}

	// 三日榜 is a third window beside 日榜 / 周榜.
	if err := tt.Click("三日榜"); err != nil {
		t.Fatalf("switch to 三日榜: %v", err)
	}
	if !drainDrama(a, tt, func() bool { return d.banana[1].loaded && d.banana[1].period == acfun.RankThreeDays }) {
		t.Fatalf("三日榜 did not load: %+v", d.banana[1])
	}

	if err := tt.Click("香蕉榜文章乙"); err != nil {
		t.Fatalf("open article: %v", err)
	}
	if d.article == nil || d.article.id != "49070003" {
		t.Fatalf("article did not open: %+v", d.article)
	}
	// The reader shows the article's 标签 as chips under its title.
	if !drainDrama(a, tt, func() bool { return len(d.article.blocks) > 0 }) {
		t.Fatalf("article body did not load: %+v", d.article)
	}
	tt.Frame()
	if !tt.HasText("#测试标签A") || !tt.HasText("#测试标签B") {
		t.Fatalf("article tags missing: %q", tt.Texts())
	}
}

func TestAcfunEndScreen(t *testing.T) {
	a := withRoots(&app{
		pages:        []*page{stub("推荐", 1)},
		posted:       make(chan func(), 64),
		settingsFile: filepath.Join(t.TempDir(), "settings.json"),
		volume:       1,
		speeds:       [modeCount]float64{modeAcfun: 1},
		mode:         modeAcfun,
		openAcfunStream: func(_ context.Context, rawURL string, opts media.StreamOptions, _, _ bool) (players, error) {
			return players{vp: &fakeHGVideoPlayer{url: rawURL, opts: opts, dur: 2 * time.Minute, volume: 1, speed: 1}}, nil
		},
	})
	d := &acfunApp{svc: &fakeAcfunService{}}
	a.ac = d
	tt := newTester(a)
	t.Cleanup(func() { a.acfunClose(d) })

	a.acfunPlay(d, acfun.Video{ID: "49040851", Title: "测试视频一"})
	if !drainDrama(a, tt, func() bool { return d.player != nil && d.player.pl.vp != nil }) {
		t.Fatalf("player did not open: %+v", d.player)
	}
	if !drainDrama(a, tt, func() bool { return len(d.related.items) > 0 }) {
		t.Fatalf("推荐 did not load: %+v", d.related)
	}

	d.player.finished = true
	tt.Frame()
	// The UP's card lives at the top of the rail, above the tabs, with 关注 and
	// 鼓励 beside the name.
	if !tt.HasText("阿婆主甲") || !tt.HasText("1.2万 粉丝") || !tt.HasText("关注") || !tt.HasText("鼓励") {
		t.Fatalf("rail missing the UP card: %q", tt.Texts())
	}
	for _, want := range []string{"播放完毕", "重播", "点赞", "收藏", "投蕉", "分享"} {
		if !tt.HasText(want) {
			t.Fatalf("end card missing %q: %q", want, tt.Texts())
		}
	}

	// No rail, so the click below can only land on the card's own thumbnails.
	d.player.railClosed = true
	tt.Frame()
	// A thumbnail plays: 为你推荐's second entry opens its video.
	if err := tt.Click("推荐视频B"); err != nil {
		t.Fatalf("click recommended thumb: %v", err)
	}
	if !drainDrama(a, tt, func() bool { return d.player != nil && d.player.video.ID == "3002" }) {
		t.Fatalf("thumb did not play: %+v", d.player.video)
	}
}

func TestAcfunModeViewFlow(t *testing.T) {
	svc := &fakeAcfunService{}
	a := withRoots(&app{
		pages:        []*page{stub("推荐", 1)},
		posted:       make(chan func(), 64),
		settingsFile: filepath.Join(t.TempDir(), "settings.json"),
		volume:       1,
		speeds:       [modeCount]float64{modeAcfun: 1},
		mode:         modeAcfun,
		openAcfunStream: func(_ context.Context, rawURL string, opts media.StreamOptions, _, _ bool) (players, error) {
			return players{vp: &fakeHGVideoPlayer{url: rawURL, opts: opts, dur: 2 * time.Minute, volume: 1, speed: 1}}, nil
		},
	})
	d := &acfunApp{svc: svc}
	a.ac = d
	tt := newTester(a)
	t.Cleanup(func() { a.acfunClose(d) })

	if !drainDrama(a, tt, func() bool { return d.feed.loaded }) {
		t.Fatalf("all feed did not load: %q", d.feed.err)
	}
	tt.Frame()
	// 全部 leads the tabs and opens by default; only it has order controls.
	if !tt.HasText("分区全部视频") || !tt.HasText("全站综合全部内容") || tt.HasText("排序") || !tt.HasText("最多播放") {
		t.Fatalf("all view missing content: %q", tt.Texts())
	}
	svc.mu.Lock()
	sitePage, siteChannel, siteSort := svc.allPage, svc.allChannel, svc.allSort
	svc.mu.Unlock()
	if sitePage != 1 || siteChannel != "0" || siteSort != acfun.VideoSortNewest {
		t.Fatalf("all feed initial call: page=%d channel=%q sort=%q", sitePage, siteChannel, siteSort)
	}

	// Every order reloads 全部 from page 1 with its sortField.
	for _, c := range []struct {
		label string
		sort  acfun.VideoSort
		title string
	}{
		{"最多播放", acfun.VideoSortViews, "最多播放视频"},
		{"最多评论", acfun.VideoSortComments, "最多评论视频"},
		{"最多弹幕", acfun.VideoSortDanmaku, "最多弹幕视频"},
		{"最新", acfun.VideoSortNewest, "分区全部视频"},
	} {
		if err := tt.Click(c.label); err != nil {
			t.Fatalf("pick sort %s: %v", c.label, err)
		}
		if !drainDrama(a, tt, func() bool {
			svc.mu.Lock()
			got := svc.allSort
			svc.mu.Unlock()
			return d.feed.loaded && d.feed.page == 1 && got == c.sort
		}) {
			svc.mu.Lock()
			got := svc.allSort
			svc.mu.Unlock()
			t.Fatalf("sort %s did not reach service: got=%q feed=%+v", c.label, got, d.feed)
		}
		tt.Frame()
		if !tt.HasText(c.title) {
			t.Fatalf("sort %s result missing: %q", c.label, tt.Texts())
		}
	}
	if !tt.HasText("下一页") {
		t.Fatalf("next page control missing: %q", tt.Texts())
	}
	if err := tt.Click("下一页"); err != nil {
		t.Fatalf("next page: %v", err)
	}
	if !drainDrama(a, tt, func() bool { return d.feed.loaded && d.feed.page == 2 }) {
		t.Fatal("next page did not load")
	}
	tt.Frame()
	if !tt.HasText("第 2 页") || !tt.HasText("上一页") {
		t.Fatalf("pager state missing: %q", tt.Texts())
	}
	if err := tt.Click("上一页"); err != nil {
		t.Fatalf("previous page: %v", err)
	}
	if !drainDrama(a, tt, func() bool { return d.feed.loaded && d.feed.page == 1 }) {
		t.Fatal("previous page did not load")
	}

	// The rank tabs follow 全部 and carry no sort control.
	if err := tt.Click("日榜"); err != nil {
		t.Fatalf("switch to 日榜: %v", err)
	}
	if !drainDrama(a, tt, func() bool { return d.feed.loaded && d.feed.page == 1 }) {
		t.Fatal("day rank did not load")
	}
	tt.Frame()
	svc.mu.Lock()
	period := svc.period
	svc.mu.Unlock()
	if period != acfun.RankDay {
		t.Fatalf("day tab did not reach service: %s", period)
	}
	if !tt.HasText("今日热门") || tt.HasText("最新") || tt.HasText("最多播放") {
		t.Fatalf("day rank subtitle/sort wrong: %q", tt.Texts())
	}

	if err := tt.Click("周榜"); err != nil {
		t.Fatalf("switch to 周榜: %v", err)
	}
	if !drainDrama(a, tt, func() bool { return d.feed.loaded && d.feed.page == 1 }) {
		t.Fatal("week rank did not load")
	}
	svc.mu.Lock()
	period = svc.period
	svc.mu.Unlock()
	if period != acfun.RankWeek {
		t.Fatalf("week tab did not reach service: %s", period)
	}

	if err := tt.Click("三日榜"); err != nil {
		t.Fatalf("switch to 三日榜: %v", err)
	}
	if !drainDrama(a, tt, func() bool { return d.feed.loaded && d.feed.page == 1 }) {
		t.Fatal("three-day rank did not load")
	}
	svc.mu.Lock()
	period = svc.period
	svc.mu.Unlock()
	if period != acfun.RankThreeDays {
		t.Fatalf("three-day tab did not reach service: %s", period)
	}

	if err := tt.Click("游戏"); err != nil {
		t.Fatalf("pick channel: %v", err)
	}
	if !drainDrama(a, tt, func() bool { return d.feed.loaded && d.feed.page == 1 }) {
		t.Fatal("channel rank did not load")
	}
	svc.mu.Lock()
	channel := svc.channel
	svc.mu.Unlock()
	if channel != "59" {
		t.Fatalf("channel did not reach service: %s", channel)
	}
	if !drainDrama(a, tt, func() bool { return d.chLoad }) {
		t.Fatal("channels did not load")
	}
	tt.Frame()
	if !tt.HasText("近三日热门 · 游戏") || !tt.HasText("全站综合") || !tt.HasText("动画") || !tt.HasText("英雄联盟") {
		t.Fatalf("channel bar missing: %q", tt.Texts())
	}

	if err := tt.Click("科技"); err != nil {
		t.Fatalf("pick childless channel: %v", err)
	}
	if !drainDrama(a, tt, func() bool { return d.feed.loaded && d.feed.page == 1 }) {
		t.Fatal("tech rank did not load")
	}
	if err := tt.Click("全部"); err != nil {
		t.Fatalf("pick all tab: %v", err)
	}
	if !drainDrama(a, tt, func() bool { return d.feed.loaded && d.feed.page == 1 }) {
		t.Fatal("all content did not load")
	}
	tt.Frame()
	if !tt.HasText("分区全部内容 · 科技") || !tt.HasText("分区全部视频") || tt.HasText("排序") {
		t.Fatalf("all tab missing content: %q", tt.Texts())
	}
	// The sort chips sit inline right after the section summary, with no label.
	subRect, okSub := tt.Find("分区全部内容 · 科技")
	sortChip, okSort := tt.Find("最新")
	if !okSub || !okSort {
		t.Fatalf("period row labels missing: sub=%v sort=%v", okSub, okSort)
	}
	if sortChip.X < subRect.X+subRect.W || (sortChip.Y+sortChip.H/2)-(subRect.Y+subRect.H/2) < -2 || (sortChip.Y+sortChip.H/2)-(subRect.Y+subRect.H/2) > 2 {
		t.Fatalf("sort chips not inline after summary: sub=%+v chip=%+v", subRect, sortChip)
	}
	svc.mu.Lock()
	allPage, allSub := svc.allPage, svc.allSub
	svc.mu.Unlock()
	if allPage != 1 || (allSub != "" && allSub != "0") {
		t.Fatalf("all tab did not reach service: page=%d sub=%q", allPage, allSub)
	}

	if err := tt.Click("日榜"); err != nil {
		t.Fatalf("switch to day rank: %v", err)
	}
	if !drainDrama(a, tt, func() bool { return d.feed.loaded && d.feed.page == 1 }) {
		t.Fatal("day rank did not reload")
	}
	if err := tt.Click("三日榜"); err != nil {
		t.Fatalf("back to three-day rank: %v", err)
	}
	if !drainDrama(a, tt, func() bool { return d.feed.loaded && d.feed.page == 1 }) {
		t.Fatal("three-day rank did not reload")
	}
	if err := tt.Click("游戏"); err != nil {
		t.Fatalf("back to game channel: %v", err)
	}
	if !drainDrama(a, tt, func() bool { return d.feed.loaded && d.feed.page == 1 }) {
		t.Fatal("game rank did not reload")
	}

	if err := tt.Click("英雄联盟"); err != nil {
		t.Fatalf("pick sub channel: %v", err)
	}
	if !drainDrama(a, tt, func() bool { return d.feed.loaded && d.feed.page == 1 }) {
		t.Fatal("sub channel rank did not load")
	}
	svc.mu.Lock()
	sub := svc.sub
	svc.mu.Unlock()
	if sub != "85" {
		t.Fatalf("sub channel did not reach service: %s", sub)
	}
	tt.Frame()
	if !tt.HasText("近三日热门 · 游戏 · 英雄联盟") {
		t.Fatalf("sub channel subtitle missing: %q", tt.Texts())
	}

	if err := tt.Click("测试视频一"); err != nil {
		t.Fatalf("click card: %v", err)
	}
	if !drainDrama(a, tt, func() bool { return d.player != nil && d.player.pl.vp != nil }) {
		t.Fatalf("video did not open: %+v", d.player)
	}
	tt.Frame()
	if !tt.HasText("暂停") {
		t.Fatalf("player controls missing: %q", tt.Texts())
	}
	if !drainDrama(a, tt, func() bool { return d.related.loaded }) {
		t.Fatalf("related rail did not load: %q", d.related.err)
	}
	if !tt.HasText("为你推荐") || !tt.HasText("推荐视频A") {
		t.Fatalf("related rail missing: %q", tt.Texts())
	}
	if err := tt.Click("推荐视频A"); err != nil {
		t.Fatalf("click related: %v", err)
	}
	if !drainDrama(a, tt, func() bool { return d.player != nil && d.player.video.ID == "3001" }) {
		t.Fatalf("related video did not open: %+v", d.player)
	}

	if !drainDrama(a, tt, func() bool {
		return d.player != nil && d.player.danmaku.loaded && len(d.player.danmaku.items) > 0
	}) {
		t.Fatalf("danmaku did not load: %q", d.player.danmaku.err)
	}
	if !d.player.danmaku.on {
		t.Fatal("danmaku should start on")
	}
	if err := tt.Click("关闭弹幕"); err != nil {
		t.Fatalf("toggle danmaku off: %v", err)
	}
	if d.player.danmaku.on {
		t.Fatal("danmaku did not turn off")
	}
	if err := tt.Click("开启弹幕"); err != nil {
		t.Fatalf("toggle danmaku on: %v", err)
	}
	if !d.player.danmaku.on {
		t.Fatal("danmaku did not turn on")
	}

	if err := tt.Click("评论 7"); err != nil {
		t.Fatalf("open comments: %v", err)
	}
	if !drainDrama(a, tt, func() bool { return d.player != nil && d.player.comments.loaded }) {
		t.Fatalf("comments did not load: %q", d.player.comments.err)
	}
	tt.Frame()
	if !tt.HasText("测试评论内容") {
		t.Fatalf("comments missing: %q", tt.Texts())
	}

	d.signedIn = true
	tt.Frame()
	if r, ok := tt.Find("关注"); ok {
		// The author row fades out with the control bar; moving over the
		// video brings it back before the click.
		tt.Move(r.X+r.W/2, r.Y+r.H/2)
	}
	if err := tt.Click("关注"); err != nil {
		t.Fatalf("follow author: %v", err)
	}
	if !drainDrama(a, tt, func() bool { return d.player != nil && d.player.author.Following }) {
		t.Fatal("author was not followed")
	}
	svc.mu.Lock()
	followed := svc.followed
	svc.mu.Unlock()
	if !followed {
		t.Fatal("follow did not reach service")
	}

	a.acfunTogglePlay(d)
	if !d.player.paused {
		t.Fatal("toggle did not pause")
	}
	a.acfunSkip(d, 5*time.Second)
	if d.player.pl.vp == nil {
		t.Fatal("skip dropped the player")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if d.player != nil {
		t.Fatal("escape did not close player")
	}

	a.query = "动画"
	a.acfunSearch(d, "动画")
	if !drainDrama(a, tt, func() bool { return d.search.loaded }) {
		t.Fatal("search did not load")
	}
	tt.Frame()
	if !tt.HasText("搜索结果视频") {
		t.Fatalf("search view missing results: %q", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if d.searching {
		t.Fatal("escape did not leave search")
	}

	if err := tt.Click("直播"); err != nil {
		t.Fatalf("open live: %v", err)
	}
	if !drainDrama(a, tt, func() bool { return d.live.loaded }) {
		t.Fatalf("live did not load: %q", d.live.err)
	}
	tt.Frame()
	if !tt.HasText("测试直播间") {
		t.Fatalf("live view missing: %q", tt.Texts())
	}
	if err := tt.Click("测试直播间"); err != nil {
		t.Fatalf("open live room: %v", err)
	}
	if !drainDrama(a, tt, func() bool { return d.player != nil && d.player.pl.vp != nil }) {
		t.Fatal("live room did not start in the app")
	}
	if !d.player.live || d.player.liveAuthorID != "40740702" {
		t.Fatalf("wrong live player: %+v", d.player)
	}
	tt.Frame()
	if !tt.HasText("直播中") {
		t.Fatalf("live player missing live label: %q", tt.Texts())
	}
	if !tt.HasText("等待弹幕…") || !tt.HasText("弹幕内容") {
		t.Fatalf("live danmaku rail missing: %q", tt.Texts())
	}
	if !d.player.danmaku.on {
		t.Fatal("live danmaku should start enabled")
	}

	if err := tt.Click("剧场"); err != nil {
		t.Fatalf("open theater: %v", err)
	}
	if !drainDrama(a, tt, func() bool { return d.theater.loaded }) {
		t.Fatalf("theater did not load: %q", d.theater.err)
	}
	tt.Frame()
	if !tt.HasText("测试剧场") || !tt.HasText("全12话 · 88 追剧") {
		t.Fatalf("theater view missing: %q", tt.Texts())
	}
	if !tt.HasText("番剧") || !tt.HasText("电视剧") {
		t.Fatalf("theater type filters missing: %q", tt.Texts())
	}
	if err := tt.Click("番剧"); err != nil {
		t.Fatalf("filter bangumi: %v", err)
	}
	if !drainDrama(a, tt, func() bool { return d.theater.loaded && d.theater.page == 1 }) {
		t.Fatal("bangumi filter did not load")
	}
	svc.mu.Lock()
	kind := svc.theaterKind
	svc.mu.Unlock()
	if kind != "61" {
		t.Fatalf("theater filter did not reach service: %q", kind)
	}

	if err := tt.Click("测试剧场"); err != nil {
		t.Fatalf("open series: %v", err)
	}
	if !drainDrama(a, tt, func() bool { return d.series != nil && d.series.loaded }) {
		t.Fatalf("series did not load: %q", d.series.err)
	}
	tt.Frame()
	if !tt.HasText("选集") || !tt.HasText("第1集") || !tt.HasText("共 2 集") {
		t.Fatalf("episode list missing: %q", tt.Texts())
	}
	if err := tt.Click("第1集"); err != nil {
		t.Fatalf("play episode: %v", err)
	}
	if !drainDrama(a, tt, func() bool { return d.player != nil && d.player.pl.vp != nil }) {
		t.Fatal("theater episode did not start")
	}
	if d.player.bangumiID != "6147910" || d.player.itemVideoID != "5001" {
		t.Fatalf("wrong theater stream: %+v", d.player)
	}
	if err := tt.Click("下一集"); err != nil {
		t.Fatalf("next episode: %v", err)
	}
	if !drainDrama(a, tt, func() bool { return d.player != nil && d.player.itemVideoID == "5002" && d.player.pl.vp != nil }) {
		t.Fatalf("next episode did not play: %+v", d.player)
	}
	if err := tt.Click("上一集"); err != nil {
		t.Fatalf("previous episode: %v", err)
	}
	if !drainDrama(a, tt, func() bool { return d.player != nil && d.player.itemVideoID == "5001" && d.player.pl.vp != nil }) {
		t.Fatalf("previous episode did not play: %+v", d.player)
	}

	if err := tt.Click("猴子推荐"); err != nil {
		t.Fatalf("open monkey: %v", err)
	}
	if !drainDrama(a, tt, func() bool { return d.monkey.loaded }) {
		t.Fatalf("monkey did not load: %q", d.monkey.err)
	}
	tt.Frame()
	if !tt.HasText("猴子推荐视频") {
		t.Fatalf("monkey view missing: %q", tt.Texts())
	}

	if err := tt.Click("热门"); err != nil {
		t.Fatalf("back to rank: %v", err)
	}
	tt.Frame()
	if d.section != 0 {
		t.Fatalf("rank did not activate: %d", d.section)
	}
	if !tt.HasText("日榜") || !tt.HasText("三日榜") {
		t.Fatalf("rank tabs moved into content are missing: %q", tt.Texts())
	}

	a.acfunOpenUser(d, acfunAuthor{ID: "9001", Name: "阿婆主甲", Fans: "1.2万", Following: true})
	if !drainDrama(a, tt, func() bool { return d.user != nil && d.user.list.loaded }) {
		t.Fatal("user page did not load")
	}
	if !drainDrama(a, tt, func() bool { return d.user != nil && d.user.bio != "" }) {
		t.Fatal("user profile did not load")
	}
	tt.Frame()
	if !tt.HasText("TA 的视频") || !tt.HasText("UP主作品") {
		t.Fatalf("user page missing: %q", tt.Texts())
	}
	if !tt.HasText("关注 130 · 粉丝 1.2万") || !tt.HasText("这里是 UP 主简介") {
		t.Fatalf("user profile missing: %q", tt.Texts())
	}
	a.acfunBack(d)
	if d.user != nil {
		t.Fatal("back did not leave user page")
	}
}
