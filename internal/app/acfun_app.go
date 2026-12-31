package app

import (
	"context"
	"errors"
	"fmt"
	"html"
	"io"
	"log"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/orzogc/acfundanmu"

	"douyin/internal/acfun"
	"douyin/internal/hub"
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
	// feedSort orders the 全部 feed; the rank tabs ignore it.
	feedSort   acfun.VideoSort
	channel    string
	subChannel string
	channels   []acfun.Channel
	chLoad     bool
	chLoading  bool
	feed       acfunList
	search     acfunList
	monkey     acfunList
	// monkeyTab is 0 for 每日推荐 and 1 for 香蕉榜.
	monkeyTab int
	// banana holds the 香蕉榜 of each kind: [0] 视频, [1] 文章.
	banana [2]acfunBananaList
	// bananaKind is the 香蕉榜 kind on screen: 0 视频, 1 文章.
	bananaKind     int
	live           acfunLive
	theater        acfunTheater
	series         *acfunTheaterSeries
	searching      bool
	searchQuery    string
	searchTab      int // 0 视频, 1 文章, 2 UP主, 3 剧场, 4 直播
	searchArticles acfunArticleList
	searchUsers    acfunUserSearch
	searchTheaters acfunTheaterSearch
	searchLive     acfunLiveSearch
	player         *acfunPlayer
	related        acfunList
	railTab        int
	user           *acfunUserPage
	article        *acfunArticle
	articles       acfunArticleList
	commentReplies map[int64]*acfunCommentReplies
	historyOpen    bool
	history        acfunHistory
	checkInBusy    bool
	showBusy       bool
	mineTab        int
	feedOpen       bool
	follow         acfunFeed
	followLive     acfunFollowLive
	favorites      acfunFavorites
	notices        acfunNotices
	laterList      ui.ListState
	shows          acfunShowList
	likedList      ui.ListState
	// likedTab is 0 for 视频 and 1 for 文章.
	likedTab int
	// likedSync scans 观看历史 and 收藏 for likes made outside MyAcFun.
	likedSync  acfunLikeSync
	sessMu     sync.Mutex         // guards session/stop, which goroutines read via sessionCtx
	session    context.Context    // cancelled when the mode is suspended or closed
	stop       context.CancelFunc // its cancel; activate restarts it
	durCache   map[string]time.Duration
	emo        map[string]string
	emoLoading bool
	emoGen     int
	emoNext    time.Time          // earliest retry after a failed emoticon load
	emoCancel  context.CancelFunc // cancels a running acfunEnsureEmotions goroutine
	scanCancel context.CancelFunc // cancels a running acfunScanLikes goroutine

	cookiesLoaded  bool
	signedIn       bool
	authChecked    bool
	account        acfun.Account
	accountOpen    bool
	loginOpen      bool
	logoutBusy     bool
	webLogin       *mygo.WebView
	webLoginGen    int
	authSeq        atomic.Int64 // bumped on every login/logout/expiry; stale callbacks check it
	webLoginCancel context.CancelFunc
	webLoginStatus string
	webLoginErr    string
	webLoginSaving bool
	// qr is the native QR sign-in panel (acfun_auth.go); qrGen invalidates
	// its poll loop when the code is refreshed or the dialog closes.
	qr       acfunQR
	qrCancel context.CancelFunc
	qrGen    int
	// webPage is the in-app browser used by 举报 / 私信, which AcFun only serves
	// as signed-in web pages; webTitle names it and webGen invalidates a stale
	// one when another target is opened.
	webOpen  bool
	webTitle string
	webPage  *mygo.WebView
	webGen   int
}

// acfunQR is the state of MyAcFun's native QR sign-in panel, modelled on the
// Douyin mode's login panel: the code image, the line under it, and what the
// phone has done so far. It is only touched on the UI goroutine.
type acfunQR struct {
	active  bool // the dialog shows the QR panel (not the in-app web page)
	image   *ui.Bitmap
	status  string
	scanned bool
	expired bool
	failed  bool // status is an error
	loading bool
}

// acfunFail records a load failure in app.log and returns the text the list
// shows. Every loader used to put the error on screen only, so a user report
// arrived with no trace of what AcFun actually answered.
func acfunFail(where string, err error) string {
	log.Printf("acfun: %s: %v", where, err)
	return "加载失败：" + err.Error()
}

// acfunBananaLimit is how many bananas one user may throw at a video or
// article, matching AcFun's five-banana picker.
const acfunBananaLimit = 5

// acfunEmoTryAgain is how long the emoticon table waits before retrying after
// a failed load. The feed view calls acfunEnsureEmotions every frame, so
// without this a dead endpoint turned into a request per frame.
const acfunEmoTryAgain = 30 * time.Second

// acfunLikeScanTimeout bounds one 我的点赞 scan.
const acfunLikeScanTimeout = 3 * time.Minute

// acfunLikeScanEvery is how often 我的点赞 rescans outside likes on its own;
// the tab's button forces a rescan.
const acfunLikeScanEvery = 12 * time.Hour

// acfunDurCacheMax bounds the video-id → duration map the lists fill in as
// they scroll; it is only a display cache, so dropping it at the cap is fine.
const acfunDurCacheMax = 2000

// Live chat reconnect delays; retry doubles from Min up to Max.
const (
	acfunLiveDmRetryMin = 3 * time.Second
	acfunLiveDmRetryMax = time.Minute
)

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
// acfunBananaList is one 香蕉榜 window: the ranking of a kind in a period.
type acfunBananaList struct {
	kind    int              // 2 视频, 3 文章
	period  acfun.RankPeriod // 日榜 / 三日 / 周榜
	items   []acfun.BananaItem
	loading bool
	loaded  bool
	err     string
	gen     int
	list    ui.ListState
}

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
	// pending is an episode to open once the list arrives, as 观看历史 does.
	pending string
	loading bool
	loaded  bool
	err     string
	gen     int
	list    ui.ListState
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
	// hubPos is the position the cross-mode 观看历史 last heard of, so a
	// scrub or a burst of seeks does not rewrite the entry every step.
	hubPos time.Duration

	commentCount int
	comments     acfunComments
	danmaku      acfunDanmaku

	// stats is the video's date and counters shown under its title.
	stats  acfunStats
	online string // a live room's viewers, as the list rendered them
	// desc and tags are the page's 简介 and 标签, shown over the picture.
	desc string
	tags []string

	// liked, collected and bananaed are the signed-in user's state; the busy
	// flags keep one action from firing twice before it returns. bananaSent
	// counts this session's 投蕉, capped at acfunBananaLimit like the web UI.
	liked, collected, bananaed        bool
	likeBusy, collectBusy, bananaBusy bool
	bananaSent                        int
	// commentDraft and liveDraft feed the rail's composers; loop replays the
	// video when it ends.
	commentDraft string
	commentBusy  bool
	liveDraft    string
	liveBusy     bool
	loop         bool
	autoNext     bool // theater only: auto-advance to next ep on end
	// stepped records that autoNext already handed this episode off, so the
	// player view stops asking the next frame (and does not loop on the last
	// episode, where the step is a no-op).
	stepped bool
	// dmDraft is the bullet being written; innerVideoID and the channel are
	// what new-danmaku/add wants beside the ac id.
	dmDraft      string
	dmBusy       bool
	innerVideoID string
	channelID    string
	channelName  string
	// seekBack/Fwd track a held rewind or forward button.
	seekBackAt, seekFwdAt     time.Time
	seekBackHeld, seekFwdHeld bool

	// sources are the definitions the player may switch to, quality the one
	// chosen ("" for the page's pick), and resume where a switch returns to.
	sources []acfun.Source
	quality string
	resume  time.Duration
	// qualityOpen and speedOpen are the control bar's menus; railClosed hides
	// the recommendations or live danmaku beside the player.
	qualityOpen bool
	speedOpen   bool
	railClosed  bool

	// hud fades the bottom bar (progress, stats and buttons) once the pointer
	// rests, as the Hongguo and Douyin players do. dmBox keeps it pinned while
	// the bullet composer has focus.
	hud   hgStageHUD
	dmBox ui.Handle
	// controlsH is the measured height of the bottom HUD (stats/composer row,
	// progress, intro and the transport row). The end card stays above it and
	// centres in the remaining picture instead of covering the video info.
	controlsH float32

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
	side         acfunLiveSide
}

// acfunStats is the video's upload date plus the counters under its title.
type acfunStats struct {
	upload                                     string
	views, danmakus, likes, favorites, bananas int64
}

// acfunLiveChat is one live-room message shown in the chat rail.
//
// The web UI distinguishes several event kinds — regular danmaku, likes,
// enters, follows, gifts, club joins and shares — and also decorates each
// message with the sender's fan-club medal (level tag + club name) and
// manager badge. We carry all of that here so the renderer can style it.
type acfunLiveChatKind int

const (
	acfunLiveChatDanmaku  acfunLiveChatKind = iota // regular comment/弹幕
	acfunLiveChatLike                              // 点赞 ❤️
	acfunLiveChatEnter                             // 进入直播间
	acfunLiveChatFollow                            // 关注主播
	acfunLiveChatGift                              // 礼物 🎁
	acfunLiveChatJoinClub                          // 加入守护团
	acfunLiveChatShare                             // 分享直播间
)

type acfunLiveChat struct {
	Kind acfunLiveChatKind
	User string
	Text string
	// Decoration fields — come from acfundanmu.UserInfo.
	MedalClub  string // e.g. "ACER", "布狸"; empty if no medal
	MedalLevel int    // e.g. 17 → web shows tag "⑰"
	Manager    bool   // true if the sender is a room manager
	// Gift-only fields.
	GiftName  string
	GiftCount int
}

// acfunLiveSide is the live rail's profile, viewers, ranks and gifts.
type acfunLiveSide struct {
	name, avatar, fans string
	category           string
	following          bool
	watching, likes    string
	loaded, loading    bool
	err                string
	tab                int
	likeBusy, giftBusy bool
	viewers            []acfunLiveUser
	contributors       []acfunLiveUser
	guards             []acfunLiveUser
	gifts              []acfunLiveGift
	rankList           ui.ListState
	giftList           ui.ListState
}

// acfunLiveUser is one entry of a live rank or the audience list.
type acfunLiveUser struct {
	ID, Name, Avatar, Note string
	// Medal decoration — populated by GetMedalRankList (ClubName/Level)
	// and by WatchingUser.UserInfo.Medal for live viewers.
	MedalClub  string
	MedalLevel int
	Friendship int // 亲密度 — for guards tab only
}

// acfunLiveGift is one gift the room offers.
type acfunLiveGift struct {
	ID        int64
	Name, Pic string
	Price     int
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
	// sourceID/sourceType are what a comment's replies are fetched with.
	sourceID, sourceType string
	// replyTo / replyToUser hold the comment the composer writes to; 0 means a
	// new root comment.
	replyTo     int64
	replyToUser string
}

// acfunCommentReplies is one root comment's expanded reply list.
type acfunCommentReplies struct {
	items   []acfun.Comment
	page    int
	hasMore bool
	loading bool
	loaded  bool
	open    bool
	err     string
	gen     int
}

type acfunDanmaku struct {
	on      bool
	loading bool
	loaded  bool
	err     string
	videoID string
	items   []acfun.Danmaku
	// order caches items sorted by timecode: the rail asks every frame while
	// the player redraws, and sorting thousands of bullets per frame showed up
	// on slow machines. Every write to items clears it.
	order  []acfun.Danmaku
	gen    int
	stageW float32
	// list is the rail's 弹幕 tab scroll state.
	list ui.ListState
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
	ipLocation     string
	list           acfunList
	// search is the keyword typed on this page; when set, the 视频 tab shows
	// only the UP's videos whose titles contain it (searchList keeps its
	// scroll position).
	search        string
	searchList    acfunList
	tab           int // 0 视频, 1 动态, 2 关注, 3 粉丝
	dyn           acfunDynamics
	followingList acfunUserList
	fansList      acfunUserList
}

// acfunArticle is one 文章 opened from the 文章 channel or a UP's 动态,
// rendered in the app with an author/action/comment rail.
type acfunArticle struct {
	id      string
	title   string
	author  string
	time    string
	channel string
	// tags are the article's 标签, shown as chips under its title.
	tags    []string
	blocks  []acfunArticleBlock
	images  []string
	loading bool
	err     string
	list    ui.ListState

	authorID      string
	authorAvatar  string
	authorFans    string
	authorFollows string
	authorPosts   string
	authorFollow  bool
	views         string
	commentCount  string
	likes         int64
	stows         int64
	bananas       int64
	liked         bool
	favorited     bool
	bananaed      bool
	bananaSent    int
	likeBusy      bool
	stowBusy      bool
	bananaBusy    bool
	followBusy    bool

	comments    acfunComments
	draft       string
	commentBusy bool
	posts       acfunArticlePosts
	railTab     int // 0 最新投稿, 1 评论
}

// acfunArticlePosts is the author's 最新投稿 list in the reader's rail.
type acfunArticlePosts struct {
	items   []acfun.Article
	loading bool
	loaded  bool
	err     string
	gen     int
	list    ui.ListState
}

// acfunArticleList is the 文章 channel's newest entries, cursored.
type acfunArticleList struct {
	items   []acfun.Article
	cursor  string
	page    int
	hasMore bool
	loading bool
	loaded  bool
	err     string
	gen     int
	list    ui.ListState
}

// acfunUserSearch is the 搜索's UP主 results, twenty per page.
type acfunUserSearch struct {
	items   []acfun.UserBrief
	page    int
	hasMore bool
	loading bool
	loaded  bool
	err     string
	gen     int
	list    ui.ListState
}

// acfunTheaterSearch is the 搜索's 剧场 results.
type acfunTheaterSearch struct {
	items   []acfun.Theater
	loading bool
	loaded  bool
	err     string
	gen     int
	list    ui.ListState
}

// acfunLiveSearch is the 搜索's 直播 results: the live homepage's rooms,
// filtered by the query on their titles and streamer names.
type acfunLiveSearch struct {
	items   []acfun.LiveRoom
	loading bool
	loaded  bool
	err     string
	gen     int
	list    ui.ListState
}

// acfunLikeSync is 我的点赞's one-off scan of 观看历史/收藏, which finds likes
// made on the website or in other clients.
type acfunLikeSync struct {
	scanning bool
	progress int
	total    int
	gen      int
}

// acfunHistory is the signed-in user's 观看历史 list.
type acfunHistory struct {
	items   []acfun.HistoryItem
	page    int
	hasMore bool
	loading bool
	loaded  bool
	err     string
	gen     int
	// tab is 0 for 视频 and 1 for 文章.
	tab  int
	list ui.ListState
}

// acfunFeed is the 动态 section: the UPs the account follows, newest first.
type acfunFeed struct {
	items   []acfun.UserDynamic
	cursor  string
	loading bool
	loaded  bool
	err     string
	gen     int
	list    ui.ListState
}

// acfunFollowLive is the followed hosts streaming now, shown above 动态.
type acfunFollowLive struct {
	items   []acfun.LiveRoom
	loading bool
	loaded  bool
	err     string
	gen     int
}

// acfunFavorites is 我的收藏's videos and articles.
type acfunFavorites struct {
	items []acfun.Video
	// articles are the folder's 文章 favorites.
	articles []acfun.Article
	// tab is 0 for 视频 and 1 for 文章.
	tab     int
	loading bool
	loaded  bool
	err     string
	gen     int
	list    ui.ListState
}

// acfunShowList is 我的追剧, read from the account's followed series.
type acfunShowList struct {
	items   []acfun.Theater
	loading bool
	loaded  bool
	err     string
	gen     int
	list    ui.ListState
}

// acfunNotices is 我的消息: one list of the AcFun message center, plus the
// inline reply being written (replyCommentID names its comment).
type acfunNotices struct {
	tab            int // 0 评论, 1 @我的, 2 赞, 3 通知
	items          []acfun.Message
	loading        bool
	loaded         bool
	err            string
	gen            int
	list           ui.ListState
	draft          string
	replyCommentID int64
	sending        bool
}

// acfunArticleBlock is one paragraph or inline image of an article.
type acfunArticleBlock struct {
	Text  string
	Image string
}

// acfunDynamics is the UP's 动态 feed beside the video grid.
type acfunDynamics struct {
	items   []acfun.UserDynamic
	cursor  string
	loading bool
	loaded  bool
	err     string
	gen     int
	list    ui.ListState
}

// acfunUserList is one of the UP's 关注 / 粉丝 lists.
type acfunUserList struct {
	items   []acfun.UserBrief
	page    int
	hasMore bool
	loading bool
	loaded  bool
	err     string
	gen     int
	list    ui.ListState
}

var acfunTabs = []struct {
	label  string
	period acfun.RankPeriod
}{
	{"全部", acfun.RankAll},
	{"日榜", acfun.RankDay},
	{"周榜", acfun.RankWeek},
	{"三日榜", acfun.RankThreeDays},
}

// acfunTabIndex is the tab that selects period.
func acfunTabIndex(period acfun.RankPeriod) int {
	for i, tab := range acfunTabs {
		if tab.period == period {
			return i
		}
	}
	return 0
}

// acfunTabPeriod is the selected tab's period.
func acfunTabPeriod(d *acfunApp) acfun.RankPeriod {
	if d == nil || d.tab < 0 || d.tab >= len(acfunTabs) {
		return acfun.RankAll
	}
	return acfunTabs[d.tab].period
}

// acfunFeedSorts are the orders of the 全部 feed; AcFun's match endpoint
// accepts each one as its sortField, so the rank tabs have no sort control.
var acfunFeedSorts = []struct {
	sort  acfun.VideoSort
	label string
}{
	{acfun.VideoSortNewest, "最新"},
	{acfun.VideoSortViews, "最多播放"},
	{acfun.VideoSortComments, "最多评论"},
	{acfun.VideoSortDanmaku, "最多弹幕"},
}

// acfunFeedSort is the 全部 feed's active order, newest when unset.
func acfunFeedSort(d *acfunApp) acfun.VideoSort {
	if d != nil {
		for _, opt := range acfunFeedSorts {
			if d.feedSort == opt.sort {
				return opt.sort
			}
		}
	}
	return acfun.VideoSortNewest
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
	var svc acfun.Service = acfun.New()
	if a != nil && a.newAcfunService != nil {
		svc = a.newAcfunService()
	}
	d := &acfunApp{svc: svc, feedSort: acfun.VideoSortNewest}
	d.initImages(a)
	d.activate()
	return d
}

// activate (re)starts the mode's session context. acfunSuspend cancels it so a
// page load still in flight does not hold a connection for its whole timeout
// after the user has switched modes; the next visit calls this again.
func (d *acfunApp) activate() {
	if d == nil {
		return
	}
	d.sessMu.Lock()
	defer d.sessMu.Unlock()
	if d.session != nil && d.session.Err() == nil {
		return
	}
	d.session, d.stop = context.WithCancel(context.Background())
}

func (d *acfunApp) suspend() {
	if d == nil {
		return
	}
	d.sessMu.Lock()
	stop := d.stop
	d.stop = nil
	d.sessMu.Unlock()
	if stop != nil {
		stop()
	}
}

// sessionCtx is context.WithTimeout on the mode's session, so every loader dies
// with the mode. A nil session (a test's acfunApp literal) falls back to a
// plain background context, but a cancelled one stays cancelled: falling back
// to Background there would let a suspended mode keep issuing requests.
func (d *acfunApp) sessionCtx(timeout time.Duration) (context.Context, context.CancelFunc) {
	parent := context.Background()
	if d != nil {
		d.sessMu.Lock()
		if d.session != nil {
			parent = d.session
		}
		d.sessMu.Unlock()
	}
	return context.WithTimeout(parent, timeout)
}

func (d *acfunApp) initImages(a *app) {
	if d.img != nil {
		return
	}
	d.img = newImages(func(raw string) ([]byte, error) {
		// Independent of the mode's session: a suspend would abort the download
		// and the cache would remember the cover as failed for good.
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
	a.ac.activate()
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
	if d != nil {
		// Stop whatever the old page still had in flight; ensureAcfun starts a
		// new session context on the next visit.
		d.suspend()
	}
}

func (a *app) acfunClose(d *acfunApp) {
	if d != nil {
		d.suspend()
		if d.scanCancel != nil {
			d.scanCancel()
			d.scanCancel = nil
		}
		if d.emoCancel != nil {
			d.emoCancel()
			d.emoCancel = nil
		}
	}
	a.acfunCloseLogin(d)
	a.acfunClosePlayer(d)
	a.acfunCloseWebPage(d)
	a.ac = nil
}

func (a *app) acfunEnsureLoaded(d *acfunApp) {
	if d == nil {
		return
	}
	if acfunChannelID(d) == "63" {
		if !d.articles.loaded && !d.articles.loading && d.articles.err == "" {
			a.acfunLoadArticles(d, "", true)
		}
		return
	}
	if !d.feed.loaded && !d.feed.loading && d.feed.err == "" {
		a.acfunLoadFeed(d, 1)
	}
}

// acfunRefreshKey reloads the AcFun list currently on screen (F5 / Esc at root),
// leaving player, article, user and search pages alone.
func (a *app) acfunRefreshKey() {
	d := a.ac
	if d == nil || d.player != nil || d.article != nil || d.user != nil ||
		d.searching || d.historyOpen || d.feedOpen || d.series != nil {
		return
	}
	d.feed.gen++
	d.feed.loaded, d.feed.err = false, ""
	a.acfunLoadFeed(d, 1)
}

func (a *app) acfunLoadFeed(d *acfunApp, page int) {
	if d == nil || d.feed.loading {
		return
	}
	a.acfunLoadChannels(d)
	if acfunChannelID(d) == "63" {
		// 文章 has its own feed, twenty entries at a time, no rank periods.
		cursor := ""
		if page <= 1 {
			a.acfunResetArticles(d)
		} else {
			cursor = d.articles.cursor
		}
		a.acfunLoadArticles(d, cursor, page <= 1)
		return
	}
	d.feed.loading = true
	if page <= 1 {
		d.feed.err = ""
	}
	period := acfunTabPeriod(d)
	channel := acfunChannelID(d)
	sub := d.subChannel
	gen := d.feed.gen
	all := period == acfun.RankAll
	sort := acfunFeedSort(d)
	go func() {
		ctx, cancel := d.sessionCtx(20 * time.Second)
		var p acfun.Page
		var err error
		if all {
			p, err = d.svc.ChannelVideos(ctx, channel, sub, page, sort)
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
				d.feed.err = acfunFail("acfunLoadFeed", err)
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

// acfunSetSort changes the 全部 feed's order and reloads it from page 1; the
// rank tabs ignore it.
func (a *app) acfunSetSort(d *acfunApp, sort acfun.VideoSort) {
	if d == nil {
		return
	}
	valid := false
	for _, opt := range acfunFeedSorts {
		if opt.sort == sort {
			valid = true
			break
		}
	}
	if !valid || acfunFeedSort(d) == sort {
		return
	}
	d.feedSort = sort
	if acfunTabPeriod(d) != acfun.RankAll {
		return
	}
	a.acfunStopPlayer(d)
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
	// Browsing within MyAcFun keeps 全屏, as the mode is already there.
	a.acfunStopPlayer(d)
	d.user = nil
	d.article = nil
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
	a.acfunStopPlayer(d)
	d.user = nil
	d.article = nil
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
		ctx, cancel := d.sessionCtx(20 * time.Second)
		items, err := d.svc.Channels(ctx)
		cancel()
		a.post(func() {
			if a.ac != d {
				return
			}
			d.chLoading = false
			if err != nil {
				// The sidebar falls back to its built-in 分区 list; say why in the log.
				log.Printf("acfun: channels: %v", err)
				return
			}
			if len(items) == 0 {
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
	a.acfunStopPlayer(d)
	d.user = nil
	d.article = nil
	d.series = nil
	d.searching = false
	d.historyOpen = false
	d.feedOpen = false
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
		ctx, cancel := d.sessionCtx(20 * time.Second)
		items, err := d.svc.MonkeyVideos(ctx)
		cancel()
		a.post(func() {
			if a.ac != d || d.monkey.gen != gen {
				return
			}
			d.monkey.loading = false
			if err != nil {
				d.monkey.err = acfunFail("acfunLoadMonkey", err)
				return
			}
			d.monkey.items, d.monkey.loaded = items, true
		})
	}()
}

// acfunLoadBanana fills one 香蕉榜 window: kind 0 ranks videos, 1 articles.
func (a *app) acfunLoadBanana(d *acfunApp, kind int, force bool) {
	if d == nil || kind < 0 || kind > 1 {
		return
	}
	l := &d.banana[kind]
	if (l.loading && !force) || (l.loaded && !force) {
		return
	}
	if l.period == "" {
		l.period = acfun.RankDay
	}
	l.kind = 2
	if kind == 1 {
		l.kind = 3
	}
	l.gen++
	gen := l.gen
	l.loading, l.err = true, ""
	k, period := l.kind, l.period
	go func() {
		ctx, cancel := d.sessionCtx(20 * time.Second)
		items, err := d.svc.BananaRank(ctx, k, period)
		cancel()
		a.post(func() {
			if a.ac != d || l.gen != gen {
				return
			}
			l.loading = false
			if err != nil {
				l.err = acfunFail("acfunLoadBanana", err)
				return
			}
			if k == 3 {
				// AcFun has no banana-sorted article list; its 文章 rank is by
				// reads, so sort the window by bananas here.
				items = append([]acfun.BananaItem(nil), items...)
				sort.SliceStable(items, func(i, j int) bool {
					return items[i].Bananas > items[j].Bananas
				})
			}
			l.items, l.loaded = items, true
			l.list = ui.ListState{}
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
		ctx, cancel := d.sessionCtx(20 * time.Second)
		items, err := d.svc.LiveRooms(ctx)
		cancel()
		a.post(func() {
			if a.ac != d || d.live.gen != gen {
				return
			}
			d.live.loading = false
			if err != nil {
				d.live.err = acfunFail("acfunLoadLive", err)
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
		ctx, cancel := d.sessionCtx(20 * time.Second)
		items, err := d.svc.Theaters(ctx, kind, page)
		cancel()
		a.post(func() {
			if a.ac != d || d.theater.gen != gen {
				return
			}
			d.theater.loading = false
			if err != nil {
				d.theater.err = acfunFail("acfunLoadTheater", err)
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
	a.acfunStopPlayer(d)
	d.user = nil
	d.article = nil
	d.searching = false
	d.historyOpen = false
	d.feedOpen = false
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
		ctx, cancel := d.sessionCtx(20 * time.Second)
		info, err := d.svc.TheaterSeries(ctx, seriesID)
		cancel()
		a.post(func() {
			if d.series != s || s.gen != gen {
				return
			}
			s.loading = false
			if err != nil {
				s.err = acfunFail("acfunLoadTheaterSeries", err)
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
			if s.pending != "" {
				for _, ep := range s.episodes {
					if ep.VideoID == s.pending {
						s.pending = ""
						a.acfunPlayTheater(d, s, ep)
						break
					}
				}
			}
		})
	}()
}

// acfunPlayTheater plays one episode in the built-in player.
func (a *app) acfunPlayTheater(d *acfunApp, s *acfunTheaterSeries, ep acfun.TheaterEpisode) {
	if d == nil || s == nil || ep.VideoID == "" {
		return
	}
	a.acfunStopPlayer(d)
	d.railTab = 0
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
		danmaku:     acfunDanmaku{on: !a.acfunDanmakuOff},
	}
	episode := ep.Name
	if episode == "" {
		episode = ep.Title
	}
	a.acfunRememberWatch(acfun.HistoryItem{
		Kind: 1, ID: s.id, VideoID: ep.VideoID, Title: s.title, Episode: episode, Cover: s.cover,
	})
	a.acfunRecordWatch(d.player, 0)
	a.acfunOpenStream(d)
}

// acfunPlayLive opens a live room in the built-in player.
func (a *app) acfunPlayLive(d *acfunApp, r acfun.LiveRoom) {
	if d == nil || r.AuthorID == "" {
		return
	}
	a.acfunStopPlayer(d)
	d.player = &acfunPlayer{
		video:        acfun.Video{ID: r.ID, Title: r.Title, Cover: r.Cover, Author: r.User},
		author:       acfunAuthor{ID: r.AuthorID, Name: r.User},
		live:         true,
		liveAuthorID: r.AuthorID,
		liveSince:    time.Now(),
		danmaku:      acfunDanmaku{on: true, loaded: true},
		online:       r.Online,
		side:         acfunLiveSide{name: r.User, watching: r.Online},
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
	// Searching from anywhere shows the results, so leave the player, a
	// video main page, an article, a series or 观看历史 behind.
	a.acfunStopPlayer(d)
	d.user, d.article, d.series = nil, nil, nil
	d.historyOpen = false
	d.feedOpen = false
	d.searchQuery, d.searching = query, true
	d.searchTab = 0
	d.search.gen++
	d.search.items, d.search.page, d.search.hasMore = nil, 0, false
	d.search.loaded, d.search.loading, d.search.err = false, false, ""
	sa := &d.searchArticles
	sa.gen++
	sa.items, sa.page, sa.hasMore = nil, 0, false
	sa.loaded, sa.loading, sa.err = false, false, ""
	su := &d.searchUsers
	su.gen++
	su.items, su.page, su.hasMore = nil, 0, false
	su.loaded, su.loading, su.err = false, false, ""
	st := &d.searchTheaters
	st.gen++
	st.items = nil
	st.loaded, st.loading, st.err = false, false, ""
	sl := &d.searchLive
	sl.gen++
	sl.items = nil
	sl.loaded, sl.loading, sl.err = false, false, ""
	a.acfunLoadSearch(d, 1)
	a.acfunLoadSearchArticles(d, 1)
	a.acfunLoadSearchUsers(d, 1)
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
		ctx, cancel := d.sessionCtx(20 * time.Second)
		p, err := d.svc.Search(ctx, query, page)
		cancel()
		a.post(func() {
			if a.ac != d || d.search.gen != gen {
				return
			}
			d.search.loading = false
			if err != nil {
				d.search.err = acfunFail("acfunLoadSearch", err)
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

// acfunLoadSearchArticles pages through the articles matching the query.
func (a *app) acfunLoadSearchArticles(d *acfunApp, page int) {
	if d == nil || d.searchArticles.loading {
		return
	}
	l := &d.searchArticles
	l.loading = true
	if page <= 1 {
		l.err = ""
	}
	query := d.searchQuery
	l.gen++
	gen := l.gen
	go func() {
		ctx, cancel := d.sessionCtx(20 * time.Second)
		items, more, err := d.svc.SearchArticles(ctx, query, page)
		cancel()
		a.post(func() {
			if a.ac != d || l.gen != gen {
				return
			}
			l.loading = false
			if err != nil {
				l.err = acfunFail("acfunLoadSearchArticles", err)
				return
			}
			l.loaded, l.err = true, ""
			if page <= 1 {
				l.items = items
			} else {
				l.items = append(l.items, items...)
			}
			l.page, l.hasMore = page, more
		})
	}()
}

// acfunLoadSearchUsers pages through the UP主 matching the query.
func (a *app) acfunLoadSearchUsers(d *acfunApp, page int) {
	if d == nil || d.searchUsers.loading {
		return
	}
	l := &d.searchUsers
	l.loading = true
	if page <= 1 {
		l.err = ""
	}
	query := d.searchQuery
	l.gen++
	gen := l.gen
	go func() {
		ctx, cancel := d.sessionCtx(20 * time.Second)
		items, more, err := d.svc.SearchUsers(ctx, query, page)
		cancel()
		a.post(func() {
			if a.ac != d || l.gen != gen {
				return
			}
			l.loading = false
			if err != nil {
				l.err = acfunFail("acfunLoadSearchUsers", err)
				return
			}
			l.loaded, l.err = true, ""
			if page <= 1 {
				l.items = items
			} else {
				l.items = append(l.items, items...)
			}
			l.page, l.hasMore = page, more
		})
	}()
}

// acfunLoadSearchTheaters loads the 剧场 series matching the query.
func (a *app) acfunLoadSearchTheaters(d *acfunApp) {
	if d == nil || d.searchTheaters.loading {
		return
	}
	l := &d.searchTheaters
	l.loading, l.err = true, ""
	query := d.searchQuery
	l.gen++
	gen := l.gen
	go func() {
		ctx, cancel := d.sessionCtx(20 * time.Second)
		items, err := d.svc.SearchTheaters(ctx, query)
		cancel()
		a.post(func() {
			if a.ac != d || l.gen != gen {
				return
			}
			l.loading = false
			if err != nil {
				l.err = acfunFail("acfunLoadSearchTheaters", err)
				return
			}
			l.loaded, l.err = true, ""
			l.items = items
		})
	}()
}

// acfunLoadSearchLive loads the live homepage's rooms; the view filters them
// by the query because AcFun has no public live-search endpoint.
func (a *app) acfunLoadSearchLive(d *acfunApp) {
	if d == nil || d.searchLive.loading {
		return
	}
	l := &d.searchLive
	l.loading, l.err = true, ""
	l.gen++
	gen := l.gen
	go func() {
		ctx, cancel := d.sessionCtx(20 * time.Second)
		items, err := d.svc.LiveRooms(ctx)
		cancel()
		a.post(func() {
			if a.ac != d || l.gen != gen {
				return
			}
			l.loading = false
			if err != nil {
				l.err = acfunFail("acfunLoadSearchLive", err)
				return
			}
			l.loaded, l.err = true, ""
			l.items = items
		})
	}()
}

// acfunTopSearch runs the top bar's search: on an UP's page it searches that
// UP's videos, elsewhere it opens the full search results.
func (a *app) acfunTopSearch(d *acfunApp) {
	query := strings.TrimSpace(a.query)
	if d == nil {
		return
	}
	if u := d.user; u != nil {
		if query == u.search {
			return
		}
		u.search = query
		u.tab = 0
		u.searchList = acfunList{}
		if query != "" && !u.list.loaded && !u.list.loading {
			a.acfunLoadUserVideos(d, 1)
		}
		return
	}
	a.acfunSearch(d, query)
}

// acfunSignIn claims today's 签到 reward.
func (a *app) acfunSignIn(d *acfunApp) {
	if d == nil || d.checkInBusy || !d.signedIn {
		return
	}
	if d.account.CheckedIn {
		a.toast = "今日已签到"
		return
	}
	d.checkInBusy = true
	go func() {
		ctx, cancel := d.sessionCtx(acfunRequestTimeout)
		err := d.svc.SignIn(ctx)
		cancel()
		a.post(func() {
			if a.ac != d {
				return
			}
			d.checkInBusy = false
			if err != nil {
				a.toast = strings.TrimPrefix(err.Error(), "acfun: ")
				return
			}
			d.account.CheckedIn = true
			a.toast = "签到成功"
			a.acfunFetchProfile(d)
		})
	}()
}

// acfunOpenHistory shows the signed-in account's 观看历史.
func (a *app) acfunOpenHistory(d *acfunApp) {
	if d == nil {
		return
	}
	d.accountOpen = false
	d.user, d.article, d.series = nil, nil, nil
	d.searching = false
	a.acfunStopPlayer(d)
	d.historyOpen = true
	d.mineTab = 0
	d.history.gen++
	d.history.items, d.history.page, d.history.hasMore = nil, 0, false
	d.history.loaded, d.history.loading, d.history.err = false, false, ""
	a.acfunLoadHistory(d, 1)
}

// acfunLoadHistory pages through the 观看历史 list. AcFun's server only records
// browser playback, so what was played in MyAcFun is merged in from
// a.acfunHistory, newest first.
func (a *app) acfunLoadHistory(d *acfunApp, page int) {
	if d == nil || d.history.loading {
		return
	}
	l := &d.history
	if !d.signedIn {
		l.loading, l.loaded, l.err = false, true, ""
		l.items = append([]acfun.HistoryItem(nil), a.acfunHistory...)
		l.page, l.hasMore = 1, false
		return
	}
	l.loading = true
	if page <= 1 {
		l.err = ""
	}
	l.gen++
	gen := l.gen
	go func() {
		ctx, cancel := d.sessionCtx(20 * time.Second)
		items, more, err := d.svc.History(ctx, page)
		cancel()
		a.post(func() {
			if a.ac != d || l.gen != gen {
				return
			}
			l.loading = false
			if err != nil {
				if len(a.acfunHistory) == 0 {
					l.err = acfunFail("acfunLoadHistory", err)
					return
				}
				// Keep showing what the app itself played.
				l.loaded, l.err = true, ""
				l.items = append([]acfun.HistoryItem(nil), a.acfunHistory...)
				l.page, l.hasMore = 1, false
				return
			}
			l.loaded, l.err = true, ""
			if page <= 1 {
				l.items = a.acfunMergeHistory(a.acfunHistory, items)
			} else {
				l.items = a.acfunMergeHistory(l.items, items)
			}
			l.page, l.hasMore = page, more
		})
	}()
}

// acfunMergeHistory joins two newest-first lists, dropping duplicates, then
// re-sorts by Browsed desc so the combined list stays newest-first.
func (a *app) acfunMergeHistory(base, extra []acfun.HistoryItem) []acfun.HistoryItem {
	out := make([]acfun.HistoryItem, 0, len(base)+len(extra))
	seen := make(map[string]bool, len(base)+len(extra))
	for _, list := range [][]acfun.HistoryItem{base, extra} {
		for _, it := range list {
			key := acfunHistoryKey(it)
			if key == "" || seen[key] {
				continue
			}
			seen[key] = true
			out = append(out, it)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Browsed > out[j].Browsed })
	return out
}

// acfunHistoryKey identifies one history entry across the local and server lists.
func acfunHistoryKey(it acfun.HistoryItem) string {
	if it.ID == "" {
		return ""
	}
	if it.Kind == 1 {
		// 剧场 episodes share a bangumi id, so the episode distinguishes them.
		return "1|" + it.ID + "|" + it.VideoID
	}
	return fmt.Sprintf("%d|%s", it.Kind, it.ID)
}

// acfunRememberWatch moves something the app just played to the top of
// 观看历史.
func (a *app) acfunRememberWatch(it acfun.HistoryItem) {
	if it.ID == "" {
		return
	}
	it.Browsed = time.Now().UnixMilli()
	key := acfunHistoryKey(it)
	if it.Played <= 0 {
		// Opening an entry records it at 0 before the player knows where it
		// stopped; keep the position that is already known instead of erasing
		// it (acfunRecordWatch only writes a real position later, and a failed
		// stream never gets there).
		for _, old := range a.acfunHistory {
			if acfunHistoryKey(old) == key && old.Played > 0 {
				it.Played = old.Played
				break
			}
		}
	}
	out := make([]acfun.HistoryItem, 0, len(a.acfunHistory)+1)
	out = append(out, it)
	for _, old := range a.acfunHistory {
		if acfunHistoryKey(old) == key {
			continue
		}
		out = append(out, old)
	}
	if len(out) > 200 {
		out = out[:200]
	}
	a.acfunHistory = out
	a.saveSettings()
}

// acfunOpenHistoryItem reopens what a 观看历史 row points at.
func (a *app) acfunOpenHistoryItem(d *acfunApp, h acfun.HistoryItem) {
	if d == nil {
		return
	}
	a.acfunStopPlayer(d)
	d.user, d.article = nil, nil
	d.searching, d.feedOpen, d.historyOpen = false, false, false
	switch h.Kind {
	case 1: // 剧场: reopen the series and jump to the episode watched.
		s := &acfunTheaterSeries{id: h.ID, title: h.Title, cover: h.Cover, pending: h.VideoID}
		d.series = s
		a.acfunLoadTheaterSeries(d, s)
	case 3:
		a.acfunOpenArticleItem(d, acfun.Article{ID: h.ID, Title: h.Title, Cover: h.Cover})
	default:
		a.acfunPlayAt(d, acfun.Video{ID: h.ID, Title: h.Title, Cover: h.Cover}, time.Duration(h.Played)*time.Second)
	}
}

// acfunOpenMine shows 我的: 观看历史 / 稍后再看 / 我的收藏 / 我的消息.
func (a *app) acfunOpenMine(d *acfunApp, tab int) {
	if d == nil {
		return
	}
	a.acfunStopPlayer(d)
	d.user, d.article, d.series = nil, nil, nil
	d.searching, d.feedOpen = false, false
	d.historyOpen = true
	d.mineTab = tab
	switch tab {
	case 0:
		// 观看历史 changes while the app runs, so reopen always reloads it.
		d.history.gen++
		d.history.items, d.history.page, d.history.hasMore = nil, 0, false
		d.history.loaded, d.history.loading, d.history.err = false, false, ""
		a.acfunLoadHistory(d, 1)
	case 2:
		// 我的收藏每次进入都刷新
		d.favorites.loaded, d.favorites.loading = false, false
		d.favorites.items, d.favorites.articles = nil, nil
		d.favorites.err = ""
		a.acfunLoadFavorites(d)
	case 3:
		// 我的追剧每次进入都刷新（需登录）
		if d.signedIn {
			d.shows.loaded, d.shows.loading = false, false
			d.shows.items, d.shows.err = nil, ""
			a.acfunLoadShows(d)
		}
	case 4:
		// 我的点赞 rescans when the last scan is older than acfunLikeScanEvery;
		// the tab's own button forces one.
		a.acfunScanLikes(d, false)
	case 5:
		// 我的消息每次进入都刷新（需登录）
		if d.signedIn {
			d.notices.loaded, d.notices.loading = false, false
			d.notices.items, d.notices.err = nil, ""
			a.acfunLoadNotices(d)
		}
	}
}

// acfunLoadShows reads the account's followed series for 我的追剧.
func (a *app) acfunLoadShows(d *acfunApp) {
	if d == nil || d.shows.loading {
		return
	}
	l := &d.shows
	l.loading, l.err = true, ""
	l.gen++
	gen := l.gen
	go func() {
		ctx, cancel := d.sessionCtx(20 * time.Second)
		items, err := d.svc.FollowedShows(ctx)
		cancel()
		a.post(func() {
			if a.ac != d || l.gen != gen {
				return
			}
			l.loading = false
			if err != nil {
				l.err = acfunFail("acfunLoadShows", err)
				return
			}
			l.loaded, l.err = true, ""
			l.items = items
		})
	}()
}

// acfunOpenHot shows 首页's 今日热门.
func (a *app) acfunOpenHot(d *acfunApp) {
	if d == nil {
		return
	}
	a.acfunStopPlayer(d)
	d.user, d.article, d.series = nil, nil, nil
	d.searching, d.historyOpen, d.feedOpen = false, false, false
	d.section, d.tab = 0, acfunTabIndex(acfun.RankDay)
	d.feed.gen++
	d.feed.items, d.feed.page, d.feed.hasMore = nil, 0, false
	d.feed.loaded, d.feed.loading, d.feed.err = false, false, ""
	a.acfunLoadFeed(d, 1)
}

// acfunOpenFeed shows 动态: the UPs the account follows, newest first.
func (a *app) acfunOpenFeed(d *acfunApp) {
	if d == nil {
		return
	}
	a.acfunStopPlayer(d)
	d.user, d.article, d.series = nil, nil, nil
	d.searching, d.historyOpen = false, false
	d.feedOpen = true
	d.follow.gen++
	d.follow.items, d.follow.cursor = nil, ""
	d.follow.loaded, d.follow.loading, d.follow.err = false, false, ""
	a.acfunLoadFeedPage(d, "")
	a.acfunLoadFollowLive(d)
}

// acfunLoadFollowLive reads the followed hosts' live rooms for 动态.
func (a *app) acfunLoadFollowLive(d *acfunApp) {
	if d == nil || d.followLive.loading || !d.signedIn {
		return
	}
	l := &d.followLive
	l.loading, l.err = true, ""
	l.gen++
	gen := l.gen
	go func() {
		ctx, cancel := d.sessionCtx(20 * time.Second)
		items, err := d.svc.FollowedLiveRooms(ctx)
		cancel()
		a.post(func() {
			if a.ac != d || l.gen != gen {
				return
			}
			l.loading = false
			if err != nil {
				l.err = acfunFail("acfunLoadFollowLive", err)
				return
			}
			l.loaded, l.err = true, ""
			l.items = items
		})
	}()
}

// acfunLoadFeedPage appends one page of 关注动态; cursor "" starts over.
func (a *app) acfunLoadFeedPage(d *acfunApp, cursor string) {
	if d == nil || d.follow.loading {
		return
	}
	l := &d.follow
	l.loading = true
	if cursor == "" {
		l.err = ""
	}
	l.gen++
	gen := l.gen
	go func() {
		ctx, cancel := d.sessionCtx(20 * time.Second)
		items, next, err := d.svc.FollowFeed(ctx, cursor)
		cancel()
		a.post(func() {
			if a.ac != d || l.gen != gen {
				return
			}
			l.loading = false
			if err != nil {
				l.err = acfunFail("acfunLoadFeedPage", err)
				return
			}
			l.loaded, l.err = true, ""
			if cursor == "" {
				l.items = items
			} else {
				l.items = append(l.items, items...)
			}
			l.cursor = next
		})
	}()
}

// acfunLoadFavorites loads the videos of the account's first 收藏夹.
func (a *app) acfunLoadFavorites(d *acfunApp) {
	if d == nil || d.favorites.loading {
		return
	}
	l := &d.favorites
	l.loading, l.err = true, ""
	l.gen++
	gen := l.gen
	go func() {
		ctx, cancel := d.sessionCtx(20 * time.Second)
		items, err := d.svc.Favorites(ctx)
		var articles []acfun.Article
		if err == nil {
			articles, err = d.svc.FavoriteArticles(ctx)
		}
		cancel()
		a.post(func() {
			if a.ac != d || l.gen != gen {
				return
			}
			l.loading = false
			if err != nil {
				l.err = acfunFail("acfunLoadFavorites", err)
				return
			}
			l.loaded, l.err = true, ""
			l.items = items
			l.articles = articles
		})
	}()
}

// acfunLoadNotices loads the message center list of the open tab.
func (a *app) acfunLoadNotices(d *acfunApp) {
	if d == nil || d.notices.loading {
		return
	}
	l := &d.notices
	l.loading, l.err = true, ""
	l.replyCommentID = 0
	kind := []int{acfun.MessageComments, acfun.MessageMentions, acfun.MessageLikes, acfun.MessageNotices}[l.tab]
	l.gen++
	gen := l.gen
	go func() {
		ctx, cancel := d.sessionCtx(20 * time.Second)
		items, err := d.svc.Messages(ctx, kind)
		cancel()
		a.post(func() {
			if a.ac != d || l.gen != gen {
				return
			}
			l.loading = false
			if err != nil {
				l.err = acfunFail("acfunLoadNotices", err)
				return
			}
			l.loaded, l.err = true, ""
			l.items = items
		})
	}()
}

// acfunSetNoticeTab switches 我的消息 between 评论 / @我的 / 赞 / 通知.
func (a *app) acfunSetNoticeTab(d *acfunApp, tab int) {
	if d == nil || d.notices.tab == tab {
		return
	}
	l := &d.notices
	l.tab = tab
	l.gen++
	l.items, l.loaded, l.loading, l.err = nil, false, false, ""
	l.draft, l.replyCommentID = "", 0
	a.acfunLoadNotices(d)
}

// acfunSendNoticeReply answers one message's comment in its thread.
func (a *app) acfunSendNoticeReply(d *acfunApp, m acfun.Message) {
	if d == nil || d.notices.sending || m.CommentID == 0 || m.TargetID == "" {
		return
	}
	content := strings.TrimSpace(d.notices.draft)
	if content == "" {
		a.toast = "回复内容不能为空"
		return
	}
	sourceType := "3"
	l := &d.notices
	l.sending = true
	go func() {
		ctx, cancel := d.sessionCtx(20 * time.Second)
		err := d.svc.ReplyComment(ctx, m.TargetID, sourceType, content, m.CommentID)
		cancel()
		a.post(func() {
			if a.ac != d {
				return
			}
			l.sending = false
			if err != nil {
				a.toast = "回复失败：" + err.Error()
				return
			}
			l.draft, l.replyCommentID = "", 0
			a.toast = "回复成功"
		})
	}()
}

// acfunToggleLater adds or removes the playing video from 稍后再看.
func (a *app) acfunToggleLater(d *acfunApp) {
	dp := d.player
	if dp == nil || dp.live || dp.video.ID == "" {
		return
	}
	for _, v := range a.acfunLater {
		if v.ID == dp.video.ID {
			a.acfunRemoveLater(d, dp.video.ID, false)
			return
		}
	}
	a.acfunLater = append([]acfun.Video{{
		ID:        dp.video.ID,
		Title:     dp.video.Title,
		Cover:     dp.video.Cover,
		Author:    dp.author.Name,
		Duration:  dp.video.Duration,
		BangumiID: dp.bangumiID,
	}}, a.acfunLater...)
	a.toast = "已加入稍后再看"
	a.saveSettings()
}

// acfunRemoveLater drops id from 稍后再看; quiet keeps the toast for 加入.
func (a *app) acfunRemoveLater(d *acfunApp, id string, quiet bool) {
	for i := range a.acfunLater {
		if a.acfunLater[i].ID != id {
			continue
		}
		a.acfunLater = append(a.acfunLater[:i], a.acfunLater[i+1:]...)
		if !quiet {
			a.toast = "已移出稍后再看"
			a.saveSettings()
		}
		return
	}
}

// acfunToggleShow follows or unfollows the open series (or the 剧场 episode in
// the player) through AcFun's favorite resourceType 1 API.
func (a *app) acfunToggleShow(d *acfunApp) {
	if d == nil || d.showBusy {
		return
	}
	var id, title, cover string
	switch {
	case d.series != nil:
		id, title, cover = d.series.id, d.series.title, d.series.cover
	case d.player != nil && d.player.bangumiID != "":
		id, title, cover = d.player.bangumiID, d.player.video.Title, d.player.video.Cover
	}
	if id == "" {
		return
	}
	if !d.signedIn {
		a.toast = "请先登录"
		return
	}
	on := true
	for i := range a.acfunShows {
		if a.acfunShows[i].ID == id {
			on = false
			break
		}
	}
	d.showBusy = true
	go func() {
		ctx, cancel := d.sessionCtx(20 * time.Second)
		err := d.svc.SetTheaterShow(ctx, id, on)
		cancel()
		a.post(func() {
			if a.ac != d {
				return
			}
			d.showBusy = false
			if err != nil {
				a.toast = "操作失败：" + err.Error()
				return
			}
			if on {
				a.acfunShows = append([]acfun.Theater{{ID: id, Title: title, Cover: cover}}, a.acfunShows...)
				a.toast = "已加入追剧"
			} else {
				for i := range a.acfunShows {
					if a.acfunShows[i].ID == id {
						a.acfunShows = append(a.acfunShows[:i], a.acfunShows[i+1:]...)
						break
					}
				}
				a.toast = "已取消追剧"
			}
			// The server list is now stale; 我的追剧 reloads it.
			d.shows.loaded = false
			a.saveSettings()
		})
	}()
}

// acfunOpenTheaterLater reopens a 剧场 episode kept in 稍后再看: the series
// list loads and jumps to the saved episode.
func (a *app) acfunOpenTheaterLater(d *acfunApp, v acfun.Video) {
	if d == nil || v.BangumiID == "" {
		return
	}
	a.acfunStopPlayer(d)
	d.user, d.article = nil, nil
	d.searching, d.historyOpen, d.feedOpen = false, false, false
	s := &acfunTheaterSeries{id: v.BangumiID, title: v.Title, cover: v.Cover, pending: v.ID}
	d.series = s
	a.acfunLoadTheaterSeries(d, s)
}

// acfunLoadCommentReplies expands one root comment's reply list.
func (a *app) acfunLoadCommentReplies(d *acfunApp, sourceID, sourceType string, commentID int64, page int) {
	if d == nil || sourceID == "" || commentID <= 0 {
		return
	}
	if d.commentReplies == nil {
		d.commentReplies = map[int64]*acfunCommentReplies{}
	}
	st := d.commentReplies[commentID]
	if st == nil {
		st = &acfunCommentReplies{open: true}
		d.commentReplies[commentID] = st
	}
	if st.loading {
		return
	}
	st.loading = true
	if page <= 1 {
		st.err = ""
	}
	st.gen++
	gen := st.gen
	go func() {
		ctx, cancel := d.sessionCtx(20 * time.Second)
		p, err := d.svc.CommentReplies(ctx, sourceID, sourceType, commentID, page)
		cancel()
		a.post(func() {
			if a.ac != d || st.gen != gen {
				return
			}
			st.loading = false
			if err != nil {
				st.err = "加载回复失败：" + err.Error()
				return
			}
			st.loaded, st.err = true, ""
			if page <= 1 {
				st.items = p.Items
			} else {
				st.items = append(st.items, p.Items...)
			}
			st.page, st.hasMore = page, p.HasMore
		})
	}()
}

// acfunHubItem is what the cross-mode 观看历史 keeps of what dp plays: the
// episode's own id, the bangumi it belongs to in Ref, and where it stopped.
func acfunHubItem(dp *acfunPlayer, pos time.Duration) hub.Item {
	it := hub.Item{
		Source:   hub.Acfun,
		ID:       dp.video.ID,
		Title:    dp.video.Title,
		Author:   dp.video.Author,
		Cover:    dp.video.Cover,
		Duration: dp.duration(),
		Progress: pos,
	}
	if bg := strings.TrimSpace(dp.bangumiID); bg != "" {
		if id, err := strconv.ParseInt(bg, 10, 64); err == nil {
			it.Ref = id
		}
	}
	return it
}

// acfunRecordWatch puts what dp plays on the cross-mode timeline, at pos. A
// live room is not 观看历史: it has no position to come back to.
func (a *app) acfunRecordWatch(dp *acfunPlayer, pos time.Duration) {
	if dp == nil || dp.video.ID == "" || dp.live {
		return
	}
	if pos > 0 && (pos-dp.hubPos).Abs() < 5*time.Second {
		return
	}
	dp.hubPos = pos
	a.recordItem(acfunHubItem(dp, pos))
}

// acfunHubOpen reopens an entry of the cross-mode 观看历史 in MyAcFun: a
// theater episode through its bangumi, a video on its own page, where usable
// at the position it stopped.
func (a *app) acfunHubOpen(it hub.Item) {
	a.ensureAcfun()
	d := a.ac
	if d == nil || it.ID == "" {
		return
	}
	v := acfun.Video{ID: it.ID, Title: it.Title, Cover: it.Cover}
	if it.Ref > 0 {
		v.BangumiID = strconv.FormatInt(it.Ref, 10)
		a.acfunOpenTheaterLater(d, v)
		return
	}
	a.acfunPlayAt(d, v, it.Progress)
}

// acfunPlayAt opens v and resumes it at resume, so an entry opened from 观看历史
// continues where it stopped instead of from the top.
func (a *app) acfunPlayAt(d *acfunApp, v acfun.Video, resume time.Duration) {
	a.acfunPlay(d, v)
	dp := d.player
	if dp == nil || dp.video.ID != v.ID || resume <= 0 {
		return
	}
	dp.resume = resume
	a.acfunRecordWatch(dp, resume)
}

func (a *app) acfunPlay(d *acfunApp, v acfun.Video) {
	if d == nil {
		return
	}
	a.acfunStopPlayer(d)
	d.article = nil
	d.player = &acfunPlayer{video: v, danmaku: acfunDanmaku{on: !a.acfunDanmakuOff}}
	a.acfunRememberWatch(acfun.HistoryItem{Kind: 2, ID: v.ID, Title: v.Title, Cover: v.Cover})
	a.acfunRecordWatch(d.player, 0)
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
		ctx, cancel := d.sessionCtx(20 * time.Second)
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

// acfunNeedLogin opens the login dialog when an action needs a session.
func (a *app) acfunNeedLogin(d *acfunApp) bool {
	if d != nil && d.signedIn {
		return false
	}
	a.toast = "请先登录 AcFun"
	if d != nil {
		a.acfunOpenLogin(d)
	}
	return true
}

// acfunToggleLike likes or unlikes the video, moving its count with it.
func (a *app) acfunToggleLike(d *acfunApp) {
	dp := d.player
	if dp == nil || dp.likeBusy || a.acfunNeedLogin(d) {
		return
	}
	dp.likeBusy = true
	like, videoID := !dp.liked, dp.video.ID
	go func() {
		ctx, cancel := d.sessionCtx(20 * time.Second)
		err := d.svc.SetLike(ctx, videoID, like)
		cancel()
		a.post(func() {
			if a.ac != d || d.player != dp {
				return
			}
			dp.likeBusy = false
			if err != nil {
				a.toast = "点赞失败：" + err.Error()
				return
			}
			dp.liked = like
			if like {
				dp.stats.likes++
				a.acfunRememberLike(dp)
			} else {
				if dp.stats.likes > 0 {
					dp.stats.likes--
				}
				a.acfunForgetLike(videoID)
			}
			a.toast = onOff(like, "点赞成功", "已取消点赞")
		})
	}()
}

// acfunRememberLike adds the open video (or 剧场 episode) to 我的点赞.
func (a *app) acfunRememberLike(dp *acfunPlayer) {
	if dp == nil {
		return
	}
	a.acfunAddLikeVideo(acfun.Video{
		ID:        dp.video.ID,
		Title:     dp.video.Title,
		Cover:     dp.video.Cover,
		Author:    dp.author.Name,
		Duration:  dp.video.Duration,
		BangumiID: dp.bangumiID,
	})
	a.saveSettings()
}

// acfunAddLikeVideo puts one video at the top of 我的点赞, once.
func (a *app) acfunAddLikeVideo(v acfun.Video) {
	if v.ID == "" {
		return
	}
	for i := range a.acfunLikeVideos {
		if a.acfunLikeVideos[i].ID == v.ID {
			return
		}
	}
	a.acfunLikeVideos = append([]acfun.Video{v}, a.acfunLikeVideos...)
}

// acfunForgetLike drops a video from 我的点赞.
func (a *app) acfunForgetLike(id string) {
	for i := range a.acfunLikeVideos {
		if a.acfunLikeVideos[i].ID != id {
			continue
		}
		a.acfunLikeVideos = append(a.acfunLikeVideos[:i], a.acfunLikeVideos[i+1:]...)
		a.saveSettings()
		return
	}
}

// acfunToggleFavorite adds the video to or removes it from the favorites.
func (a *app) acfunToggleFavorite(d *acfunApp) {
	dp := d.player
	if dp == nil || dp.collectBusy || a.acfunNeedLogin(d) {
		return
	}
	dp.collectBusy = true
	favorite, videoID := !dp.collected, dp.video.ID
	go func() {
		ctx, cancel := d.sessionCtx(20 * time.Second)
		err := d.svc.SetFavorite(ctx, videoID, favorite)
		cancel()
		a.post(func() {
			if a.ac != d || d.player != dp {
				return
			}
			dp.collectBusy = false
			if err != nil {
				a.toast = "收藏失败：" + err.Error()
				return
			}
			dp.collected = favorite
			if favorite {
				dp.stats.favorites++
			} else if dp.stats.favorites > 0 {
				dp.stats.favorites--
			}
			a.toast = onOff(favorite, "收藏成功", "已取消收藏")
		})
	}()
}

// acfunThrowBanana feeds one banana to the video.
func (a *app) acfunThrowBanana(d *acfunApp) {
	dp := d.player
	if dp == nil || dp.bananaBusy || a.acfunNeedLogin(d) {
		return
	}
	if dp.bananaSent >= acfunBananaLimit {
		a.toast = fmt.Sprintf("投蕉上限为 %d 根", acfunBananaLimit)
		return
	}
	dp.bananaBusy = true
	videoID := dp.video.ID
	go func() {
		ctx, cancel := d.sessionCtx(20 * time.Second)
		n, err := d.svc.ThrowBanana(ctx, videoID, 1)
		cancel()
		a.post(func() {
			if a.ac != d || d.player != dp {
				return
			}
			dp.bananaBusy = false
			if err != nil {
				a.toast = "投蕉失败：" + err.Error()
				return
			}
			dp.bananaed = true
			dp.bananaSent += n
			dp.stats.bananas += int64(n)
			a.toast = fmt.Sprintf("投蕉成功，喂了 %d 根香蕉", n)
		})
	}()
}

// acfunShare copies the video's address to the clipboard.
func (a *app) acfunShare(d *acfunApp) {
	dp := d.player
	if dp == nil || dp.video.ID == "" {
		return
	}
	// A 剧场 episode has no /v/ac page (see acfunOpenStream's TheaterPlay
	// comment), so sharing it has to hand out the series page with ?videoId=
	// rather than a link that 404s.
	link := acfun.BaseURL + "/v/ac" + dp.video.ID
	switch {
	case dp.live && dp.liveAuthorID != "":
		link = "https://live.acfun.cn/live/" + dp.liveAuthorID
	case dp.bangumiID != "":
		link = acfun.BaseURL + "/bangumi/aa" + dp.bangumiID
		if dp.itemVideoID != "" {
			link += "?videoId=" + dp.itemVideoID
		}
	}
	mygo.Clipboard.WriteText(link)
	a.toast = "视频链接已复制"
}

// acfunSubmitComment posts the rail's draft under the video or episode.
func (a *app) acfunSubmitComment(d *acfunApp) {
	dp := d.player
	if dp == nil || dp.commentBusy || a.acfunNeedLogin(d) {
		return
	}
	text := strings.TrimSpace(dp.commentDraft)
	if text == "" {
		return
	}
	dp.commentBusy = true
	sourceID := dp.comments.sourceID
	if sourceID == "" {
		sourceID = dp.video.ID
	}
	sourceType := dp.comments.sourceType
	if sourceType == "" {
		sourceType = "3"
	}
	replyTo := dp.comments.replyTo
	go func() {
		ctx, cancel := d.sessionCtx(20 * time.Second)
		err := d.svc.ReplyComment(ctx, sourceID, sourceType, text, replyTo)
		cancel()
		a.post(func() {
			if a.ac != d || d.player != dp {
				return
			}
			dp.commentBusy = false
			if err != nil {
				a.toast = "评论失败：" + err.Error()
				return
			}
			dp.commentDraft = ""
			dp.comments.replyTo, dp.comments.replyToUser = 0, ""
			a.toast = onOff(replyTo > 0, "回复成功", "评论成功")
			a.acfunLoadComments(d, 1)
		})
	}()
}

// acfunToggleCommentLike 赞 / 取消赞 one comment, flipping the row in place
// once the call returns.
func (a *app) acfunToggleCommentLike(d *acfunApp, cm *acfun.Comment, sourceID, sourceType string) {
	if d == nil || cm == nil || cm.ID == 0 {
		return
	}
	if a.acfunNeedLogin(d) {
		return
	}
	like := !cm.Liked
	go func() {
		ctx, cancel := d.sessionCtx(20 * time.Second)
		err := d.svc.SetCommentLike(ctx, sourceID, sourceType, cm.ID, like)
		cancel()
		a.post(func() {
			if a.ac != d {
				return
			}
			if err != nil {
				a.toast = onOff(like, "点赞失败：", "取消赞失败：") + err.Error()
				return
			}
			cm.Liked = like
			if like {
				cm.Likes++
			} else if cm.Likes > 0 {
				cm.Likes--
			}
		})
	}()
}

// acfunReplyToComment points the rail's composer at one comment.
func (a *app) acfunReplyToComment(d *acfunApp, cm acfun.Comment, list *acfunComments) {
	if d == nil || list == nil || cm.ID == 0 {
		return
	}
	if a.acfunNeedLogin(d) {
		return
	}
	list.replyTo, list.replyToUser = cm.ID, cm.User
	switch {
	case d.player != nil && &d.player.comments == list:
		d.player.commentDraft = ""
	case d.article != nil && &d.article.comments == list:
		d.article.draft = ""
	}
}

// acfunCancelReply drops the composer's reply target.
func (a *app) acfunCancelReply(list *acfunComments) {
	if list == nil {
		return
	}
	list.replyTo, list.replyToUser = 0, ""
}

// acfunReportURL builds AcFun's own 举报 link for one object. The site routes
// every report through /report with a type (1 剧集, 2 视频, 3 文章, 4 直播,
// 5 用户, 6 评论), the object's id, its author and the page it came from.
func acfunReportURL(kind int, title, id, authorID, pageURL string) string {
	q := url.Values{}
	q.Set("type", strconv.Itoa(kind))
	if title != "" {
		q.Set("proof", title)
	}
	if id != "" {
		q.Set("rid", id)
	}
	if authorID != "" {
		q.Set("duid", authorID)
	}
	if pageURL != "" {
		q.Set("url", pageURL)
	}
	return acfun.BaseURL + "/report?" + q.Encode()
}

// acfunMessageURL is AcFun's 私信 page for one user.
func acfunMessageURL(userID string) string {
	return "https://message.acfun.cn/im?targetId=" + url.QueryEscape(userID)
}

// acfunCommentReportURL reports one comment the way AcFun's own comment widget
// does: report type 6, the comment's first 50 characters as proof, its id and
// author, and the page it sits on.
func acfunCommentReportURL(cm acfun.Comment, pageURL string) string {
	proof := strings.Join(strings.Fields(cm.Text), " ")
	if r := []rune(proof); len(r) > 50 {
		proof = string(r[:50])
	}
	q := url.Values{}
	q.Set("type", "6")
	q.Set("proof", proof)
	q.Set("rid", strconv.FormatInt(cm.ID, 10))
	if cm.UserID != "" {
		q.Set("duid", cm.UserID)
	}
	if pageURL != "" {
		q.Set("url", pageURL)
	}
	return acfun.BaseURL + "/report?" + q.Encode()
}

// acfunOpenWebPage shows an AcFun page (举报 form or 私信) in the in-app
// browser, sharing the signed-in cookies so the site does not ask to log in.
func (a *app) acfunOpenWebPage(d *acfunApp, title, pageURL string) {
	if d == nil || pageURL == "" {
		return
	}
	if a.win == nil {
		a.toast = "无法打开应用内页面：窗口不可用"
		return
	}
	a.acfunCloseWebPage(d)
	v, err := newWebView(a.win, mygo.WebViewOptions{
		URL:  pageURL,
		Page: acfunWebViewPageOptions(),
	})
	if err != nil {
		a.toast = "无法打开应用内页面：" + err.Error()
		return
	}
	v.Page().SetAudioMuted(true)
	_ = v.SetBackgroundColor(onOff(pal.dark, "#1b1c23", "#ffffff"))
	d.webPage, d.webTitle, d.webOpen = v, title, true
	d.webGen++
}

// acfunCloseWebPage tears the in-app page down.
func (a *app) acfunCloseWebPage(d *acfunApp) {
	if d == nil {
		return
	}
	d.webGen++
	if d.webPage != nil {
		d.webPage.Destroy()
		d.webPage = nil
	}
	d.webOpen, d.webTitle = false, ""
}

// acfunCommentsPageURL is the page a comment thread lives on, which AcFun's
// report form wants beside the comment itself.
func acfunCommentsPageURL(d *acfunApp, list *acfunComments) string {
	if d == nil || list == nil {
		return ""
	}
	if dp := d.player; dp != nil && &dp.comments == list {
		switch {
		case dp.live:
			return "https://live.acfun.cn/live/" + dp.liveAuthorID
		case dp.bangumiID != "":
			return "https://www.acfun.cn/bangumi/" + dp.bangumiID
		default:
			return "https://www.acfun.cn/v/ac" + dp.video.ID
		}
	}
	if ar := d.article; ar != nil && &ar.comments == list {
		return "https://www.acfun.cn/a/ac" + ar.id
	}
	return ""
}

// acfunReportPlayer 举报 the open video, episode or live room through AcFun's
// own report form.
func (a *app) acfunReportPlayer(d *acfunApp) {
	dp := d.player
	if dp == nil {
		return
	}
	switch {
	case dp.live:
		a.acfunOpenWebPage(d, "举报直播间", acfunReportURL(4, dp.video.Title, dp.liveAuthorID,
			dp.liveAuthorID, "https://live.acfun.cn/live/"+dp.liveAuthorID))
	case dp.bangumiID != "":
		a.acfunOpenWebPage(d, "举报剧集", acfunReportURL(1, dp.video.Title, dp.bangumiID,
			dp.author.ID, "https://www.acfun.cn/bangumi/"+dp.bangumiID))
	default:
		a.acfunOpenWebPage(d, "举报视频", acfunReportURL(2, dp.video.Title, dp.video.ID,
			dp.author.ID, "https://www.acfun.cn/v/ac"+dp.video.ID))
	}
}

// acfunLoadLiveSide fills the live rail's profile, audience, ranks and gifts.
func (a *app) acfunLoadLiveSide(d *acfunApp, dp *acfunPlayer, ac *acfundanmu.AcFunLive, uid int64) {
	if dp.side.loaded || dp.side.loading {
		return
	}
	dp.side.loading = true
	baseName, baseWatching := dp.side.name, dp.side.watching
	go func() {
		side := acfunLiveSide{name: baseName, watching: baseWatching}
		if info := ac.GetLiveInfo(); info != nil {
			if info.WatchingCount != "" {
				side.watching = info.WatchingCount
			}
			side.likes = info.LikeCount
		}
		if u, err := ac.GetUserInfo(uid); err == nil && u != nil {
			side.name, side.avatar, side.fans = u.Nickname, u.Avatar, u.FansCount
			side.following = u.IsFollowing
		}
		pctx, pcancel := d.sessionCtx(25 * time.Second)
		if p, err := d.svc.LiveProfile(pctx, strconv.FormatInt(uid, 10)); err == nil && p.Name != "" {
			side.name, side.avatar, side.fans = p.Name, p.Avatar, p.Fans
			side.following = p.Following
		}
		if cat, err := d.svc.LiveCategory(pctx, strconv.FormatInt(uid, 10)); err == nil {
			side.category = cat
		}
		pcancel()
		// Show the host card as soon as its profile lands; the ranks and
		// gifts below would otherwise hold it back.
		profile := acfunLiveSide{
			name: side.name, avatar: side.avatar, fans: side.fans,
			category: side.category, following: side.following,
		}
		a.post(func() {
			if d.player != dp {
				return
			}
			dp.side.name, dp.side.avatar, dp.side.fans = profile.name, profile.avatar, profile.fans
			dp.side.category, dp.side.following = profile.category, profile.following
			if dp.author.ID != "" {
				if profile.name != "" {
					dp.author.Name = profile.name
				}
				dp.author.Avatar, dp.author.Following = profile.avatar, profile.following
			}
		})
		if liveID := ac.GetLiveID(); liveID != "" {
			if ws, err := ac.GetWatchingList(liveID); err == nil {
				for _, w := range ws {
					side.viewers = append(side.viewers, acfunLiveUser{
						ID:         strconv.FormatInt(w.UserID, 10),
						Name:       w.Nickname,
						Avatar:     w.Avatar,
						Note:       w.DisplaySendAmount,
						MedalClub:  w.Medal.ClubName,
						MedalLevel: w.Medal.Level,
					})
				}
			}
			if gs, err := ac.GetGiftList(liveID); err == nil {
				for id, g := range gs {
					pic := g.SmallPngPic
					if pic == "" {
						pic = g.PngPic
					}
					side.gifts = append(side.gifts, acfunLiveGift{ID: id, Name: g.GiftName, Pic: pic, Price: g.Price})
				}
				sort.Slice(side.gifts, func(i, j int) bool { return side.gifts[i].Price < side.gifts[j].Price })
			}
		}
		if bs, err := ac.GetBillboard(uid); err == nil {
			for _, b := range bs {
				side.contributors = append(side.contributors, acfunLiveUser{
					ID: strconv.FormatInt(b.UserID, 10), Name: b.Nickname,
					Avatar: b.Avatar, Note: b.DisplaySendAmount,
				})
			}
		}
		if ml, err := ac.GetMedalRankList(uid); err == nil && ml != nil {
			for _, m := range ml.RankList {
				side.guards = append(side.guards, acfunLiveUser{
					ID:         strconv.FormatInt(m.UserID, 10),
					Name:       m.Nickname,
					Avatar:     m.Avatar,
					Note:       fmt.Sprintf("亲密度 %d", m.FriendshipDegree),
					MedalClub:  ml.ClubName,
					MedalLevel: m.Level,
					Friendship: m.FriendshipDegree,
				})
			}
		}
		a.post(func() {
			if d.player != dp {
				return
			}
			side.tab = dp.side.tab
			dp.side = side
			dp.side.loading = false
			dp.side.loaded = true
			if dp.author.ID != "" {
				if side.name != "" {
					dp.author.Name = side.name
				}
				dp.author.Avatar = side.avatar
				dp.author.Following = side.following
			}
		})
	}()
}

// acfunLikeLive sends a like to the room.
func (a *app) acfunLikeLive(d *acfunApp) {
	dp := d.player
	if dp == nil || !dp.live || dp.side.likeBusy || a.acfunNeedLogin(d) {
		return
	}
	dp.side.likeBusy = true
	authorID := dp.liveAuthorID
	go func() {
		ctx, cancel := d.sessionCtx(25 * time.Second)
		err := d.svc.LikeLive(ctx, authorID, 1)
		cancel()
		a.post(func() {
			if a.ac != d || d.player != dp {
				return
			}
			dp.side.likeBusy = false
			if err != nil {
				a.toast = "点赞失败：" + err.Error()
				return
			}
			a.toast = "点赞成功"
		})
	}()
}

// acfunSendGiftTo sends one gift to the room.
func (a *app) acfunSendGiftTo(d *acfunApp, gift acfunLiveGift) {
	dp := d.player
	if dp == nil || !dp.live || gift.ID <= 0 || dp.side.giftBusy || a.acfunNeedLogin(d) {
		return
	}
	dp.side.giftBusy = true
	authorID, name := dp.liveAuthorID, gift.Name
	go func() {
		ctx, cancel := d.sessionCtx(25 * time.Second)
		err := d.svc.SendGift(ctx, authorID, gift.ID, 1)
		cancel()
		a.post(func() {
			if a.ac != d || d.player != dp {
				return
			}
			dp.side.giftBusy = false
			if err != nil {
				a.toast = "送礼失败：" + err.Error()
				return
			}
			a.toast = "已送出 " + name
		})
	}()
}

// acfunShareLive copies the room's address.
func (a *app) acfunShareLive(d *acfunApp) {
	dp := d.player
	if dp == nil || dp.liveAuthorID == "" {
		return
	}
	mygo.Clipboard.WriteText("https://live.acfun.cn/live/" + dp.liveAuthorID)
	a.toast = "直播间链接已复制"
}

// acfunShareUser copies the 主页 link into the clipboard.
func (a *app) acfunShareUser(d *acfunApp) {
	u := d.user
	if u == nil || u.id == "" {
		return
	}
	mygo.Clipboard.WriteText(acfun.BaseURL + "/u/" + u.id)
	a.toast = "主页链接已复制"
}

// acfunToggleLiveFollow follows the room's host.
func (a *app) acfunToggleLiveFollow(d *acfunApp) {
	dp := d.player
	if dp == nil || !dp.live {
		return
	}
	a.acfunToggleFollow(d, acfunAuthor{ID: dp.liveAuthorID, Name: dp.side.name, Following: dp.side.following})
}

// acfunSubmitLiveComment posts the rail's draft into the live room.
func (a *app) acfunSubmitLiveComment(d *acfunApp) {
	dp := d.player
	if dp == nil || dp.liveBusy || a.acfunNeedLogin(d) {
		return
	}
	text := strings.TrimSpace(dp.liveDraft)
	if text == "" {
		return
	}
	dp.liveBusy = true
	authorID := dp.liveAuthorID
	go func() {
		ctx, cancel := d.sessionCtx(25 * time.Second)
		err := d.svc.SendLiveComment(ctx, authorID, text)
		cancel()
		a.post(func() {
			if a.ac != d || d.player != dp {
				return
			}
			dp.liveBusy = false
			if err != nil {
				a.toast = "发送失败：" + err.Error()
				return
			}
			dp.liveDraft = ""
			dp.liveChat = append(dp.liveChat, acfunLiveChat{User: "我", Text: text})
			if len(dp.liveChat) > 300 {
				dp.liveChat = dp.liveChat[len(dp.liveChat)-300:]
			}
			a.toast = "已发送"
		})
	}()
}

// acfunSendDanmaku posts the player's bullet draft at the current position.
func (a *app) acfunSendDanmaku(d *acfunApp) {
	dp := d.player
	if dp == nil || dp.live || dp.dmBusy || a.acfunNeedLogin(d) {
		return
	}
	text := strings.TrimSpace(dp.dmDraft)
	if text == "" {
		return
	}
	dp.dmBusy = true
	post := acfun.DanmakuPost{
		ACID:        dp.video.ID,
		VideoID:     dp.innerVideoID,
		ChannelID:   dp.channelID,
		ChannelName: dp.channelName,
		Body:        text,
		PositionMS:  int64(dp.position() / time.Millisecond),
	}
	go func() {
		ctx, cancel := d.sessionCtx(20 * time.Second)
		err := d.svc.SendDanmaku(ctx, post)
		cancel()
		a.post(func() {
			if a.ac != d || d.player != dp {
				return
			}
			dp.dmBusy = false
			if err != nil {
				a.toast = "弹幕发送失败：" + err.Error()
				return
			}
			dp.dmDraft = ""
			a.toast = "弹幕已发送"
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
		ctx, cancel := d.sessionCtx(20 * time.Second)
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
			dp.danmaku.items, dp.danmaku.order = items, nil
			dp.danmaku.list = ui.ListState{}
		})
	}()
}

// acfunEnsureDanmaku loads the bullet list when the rail's 弹幕 tab asks for
// it, without turning the overlay on.
func (a *app) acfunEnsureDanmaku(d *acfunApp) {
	if d == nil || d.player == nil {
		return
	}
	dp := d.player
	if dp.live {
		return
	}
	if dp.danmaku.loaded || dp.danmaku.loading || dp.danmaku.videoID == "" {
		return
	}
	a.acfunLoadDanmaku(d, dp, dp.danmaku.videoID)
}

// acfunDanmakuCount is the rail tab's bullet count: the page's total once the
// play info lands, else however many the list holds.
func acfunDanmakuCount(dp *acfunPlayer) int {
	if dp == nil {
		return 0
	}
	if n := int(dp.stats.danmakus); n > 0 {
		return n
	}
	return len(dp.danmaku.items)
}

// acfunJumpToDanmaku seeks the picture to a bullet's timecode.
func (a *app) acfunJumpToDanmaku(d *acfunApp, at time.Duration) {
	dp := d.player
	if dp == nil || dp.live || dp.pl.vp == nil || at < 0 {
		return
	}
	a.acfunSeekPlayer(dp, at)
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
	// Bangumi theater episodes have no standalone comments endpoint — the
	// whole bangumi series shares one pool.  Use bangumiID + sourceType "2".
	// Regular standalone videos keep videoID + sourceType "3".
	sourceID, sourceType := videoID, "3"
	if dp.bangumiID != "" {
		sourceID, sourceType = dp.bangumiID, "2"
	}
	dp.comments.sourceID, dp.comments.sourceType = sourceID, sourceType
	go func() {
		ctx, cancel := d.sessionCtx(20 * time.Second)
		p, err := d.svc.CommentsWithSource(ctx, sourceID, sourceType, page)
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
		ctx, cancel := d.sessionCtx(20 * time.Second)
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
				if dp.live && dp.liveAuthorID == author.ID {
					dp.side.following = follow
				}
			}
			if u := d.user; u != nil && u.id == author.ID {
				u.following = follow
			}
			if ar := d.article; ar != nil && ar.authorID == author.ID {
				ar.authorFollow = follow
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
	a.acfunStopPlayer(d)
	d.article = nil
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

// acfunOpenArticle reads one 文章 from the UP's feed into the reader.
func (a *app) acfunOpenArticle(d *acfunApp, it acfun.UserDynamic) {
	if d == nil {
		return
	}
	// Save author info from the UP主主页 before clearing互斥字段.
	var authorName, authorID, authorAvatar, authorFans string
	if d.user != nil {
		authorName, authorID = d.user.name, d.user.id
		authorAvatar = d.user.avatar
		authorFans = d.user.fans
	}
	a.acfunStopPlayer(d)
	d.user, d.series = nil, nil
	d.searching, d.historyOpen, d.feedOpen = false, false, false
	ar := &acfunArticle{id: it.ID, title: it.Title, time: it.Time, channel: it.Channel}
	ar.author = authorName
	ar.authorID = authorID
	ar.authorAvatar = authorAvatar
	ar.authorFans = authorFans
	body := it.Body
	if strings.TrimSpace(body) == "" {
		body = it.Text
	}
	ar.blocks = acfunSplitArticle(body)
	for _, b := range ar.blocks {
		if b.Image != "" {
			ar.images = append(ar.images, b.Image)
		}
	}
	d.article = ar
	a.acfunLoadArticle(d, ar)
}

// acfunResetArticles drops the 文章 channel's feed, invalidating a load in
// flight so its reply cannot land on a new channel.
func (a *app) acfunResetArticles(d *acfunApp) {
	if d == nil {
		return
	}
	d.articles.gen++
	d.articles.items = nil
	d.articles.cursor = ""
	d.articles.loaded, d.articles.loading, d.articles.err = false, false, ""
}

// acfunLoadArticles pages the 文章 channel's feed; cursor is "" for the first.
func (a *app) acfunLoadArticles(d *acfunApp, cursor string, first bool) {
	if d == nil || d.articles.loading {
		return
	}
	d.articles.loading = true
	if first {
		d.articles.err = ""
	}
	gen := d.articles.gen
	go func() {
		ctx, cancel := d.sessionCtx(20 * time.Second)
		items, next, err := d.svc.ArticleFeed(ctx, cursor)
		cancel()
		a.post(func() {
			if a.ac != d || d.articles.gen != gen {
				return
			}
			d.articles.loading = false
			if err != nil {
				d.articles.err = acfunFail("acfunLoadArticles", err)
				return
			}
			d.articles.loaded, d.articles.err = true, ""
			if first {
				d.articles.items = items
			} else {
				d.articles.items = append(d.articles.items, items...)
			}
			if next == "no_more" {
				next = ""
			}
			d.articles.cursor = next
		})
	}()
}

// acfunOpenArticleItem reads one 文章 of the 文章 channel into the reader.
func (a *app) acfunOpenArticleItem(d *acfunApp, it acfun.Article) {
	if d == nil || it.ID == "" {
		return
	}
	a.acfunStopPlayer(d)
	d.user, d.series = nil, nil
	d.searching, d.historyOpen, d.feedOpen = false, false, false
	ar := &acfunArticle{
		id: it.ID, title: it.Title, author: it.Author, time: it.Time,
		channel: it.Channel, views: it.Views, commentCount: it.Comments,
		tags: it.Tags, loading: true,
	}
	d.article = ar
	a.acfunRememberWatch(acfun.HistoryItem{Kind: 3, ID: it.ID, Title: it.Title, Cover: it.Cover})
	a.acfunLoadArticle(d, ar)
}

// acfunLoadArticle fills the reader and its rail from the article's page.
func (a *app) acfunLoadArticle(d *acfunApp, ar *acfunArticle) {
	if d == nil || ar == nil || ar.id == "" {
		return
	}
	a.acfunEnsureEmotions(d)
	id := ar.id
	// remember whether we already had content (e.g. from a feed/rich-text jump)
	had := len(ar.blocks) > 0
	go func() {
		ctx, cancel := d.sessionCtx(20 * time.Second)
		full, err := d.svc.Article(ctx, id)
		cancel()
		a.post(func() {
			if d.article != ar {
				return
			}
			ar.loading = false
			if err != nil {
				// AcFun's article/info endpoint has been unreliable since the
				//快手 migration; if the caller already supplied article body
				// (from a feed jump) we keep what we have and stay silent so
				// the reader page doesn't show a scary red bubble.
				if had {
					// The body came from the feed; the rail still needs its
					// comments/posts or it stays on "载入评论中…" forever.
					a.acfunLoadArticleComments(d, ar, 1)
					a.acfunLoadArticlePosts(d, ar)
					return
				}
				ar.err = "加载失败：AcFun 文章接口暂时不可用"
				return
			}
			a.acfunApplyArticle(d, ar, full)
		})
	}()
}

// acfunApplyArticle copies a fetched article onto the reader and loads its rail.
func (a *app) acfunApplyArticle(d *acfunApp, ar *acfunArticle, full acfun.Article) {
	if full.Title != "" {
		ar.title = full.Title
	}
	if full.Author != "" {
		ar.author = full.Author
	}
	if full.Time != "" {
		ar.time = full.Time
	}
	if full.Channel != "" {
		ar.channel = full.Channel
	}
	if len(full.Tags) > 0 {
		ar.tags = full.Tags
	}
	ar.authorID, ar.authorAvatar = full.AuthorID, full.Avatar
	ar.authorFans, ar.authorFollows, ar.authorPosts = full.AuthorFans, full.AuthorFollowCount, full.AuthorPosts
	ar.authorFollow = full.AuthorFollowing
	ar.views, ar.commentCount = full.Views, full.Comments
	ar.likes, ar.stows, ar.bananas = full.LikeCount, full.StowCount, full.BananaCount
	ar.liked, ar.favorited, ar.bananaed = full.Liked, full.Favorited, full.Bananaed
	if strings.TrimSpace(full.Body) != "" {
		ar.blocks = acfunSplitArticle(full.Body)
		ar.images = ar.images[:0]
		for _, b := range ar.blocks {
			if b.Image != "" {
				ar.images = append(ar.images, b.Image)
			}
		}
	}
	a.acfunLoadArticleComments(d, ar, 1)
	a.acfunLoadArticlePosts(d, ar)
}

// acfunLoadArticleComments pages an article's comments into its rail.
func (a *app) acfunLoadArticleComments(d *acfunApp, ar *acfunArticle, page int) {
	if d == nil || ar == nil || ar.id == "" || ar.comments.loading {
		return
	}
	ar.comments.loading = true
	if page <= 1 {
		ar.comments.err = ""
	}
	ar.comments.gen++
	gen := ar.comments.gen
	ar.comments.sourceID, ar.comments.sourceType = ar.id, "3"
	go func() {
		ctx, cancel := d.sessionCtx(20 * time.Second)
		p, err := d.svc.CommentsWithSource(ctx, ar.id, "3", page)
		cancel()
		a.post(func() {
			if d.article != ar || ar.comments.gen != gen {
				return
			}
			ar.comments.loading = false
			if err != nil {
				ar.comments.err = acfunFail("acfunLoadArticleComments", err)
				return
			}
			ar.comments.loaded, ar.comments.err = true, ""
			if page <= 1 {
				ar.comments.items = p.Items
			} else {
				ar.comments.items = append(ar.comments.items, p.Items...)
			}
			ar.comments.page = page
			ar.comments.hasMore = p.HasMore
		})
	}()
}

// acfunLoadArticlePosts reads the author's 最新投稿 for the rail.
func (a *app) acfunLoadArticlePosts(d *acfunApp, ar *acfunArticle) {
	if d == nil || ar == nil || ar.authorID == "" || ar.posts.loading || ar.posts.loaded {
		return
	}
	ar.posts.loading = true
	ar.posts.gen++
	gen := ar.posts.gen
	go func() {
		ctx, cancel := d.sessionCtx(20 * time.Second)
		items, err := d.svc.UserArticles(ctx, ar.authorID)
		cancel()
		a.post(func() {
			if d.article != ar || ar.posts.gen != gen {
				return
			}
			ar.posts.loading = false
			if err != nil {
				ar.posts.err = "加载失败"
				return
			}
			ar.posts.loaded = true
			ar.posts.items = items
		})
	}()
}

// acfunEnsureEmotions loads the site's "acfun" emoticon table once, so
// [emot=acfun,<id>/] in comments and article text can be drawn.
func (a *app) acfunEnsureEmotions(d *acfunApp) {
	if d == nil || d.emo != nil || d.emoLoading {
		return
	}
	// The view calls this every frame: after a failure, wait before trying
	// again instead of re-requesting at frame rate.
	if !d.emoNext.IsZero() && time.Now().Before(d.emoNext) {
		return
	}
	d.emoLoading = true
	d.emoGen++
	gen := d.emoGen
	// The cancel func is stored from the main thread (this function runs in the
	// view), so acfunClose can always reach it; the goroutine only reads it.
	ctx, cancel := d.sessionCtx(acfunRequestTimeout)
	d.emoCancel = cancel
	go func() {
		m, err := d.svc.Emotions(ctx)
		cancel()
		a.post(func() {
			if a.ac != d || d.emoGen != gen {
				return
			}
			d.emoLoading = false
			if err != nil {
				// A suspend cancels the request; that is not a dead endpoint.
				if errors.Is(err, context.Canceled) {
					return
				}
				log.Printf("acfun: emoticon table: %v", err)
				d.emoNext = time.Now().Add(acfunEmoTryAgain)
				return
			}
			if m == nil {
				m = map[string]string{}
			}
			d.emo = m
		})
	}()
}

// acfunArticleToggleLike likes or unlikes the open article.
func (a *app) acfunArticleToggleLike(d *acfunApp) {
	ar := d.article
	if ar == nil || ar.id == "" || ar.likeBusy || a.acfunNeedLogin(d) {
		return
	}
	ar.likeBusy = true
	like := !ar.liked
	go func() {
		ctx, cancel := d.sessionCtx(20 * time.Second)
		err := d.svc.SetArticleLike(ctx, ar.id, like)
		cancel()
		a.post(func() {
			if a.ac != d || d.article != ar {
				return
			}
			ar.likeBusy = false
			if err != nil {
				a.toast = "点赞失败：" + err.Error()
				return
			}
			ar.liked = like
			if like {
				ar.likes++
				a.acfunRememberArticleLike(ar)
			} else {
				if ar.likes > 0 {
					ar.likes--
				}
				a.acfunForgetArticleLike(ar.id)
			}
		})
	}()
}

// acfunRememberArticleLike adds the open article to 我的点赞.
func (a *app) acfunRememberArticleLike(ar *acfunArticle) {
	if ar == nil {
		return
	}
	cover := ""
	if len(ar.images) > 0 {
		cover = ar.images[0]
	}
	a.acfunAddLikeArticle(acfun.Article{
		ID:       ar.id,
		Title:    ar.title,
		Cover:    cover,
		Author:   ar.author,
		AuthorID: ar.authorID,
		Channel:  ar.channel,
		Views:    ar.views,
	})
	a.saveSettings()
}

// acfunAddLikeArticle puts one article at the top of 我的点赞, once.
func (a *app) acfunAddLikeArticle(ar acfun.Article) {
	if ar.ID == "" {
		return
	}
	for i := range a.acfunLikeArticles {
		if a.acfunLikeArticles[i].ID == ar.ID {
			return
		}
	}
	a.acfunLikeArticles = append([]acfun.Article{ar}, a.acfunLikeArticles...)
}

// acfunForgetArticleLike drops an article from 我的点赞.
func (a *app) acfunForgetArticleLike(id string) {
	for i := range a.acfunLikeArticles {
		if a.acfunLikeArticles[i].ID != id {
			continue
		}
		a.acfunLikeArticles = append(a.acfunLikeArticles[:i], a.acfunLikeArticles[i+1:]...)
		a.saveSettings()
		return
	}
}

// acfunScanLikes finds likes made outside MyAcFun. AcFun has no liked list, so
// it checks what the account watched and collected instead: the first page of
// 观看历史 plus 收藏, asking each entry whether it is still liked.
// acfunScanLikes(d, force) rescans at most once per acfunLikeScanEvery unless
// force is set (the 我的点赞 button), so merely opening the tab no longer walks
// 观看历史 and 收藏 again.
func (a *app) acfunScanLikes(d *acfunApp, force bool) {
	if d == nil || d.likedSync.scanning || !d.signedIn {
		return
	}
	if !force && a.acfunLikeScanAt > 0 &&
		time.Since(time.UnixMilli(a.acfunLikeScanAt)) < acfunLikeScanEvery {
		return
	}
	st := &d.likedSync
	st.gen++
	gen := st.gen
	st.scanning, st.progress, st.total = true, 0, 0

	type candidate struct {
		kind   int // 1 剧场, 2 视频, 3 文章
		id     string
		video  string // 剧场 episode id
		title  string
		cover  string
		author string
	}
	type outcome struct {
		video   acfun.Video
		article acfun.Article
	}

	if d.scanCancel != nil {
		d.scanCancel()
	}
	// Not the mode's session context: a suspend would cancel a scan halfway
	// through and its partial result would then look complete. scanCancel is
	// what stops this one.
	ctx, cancel := context.WithTimeout(context.Background(), acfunLikeScanTimeout)
	d.scanCancel = cancel
	go func() {
		// A cancelled context's cancel func stays valid, so leaving it in the
		// field is safe: the next scan and acfunClose both call it again.
		defer cancel()

		var cands []candidate
		seen := map[string]bool{}
		add := func(c candidate) {
			if c.id == "" {
				return
			}
			key := fmt.Sprintf("%d|%s", c.kind, c.id)
			if c.kind == 1 {
				key += "|" + c.video
			}
			if seen[key] {
				return
			}
			seen[key] = true
			cands = append(cands, c)
		}
		if items, _, err := d.svc.History(ctx, 1); err == nil {
			for _, it := range items {
				add(candidate{kind: it.Kind, id: it.ID, video: it.VideoID, title: it.Title, cover: it.Cover})
			}
		}
		if vids, err := d.svc.Favorites(ctx); err == nil {
			for _, v := range vids {
				add(candidate{kind: 2, id: v.ID, title: v.Title, cover: v.Cover, author: v.Author})
			}
		}
		if arts, err := d.svc.FavoriteArticles(ctx); err == nil {
			for _, ar := range arts {
				add(candidate{kind: 3, id: ar.ID, title: ar.Title, cover: ar.Cover, author: ar.Author})
			}
		}
		a.post(func() {
			if a.ac == d && st.gen == gen {
				st.total = len(cands)
			}
		})

		outcomes := make([]outcome, len(cands))
		sem := make(chan struct{}, 4)
		var wg sync.WaitGroup
		for i := range cands {
			wg.Add(1)
			sem <- struct{}{}
			go func(i int, c candidate) {
				defer wg.Done()
				defer func() { <-sem }()
				switch c.kind {
				case 1:
					if c.video == "" {
						break
					}
					if p, err := d.svc.BangumiEpisodeInfo(ctx, c.id, c.video); err == nil && p.Liked {
						outcomes[i].video = acfun.Video{
							ID: c.video, Title: c.title, Cover: c.cover, BangumiID: c.id,
						}
					}
				case 3:
					if full, err := d.svc.Article(ctx, c.id); err == nil && full.Liked {
						if full.Title != "" {
							c.title = full.Title
						}
						if full.Cover != "" {
							c.cover = full.Cover
						}
						if full.Author != "" {
							c.author = full.Author
						}
						outcomes[i].article = acfun.Article{ID: c.id, Title: c.title, Cover: c.cover, Author: c.author}
					}
				default:
					if p, err := d.svc.Play(ctx, c.id); err == nil && p.Liked {
						if p.Title != "" {
							c.title = p.Title
						}
						if p.Author != "" {
							c.author = p.Author
						}
						outcomes[i].video = acfun.Video{ID: c.id, Title: c.title, Cover: c.cover, Author: c.author}
					}
				}
				a.post(func() {
					if a.ac != d || st.gen != gen {
						return
					}
					st.progress++
				})
			}(i, cands[i])
		}
		wg.Wait()

		a.post(func() {
			if a.ac != d || st.gen != gen {
				return
			}
			// Prepend in reverse so the first candidate ends on top.
			for i := len(outcomes) - 1; i >= 0; i-- {
				if outcomes[i].video.ID != "" {
					a.acfunAddLikeVideo(outcomes[i].video)
				}
				if outcomes[i].article.ID != "" {
					a.acfunAddLikeArticle(outcomes[i].article)
				}
			}
			st.scanning = false
			// Only a scan that ran to the end counts as "done"; a cancelled one
			// must not block the next visit for 12 hours.
			if ctx.Err() == nil {
				a.acfunLikeScanAt = time.Now().UnixMilli()
			}
			a.saveSettings()
		})
	}()
}

// acfunArticleToggleFavorite adds the article to or removes it from favorites.
func (a *app) acfunArticleToggleFavorite(d *acfunApp) {
	ar := d.article
	if ar == nil || ar.id == "" || ar.stowBusy || a.acfunNeedLogin(d) {
		return
	}
	ar.stowBusy = true
	favorite := !ar.favorited
	go func() {
		ctx, cancel := d.sessionCtx(20 * time.Second)
		err := d.svc.SetArticleFavorite(ctx, ar.id, favorite)
		cancel()
		a.post(func() {
			if a.ac != d || d.article != ar {
				return
			}
			ar.stowBusy = false
			if err != nil {
				a.toast = "收藏失败：" + err.Error()
				return
			}
			ar.favorited = favorite
			if favorite {
				ar.stows++
			} else if ar.stows > 0 {
				ar.stows--
			}
		})
	}()
}

// acfunArticleThrowBanana feeds one banana to the open article.
func (a *app) acfunArticleThrowBanana(d *acfunApp) {
	ar := d.article
	if ar == nil || ar.id == "" || ar.bananaBusy || a.acfunNeedLogin(d) {
		return
	}
	if ar.bananaSent >= acfunBananaLimit {
		a.toast = fmt.Sprintf("投蕉上限为 %d 根", acfunBananaLimit)
		return
	}
	ar.bananaBusy = true
	go func() {
		ctx, cancel := d.sessionCtx(20 * time.Second)
		n, err := d.svc.ThrowArticleBanana(ctx, ar.id, 1)
		cancel()
		a.post(func() {
			if a.ac != d || d.article != ar {
				return
			}
			ar.bananaBusy = false
			if err != nil {
				a.toast = "投蕉失败：" + err.Error()
				return
			}
			ar.bananaed = true
			ar.bananaSent += n
			ar.bananas += int64(n)
			a.toast = fmt.Sprintf("投蕉成功，喂了 %d 根香蕉", n)
		})
	}()
}

// acfunArticleSubmitComment posts the rail's draft under the article.
func (a *app) acfunArticleSubmitComment(d *acfunApp) {
	ar := d.article
	if ar == nil || ar.id == "" || ar.commentBusy {
		return
	}
	text := strings.TrimSpace(ar.draft)
	if text == "" {
		return
	}
	if a.acfunNeedLogin(d) {
		return
	}
	ar.commentBusy = true
	sourceType := ar.comments.sourceType
	if sourceType == "" {
		sourceType = "3"
	}
	replyTo := ar.comments.replyTo
	go func() {
		ctx, cancel := d.sessionCtx(20 * time.Second)
		err := d.svc.ReplyComment(ctx, ar.id, sourceType, text, replyTo)
		cancel()
		a.post(func() {
			if a.ac != d || d.article != ar {
				return
			}
			ar.commentBusy = false
			if err != nil {
				a.toast = "评论失败：" + err.Error()
				return
			}
			ar.draft = ""
			ar.comments.replyTo, ar.comments.replyToUser = 0, ""
			a.toast = onOff(replyTo > 0, "回复成功", "评论成功")
			a.acfunLoadArticleComments(d, ar, 1)
		})
	}()
}

var (
	acfunArticleTagRe   = regexp.MustCompile(`(?is)<img[^>]*?src=["']([^"']+)["'][^>]*>|</p\s*>|<br\s*/?>|</div\s*>|<p[^>]*>|</?h[1-6][^>]*>`)
	acfunArticleStripRe = regexp.MustCompile(`(?s)<[^>]*>`)
	acfunArticleLinkRe  = regexp.MustCompile(`(?is)<a[^>]*?href=["']([^"']+)["'][^>]*>(.*?)</a>`)
	acfunRichRe         = regexp.MustCompile(`(?s)\[emot=([A-Za-z0-9_-]+),([A-Za-z0-9]+)/\]|\[img(?:=[^\]]*)?\](https?://[^\[\s]+)\[/img\]|\[url=(https?://[^\]]+)\](.*?)\[/url\]|\[resource\s+([^\]]+)\](.*?)\[/resource\]|\[at\s+uid=([0-9]+)\](.*?)\[/at\]`)
	acfunResIDRe        = regexp.MustCompile(`\bid=([0-9]+)`)
	acfunResTypeRe      = regexp.MustCompile(`\btype=([0-9]+)`)
	acfunResIconRe      = regexp.MustCompile(`\bicon=(\S+)`)
	acfunStyleTagRe     = regexp.MustCompile(`(?i)\[/?(?:font|size|color|b|i|u|s)(?:=[^\]]*)?\]`)
	acfunBrTagRe        = regexp.MustCompile(`(?i)<br\s*/?>`)

	// URL interceptors: keep the order specific ("/v/ac" comes before "/u/").
	acfunVideoURLRe   = regexp.MustCompile(`(?i)(?:https?://(?:www\.)?acfun\.cn)?/(?:v|b)/ac(\d+)`)
	acfunArticleURLRe = regexp.MustCompile(`(?i)(?:https?://(?:www\.)?acfun\.cn)?/a/ac(\d+)`)
	acfunUserURLRe    = regexp.MustCompile(`(?i)(?:https?://(?:www\.)?acfun\.cn)?/u/(\d+)`)
	acfunTheaterURLRe = regexp.MustCompile(`(?i)(?:https?://(?:www\.)?acfun\.cn)?/bangumi/((?:season|theater)/\d+|play/[-\w]+)`)
)

// acfunHandleRichURL intercepts AcFun internal links from rich text comments/articles
// and routes them to their in-app equivalents; anything else falls back to openInBrowser.
func (a *app) acfunHandleRichURL(d *acfunApp, href string) {
	if href == "" {
		return
	}
	// Strip any query/fragment after the resource id.
	if m := acfunVideoURLRe.FindStringSubmatch(href); m != nil {
		a.acfunPlay(d, acfun.Video{ID: m[1]})
		return
	}
	if m := acfunArticleURLRe.FindStringSubmatch(href); m != nil {
		a.acfunOpenArticle(d, acfun.UserDynamic{ID: m[1], Kind: 3})
		return
	}
	if m := acfunUserURLRe.FindStringSubmatch(href); m != nil {
		a.acfunOpenUser(d, acfunAuthor{ID: m[1]})
		return
	}
	if m := acfunTheaterURLRe.FindStringSubmatch(href); m != nil {
		// No direct 剧场 jump URL — leave to the browser.
		a.openInBrowser(href)
		return
	}
	a.openInBrowser(href)
}

// acfunSplitArticle turns an article's HTML body into paragraphs and images.
func acfunSplitArticle(body string) []acfunArticleBlock {
	// Keep links as [url=...]...[/url] so the renderer can make them clickable.
	body = acfunArticleLinkRe.ReplaceAllStringFunc(body, func(tag string) string {
		sub := acfunArticleLinkRe.FindStringSubmatch(tag)
		if len(sub) < 3 {
			return ""
		}
		href := strings.TrimSpace(sub[1])
		if strings.HasPrefix(href, "//") {
			href = "https:" + href
		}
		label := html.UnescapeString(strings.TrimSpace(acfunArticleStripRe.ReplaceAllString(sub[2], "")))
		if !strings.HasPrefix(href, "http") {
			return label
		}
		if label == "" {
			label = href
		}
		label = strings.ReplaceAll(label, "]", "）")
		return "[url=" + href + "]" + label + "[/url]"
	})
	var out []acfunArticleBlock
	var buf strings.Builder
	flush := func() {
		s := acfunArticleStripRe.ReplaceAllString(buf.String(), "")
		buf.Reset()
		s = html.UnescapeString(s)
		s = strings.ReplaceAll(s, "\u00a0", " ")
		s = strings.Join(strings.Fields(s), " ")
		if s != "" {
			out = append(out, acfunArticleBlock{Text: s})
		}
	}
	last := 0
	for _, m := range acfunArticleTagRe.FindAllStringSubmatchIndex(body, -1) {
		buf.WriteString(body[last:m[0]])
		if m[2] >= 0 {
			src := strings.TrimSpace(html.UnescapeString(body[m[2]:m[3]]))
			if strings.HasPrefix(src, "//") {
				src = "https:" + src
			} else if strings.HasPrefix(src, "/") {
				src = "https://www.acfun.cn" + src
			}
			// A ?query only sizes AcFun's own CDN pictures; an imageProxy URL
			// carries the real picture in it, so its query must stay.
			if i := strings.IndexByte(src, '?'); i > 0 && !strings.Contains(src, "/imageProxy?") {
				src = src[:i]
			}
			if pack, id := acfunEmotSrc(src); pack != "" {
				// An inline emoticon keeps its place in the sentence.
				buf.WriteString("[emot=" + pack + "," + id + "/]")
			} else if strings.HasPrefix(src, "http") {
				flush()
				out = append(out, acfunArticleBlock{Image: src})
			}
		} else {
			// A paragraph, line break or heading boundary ends the block, so
			// the page keeps its paragraphs instead of one dense run.
			flush()
		}
		last = m[1]
	}
	buf.WriteString(body[last:])
	flush()
	return out
}

// acfunEmotSrc reads the pack and id of a legacy emoticon image address.
func acfunEmotSrc(src string) (pack, id string) {
	const marker = "/emotion/images/"
	i := strings.Index(src, marker)
	if i < 0 {
		return "", ""
	}
	parts := strings.Split(strings.Trim(src[i+len(marker):], "/"), "/")
	if len(parts) < 2 {
		return "", ""
	}
	pack = parts[len(parts)-2]
	id = strings.TrimSuffix(parts[len(parts)-1], ".gif")
	for _, s := range []string{pack, id} {
		if s == "" {
			return "", ""
		}
		for _, r := range s {
			if !(r == '_' || r == '-' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z') {
				return "", ""
			}
		}
	}
	return pack, id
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
		ctx, cancel := d.sessionCtx(20 * time.Second)
		p, err := d.svc.UserInfo(ctx, userID)
		cancel()
		if err != nil {
			log.Printf("acfun: user info %s: %v", userID, err)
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
			u.ipLocation = strings.TrimSpace(p.IPLocation)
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
		ctx, cancel := d.sessionCtx(20 * time.Second)
		p, err := d.svc.UserVideos(ctx, userID, page)
		cancel()
		a.post(func() {
			if d.user != u || u.list.gen != gen {
				return
			}
			u.list.loading = false
			if err != nil {
				u.list.err = acfunFail("acfunLoadUserVideos", err)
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
			a.acfunFillDurations(d, u)
		})
	}()
}

// acfunFillDurations reads the running time of the UP's videos whose space
// cards omit it, a few pages at a time, and keeps those it has seen.
func (a *app) acfunFillDurations(d *acfunApp, u *acfunUserPage) {
	if d == nil || u == nil {
		return
	}
	if d.durCache == nil {
		d.durCache = map[string]time.Duration{}
	}
	var missing []string
	seen := map[string]bool{}
	for i, it := range u.list.items {
		if it.Duration > 0 {
			continue
		}
		if dur, ok := d.durCache[it.ID]; ok {
			if dur > 0 {
				u.list.items[i].Duration = dur
			}
			continue
		}
		if !seen[it.ID] {
			seen[it.ID] = true
			missing = append(missing, it.ID)
		}
	}
	if len(missing) == 0 {
		return
	}
	go func() {
		sem := make(chan struct{}, 4)
		for _, id := range missing {
			sem <- struct{}{}
			go func(id string) {
				defer func() { <-sem }()
				ctx, cancel := d.sessionCtx(15 * time.Second)
				dur, err := d.svc.VideoDuration(ctx, id)
				cancel()
				if err != nil || dur <= 0 {
					return
				}
				a.post(func() {
					if a.ac != d {
						return
					}
					if d.durCache == nil {
						d.durCache = map[string]time.Duration{}
					}
					if len(d.durCache) >= acfunDurCacheMax {
						clear(d.durCache)
					}
					d.durCache[id] = dur
					cur := d.user
					if cur == nil {
						return
					}
					for i := range cur.list.items {
						if cur.list.items[i].ID == id && cur.list.items[i].Duration == 0 {
							cur.list.items[i].Duration = dur
						}
					}
				})
			}(id)
		}
	}()
}

// acfunLoadUserDynamics appends the next page of the UP's 动态.
func (a *app) acfunLoadUserDynamics(d *acfunApp) {
	if d == nil {
		return
	}
	u := d.user
	if u == nil || u.dyn.loading {
		return
	}
	u.dyn.loading = true
	if u.dyn.cursor == "" {
		u.dyn.err = ""
	}
	u.dyn.gen++
	gen := u.dyn.gen
	userID, cursor := u.id, u.dyn.cursor
	go func() {
		ctx, cancel := d.sessionCtx(20 * time.Second)
		items, next, err := d.svc.UserDynamics(ctx, userID, cursor)
		cancel()
		a.post(func() {
			if d.user != u || u.dyn.gen != gen {
				return
			}
			u.dyn.loading = false
			if err != nil {
				u.dyn.err = acfunFail("acfunLoadUserDynamics", err)
				return
			}
			u.dyn.loaded, u.dyn.err = true, ""
			u.dyn.items = append(u.dyn.items, items...)
			u.dyn.cursor = next
		})
	}()
}

// acfunLoadUserFollows appends one page of the UP's 关注 or 粉丝 list.
func (a *app) acfunLoadUserFollows(d *acfunApp, fans bool, page int) {
	if d == nil {
		return
	}
	u := d.user
	if u == nil {
		return
	}
	l, kind := &u.followingList, "following"
	if fans {
		l, kind = &u.fansList, "followed"
	}
	if l.loading {
		return
	}
	l.loading = true
	if page <= 1 {
		l.err = ""
	}
	l.gen++
	gen := l.gen
	userID := u.id
	go func() {
		ctx, cancel := d.sessionCtx(20 * time.Second)
		items, err := d.svc.UserFollows(ctx, userID, kind, page)
		cancel()
		a.post(func() {
			if d.user != u || l.gen != gen {
				return
			}
			l.loading = false
			if err != nil {
				l.err = acfunFail("acfunLoadUserFollows", err)
				return
			}
			l.loaded, l.err = true, ""
			if page <= 1 {
				l.items = items
			} else {
				l.items = append(l.items, items...)
			}
			l.page = page
			l.hasMore = len(items) >= 10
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
	dp.stepped = false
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
	wantQuality := dp.quality
	go func() {
		pctx, pcancel := context.WithTimeout(ctx, 25*time.Second)
		defer pcancel()
		var play acfun.Play
		var err error
		if bangumiID != "" {
			play, err = d.svc.TheaterPlay(pctx, itemVideoID, bangumiID, mkey)
			if err == nil {
				// Bangumi episodes have no standalone /v/ac page, so plain
				// Play() 404s.  Grab metadata directly from the bangumi
				// series page (which requires full browser headers — see
				// BangumiEpisodeInfo in client.go).
				mctx, mcancel := context.WithTimeout(ctx, 10*time.Second)
				defer mcancel()
				meta, merr := d.svc.BangumiEpisodeInfo(mctx, bangumiID, itemVideoID)
				if merr == nil {
					if play.Title == "" {
						play.Title = meta.Title
					}
					if meta.Description != "" {
						play.Description = meta.Description
					}
					if len(meta.Tags) > 0 {
						play.Tags = meta.Tags
					}
					play.UploadTime = meta.UploadTime
					play.Views = meta.Views
					play.Danmakus = meta.Danmakus
					play.CommentCount = meta.CommentCount
					play.Favorites = meta.Favorites
					play.Likes = meta.Likes
					play.Bananas = meta.Bananas
					play.Liked = meta.Liked
					play.Collected = meta.Collected
					play.Bananaed = meta.Bananaed
				}
			}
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
		link := acfunPickSource(play, wantQuality)
		a.post(func() {
			if d.player != dp || dp.gen != gen {
				return
			}
			dp.sources = play.Sources
			if dp.quality == "" {
				dp.quality = play.Quality
				for _, s := range play.Sources {
					if dp.quality == "" && s.URL == link {
						dp.quality = s.Label
					}
				}
			}
			if t := strings.TrimSpace(play.Title); t != "" {
				dp.video.Title = t
			}
			dp.desc, dp.tags = strings.TrimSpace(play.Description), play.Tags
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
			dp.innerVideoID, dp.channelID, dp.channelName = play.VideoID, play.ChannelID, play.ChannelName
			dp.liked, dp.collected, dp.bananaed = play.Liked, play.Collected, play.Bananaed
			dp.stats = acfunStats{
				upload:    play.UploadTime,
				views:     play.Views,
				danmakus:  play.Danmakus,
				likes:     play.Likes,
				favorites: play.Favorites,
				bananas:   play.Bananas,
			}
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
		pl, err := openFn(ctx, link, opts, native, !dp.live)
		a.post(func() { a.acfunFinishStream(d, dp, gen, cancel, pl, err) })
	}()
}

// acfunPickSource is the address for label, or the page's default pick.
func acfunPickSource(play acfun.Play, label string) string {
	if label == "" {
		return play.URL
	}
	for _, s := range play.Sources {
		if s.Label == label && s.URL != "" {
			return s.URL
		}
	}
	return play.URL
}

// acfunSetQuality reopens the stream at label, staying where it played.
func (a *app) acfunSetQuality(d *acfunApp, label string) {
	dp := d.player
	if dp == nil {
		return
	}
	dp.qualityOpen = false
	if label == "" || label == dp.quality {
		return
	}
	dp.resume = dp.position()
	dp.quality = label
	a.acfunOpenStream(d)
}

// acfunApplySpeed keeps the video at the speed chosen for it, not live rooms.
func (a *app) acfunApplySpeed(r float64) {
	if a.ac == nil || a.ac.player == nil || a.ac.player.live || r <= 0 {
		return
	}
	if cp, ok := a.ac.player.pl.vp.(hgClockPlayer); ok {
		cp.SetSpeed(r)
	}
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
		defer cancel()
		defer func() {
			// Clearing this on the way out is what lets the same player start a
			// new chat: the guard above refuses while it is set, and a room that
			// simply ended used to leave it set forever.
			a.post(func() {
				if d.player == dp && dp.liveDmCancel != nil {
					dp.liveDmCancel = nil
				}
			})
		}()
		// retry doubles up to a minute: a chat socket that keeps dropping is
		// usually being rate limited, and a fixed 3s/5s beat makes it worse.
		retry := acfunLiveDmRetryMin
		for ctx.Err() == nil {
			ended := make(chan struct{}, 1)
			ac, err := acfundanmu.NewAcFunLive(acfundanmu.SetLiverUID(uid))
			if err != nil {
				a.post(func() {
					if d.player == dp {
						dp.liveDmErr = "弹幕连接失败，将自动重试"
					}
				})
				select {
				case <-ctx.Done():
					return
				case <-time.After(retry):
				}
				retry = min(retry*2, acfunLiveDmRetryMax)
				continue
			}
			a.post(func() {
				if d.player == dp {
					dp.liveDmErr = ""
				}
			})
			a.acfunLoadLiveSide(d, dp, ac, uid)
			ac.OnDisplayInfo(func(_ *acfundanmu.AcFunLive, di *acfundanmu.DisplayInfo) {
				if di == nil {
					return
				}
				watching, likes := di.WatchingCount, di.LikeCount
				a.post(func() {
					if d.player != dp {
						return
					}
					if watching != "" {
						dp.side.watching = watching
						dp.online = watching
					}
					if likes != "" {
						dp.side.likes = likes
					}
				})
			})
			ac.OnRecentComment(func(_ *acfundanmu.AcFunLive, cm []acfundanmu.Comment) {
				if len(cm) == 0 {
					return
				}
				a.post(func() {
					if d.player != dp || ctx.Err() != nil {
						return
					}
					for _, c := range cm {
						nick := strings.TrimSpace(c.Nickname)
						text := strings.TrimSpace(c.Content)
						if nick == "" || text == "" {
							continue
						}
						dp.liveChat = append(dp.liveChat, buildLiveChatDanmaku(nick, text, &c.UserInfo))
					}
					if len(dp.liveChat) > 300 {
						dp.liveChat = dp.liveChat[len(dp.liveChat)-300:]
					}
				})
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
					chat := buildLiveChatDanmaku(user, text, &cm.UserInfo)
					dp.liveChat = append(dp.liveChat, chat)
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
						dp.danmaku.order = nil
					}
				})
			})
			ac.OnLike(func(_ *acfundanmu.AcFunLive, lk *acfundanmu.Like) {
				if lk == nil {
					return
				}
				user := strings.TrimSpace(lk.Nickname)
				if user == "" {
					return
				}
				a.post(func() {
					if d.player != dp || ctx.Err() != nil {
						return
					}
					dp.liveChat = append(dp.liveChat, acfunLiveChat{
						Kind:       acfunLiveChatLike,
						User:       user,
						Text:       "点赞了 ❤️",
						MedalClub:  lk.Medal.ClubName,
						MedalLevel: lk.Medal.Level,
						Manager:    lk.ManagerType == acfundanmu.NormalManager,
					})
					if len(dp.liveChat) > 300 {
						dp.liveChat = dp.liveChat[len(dp.liveChat)-300:]
					}
				})
			})
			ac.OnEnterRoom(func(_ *acfundanmu.AcFunLive, en *acfundanmu.EnterRoom) {
				if en == nil {
					return
				}
				user := strings.TrimSpace(en.Nickname)
				if user == "" {
					return
				}
				a.post(func() {
					if d.player != dp || ctx.Err() != nil {
						return
					}
					dp.liveChat = append(dp.liveChat, acfunLiveChat{
						Kind:       acfunLiveChatEnter,
						User:       user,
						Text:       "进入直播间",
						MedalClub:  en.Medal.ClubName,
						MedalLevel: en.Medal.Level,
						Manager:    en.ManagerType == acfundanmu.NormalManager,
					})
					if len(dp.liveChat) > 300 {
						dp.liveChat = dp.liveChat[len(dp.liveChat)-300:]
					}
				})
			})
			ac.OnFollowAuthor(func(_ *acfundanmu.AcFunLive, fo *acfundanmu.FollowAuthor) {
				if fo == nil {
					return
				}
				user := strings.TrimSpace(fo.Nickname)
				if user == "" {
					return
				}
				a.post(func() {
					if d.player != dp || ctx.Err() != nil {
						return
					}
					dp.liveChat = append(dp.liveChat, acfunLiveChat{
						Kind:       acfunLiveChatFollow,
						User:       user,
						Text:       "关注了主播",
						MedalClub:  fo.Medal.ClubName,
						MedalLevel: fo.Medal.Level,
						Manager:    fo.ManagerType == acfundanmu.NormalManager,
					})
					if len(dp.liveChat) > 300 {
						dp.liveChat = dp.liveChat[len(dp.liveChat)-300:]
					}
				})
			})
			ac.OnGift(func(_ *acfundanmu.AcFunLive, gt *acfundanmu.Gift) {
				if gt == nil {
					return
				}
				user := strings.TrimSpace(gt.Nickname)
				name := strings.TrimSpace(gt.GiftName)
				if user == "" || name == "" {
					return
				}
				a.post(func() {
					if d.player != dp || ctx.Err() != nil {
						return
					}
					count := int(gt.Count)
					if count == 0 {
						count = 1
					}
					dp.liveChat = append(dp.liveChat, acfunLiveChat{
						Kind:       acfunLiveChatGift,
						User:       user,
						Text:       fmt.Sprintf("送出 %s ×%d", name, count),
						MedalClub:  gt.Medal.ClubName,
						MedalLevel: gt.Medal.Level,
						Manager:    gt.ManagerType == acfundanmu.NormalManager,
						GiftName:   name,
						GiftCount:  count,
					})
					if len(dp.liveChat) > 300 {
						dp.liveChat = dp.liveChat[len(dp.liveChat)-300:]
					}
				})
			})
			ac.OnJoinClub(func(_ *acfundanmu.AcFunLive, jc *acfundanmu.JoinClub) {
				if jc == nil {
					return
				}
				user := strings.TrimSpace(jc.FansInfo.Nickname)
				if user == "" {
					return
				}
				a.post(func() {
					if d.player != dp || ctx.Err() != nil {
						return
					}
					dp.liveChat = append(dp.liveChat, acfunLiveChat{
						Kind: acfunLiveChatJoinClub,
						User: user,
						Text: "加入了主播的守护团",
					})
					if len(dp.liveChat) > 300 {
						dp.liveChat = dp.liveChat[len(dp.liveChat)-300:]
					}
				})
			})
			ac.OnShareLive(func(_ *acfundanmu.AcFunLive, sh *acfundanmu.ShareLive) {
				if sh == nil {
					return
				}
				user := strings.TrimSpace(sh.Nickname)
				if user == "" {
					return
				}
				a.post(func() {
					if d.player != dp || ctx.Err() != nil {
						return
					}
					dp.liveChat = append(dp.liveChat, acfunLiveChat{
						Kind: acfunLiveChatShare,
						User: user,
						Text: "分享了直播间",
					})
					if len(dp.liveChat) > 300 {
						dp.liveChat = dp.liveChat[len(dp.liveChat)-300:]
					}
				})
			})
			// OnTopUsers pushes the donation leaderboard (usually top 3),
			// but we already loaded the full top-50 list once via
			// GetWatchingList. Instead of clobbering it down to 3 entries,
			// we only refresh each matching viewer's Note (AC-coin count).
			// Users that appear in the stream but aren't in our list yet
			// get appended up to a cap of 50.
			ac.OnTopUsers(func(_ *acfundanmu.AcFunLive, top []acfundanmu.TopUser) {
				a.post(func() {
					if d.player != dp || ctx.Err() != nil {
						return
					}
					for _, t := range top {
						uid := strconv.FormatInt(t.UserID, 10)
						name := strings.TrimSpace(t.Nickname)
						if uid == "" {
							continue
						}
						found := false
						for i, v := range dp.side.viewers {
							if v.ID == uid {
								if t.DisplaySendAmount != "" {
									dp.side.viewers[i].Note = t.DisplaySendAmount
								}
								found = true
								break
							}
						}
						if !found && name != "" && len(dp.side.viewers) < 50 {
							dp.side.viewers = append(dp.side.viewers, acfunLiveUser{
								ID: uid, Name: name, Avatar: t.Avatar, Note: t.DisplaySendAmount,
							})
						}
					}
				})
			})
			// OnGift also drives the "贡献" tab. We accumulate AC-coin
			// values into a per-user map and re-sort the list each time a
			// gift happens, so the contributor ranking reflects the current
			// session, not a stale once-at-join snapshot.
			ac.OnGift(func(_ *acfundanmu.AcFunLive, gt *acfundanmu.Gift) {
				if gt == nil {
					return
				}
				uid := strconv.FormatInt(gt.UserID, 10)
				name := strings.TrimSpace(gt.Nickname)
				if uid == "" || name == "" {
					return
				}
				// AcFun bills gifts at Value * Count * Combo AC coins,
				// with Value given in AC币×1000 for paid gifts.
				coins := gt.Value * int64(gt.Count) * int64(gt.Combo) / 1000
				if coins < 1 {
					coins = 1
				}
				a.post(func() {
					if d.player != dp || ctx.Err() != nil {
						return
					}
					// Merge or append.
					found := false
					for i, u := range dp.side.contributors {
						if u.ID == uid {
							if coins > 0 {
								dp.side.contributors[i].Note = formatAcCoins(acfunCoinValue(u.Note) + coins)
							}
							found = true
							break
						}
					}
					if !found {
						dp.side.contributors = append(dp.side.contributors, acfunLiveUser{
							ID: uid, Name: name, Avatar: gt.Avatar,
							Note: formatAcCoins(coins),
						})
					}
					// Re-sort descending by coin count.
					sort.SliceStable(dp.side.contributors, func(i, j int) bool {
						return acfunCoinValue(dp.side.contributors[i].Note) >
							acfunCoinValue(dp.side.contributors[j].Note)
					})
					// Trim to the top 50 so the list never grows unbounded.
					if len(dp.side.contributors) > 50 {
						dp.side.contributors = dp.side.contributors[:50]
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
			// The chat socket dropped (EOF and the like): reconnect, backing off
			// if it keeps happening.
			select {
			case <-ctx.Done():
				return
			case <-time.After(retry):
			}
			retry = min(retry*2, acfunLiveDmRetryMax)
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
		if !dp.live {
			cp.SetSpeed(a.rate())
		}
	}
	if dp.resume > 0 && !dp.live {
		a.acfunSeekPlayer(dp, dp.resume)
		dp.resume = 0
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

// acfunStopPlayer drops the running stream but keeps the window as it is, so
// switching to another video or episode inside 全屏 stays in 全屏.
func (a *app) acfunStopPlayer(d *acfunApp) {
	if d != nil && d.player != nil {
		a.acfunRecordWatch(d.player, d.player.position())
		d.player.release()
		d.player = nil
		// These are keyed by the video/episode that was open: keeping them for
		// the life of the session only grows (each reply holds whole comments).
		d.commentReplies = nil
	}
	a.mainVideo.hide()
	a.mainVideo.player = nil
}

// acfunClosePlayer stops playback and leaves 全屏 for the browse UI.
func (a *app) acfunClosePlayer(d *acfunApp) {
	a.acfunStopPlayer(d)
	if a.theater || a.fullScreen() {
		a.setFullScreen(false)
	}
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
	dp.stepped = false
	a.acfunRecordWatch(dp, t)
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
	a.acfunRecordWatch(dp, dp.position())
}

// acfunSeekButton makes a rewind/forward button click-to-jump and
// hold-to-scrub: after a short delay it keeps stepping while pressed.
func (a *app) acfunSeekButton(d *acfunApp, dp *acfunPlayer, b ui.Element, dir int) {
	clicked := b.Clicked()
	at, held := &dp.seekFwdAt, &dp.seekFwdHeld
	if dir < 0 {
		at, held = &dp.seekBackAt, &dp.seekBackHeld
	}
	if b.Pressed() {
		if at.IsZero() {
			*at, *held = time.Now(), false
		}
		if time.Since(*at) > 350*time.Millisecond {
			*held = true
			a.acfunSkip(d, time.Duration(dir)*120*time.Millisecond)
		}
		return
	}
	wasHeld := *held
	*at, *held = time.Time{}, false
	if clicked && !wasHeld {
		a.acfunSkip(d, time.Duration(dir)*5*time.Second)
	}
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

// acfunEscape is the Esc key: it leaves 全屏 first, then unwinds the mode.
func (a *app) acfunEscape(d *acfunApp) {
	if d == nil {
		return
	}
	if a.theater || a.fullScreen() {
		switch {
		case d.loginOpen:
			a.acfunCloseLogin(d)
		case d.accountOpen:
			d.accountOpen = false
		default:
			a.setFullScreen(false)
		}
		return
	}
	a.acfunBack(d)
}

// acfunBack is the top bar's arrow: it unwinds the mode but keeps 全屏, so
// browsing the list, a series or an author inside 全屏 stays 全屏.
func (a *app) acfunBack(d *acfunApp) {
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
	if dp := d.player; dp != nil && (dp.qualityOpen || dp.speedOpen) {
		dp.qualityOpen, dp.speedOpen = false, false
		return
	}
	switch {
	case d.player != nil:
		a.acfunStopPlayer(d)
	case d.article != nil:
		d.article = nil
	case d.user != nil:
		d.user = nil
	case d.historyOpen:
		d.historyOpen = false
	case d.feedOpen:
		d.feedOpen = false
	case d.searching:
		d.searching = false
	case d.series != nil:
		d.series = nil
	}
}

func (a *app) acfunCanBack(d *acfunApp) bool {
	return d != nil && (d.player != nil || d.article != nil || d.user != nil || d.series != nil || d.searching || d.historyOpen || d.feedOpen)
}

func (a *app) acfunTitle(d *acfunApp) string {
	switch {
	case d == nil:
		return ""
	case d.player != nil:
		return d.player.video.Title
	case d.article != nil:
		return d.article.title
	case d.user != nil:
		return d.user.name
	case d.historyOpen:
		return "观看历史"
	case d.feedOpen:
		return "动态"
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

// buildLiveChatDanmaku constructs a regular chat-line from a plain
// nickname/content pair and an optional UserInfo that supplies medal and
// manager decoration. Passing nil for info is valid — decoration fields are
// then left zero-valued.
func buildLiveChatDanmaku(user, text string, info *acfundanmu.UserInfo) acfunLiveChat {
	chat := acfunLiveChat{
		Kind: acfunLiveChatDanmaku,
		User: user,
		Text: text,
	}
	if info != nil {
		chat.MedalClub = info.Medal.ClubName
		chat.MedalLevel = info.Medal.Level
		chat.Manager = info.ManagerType == acfundanmu.NormalManager
	}
	return chat
}

// circledNumber returns the level as a plain Arabic numeral string.
// Historically we used Unicode circled digits (⑰) but the user prefers
// plain numbers — which is also easier to read at small font sizes in UI
// lists, and avoids any font/ICU rendering surprises on older systems.
func circledNumber(n int) string {
	if n <= 0 {
		return ""
	}
	return strconv.Itoa(n)
}

// acfunCoinValue parses an AcFun "DisplaySendAmount" string (e.g. "128AC币",
// "2.5万AC币", "66") into an integer coin count. Returns 0 on any failure —
// that lets callers safely fall back without branching on errors.
func acfunCoinValue(s string) int64 {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0
	}
	// Strip non-digit trailing/leading noise except the decimal dot and 万.
	s = strings.ReplaceAll(s, ",", "")
	var hasWan bool
	if strings.Contains(s, "万") {
		hasWan = true
		s = strings.ReplaceAll(s, "万", "")
	}
	s = strings.TrimFunc(s, func(r rune) bool { return !((r >= '0' && r <= '9') || r == '.') })
	if s == "" || s == "." {
		return 0
	}
	var v float64
	if _, err := fmt.Sscanf(s, "%f", &v); err != nil {
		return 0
	}
	if hasWan {
		v *= 10000
	}
	return int64(v)
}

// acfunCountText renders a counter the way AcFun does: raw digits under a
// myriad, "X.X万" above.
func acfunCountText(n int64) string {
	if n < 10000 {
		return strconv.FormatInt(n, 10)
	}
	return fmt.Sprintf("%.1f万", float64(n)/10000)
}

// acfunCountLabel is a counter as the window shows it: 12.3K in the English
// UI, AcFun's 万 in Chinese. A plain number is not a sentence, so callers
// still wrap it in rawStr for the i18n audit.
func acfunCountLabel(n int64) string {
	if uiEnglish.Load() {
		return countEnglish(n)
	}
	return acfunCountText(n)
}

// formatAcCoins produces the same shape as AcFun's "DisplaySendAmount":
// raw integers under 10000, "X.X万" above, with "AC币" suffix.
func formatAcCoins(c int64) string {
	if c < 10000 {
		return strconv.FormatInt(c, 10) + "AC币"
	}
	return fmt.Sprintf("%.1f万AC币", float64(c)/10000)
}
