// Package acfun reads AcFun's public video catalog and play pages.
package acfun

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	stdhtml "html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// BaseURL is the site every request goes to.
const BaseURL = "https://www.acfun.cn"

// LiveURL is where AcFun's live rooms are listed.
const LiveURL = "https://live.acfun.cn"

// Client is an AcFun catalog client; call New.
type Client struct {
	HTTP *http.Client

	mu      sync.RWMutex
	cookies map[string]string
}

// Service is the catalog surface the app uses, so tests can stand in for it.
type Service interface {
	Rank(ctx context.Context, channelID, subChannelID string, period RankPeriod) (Page, error)
	ChannelVideos(ctx context.Context, channelID, subChannelID string, page int, sort VideoSort) (Page, error)
	Channels(ctx context.Context) ([]Channel, error)
	Search(ctx context.Context, keyword string, page int) (Page, error)
	SearchArticles(ctx context.Context, keyword string, page int) ([]Article, bool, error)
	SearchUsers(ctx context.Context, keyword string, page int) ([]UserBrief, bool, error)
	SearchTheaters(ctx context.Context, keyword string) ([]Theater, error)
	Play(ctx context.Context, videoID string) (Play, error)
	Related(ctx context.Context, videoID string) ([]Video, error)
	Danmakus(ctx context.Context, videoID string) ([]Danmaku, error)
	Comments(ctx context.Context, videoID string, page int) (CommentPage, error)
	CommentsWithSource(ctx context.Context, sourceID, sourceType string, page int) (CommentPage, error)
	CommentReplies(ctx context.Context, sourceID, sourceType string, commentID int64, page int) (CommentPage, error)
	UserVideos(ctx context.Context, userID string, page int) (Page, error)
	VideoDuration(ctx context.Context, videoID string) (time.Duration, error)
	UserInfo(ctx context.Context, userID string) (Profile, error)
	UserDynamics(ctx context.Context, userID, cursor string) ([]UserDynamic, string, error)
	UserFollows(ctx context.Context, userID, kind string, page int) ([]UserBrief, error)
	ArticleFeed(ctx context.Context, cursor string) ([]Article, string, error)
	Article(ctx context.Context, articleID string) (Article, error)
	UserArticles(ctx context.Context, userID string) ([]Article, error)
	SetArticleLike(ctx context.Context, articleID string, like bool) error
	SetArticleFavorite(ctx context.Context, articleID string, favorite bool) error
	ThrowArticleBanana(ctx context.Context, articleID string, count int) (int, error)
	Emotions(ctx context.Context) (map[string]string, error)
	SignIn(ctx context.Context) error
	History(ctx context.Context, page int) ([]HistoryItem, bool, error)
	FollowFeed(ctx context.Context, cursor string) ([]UserDynamic, string, error)
	Favorites(ctx context.Context) ([]Video, error)
	FavoriteArticles(ctx context.Context) ([]Article, error)
	FollowedShows(ctx context.Context) ([]Theater, error)
	SetTheaterShow(ctx context.Context, bangumiID string, on bool) error
	Unread(ctx context.Context) (Notices, error)
	Messages(ctx context.Context, kind int) ([]Message, error)
	ReplyComment(ctx context.Context, sourceID, sourceType, content string, replyTo int64) error
	SetCommentLike(ctx context.Context, sourceID, sourceType string, commentID int64, like bool) error
	Follow(ctx context.Context, userID string, follow bool) error
	SetLike(ctx context.Context, videoID string, like bool) error
	SetFavorite(ctx context.Context, videoID string, favorite bool) error
	ThrowBanana(ctx context.Context, videoID string, count int) (int, error)
	SendComment(ctx context.Context, videoID, content string) error
	SendLiveComment(ctx context.Context, authorID, content string) error
	SendDanmaku(ctx context.Context, dm DanmakuPost) error
	LikeLive(ctx context.Context, authorID string, count int) error
	LiveGifts(ctx context.Context, authorID string) ([]LiveGift, error)
	SendGift(ctx context.Context, authorID string, giftID int64, batch int) error
	LiveProfile(ctx context.Context, userID string) (LiveProfile, error)
	LiveCategory(ctx context.Context, authorID string) (string, error)
	MonkeyVideos(ctx context.Context) ([]Video, error)
	BananaRank(ctx context.Context, kind int, period RankPeriod) ([]BananaItem, error)
	LiveRooms(ctx context.Context) ([]LiveRoom, error)
	FollowedLiveRooms(ctx context.Context) ([]LiveRoom, error)
	LivePlay(ctx context.Context, authorID string) (Play, error)
	Theaters(ctx context.Context, kind string, page int) ([]Theater, error)
	TheaterSeries(ctx context.Context, bangumiID string) (TheaterSeries, error)
	TheaterPlay(ctx context.Context, videoID, bangumiID, mkey string) (Play, error)
	BangumiEpisodeInfo(ctx context.Context, bangumiID, videoID string) (Play, error)
}

// AuthService is the signed-in surface: what the app saves after the login
// window collects AcFun's cookies.
type AuthService interface {
	SetCookies(cookies map[string]string)
	LoggedIn() bool
	Profile(ctx context.Context) (Account, error)
}

// ErrNotSignedIn is what the signed-in endpoints answer while the session
// cookies no longer name anyone: AcFun replies HTTP 200 with result != 0.
var ErrNotSignedIn = errors.New("acfun: not signed in")

// ErrUnauthorized is an HTTP 401: the saved session is gone and the caller may
// drop it.
var ErrUnauthorized = errors.New("acfun: session rejected")

// ErrForbidden is an HTTP 403. AcFun answers 403 for rate limits and bot
// checks as well, so this is *not* a reason to forget a session.
var ErrForbidden = errors.New("acfun: request forbidden")

// statusError turns a non-200 reply into an error, keeping 401 and 403 apart:
// callers decide whether to forget the session, so a rate-limited IP must not
// look like a logout.
func statusError(code int) error {
	switch code {
	case http.StatusUnauthorized:
		return fmt.Errorf("%w: HTTP %d", ErrUnauthorized, code)
	case http.StatusForbidden:
		return fmt.Errorf("%w: HTTP %d", ErrForbidden, code)
	}
	return fmt.Errorf("acfun: HTTP %d", code)
}

// resultError is AcFun's "HTTP 200 but result != 0" reply: not signed in, rate
// limited, or refused. It must surface as an error, never as an empty list —
// otherwise "you have no favorites" and "we will not show them" look alike.
func resultError(what string, result int, msg string) error {
	msg = strings.TrimSpace(msg)
	if msg == "" {
		msg = "request refused"
	}
	return fmt.Errorf("acfun: %s: %s (result %d)", what, msg, result)
}

// Write limits. These are the server's own caps: clamping them here keeps a
// caller's mistake (a held button, a wrong constant) from spending more
// bananas or gifts than the site allows.
const (
	maxBananasPerThrow = 5    // the five-banana picker
	maxGiftBatch       = 100  // one combo
	maxCommentRunes    = 1000 // /rest/pc-direct/comment/add
	maxDanmakuRunes    = 100
)

// Account is the signed-in AcFun user.
type Account struct {
	UserID string
	Name   string
	Avatar string
	// CheckedIn is today's 签到 state; Bananas is the account's balance.
	CheckedIn bool
	Bananas   int64
}

// New returns a client with a bounded timeout.
func New() *Client {
	return &Client{HTTP: &http.Client{Timeout: 20 * time.Second}}
}

func (c *Client) client() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return http.DefaultClient
}

func (c *Client) headers(req *http.Request) {
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0 Safari/537.36")
	req.Header.Set("Referer", BaseURL+"/")
	req.Header.Set("Accept", "application/json, text/plain, */*")
	if cookie := c.cookieHeader(); cookie != "" {
		req.Header.Set("Cookie", cookie)
	}
}

// browserHeaders adds the full set of headers a real browser sends on document
// navigation.  AcFun's bangumi pages return an SSR __INITIAL_STATE__ shell
// (with zero episode metadata) unless the request looks like a real browser
// — a lightweight Client.headers() is not enough.
func (c *Client) browserHeaders(req *http.Request) {
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/136.0.0.0 Safari/537.36")
	req.Header.Set("Referer", BaseURL+"/")
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,image/avif,image/webp,image/apng,*/*;q=0.8")
	req.Header.Set("Accept-Language", "zh-CN,zh;q=0.9,en;q=0.8")
	req.Header.Set("Sec-Fetch-Dest", "document")
	req.Header.Set("Sec-Fetch-Mode", "navigate")
	req.Header.Set("Sec-Fetch-Site", "none")
	req.Header.Set("Sec-Fetch-User", "?1")
	req.Header.Set("Upgrade-Insecure-Requests", "1")
	if cookie := c.cookieHeader(); cookie != "" {
		req.Header.Set("Cookie", cookie)
	}
}

// SetCookies replaces the session cookies sent with every request.
func (c *Client) SetCookies(cookies map[string]string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(cookies) == 0 {
		c.cookies = nil
		return
	}
	c.cookies = make(map[string]string, len(cookies))
	for k, v := range cookies {
		if k = strings.TrimSpace(k); k != "" {
			c.cookies[k] = v
		}
	}
}

// Cookies returns a copy of the session cookies.
func (c *Client) Cookies() map[string]string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if len(c.cookies) == 0 {
		return nil
	}
	out := make(map[string]string, len(c.cookies))
	for k, v := range c.cookies {
		out[k] = v
	}
	return out
}

// LoggedIn reports whether the session cookie AcFun sets at login is present.
func (c *Client) LoggedIn() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return strings.TrimSpace(c.cookies["acPasstoken"]) != ""
}

func (c *Client) cookieHeader() string {
	return c.cookieHeaderWith("")
}

// cookieHeaderWith is the session's cookies plus did, which live's start and
// social calls require alongside the session.
func (c *Client) cookieHeaderWith(did string) string {
	cs := c.Cookies()
	if len(cs) == 0 && did == "" {
		return ""
	}
	if did != "" {
		if cs == nil {
			cs = map[string]string{}
		}
		cs["_did"] = did
	}
	var b strings.Builder
	for k, v := range cs {
		if b.Len() > 0 {
			b.WriteString("; ")
		}
		b.WriteString(k)
		b.WriteByte('=')
		b.WriteString(v)
	}
	return b.String()
}

// Profile reads the signed-in account from the session cookies.
func (c *Client) Profile(ctx context.Context) (Account, error) {
	raw, err := c.getJSON(ctx, "/rest/pc-direct/user/personalInfo", nil)
	if err != nil {
		return Account{}, err
	}
	var env struct {
		Result   int `json:"result"`
		UserInfo struct {
			UserID   flexString `json:"userId"`
			UserName string     `json:"userName"`
			UserImg  string     `json:"userImg"`
		} `json:"userInfo"`
		Info struct {
			UserID   flexString `json:"userId"`
			UserName string     `json:"userName"`
			HeadURL  string     `json:"headUrl"`
			UserImg  string     `json:"userImg"`
			SignIn   bool       `json:"signIn"`
			Banana   flexString `json:"banana"`
		} `json:"info"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return Account{}, err
	}
	if env.Result != 0 {
		return Account{}, ErrNotSignedIn
	}
	id := firstNonEmpty(env.Info.UserID.String(), env.UserInfo.UserID.String())
	name := plainText(firstNonEmpty(env.Info.UserName, env.UserInfo.UserName))
	if name == "" {
		name = "AcFun 账号"
	}
	avatar := strings.TrimSpace(firstNonEmpty(env.Info.HeadURL, env.Info.UserImg, env.UserInfo.UserImg))
	return Account{
		UserID:    id,
		Name:      name,
		Avatar:    avatar,
		CheckedIn: env.Info.SignIn,
		Bananas:   int64(countOf(env.Info.Banana)),
	}, nil
}

// SignIn claims today's AcFun check-in reward.
func (c *Client) SignIn(ctx context.Context) error {
	raw, err := c.postForm(ctx, "/rest/pc-direct/user/signIn", url.Values{})
	if err != nil {
		return err
	}
	var env struct {
		Result   int    `json:"result"`
		Msg      string `json:"msg"`
		ErrorMsg string `json:"error_msg"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return err
	}
	if env.Result != 0 {
		msg := firstNonEmpty(env.ErrorMsg, env.Msg, "签到失败")
		return errors.New("acfun: " + msg)
	}
	return nil
}

// HistoryItem is one entry of the signed-in user's 观看历史.
type HistoryItem struct {
	Kind    int    // 1 剧场, 2 视频, 3 文章
	ID      string // resourceId: the video/article id, or the 剧场 bangumi id
	VideoID string // videoId: the episode/video the history points at
	Title   string
	Episode string // e.g. "01" for a 剧场 episode
	Cover   string
	Played  int   // seconds watched
	Browsed int64 // browse time, Unix milliseconds
}

// History lists the signed-in user's recent views, newest first.
func (c *Client) History(ctx context.Context, page int) ([]HistoryItem, bool, error) {
	if page < 1 {
		page = 1
	}
	const pageSize = 30
	raw, err := c.postForm(ctx, "/rest/pc-direct/browse/history/list", url.Values{
		"pageNo":        {strconv.Itoa(page)},
		"pageSize":      {strconv.Itoa(pageSize)},
		"resourceTypes": {""},
	})
	if err != nil {
		return nil, false, err
	}
	var env struct {
		Result     int        `json:"result"`
		ErrorMsg   string     `json:"error_msg"`
		TotalCount flexString `json:"totalCount"`
		Histories  []struct {
			ResourceType  int        `json:"resourceType"`
			ResourceID    flexString `json:"resourceId"`
			VideoID       flexString `json:"videoId"`
			Title         string     `json:"title"`
			Episode       string     `json:"bangumiItemTitle"`
			Cover         string     `json:"cover"`
			PlayedSeconds int        `json:"playedSeconds"`
			BrowseTime    flexString `json:"browseTime"`
			Disable       bool       `json:"disable"`
		} `json:"histories"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, false, err
	}
	if env.Result != 0 {
		msg := firstNonEmpty(env.ErrorMsg, "加载观看历史失败")
		return nil, false, errors.New("acfun: " + msg)
	}
	items := make([]HistoryItem, 0, len(env.Histories))
	for _, h := range env.Histories {
		if h.Disable {
			continue
		}
		id := h.ResourceID.String()
		if id == "" || id == "0" {
			continue
		}
		items = append(items, HistoryItem{
			Kind:    h.ResourceType,
			ID:      id,
			VideoID: h.VideoID.String(),
			Title:   stdhtml.UnescapeString(h.Title),
			Episode: stdhtml.UnescapeString(h.Episode),
			Cover:   cleanCover(h.Cover),
			Played:  h.PlayedSeconds,
			Browsed: int64(countOf(h.BrowseTime)),
		})
	}
	hasMore := page*pageSize < int(countOf(env.TotalCount))
	return items, hasMore, nil
}

// Video is one catalog entry.
// Video is one video listed in a rank, search or space page.
type Video struct {
	ID       string
	Title    string
	Cover    string
	Author   string
	AuthorID string
	Date     string // upload date, 2026-12-05
	Duration time.Duration
	Views    string
	// BangumiID marks a 剧场 episode kept in 稍后再看, so it reopens as a
	// series episode rather than a standalone video.
	BangumiID string
	// Invalid marks a 我的收藏 entry AcFun no longer serves.
	Invalid bool
}

// Page is one page of rank or search results.
type Page struct {
	Items   []Video
	HasMore bool
	PageNum int
}

// VideoSort is the order of a partition's upload feed (the 全部 tab), matching
// the sortField values AcFun's match endpoint accepts.
type VideoSort string

const (
	VideoSortNewest   VideoSort = "createTime"
	VideoSortViews    VideoSort = "viewCount"
	VideoSortComments VideoSort = "commentCount"
	VideoSortDanmaku  VideoSort = "danmakuCount"
)

// normalizeVideoSort maps anything unknown to newest uploads first.
func normalizeVideoSort(sort VideoSort) VideoSort {
	switch sort {
	case VideoSortViews, VideoSortComments, VideoSortDanmaku:
		return sort
	default:
		return VideoSortNewest
	}
}

// UserDynamic is one entry of a UP's 动态 feed: a video, an article or a
// text/image moment.
type UserDynamic struct {
	Kind     int // 2 视频, 3 文章, 10 动态
	ID       string
	Title    string
	Text     string
	Body     string // an article's HTML body
	Channel  string
	Cover    string
	Images   []string
	Time     string
	Duration time.Duration
	// The author's fields come from the 关注动态 feed, which mixes UPs.
	UserID   string
	UserName string
	Avatar   string
}

// UserBrief is one row of a UP's 关注 or 粉丝 list.
type UserBrief struct {
	ID        string
	Name      string
	Avatar    string
	Bio       string
	Following string
	Fans      string
	Videos    string
}

// Article is one entry of AcFun's 文章 channel, and, once its body is read,
// the article itself.
type Article struct {
	ID       string
	Title    string
	Cover    string
	Author   string
	AuthorID string
	Avatar   string
	Time     string
	Channel  string
	Desc     string
	Views    string
	Comments string
	Tags     []string
	Body     string // the HTML body, as parts' contents joined

	// The author's counts and the signed-in user's state, for the reader's rail.
	AuthorFollowing   bool
	AuthorFans        string
	AuthorFollowCount string
	AuthorPosts       string
	LikeCount         int64
	StowCount         int64
	BananaCount       int64
	Liked, Favorited  bool
	Bananaed          bool

	// Invalid marks a 我的收藏 entry AcFun no longer serves.
	Invalid bool
}

// Source is one definition a video, episode or live room offers.
type Source struct {
	Label   string
	Type    string
	URL     string
	Bitrate int
}

// Play is a resolved playback address.
type Play struct {
	URL         string
	Quality     string
	Title       string
	Author      string
	Description string
	Tags        []string

	// Sources are the definitions the page offers, best first; URL is the one
	// picked by default.
	Sources []Source

	// VideoID is the internal id danmaku are keyed by, unlike the page's ac id.
	VideoID         string
	ChannelID       string // the sub-section's parent id, sent with danmaku
	ChannelName     string
	AuthorID        string
	AuthorAvatar    string
	AuthorFans      string
	AuthorFollowing bool
	CommentCount    int

	// UploadTime is the page's date line; the rest are its counters.
	UploadTime string
	Views      int64
	Danmakus   int64
	Likes      int64
	Favorites  int64
	Bananas    int64

	// Liked, Collected and Bananaed are the signed-in user's state on the page.
	Liked     bool
	Collected bool
	Bananaed  bool
}

// LiveGift is one gift a live room offers.
type LiveGift struct {
	ID    int64
	Name  string
	Pic   string
	Price int
}

// LiveProfile is a room host's public profile.
type LiveProfile struct {
	Name, Avatar, Fans string
	Following          bool
}

// DanmakuPost is one bullet to publish on a video or an episode.
type DanmakuPost struct {
	ACID        string
	VideoID     string
	ChannelID   string
	ChannelName string
	Body        string
	PositionMS  int64
}

// Danmaku is one bullet comment on a video's timeline.
type Danmaku struct {
	ID       int64
	Body     string
	Position time.Duration
	Color    int
	Mode     int
}

// Comment is one comment under a video.
type Comment struct {
	ID         int64
	User       string
	UserID     string
	Avatar     string
	Text       string
	Date       string
	Likes      int
	Liked      bool // the signed-in user already 赞'd this comment
	IsUp       bool
	ReplyCount int    // replies under this root comment
	ReplyTo    string // the user a reply answers, empty on root comments
	ReplyToID  int64  // the reply a reply answers, 0 for the floor owner
	IPLocation string // 匿名化的省份, 如 "浙江", 未返回时为空
}

// CommentPage is one page of a video's comments.
type CommentPage struct {
	Items   []Comment
	HasMore bool
}

// Profile is a user's space header: name, avatar, counts and signature.
type Profile struct {
	ID         string
	Name       string
	Avatar     string
	Fans       string
	Following  string
	Bio        string
	IPLocation string
}

// LiveRoom is one room on AcFun's live homepage.
type LiveRoom struct {
	ID       string
	Title    string
	Cover    string
	User     string
	Online   string
	AuthorID string
}

// Theater is one series in AcFun's 剧场 (bangumi) catalog.
type Theater struct {
	ID        string
	Title     string
	Cover     string
	Status    string
	Followers string
}

// TheaterSeries is a 剧场 series with its episodes.
type TheaterSeries struct {
	ID       string
	Title    string
	Intro    string
	Cover    string
	MKey     string
	Episodes []TheaterEpisode
}

// TheaterEpisode is one playable episode of a series.
type TheaterEpisode struct {
	ItemID  string
	VideoID string
	Title   string
	Name    string
}

// Channel is a top-level section with its sub-sections.
type Channel struct {
	ID       string
	Name     string
	Children []SubChannel
}

// SubChannel is a sub-section of a Channel; ID "0" means the whole channel.
type SubChannel struct {
	ID   string
	Name string
}

type flexString string

func (s *flexString) UnmarshalJSON(b []byte) error {
	b = bytes.TrimSpace(b)
	if len(b) == 0 || string(b) == "null" {
		*s = ""
		return nil
	}
	if b[0] == '"' {
		var v string
		if err := json.Unmarshal(b, &v); err != nil {
			return err
		}
		*s = flexString(v)
		return nil
	}
	var n json.Number
	if err := json.Unmarshal(b, &n); err != nil {
		return err
	}
	*s = flexString(n.String())
	return nil
}

func (s flexString) String() string { return string(s) }

var tagRe = regexp.MustCompile(`<[^>]*>`)

func plainText(s string) string {
	return strings.TrimSpace(tagRe.ReplaceAllString(s, ""))
}

// hotTagNames reads the 剧场 page's hotTags, which is either a list of names
// or a list of tag objects depending on the series.
func hotTagNames(raw json.RawMessage) []string {
	if len(raw) == 0 {
		return nil
	}
	var objs []acfunTag
	if json.Unmarshal(raw, &objs) == nil {
		if names := tagNames(objs); len(names) > 0 {
			return names
		}
	}
	var names []string
	if json.Unmarshal(raw, &names) == nil {
		var out []string
		for _, n := range names {
			if n = strings.TrimSpace(n); n != "" {
				out = append(out, n)
			}
		}
		return out
	}
	return nil
}

// tagNames lists the video's tags in the order the page shows them.
func tagNames(tags []acfunTag) []string {
	var out []string
	for _, t := range tags {
		if name := strings.TrimSpace(t.Name); name != "" {
			out = append(out, name)
		}
	}
	return out
}

var videoIDRe = regexp.MustCompile(`^[0-9]{1,20}$`)

func cleanCover(u string) string {
	u = strings.TrimSpace(u)
	if i := strings.IndexByte(u, '?'); i >= 0 {
		u = u[:i]
	}
	return u
}

func formatCount(n int64) string {
	switch {
	case n >= 100000000:
		return strconv.FormatFloat(float64(n)/100000000, 'f', 1, 64) + "亿"
	case n >= 10000:
		return strconv.FormatFloat(float64(n)/10000, 'f', 1, 64) + "万"
	case n > 0:
		return strconv.FormatInt(n, 10)
	}
	return ""
}

// dateOfMillis formats a millisecond timestamp as the cards' upload date.
func dateOfMillis(ms int64) string {
	if ms <= 0 {
		return ""
	}
	return time.UnixMilli(ms).Format("2006-01-02")
}

func parseClock(s string) time.Duration {
	parts := strings.Split(strings.TrimSpace(s), ":")
	if len(parts) < 2 || len(parts) > 3 {
		return 0
	}
	var total time.Duration
	for _, p := range parts {
		n, err := strconv.Atoi(strings.TrimSpace(p))
		if err != nil || n < 0 || n > 1_000_000 {
			return 0
		}
		total = total*60 + time.Duration(n)*time.Second
	}
	return total
}

// RankPeriod is a rank window: DAY, WEEK or MONTH.
type RankPeriod string

const (
	RankDay       RankPeriod = "DAY"
	RankThreeDays RankPeriod = "THREE_DAYS"
	RankWeek      RankPeriod = "WEEK"
	// RankAll is not a rank window: it lists the partition's uploads instead.
	RankAll RankPeriod = "ALL"
)

// Channels reads AcFun's section tree (分区 and 子分区).
func (c *Client) Channels(ctx context.Context) ([]Channel, error) {
	raw, err := c.getJSON(ctx, "/rest/pc-direct/page/queryNavigators", nil)
	if err != nil {
		return nil, err
	}
	var env struct {
		Result int `json:"result"`
		Data   []struct {
			NavName  string     `json:"navName"`
			CID      flexString `json:"cid"`
			Children []struct {
				NavName string     `json:"navName"`
				CID     flexString `json:"cid"`
			} `json:"children"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, err
	}
	if env.Result != 0 {
		return nil, errors.New("acfun: channels failed")
	}
	out := make([]Channel, 0, len(env.Data))
	for _, n := range env.Data {
		id := strings.TrimSpace(n.CID.String())
		ch := Channel{ID: id, Name: plainText(n.NavName)}
		for _, k := range n.Children {
			kid := strings.TrimSpace(k.CID.String())
			if kid == "" || kid == "0" {
				continue
			}
			ch.Children = append(ch.Children, SubChannel{ID: kid, Name: plainText(k.NavName)})
		}
		if id == "" || id == "0" || len(ch.Children) == 0 {
			continue
		}
		out = append(out, ch)
	}
	return out, nil
}

// Rank lists the top videos of a period in channelID; "0" is every channel.
func (c *Client) Rank(ctx context.Context, channelID, subChannelID string, period RankPeriod) (Page, error) {
	switch period {
	case RankDay, RankThreeDays, RankWeek:
	default:
		period = RankDay
	}
	channelID = strings.TrimSpace(channelID)
	if !videoIDRe.MatchString(channelID) {
		channelID = "0"
	}
	subChannelID = strings.TrimSpace(subChannelID)
	if !videoIDRe.MatchString(subChannelID) {
		subChannelID = "0"
	}
	q := url.Values{
		"channelId":    {channelID},
		"subChannelId": {subChannelID},
		"rankPeriod":   {string(period)},
		"rankLimit":    {"50"},
	}
	raw, err := c.getJSON(ctx, "/rest/pc-direct/rank/channel", q)
	if err != nil {
		return Page{}, err
	}
	var env struct {
		Result   int `json:"result"`
		RankList []struct {
			DougaID        flexString `json:"dougaId"`
			ContentTitle   string     `json:"contentTitle"`
			Title          string     `json:"title"`
			VideoCover     string     `json:"videoCover"`
			CoverURL       string     `json:"coverUrl"`
			UserName       string     `json:"userName"`
			UserID         flexString `json:"userId"`
			Duration       int64      `json:"duration"`
			ViewCount      int64      `json:"viewCount"`
			ContributeTime int64      `json:"contributeTime"`
		} `json:"rankList"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return Page{}, err
	}
	if env.Result != 0 {
		return Page{}, errors.New("acfun: rank failed")
	}
	seen := map[string]bool{}
	items := make([]Video, 0, len(env.RankList))
	for _, it := range env.RankList {
		id := strings.TrimSpace(it.DougaID.String())
		title := plainText(it.ContentTitle)
		if title == "" {
			title = plainText(it.Title)
		}
		cover := cleanCover(it.VideoCover)
		if cover == "" {
			cover = cleanCover(it.CoverURL)
		}
		if !videoIDRe.MatchString(id) || title == "" || cover == "" || seen[id] {
			continue
		}
		seen[id] = true
		items = append(items, Video{
			ID:       id,
			Title:    title,
			Cover:    cover,
			Author:   plainText(it.UserName),
			AuthorID: it.UserID.String(),
			Date:     dateOfMillis(it.ContributeTime),
			Duration: time.Duration(it.Duration) * time.Millisecond,
			Views:    formatCount(it.ViewCount),
		})
	}
	return Page{Items: items}, nil
}

// ChannelVideos lists a partition's uploads ordered by sort (newest first by
// default); page starts at 1. It backs the 全部 tab, which shows everything
// rather than a rank window.
func (c *Client) ChannelVideos(ctx context.Context, channelID, subChannelID string, page int, sort VideoSort) (Page, error) {
	sort = normalizeVideoSort(sort)
	channelID = strings.TrimSpace(channelID)
	if !videoIDRe.MatchString(channelID) {
		channelID = "0"
	}
	subChannelID = strings.TrimSpace(subChannelID)
	if !videoIDRe.MatchString(subChannelID) {
		subChannelID = "0"
	}
	if page < 1 {
		page = 1
	}
	if channelID == "0" {
		return c.allVideos(ctx, page, sort)
	}
	// Sub-sections are channels of their own: the feed filters by passing the
	// sub-section id as channelId (a separate subChannelId is ignored).
	feedChannel := channelID
	if subChannelID != "0" {
		feedChannel = subChannelID
	}
	feed, more, err := c.channelFeed(ctx, feedChannel, page, sort)
	if err != nil {
		return Page{}, err
	}
	items := make([]Video, 0, len(feed))
	for _, it := range feed {
		items = append(items, it.Video)
	}
	return Page{Items: items, HasMore: more, PageNum: page}, nil
}

// channelVideo is one upload from a partition feed, with its publish time and
// engagement counts so the all-site feed can merge partitions and order them.
type channelVideo struct {
	Video
	created  int64
	views    int64
	comments int64
	danmaku  int64
}

// channelFeed lists a partition's uploads ordered by sort; page starts at 1.
func (c *Client) channelFeed(ctx context.Context, channelID string, page int, sort VideoSort) ([]channelVideo, bool, error) {
	sort = normalizeVideoSort(sort)
	form := url.Values{
		"sortField": {string(sort)},
		"channelId": {channelID},
		"page":      {strconv.Itoa(page)},
	}
	raw, err := c.postJSON(ctx, "/rest/pc-direct/channel/resource/query/match", form)
	if err != nil {
		return nil, false, err
	}
	var env struct {
		Result int `json:"result"`
		Total  int `json:"total"`
		Feed   []struct {
			DougaID        flexString `json:"dougaId"`
			Title          string     `json:"title"`
			CoverURL       string     `json:"coverUrl"`
			DurationMillis int64      `json:"durationMillis"`
			CreateTime     int64      `json:"createTimeMillis"`
			ViewCount      int64      `json:"viewCount"`
			ViewCountShow  string     `json:"viewCountShow"`
			CommentCount   int64      `json:"commentCount"`
			DanmakuCount   int64      `json:"danmakuCount"`
			User           struct {
				ID   flexString `json:"id"`
				Name string     `json:"name"`
			} `json:"user"`
		} `json:"feed"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, false, err
	}
	if env.Result != 0 {
		return nil, false, errors.New("acfun: channel videos failed")
	}
	seen := map[string]bool{}
	items := make([]channelVideo, 0, len(env.Feed))
	for _, it := range env.Feed {
		id := strings.TrimSpace(it.DougaID.String())
		title := plainText(it.Title)
		cover := cleanCover(it.CoverURL)
		if !videoIDRe.MatchString(id) || title == "" || cover == "" || seen[id] {
			continue
		}
		seen[id] = true
		views := strings.TrimSpace(it.ViewCountShow)
		if views == "" {
			views = formatCount(it.ViewCount)
		}
		items = append(items, channelVideo{
			Video: Video{
				ID:       id,
				Title:    title,
				Cover:    cover,
				Author:   plainText(it.User.Name),
				AuthorID: it.User.ID.String(),
				Date:     dateOfMillis(it.CreateTime),
				Duration: time.Duration(it.DurationMillis) * time.Millisecond,
				Views:    views,
			},
			created:  it.CreateTime,
			views:    it.ViewCount,
			comments: it.CommentCount,
			danmaku:  it.DanmakuCount,
		})
	}
	return items, env.Total > 0 && page*30 < env.Total, nil
}

// sortChannelVideos orders a merged feed by sort, falling back to newest
// uploads and then the video id so pages are deterministic.
func sortChannelVideos(all []channelVideo, order VideoSort) {
	metric := func(v channelVideo) int64 {
		switch order {
		case VideoSortViews:
			return v.views
		case VideoSortComments:
			return v.comments
		case VideoSortDanmaku:
			return v.danmaku
		default:
			return 0
		}
	}
	sort.SliceStable(all, func(i, j int) bool {
		if order != VideoSortNewest {
			if mi, mj := metric(all[i]), metric(all[j]); mi != mj {
				return mi > mj
			}
		}
		if all[i].created != all[j].created {
			return all[i].created > all[j].created
		}
		return all[i].ID < all[j].ID
	})
}

// allVideos builds the site-wide 全部 feed. Page N is the first N pages of
// every partition merged by sort (newest by default), so pages stay globally
// ordered.
func (c *Client) allVideos(ctx context.Context, page int, sort VideoSort) (Page, error) {
	sort = normalizeVideoSort(sort)
	chans, err := c.Channels(ctx)
	if err != nil {
		return Page{}, err
	}
	ids := make([]string, 0, len(chans))
	for _, ch := range chans {
		if ch.ID != "0" && videoIDRe.MatchString(ch.ID) {
			ids = append(ids, ch.ID)
		}
	}
	if len(ids) == 0 {
		return Page{}, errors.New("acfun: no channels")
	}
	if page < 1 {
		page = 1
	}
	if page > 100 {
		return Page{}, errors.New("acfun: page too deep")
	}
	jobs := page * len(ids)
	if jobs <= 0 || jobs > 2000 {
		return Page{}, errors.New("acfun: too many channel requests")
	}
	results := make(chan []channelVideo, jobs)
	sem := make(chan struct{}, 6)
	failures := make(chan struct{}, jobs)
	for p := 1; p <= page; p++ {
		for _, id := range ids {
			go func(id string, p int) {
				sem <- struct{}{}
				defer func() { <-sem }()
				feed, _, err := c.channelFeed(ctx, id, p, sort)
				if err != nil {
					failures <- struct{}{}
					results <- nil
					return
				}
				results <- feed
			}(id, p)
		}
	}
	seen := map[string]bool{}
	all := make([]channelVideo, 0, jobs*30)
	for i := 0; i < jobs; i++ {
		for _, it := range <-results {
			if seen[it.ID] {
				continue
			}
			seen[it.ID] = true
			all = append(all, it)
		}
	}
	if len(failures) == jobs {
		return Page{}, errors.New("acfun: all videos failed")
	}
	sortChannelVideos(all, sort)
	start := (page - 1) * 30
	if start > len(all) {
		start = len(all)
	}
	end := start + 30
	if end > len(all) {
		end = len(all)
	}
	items := make([]Video, 0, end-start)
	for _, it := range all[start:end] {
		items = append(items, it.Video)
	}
	return Page{Items: items, HasMore: end < len(all), PageNum: page}, nil
}

// Search finds videos by keyword; page starts at 1.
func (c *Client) Search(ctx context.Context, keyword string, page int) (Page, error) {
	keyword = strings.TrimSpace(keyword)
	if keyword == "" {
		return Page{}, errors.New("acfun: empty keyword")
	}
	if page < 1 {
		page = 1
	}
	q := url.Values{
		"keyword":  {keyword},
		"pCursor":  {strconv.Itoa(page)},
		"pageSize": {"30"},
	}
	raw, err := c.getJSON(ctx, "/rest/pc-direct/search/video", q)
	if err != nil {
		return Page{}, err
	}
	var env struct {
		Result    int `json:"result"`
		TotalNum  int `json:"totalNum"`
		PageNum   int `json:"pageNum"`
		VideoList []struct {
			VideoID          flexString `json:"videoId"`
			ContentID        flexString `json:"contentId"`
			Title            string     `json:"title"`
			EmTitle          string     `json:"emTitle"`
			CoverURL         string     `json:"coverUrl"`
			UserName         string     `json:"userName"`
			PlayDuration     string     `json:"playDuration"`
			ViewCountInfo    string     `json:"viewCountInfo"`
			DanmakuCountInfo string     `json:"danmakuCountInfo"`
			UserID           flexString `json:"userId"`
			CreateTime       int64      `json:"ctime"`
		} `json:"videoList"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return Page{}, err
	}
	if env.Result != 0 {
		return Page{}, errors.New("acfun: search failed")
	}
	seen := map[string]bool{}
	items := make([]Video, 0, len(env.VideoList))
	for _, it := range env.VideoList {
		// contentId is the ac id the video page lives at; videoId is the
		// internal stream id, which /v/ac<videoId> does not serve.
		id := strings.TrimSpace(it.ContentID.String())
		if id == "" {
			id = strings.TrimSpace(it.VideoID.String())
		}
		title := plainText(it.Title)
		if title == "" {
			title = plainText(it.EmTitle)
		}
		cover := cleanCover(it.CoverURL)
		if !videoIDRe.MatchString(id) || title == "" || seen[id] {
			continue
		}
		seen[id] = true
		views := strings.TrimSpace(it.ViewCountInfo)
		views = strings.TrimSuffix(views, "次播放")
		items = append(items, Video{
			ID:       id,
			Title:    title,
			Cover:    cover,
			Author:   plainText(it.UserName),
			AuthorID: it.UserID.String(),
			Date:     dateOfMillis(it.CreateTime),
			Duration: parseClock(it.PlayDuration),
			Views:    views,
		})
	}
	hasMore := env.PageNum > 0 && page < env.PageNum
	if env.PageNum == 0 && len(items) > 0 {
		hasMore = true
	}
	return Page{Items: items, HasMore: hasMore, PageNum: env.PageNum}, nil
}

// SearchArticles finds articles by keyword; page starts at 1.
func (c *Client) SearchArticles(ctx context.Context, keyword string, page int) ([]Article, bool, error) {
	keyword = strings.TrimSpace(keyword)
	if keyword == "" {
		return nil, false, errors.New("acfun: empty keyword")
	}
	if page < 1 {
		page = 1
	}
	q := url.Values{
		"keyword":  {keyword},
		"pageNum":  {strconv.Itoa(page)},
		"pageSize": {"20"},
		"pCursor":  {strconv.Itoa(page)},
	}
	raw, err := c.getJSON(ctx, "/rest/pc-direct/search/article", q)
	if err != nil {
		return nil, false, err
	}
	var env struct {
		Result      int    `json:"result"`
		ErrorMsg    string `json:"error_msg"`
		Msg         string `json:"msg"`
		TotalNum    int    `json:"totalNum"`
		ArticleList []struct {
			ContentID        flexString `json:"contentId"`
			Title            string     `json:"title"`
			UserID           flexString `json:"userId"`
			UserName         string     `json:"userName"`
			UserImg          string     `json:"userImg"`
			ChannelName      string     `json:"channelName"`
			ViewCountInfo    string     `json:"viewCountInfo"`
			CommentCountInfo string     `json:"commentCountInfo"`
			CreateTime       int64      `json:"ctime"`
		} `json:"articleList"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, false, err
	}
	if env.Result != 0 {
		msg := firstNonEmpty(env.ErrorMsg, env.Msg, "加载文章搜索结果失败")
		return nil, false, errors.New("acfun: " + msg)
	}
	items := make([]Article, 0, len(env.ArticleList))
	for _, it := range env.ArticleList {
		items = append(items, Article{
			ID:       it.ContentID.String(),
			Title:    plainText(it.Title),
			Author:   plainText(it.UserName),
			AuthorID: it.UserID.String(),
			Avatar:   it.UserImg,
			Channel:  it.ChannelName,
			Time:     dateOfMillis(it.CreateTime),
			Views:    it.ViewCountInfo,
			Comments: it.CommentCountInfo,
		})
	}
	hasMore := page*20 < env.TotalNum
	return items, hasMore, nil
}

// SearchUsers lists the UP主 matching keyword, twenty per page.
func (c *Client) SearchUsers(ctx context.Context, keyword string, page int) ([]UserBrief, bool, error) {
	keyword = strings.TrimSpace(keyword)
	if keyword == "" {
		return nil, false, errors.New("acfun: empty keyword")
	}
	if page < 1 {
		page = 1
	}
	const pageSize = 20
	q := url.Values{
		"keyword":  {keyword},
		"pageNum":  {strconv.Itoa(page)},
		"pageSize": {strconv.Itoa(pageSize)},
	}
	raw, err := c.getJSON(ctx, "/rest/pc-direct/search/user", q)
	if err != nil {
		return nil, false, err
	}
	var env struct {
		Result   int    `json:"result"`
		ErrorMsg string `json:"error_msg"`
		TotalNum int    `json:"totalNum"`
		UserList []struct {
			UserID          flexString `json:"userId"`
			UserName        string     `json:"userName"`
			UserImg         string     `json:"userImg"`
			FansCount       flexString `json:"fansCount"`
			FansCountStr    string     `json:"fansCountStr"`
			ContentCountStr string     `json:"contentCountStr"`
			PubDougaCount   string     `json:"pubDougaCount"`
			Signature       string     `json:"signature"`
		} `json:"userList"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, false, err
	}
	if env.Result != 0 {
		return nil, false, resultError("user search", env.Result, env.ErrorMsg)
	}
	items := make([]UserBrief, 0, len(env.UserList))
	for _, u := range env.UserList {
		id, name := u.UserID.String(), plainText(u.UserName)
		if !videoIDRe.MatchString(id) || name == "" {
			continue
		}
		items = append(items, UserBrief{
			ID:     id,
			Name:   name,
			Avatar: cleanCover(u.UserImg),
			Bio:    plainText(u.Signature),
			Fans:   firstNonEmpty(u.FansCountStr, u.FansCount.String()),
			Videos: firstNonEmpty(u.PubDougaCount, u.ContentCountStr),
		})
	}
	hasMore := page*pageSize < env.TotalNum
	return items, hasMore, nil
}

// SearchTheaters finds 剧场 series by keyword. AcFun renders these search
// results on the server, so this reads the 番剧 pagelet out of the page.
func (c *Client) SearchTheaters(ctx context.Context, keyword string) ([]Theater, error) {
	keyword = strings.TrimSpace(keyword)
	if keyword == "" {
		return nil, errors.New("acfun: empty keyword")
	}
	q := url.Values{"keyword": {keyword}, "type": {"bangumi"}}
	raw, err := c.getJSON(ctx, "/search", q)
	if err != nil {
		return nil, err
	}
	html := bangumiSearchHTML(raw)
	items := make([]Theater, 0, 24)
	for _, block := range strings.Split(html, `<div class="search-bangumi"`)[1:] {
		id := firstGroup(theaterSearchIDRe, block)
		title := stdhtml.UnescapeString(firstGroup(theaterSearchTitleRe, block))
		cover := stdhtml.UnescapeString(firstGroup(theaterSearchCoverRe, block))
		if !videoIDRe.MatchString(id) || title == "" || cover == "" {
			continue
		}
		fans := stdhtml.UnescapeString(firstGroup(theaterSearchFansRe, block))
		fans = strings.TrimSuffix(strings.TrimSuffix(fans, "追番"), "个")
		items = append(items, Theater{
			ID:        id,
			Title:     title,
			Cover:     cleanCover(cover),
			Status:    stdhtml.UnescapeString(firstGroup(theaterSearchStatusRe, block)),
			Followers: fans,
		})
	}
	return items, nil
}

// bangumiSearchHTML returns the pagelet_bangumi HTML of a search page.
func bangumiSearchHTML(page []byte) string {
	const marker = "bigPipe.onPageletArrive("
	for i := 0; ; {
		j := bytes.Index(page[i:], []byte(marker))
		if j < 0 {
			return ""
		}
		start := i + j + len(marker)
		var env struct {
			ID   string `json:"id"`
			HTML string `json:"html"`
		}
		if err := json.NewDecoder(bytes.NewReader(page[start:])).Decode(&env); err == nil && env.ID == "pagelet_bangumi" {
			return env.HTML
		}
		i = start
	}
}

var (
	theaterSearchIDRe     = regexp.MustCompile(`href="/bangumi/aa(\d+)"`)
	theaterSearchTitleRe  = regexp.MustCompile(`<div class="bangumi__main__title[^"]*"><a[^>]*>([^<]+)</a>`)
	theaterSearchCoverRe  = regexp.MustCompile(`class="bangumi__cover"[^>]*>\s*<img src="([^"]+)"`)
	theaterSearchStatusRe = regexp.MustCompile(`class="episode-info">([^<]*)<`)
	theaterSearchFansRe   = regexp.MustCompile(`class="info__sub-count[^"]*">([^<]*)<`)
)

func (c *Client) getJSON(ctx context.Context, path string, q url.Values) ([]byte, error) {
	u := BaseURL + path
	if query := q.Encode(); query != "" {
		u += "?" + query
	}
	return c.getRaw(ctx, u)
}

func (c *Client) getRaw(ctx context.Context, u string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	c.headers(req)
	resp, err := c.client().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, statusError(resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 8<<20))
}

// getBrowserHTML fetches a document with real-browser navigation headers;
// AcFun serves bangumi SSR blobs only to requests that look like a browser.
func (c *Client) getBrowserHTML(ctx context.Context, u string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	c.browserHeaders(req)
	resp, err := c.client().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, statusError(resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 32<<20))
}

func (c *Client) postJSON(ctx context.Context, path string, form url.Values) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, BaseURL+path, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	c.headers(req)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := c.client().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, statusError(resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 8<<20))
}

// Play resolves one video's HLS address from its public page.
func (c *Client) Play(ctx context.Context, videoID string) (Play, error) {
	videoID = strings.TrimSpace(videoID)
	if !videoIDRe.MatchString(videoID) {
		return Play{}, errors.New("acfun: invalid video id")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, BaseURL+"/v/ac"+videoID, nil)
	if err != nil {
		return Play{}, err
	}
	c.headers(req)
	resp, err := c.client().Do(req)
	if err != nil {
		return Play{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return Play{}, statusError(resp.StatusCode)
	}
	html, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return Play{}, err
	}
	info, err := pageInfo(html)
	if err != nil {
		return Play{}, err
	}
	// Identify which id in pageInfo represents the video we asked for:
	//   - Regular standalone /v/ac{videoID} pages: dougaId == videoID,
	//     currentVideoId may be the internal stream id (different).
	//   - Bangumi/剧场 episode pages: dougaId is the bangumi series id,
	//     currentVideoId == episode videoID.
	dougaMatches := info.DougaID.String() == videoID
	currentMatches := info.CurrentVideoID.String() == videoID
	if !dougaMatches && !currentMatches {
		return Play{}, errors.New("acfun: page does not match request")
	}
	if strings.TrimSpace(info.CurrentVideoInfo.KsPlayJson) == "" {
		// bangumi/剧场 standalone pages don't always include a playable
		// ksPlayJson; for those we only need the metadata that pageInfo
		// carries, and callers that already have a stream URL (theater mode)
		// merge this Play on top.
		vid := strings.TrimSpace(info.CurrentVideoInfo.ID.String())
		if vid == "" {
			// bangumiData pages often put the video id at the top level
			// under dougaId (or leave it blank entirely); fall back to
			// dougaId so callers still have something to key danmaku by.
			vid = strings.TrimSpace(info.DougaID.String())
		}
		if vid == "" {
			vid = strings.TrimSpace(info.CurrentVideoID.String())
		}
		return Play{
			Title:           plainText(info.Title),
			Description:     plainText(info.Description),
			Tags:            tagNames(info.TagList),
			Author:          plainText(info.User.Name),
			VideoID:         vid,
			ChannelID:       strings.TrimSpace(info.Channel.ParentID.String()),
			ChannelName:     plainText(info.Channel.ParentName),
			AuthorID:        authorIDFromHref(info.User.Href.String()),
			AuthorAvatar:    cleanCover(info.User.HeadURL),
			AuthorFans:      strings.TrimSpace(info.User.FanCount),
			AuthorFollowing: info.User.IsFollowing,
			CommentCount:    info.CommentCount,
			UploadTime:      strings.TrimSpace(string(info.CreateTime)),
			Views:           countOf(info.ViewCount),
			Danmakus:        countOf(info.DanmakuCount),
			Likes:           countOf(info.LikeCount),
			Favorites:       countOf(info.StowCount),
			Bananas:         countOf(info.BananaCount),
			Liked:           info.IsLike,
			Collected:       info.IsFavorite,
			Bananaed:        info.IsThrowBanana,
		}, nil
	}
	var ks ksPlay
	if err := json.Unmarshal([]byte(info.CurrentVideoInfo.KsPlayJson), &ks); err != nil {
		return Play{}, err
	}
	link, quality := pickStream(ks.AdaptationSet)
	if link == "" {
		return Play{}, errors.New("acfun: no play address")
	}
	if _, ok := validMediaURL(link); !ok {
		return Play{}, errors.New("acfun: invalid play address")
	}
	return Play{
		URL:             link,
		Quality:         quality,
		Sources:         streamSources(ks.AdaptationSet),
		Title:           plainText(info.Title),
		Description:     plainText(info.Description),
		Tags:            tagNames(info.TagList),
		Author:          plainText(info.User.Name),
		VideoID:         strings.TrimSpace(info.CurrentVideoInfo.ID.String()),
		ChannelID:       strings.TrimSpace(info.Channel.ParentID.String()),
		ChannelName:     plainText(info.Channel.ParentName),
		AuthorID:        authorIDFromHref(info.User.Href.String()),
		AuthorAvatar:    cleanCover(info.User.HeadURL),
		AuthorFans:      strings.TrimSpace(info.User.FanCount),
		AuthorFollowing: info.User.IsFollowing,
		CommentCount:    info.CommentCount,
		UploadTime:      strings.TrimSpace(string(info.CreateTime)),
		Views:           countOf(info.ViewCount),
		Danmakus:        countOf(info.DanmakuCount),
		Likes:           countOf(info.LikeCount),
		Favorites:       countOf(info.StowCount),
		Bananas:         countOf(info.BananaCount),
		Liked:           info.IsLike,
		Collected:       info.IsFavorite,
		Bananaed:        info.IsThrowBanana,
	}, nil
}

// VideoDuration reads a video's running time off its page; the space page's
// video cards omit it, so the UP page fills them in one by one.
func (c *Client) VideoDuration(ctx context.Context, videoID string) (time.Duration, error) {
	videoID = strings.TrimSpace(videoID)
	if !videoIDRe.MatchString(videoID) {
		return 0, errors.New("acfun: invalid video id")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, BaseURL+"/v/ac"+videoID, nil)
	if err != nil {
		return 0, err
	}
	c.headers(req)
	resp, err := c.client().Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 0, statusError(resp.StatusCode)
	}
	html, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return 0, err
	}
	info, err := pageInfo(html)
	if err != nil {
		return 0, err
	}
	if info.DurationMillis <= 0 {
		return 0, errors.New("acfun: no duration")
	}
	return time.Duration(info.DurationMillis) * time.Millisecond, nil
}

// countOf reads a counter the page may render as a number or a string.
func countOf(v flexString) int64 {
	n, _ := strconv.ParseInt(strings.TrimSpace(string(v)), 10, 64)
	return n
}

// fetchStreamMarker ends a BigPipe pagelet response after its JSON envelope.
var fetchStreamMarker = []byte("/*<!-- fetch-stream -->*/")

// Related lists the videos AcFun recommends beside videoID, as its video page
// shows them. The site renders that rail server-side into a BigPipe pagelet,
// so the page is asked for that pagelet and the list under its noscript read.
func (c *Client) Related(ctx context.Context, videoID string) ([]Video, error) {
	videoID = strings.TrimSpace(videoID)
	if !videoIDRe.MatchString(videoID) {
		return nil, errors.New("acfun: invalid video id")
	}
	q := url.Values{
		"quickViewId": {"pagelet_newrecommend"},
		"reqID":       {"1"},
		"ajaxpipe":    {"1"},
	}
	raw, err := c.getJSON(ctx, "/v/ac"+videoID, q)
	if err != nil {
		return nil, err
	}
	if i := bytes.Index(raw, fetchStreamMarker); i >= 0 {
		raw = raw[:i]
	}
	var env struct {
		HTML string `json:"html"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, err
	}
	const open = `<noscript id="recommendList">`
	i := strings.Index(env.HTML, open)
	if i < 0 {
		return nil, errors.New("acfun: no recommendations")
	}
	body := env.HTML[i+len(open):]
	j := strings.Index(body, "</noscript>")
	if j < 0 {
		return nil, errors.New("acfun: truncated recommendations")
	}
	var list []struct {
		DougaFeedView struct {
			DougaID        flexString `json:"dougaId"`
			Caption        string     `json:"caption"`
			CoverURL       string     `json:"coverUrl"`
			PlayDuration   string     `json:"playDuration"`
			DurationMillis int64      `json:"durationMillis"`
			PlayCount      string     `json:"displayPlayCount"`
			User           struct {
				Name string `json:"name"`
			} `json:"user"`
		} `json:"dougaFeedView"`
	}
	if err := json.Unmarshal([]byte(body[:j]), &list); err != nil {
		return nil, err
	}
	seen := map[string]bool{videoID: true}
	out := make([]Video, 0, len(list))
	for _, it := range list {
		v := it.DougaFeedView
		id := strings.TrimSpace(v.DougaID.String())
		title := plainText(v.Caption)
		cover := cleanCover(v.CoverURL)
		if !videoIDRe.MatchString(id) || title == "" || cover == "" || seen[id] {
			continue
		}
		seen[id] = true
		dur := time.Duration(v.DurationMillis) * time.Millisecond
		if dur == 0 {
			dur = parseClock(v.PlayDuration)
		}
		out = append(out, Video{
			ID:       id,
			Title:    title,
			Cover:    cover,
			Author:   plainText(v.User.Name),
			Duration: dur,
			Views:    strings.TrimSpace(v.PlayCount),
		})
	}
	return out, nil
}

type acfunTag struct {
	ID   flexString `json:"id"`
	Name string     `json:"name"`
}

type acfunPageInfo struct {
	CurrentVideoID flexString `json:"currentVideoId"`
	DougaID        flexString `json:"dougaId"`
	DurationMillis int64      `json:"durationMillis"`
	Channel        struct {
		ParentID   flexString `json:"parentId"`
		ParentName string     `json:"parentName"`
	} `json:"channel"`
	Title            string     `json:"title"`
	Description      string     `json:"description"`
	TagList          []acfunTag `json:"tagList"`
	CommentCount     int        `json:"commentCount"`
	CreateTime       flexString `json:"createTime"`
	ViewCount        flexString `json:"viewCount"`
	LikeCount        flexString `json:"likeCount"`
	StowCount        flexString `json:"stowCount"`
	BananaCount      flexString `json:"bananaCount"`
	DanmakuCount     flexString `json:"danmakuCount"`
	IsLike           bool       `json:"isLike"`
	IsFavorite       bool       `json:"isFavorite"`
	IsThrowBanana    bool       `json:"isThrowBanana"`
	CurrentVideoInfo struct {
		KsPlayJson string     `json:"ksPlayJson"`
		ID         flexString `json:"id"`
	} `json:"currentVideoInfo"`
	User struct {
		Name        string     `json:"name"`
		Href        flexString `json:"href"`
		HeadURL     string     `json:"headUrl"`
		FanCount    string     `json:"fanCount"`
		IsFollowing bool       `json:"isFollowing"`
	} `json:"user"`
}

// pageInfoPrefixes lists the two page-in JSON shapes AcFun uses: regular
// videos assign pageInfo = videoInfo, while bangumi/剧场 episodes on their
// own standalone video page assign pageInfo = bangumiData instead.
var pageInfoPrefixes = [][]byte{
	[]byte("window.pageInfo = window.videoInfo = "),
	[]byte("window.pageInfo = window.bangumiData = "),
}

// pageInfo extracts the JSON object assigned to window.pageInfo on a video page.
func pageInfo(html []byte) (acfunPageInfo, error) {
	var start int
	var prefix []byte
	for _, p := range pageInfoPrefixes {
		i := bytes.Index(html, p)
		if i >= 0 {
			start = i + len(p)
			prefix = p
			break
		}
	}
	if prefix == nil {
		return acfunPageInfo{}, errors.New("acfun: no page data")
	}
	depth, inString, escaped := 0, false, false
	end := -1
	for j := start; j < len(html); j++ {
		ch := html[j]
		if inString {
			switch {
			case escaped:
				escaped = false
			case ch == '\\':
				escaped = true
			case ch == '"':
				inString = false
			}
			continue
		}
		switch ch {
		case '"':
			inString = true
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				end = j + 1
			}
		}
		if end > 0 {
			break
		}
	}
	if end < 0 {
		return acfunPageInfo{}, errors.New("acfun: truncated page data")
	}
	var info acfunPageInfo
	if err := json.Unmarshal(html[start:end], &info); err != nil {
		return info, err
	}
	return info, nil
}

type ksRep struct {
	URL          string   `json:"url"`
	BackupURL    []string `json:"backupUrl"`
	QualityType  string   `json:"qualityType"`
	QualityLabel string   `json:"qualityLabel"`
}

type ksSet struct {
	Representation []ksRep `json:"representation"`
}

type ksPlay struct {
	AdaptationSet []ksSet `json:"adaptationSet"`
}

// pickStream prefers 1080p for quality without pulling 4K, falling back to
// whatever plays.
func pickStream(sets []ksSet) (string, string) {
	var reps []ksRep
	for _, set := range sets {
		reps = append(reps, set.Representation...)
	}
	for _, want := range []string{"1080p+", "1080p", "720p", "480p"} {
		for _, r := range reps {
			if strings.EqualFold(r.QualityType, want) && strings.TrimSpace(r.URL) != "" {
				return strings.TrimSpace(r.URL), r.QualityLabel
			}
		}
	}
	for _, r := range reps {
		if strings.TrimSpace(r.URL) != "" {
			return strings.TrimSpace(r.URL), r.QualityLabel
		}
	}
	return "", ""
}

// streamSources lists every definition the page offers for the player's menu.
// validMediaURL accepts only https addresses with a host, matching Play's
// check, so a malformed or tampered manifest cannot hand the player a file://
// or plain-http URL.
func validMediaURL(raw string) (string, bool) {
	raw = strings.TrimSpace(raw)
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return "", false
	}
	return raw, true
}

func streamSources(sets []ksSet) []Source {
	var out []Source
	seen := map[string]bool{}
	for _, set := range sets {
		for _, r := range set.Representation {
			u, ok := validMediaURL(r.URL)
			if !ok || seen[u] {
				continue
			}
			seen[u] = true
			label := strings.TrimSpace(r.QualityLabel)
			typ := strings.TrimSpace(r.QualityType)
			if label == "" {
				label = strings.ToUpper(typ)
			}
			if label == "" {
				label = "默认"
			}
			out = append(out, Source{Label: label, Type: typ, URL: u})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return sourceRank(out[i].Type) > sourceRank(out[j].Type) })
	return out
}

// sourceRank orders the player's definitions from sharpest to smoothest.
func sourceRank(t string) int {
	switch strings.ToLower(strings.TrimSpace(t)) {
	case "4k", "2160p":
		return 6
	case "1080p+":
		return 5
	case "1080p":
		return 4
	case "720p":
		return 3
	case "480p":
		return 2
	}
	return 1
}

// postForm sends a form-encoded POST and reads the response body.
func (c *Client) postForm(ctx context.Context, path string, form url.Values) ([]byte, error) {
	return c.postFormURL(ctx, BaseURL+path, form)
}

// postFormURL posts to an absolute address, as the interaction and token
// services live off acfun.cn.
func (c *Client) postFormURL(ctx context.Context, u string, form url.Values) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	c.headers(req)
	if did := c.Cookies()["_did"]; did != "" {
		req.Header.Set("udid", did)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := c.client().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, statusError(resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 8<<20))
}

// Danmakus lists a video's bullet comments; videoID is the internal id from
// Play, not the ac id in the page address.
func (c *Client) Danmakus(ctx context.Context, videoID string) ([]Danmaku, error) {
	videoID = strings.TrimSpace(videoID)
	if !videoIDRe.MatchString(videoID) {
		return nil, errors.New("acfun: invalid video id")
	}
	raw, err := c.postForm(ctx, "/rest/pc-direct/new-danmaku/list", url.Values{
		"resourceId":     {videoID},
		"resourceType":   {"9"},
		"enableAdvanced": {"true"},
		"pcursor":        {"1"},
		"count":          {"500"},
	})
	if err != nil {
		return nil, err
	}
	var env struct {
		Result   int `json:"result"`
		Danmakus []struct {
			DanmakuID flexString `json:"danmakuId"`
			Body      string     `json:"body"`
			Position  int64      `json:"position"`
			Color     int        `json:"color"`
			Mode      int        `json:"mode"`
		} `json:"danmakus"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, err
	}
	if env.Result != 0 {
		return nil, errors.New("acfun: danmaku failed")
	}
	out := make([]Danmaku, 0, len(env.Danmakus))
	for _, it := range env.Danmakus {
		body := strings.TrimSpace(it.Body)
		if body == "" {
			continue
		}
		id, _ := strconv.ParseInt(it.DanmakuID.String(), 10, 64)
		out = append(out, Danmaku{
			ID:       id,
			Body:     body,
			Position: time.Duration(it.Position) * time.Millisecond,
			Color:    it.Color,
			Mode:     it.Mode,
		})
	}
	return out, nil
}

// Comments lists the comments under a standalone video; page starts at 1.
func (c *Client) Comments(ctx context.Context, videoID string, page int) (CommentPage, error) {
	return c.CommentsWithSource(ctx, videoID, "3", page)
}

// CommentsWithSource lists comments for an arbitrary source/sourceType.
// Useful for bangumi theater episodes which use different source types:
//   - sourceType "2" → bangumi-series level (use bangumiID)
//   - sourceType "3" → standalone video (use videoID)
//   - sourceType "4" → bangumi episode item level (use itemId)
func (c *Client) CommentsWithSource(ctx context.Context, sourceID, sourceType string, page int) (CommentPage, error) {
	sourceID = strings.TrimSpace(sourceID)
	sourceType = strings.TrimSpace(sourceType)
	if sourceID == "" || sourceType == "" {
		return CommentPage{}, errors.New("acfun: missing comment source")
	}
	if page < 1 {
		page = 1
	}
	p := strconv.Itoa(page)
	raw, err := c.getJSON(ctx, "/rest/pc-direct/comment/list", url.Values{
		"sourceId":   {sourceID},
		"sourceType": {sourceType},
		"page":       {p},
		"pCursor":    {p},
		"sortType":   {"1"},
		"limit":      {"20"},
	})
	if err != nil {
		return CommentPage{}, err
	}
	return parseCommentPage(raw, page)
}

// CommentReplies lists the replies under one root comment. The dedicated
// sublist endpoint returns them flat, each replyTo naming the reply it answers
// (0 for the floor owner); page starts at 1.
func (c *Client) CommentReplies(ctx context.Context, sourceID, sourceType string, commentID int64, page int) (CommentPage, error) {
	sourceID = strings.TrimSpace(sourceID)
	sourceType = strings.TrimSpace(sourceType)
	if sourceID == "" || sourceType == "" || commentID <= 0 {
		return CommentPage{}, errors.New("acfun: missing comment reply source")
	}
	if page < 1 {
		page = 1
	}
	raw, err := c.getJSON(ctx, "/rest/pc-direct/comment/sublist", url.Values{
		"sourceId":      {sourceID},
		"sourceType":    {sourceType},
		"rootCommentId": {strconv.FormatInt(commentID, 10)},
		"page":          {strconv.Itoa(page)},
		"limit":         {"20"},
	})
	if err != nil {
		return CommentPage{}, err
	}
	var env struct {
		Result      int           `json:"result"`
		TotalPage   int           `json:"totalPage"`
		SubComments []commentJSON `json:"subComments"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return CommentPage{}, err
	}
	if env.Result != 0 {
		return CommentPage{}, errors.New("acfun: comment replies failed")
	}
	out := commentsFromJSON(env.SubComments)
	return CommentPage{Items: out, HasMore: page < env.TotalPage}, nil
}

type commentJSON struct {
	CommentID       int64      `json:"commentId"`
	UserName        string     `json:"userName"`
	UserID          flexString `json:"userId"`
	Content         string     `json:"content"`
	PostDate        string     `json:"postDate"`
	LikeCount       int        `json:"likeCount"`
	Liked           bool       `json:"liked"`
	IsUp            bool       `json:"isUp"`
	SubCommentCount int        `json:"subCommentCount"`
	ReplyTo         int64      `json:"replyTo"`
	ReplyToUserName string     `json:"replyToUserName"`
	IPLocation      string     `json:"ipLocation"`
	UserHeadImgs    struct {
		ThumbnailImageCdnURL string `json:"thumbnailImageCdnUrl"`
	} `json:"userHeadImgInfo"`
}

func commentsFromJSON(items []commentJSON) []Comment {
	out := make([]Comment, 0, len(items))
	for _, it := range items {
		text := strings.TrimSpace(it.Content)
		if text == "" {
			text = "[表情]"
		}
		out = append(out, Comment{
			ID:         it.CommentID,
			User:       plainText(it.UserName),
			UserID:     strings.TrimSpace(it.UserID.String()),
			Avatar:     cleanCover(it.UserHeadImgs.ThumbnailImageCdnURL),
			Text:       text,
			Date:       strings.TrimSpace(it.PostDate),
			Likes:      it.LikeCount,
			Liked:      it.Liked,
			IsUp:       it.IsUp,
			ReplyCount: it.SubCommentCount,
			ReplyTo:    plainText(it.ReplyToUserName),
			ReplyToID:  it.ReplyTo,
			IPLocation: strings.TrimSpace(it.IPLocation),
		})
	}
	return out
}

func parseCommentPage(raw []byte, page int) (CommentPage, error) {
	var env struct {
		Result       int           `json:"result"`
		TotalPage    int           `json:"totalPage"`
		RootComments []commentJSON `json:"rootComments"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return CommentPage{}, err
	}
	if env.Result != 0 {
		return CommentPage{}, errors.New("acfun: comments failed")
	}
	return CommentPage{Items: commentsFromJSON(env.RootComments), HasMore: page < env.TotalPage}, nil
}

// UserVideos lists a user's videos, newest first; page starts at 1.
func (c *Client) UserVideos(ctx context.Context, userID string, page int) (Page, error) {
	userID = strings.TrimSpace(userID)
	if !videoIDRe.MatchString(userID) {
		return Page{}, errors.New("acfun: invalid user id")
	}
	if page < 1 {
		page = 1
	}
	q := url.Values{
		"quickViewId": {"ac-space-video-list"},
		"reqID":       {"1"},
		"ajaxpipe":    {"1"},
		"type":        {"video"},
		"order":       {"newest"},
		"page":        {strconv.Itoa(page)},
		"pageSize":    {"20"},
	}
	raw, err := c.getJSON(ctx, "/u/"+userID, q)
	if err != nil {
		return Page{}, err
	}
	if i := bytes.Index(raw, fetchStreamMarker); i >= 0 {
		raw = raw[:i]
	}
	var env struct {
		HTML string `json:"html"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return Page{}, err
	}
	items := parseUserVideos(env.HTML)
	return Page{Items: items, HasMore: len(items) >= 20}, nil
}

var (
	userVideoRe      = regexp.MustCompile(`(?s)<a href="/v/ac(\d+)"[^>]*class="ac-space-video[^"]*"[^>]*>(.*?)</a>`)
	userVideoTitleRe = regexp.MustCompile(`<p class="title[^"]*" title="([^"]*)"`)
	userVideoImgRe   = regexp.MustCompile(`<img[^>]+src="([^"]+)"`)
	userVideoInfoRe  = regexp.MustCompile(`<p class="play-info">([^<]*)</p>`)
	userVideoDateRe  = regexp.MustCompile(`<p class="date">([^<]*)</p>`)
)

// parseUserVideos reads the video cards out of a space pagelet's HTML.
func parseUserVideos(html string) []Video {
	var out []Video
	seen := map[string]bool{}
	for _, m := range userVideoRe.FindAllStringSubmatch(html, -1) {
		id := m[1]
		block := m[2]
		if seen[id] {
			continue
		}
		title, cover, views := "", "", ""
		if t := userVideoTitleRe.FindStringSubmatch(block); len(t) > 1 {
			title = plainText(stdhtml.UnescapeString(t[1]))
		}
		if c := userVideoImgRe.FindStringSubmatch(block); len(c) > 1 {
			cover = cleanCover(stdhtml.UnescapeString(c[1]))
		}
		if s := userVideoInfoRe.FindStringSubmatch(block); len(s) > 1 {
			views = parseWatchCount(s[1])
		}
		date := ""
		if m := userVideoDateRe.FindStringSubmatch(block); len(m) > 1 {
			date = strings.ReplaceAll(strings.TrimSpace(m[1]), "/", "-")
		}
		if !videoIDRe.MatchString(id) || title == "" || cover == "" {
			continue
		}
		seen[id] = true
		out = append(out, Video{ID: id, Title: title, Cover: cover, Date: date, Views: views})
	}
	return out
}

// parseWatchCount reads the count out of "观看2608 • 弹幕15".
func parseWatchCount(s string) string {
	const mark = "观看"
	i := strings.Index(s, mark)
	if i < 0 {
		return ""
	}
	rest := strings.TrimSpace(s[i+len(mark):])
	if j := strings.IndexAny(rest, " •"); j > 0 {
		rest = rest[:j]
	}
	return strings.TrimSpace(rest)
}

// UserInfo reads a user's space header: nickname, avatar, counts and bio.
func (c *Client) UserInfo(ctx context.Context, userID string) (Profile, error) {
	userID = strings.TrimSpace(userID)
	if !videoIDRe.MatchString(userID) {
		return Profile{}, errors.New("acfun: invalid user id")
	}
	raw, err := c.getJSON(ctx, "/rest/pc-direct/user/userInfo", url.Values{"userId": {userID}})
	if err != nil {
		return Profile{}, err
	}
	var env struct {
		Result  int `json:"result"`
		Profile struct {
			UserID     flexString `json:"userId"`
			Name       string     `json:"name"`
			HeadURL    string     `json:"headUrl"`
			Followed   string     `json:"followed"`
			Following  string     `json:"following"`
			Signature  string     `json:"signature"`
			IPLocation string     `json:"ipLocation"`
		} `json:"profile"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return Profile{}, err
	}
	if env.Result != 0 {
		return Profile{}, errors.New("acfun: user info failed")
	}
	return Profile{
		ID:         strings.TrimSpace(env.Profile.UserID.String()),
		Name:       plainText(env.Profile.Name),
		Avatar:     cleanCover(env.Profile.HeadURL),
		Fans:       strings.TrimSpace(env.Profile.Followed),
		Following:  strings.TrimSpace(env.Profile.Following),
		Bio:        strings.TrimSpace(env.Profile.Signature),
		IPLocation: strings.TrimSpace(env.Profile.IPLocation),
	}, nil
}

// UserDynamics lists a UP's 动态, one page at a time; cursor is "" for the
// first page and the previous reply's cursor after that.
func (c *Client) UserDynamics(ctx context.Context, userID, cursor string) ([]UserDynamic, string, error) {
	userID = strings.TrimSpace(userID)
	if !videoIDRe.MatchString(userID) {
		return nil, "", errors.New("acfun: invalid user id")
	}
	raw, err := c.getJSON(ctx, "/u/"+userID+"/dynamics", url.Values{"pcursor": {cursor}})
	if err != nil {
		return nil, "", err
	}
	var env struct {
		Result   int    `json:"result"`
		Pcursor  string `json:"pcursor"`
		FeedList []struct {
			Caption      string `json:"caption"`
			CoverURL     string `json:"coverUrl"`
			PlayDuration string `json:"playDuration"`
			Time         string `json:"time"`
			ShareURL     string `json:"shareUrl"`
			ResourceType int    `json:"resourceType"`
			ArticleTitle string `json:"articleTitle"`
			ArticleBody  string `json:"articleBody"`
			Channel      struct {
				Name string `json:"name"`
			} `json:"channel"`
			Description string `json:"description"`
			Moment      struct {
				Text           string `json:"text"`
				ReplaceUbbText string `json:"replaceUbbText"`
				Imgs           []struct {
					OriginURL string `json:"originUrl"`
					URL       string `json:"url"`
				} `json:"imgs"`
			} `json:"moment"`
		} `json:"feedList"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, "", err
	}
	if env.Result != 0 {
		return nil, "", errors.New("acfun: dynamics failed")
	}
	out := make([]UserDynamic, 0, len(env.FeedList))
	for _, it := range env.FeedList {
		d := UserDynamic{Kind: it.ResourceType, Time: strings.TrimSpace(it.Time)}
		switch it.ResourceType {
		case 2:
			d.ID = firstGroup(acShareIDRe, it.ShareURL)
			d.Title = plainText(it.Caption)
			d.Cover = cleanCover(it.CoverURL)
			d.Duration = parseClock(it.PlayDuration)
			if !videoIDRe.MatchString(d.ID) || d.Title == "" {
				continue
			}
		case 3:
			d.ID = firstGroup(acArticleIDRe, it.ShareURL)
			if d.ID == "" {
				// Article shares come as /v/?ac=<id> like videos do.
				d.ID = firstGroup(acShareIDRe, it.ShareURL)
			}
			d.Title = plainText(it.ArticleTitle)
			d.Text = plainText(it.Description)
			d.Body = it.ArticleBody
			d.Channel = plainText(it.Channel.Name)
			d.Cover = cleanCover(it.CoverURL)
			if d.Title == "" {
				continue
			}
		case 10:
			// text keeps the UBB ([img], [at], [emot]) the feed renders inline;
			// replaceUbbText is its flattened form.
			d.Text = plainText(firstNonEmpty(it.Moment.Text, it.Moment.ReplaceUbbText))
			for _, img := range it.Moment.Imgs {
				if src := cleanCover(firstNonEmpty(img.OriginURL, img.URL)); src != "" {
					d.Images = append(d.Images, src)
				}
			}
			if len(d.Images) > 4 {
				d.Images = d.Images[:4]
			}
			d.Cover = cleanCover(it.CoverURL)
			if d.Text == "" && len(d.Images) == 0 {
				continue
			}
		default:
			// 番剧 and other resource kinds have no surface in this app.
			continue
		}
		out = append(out, d)
	}
	return out, strings.TrimSpace(env.Pcursor), nil
}

// FollowFeed is the signed-in user's 关注动态: the newest videos, articles and
// moments from the UPs they follow, newest first.
func (c *Client) FollowFeed(ctx context.Context, cursor string) ([]UserDynamic, string, error) {
	raw, err := c.getJSON(ctx, "/rest/pc-direct/feed/followFeedV2", url.Values{
		"pcursor":       {cursor},
		"count":         {"20"},
		"resourceTypes": {"0"},
	})
	if err != nil {
		return nil, "", err
	}
	var env struct {
		Result   int    `json:"result"`
		Pcursor  string `json:"pcursor"`
		FeedList []struct {
			Caption      string `json:"caption"`
			CoverURL     string `json:"coverUrl"`
			PlayDuration string `json:"playDuration"`
			Time         string `json:"time"`
			ShareURL     string `json:"shareUrl"`
			ResourceType int    `json:"resourceType"`
			ArticleTitle string `json:"articleTitle"`
			ArticleBody  string `json:"articleBody"`
			Channel      struct {
				Name string `json:"name"`
			} `json:"channel"`
			Description string `json:"description"`
			UserInfo    struct {
				ID      flexString `json:"href"`
				Name    string     `json:"name"`
				HeadURL string     `json:"headUrl"`
			} `json:"userInfo"`
			Moment struct {
				Text           string `json:"text"`
				ReplaceUbbText string `json:"replaceUbbText"`
				Imgs           []struct {
					OriginURL string `json:"originUrl"`
					URL       string `json:"url"`
				} `json:"imgs"`
			} `json:"moment"`
		} `json:"feedList"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, "", err
	}
	if env.Result != 0 {
		return nil, "", errors.New("acfun: followed feed failed")
	}
	out := make([]UserDynamic, 0, len(env.FeedList))
	for _, it := range env.FeedList {
		d := UserDynamic{
			Kind:     it.ResourceType,
			Time:     strings.TrimSpace(it.Time),
			UserID:   it.UserInfo.ID.String(),
			UserName: plainText(it.UserInfo.Name),
			Avatar:   cleanCover(it.UserInfo.HeadURL),
		}
		switch it.ResourceType {
		case 2:
			d.ID = firstGroup(acShareIDRe, it.ShareURL)
			d.Title = plainText(it.Caption)
			d.Cover = cleanCover(it.CoverURL)
			d.Duration = parseClock(it.PlayDuration)
			if !videoIDRe.MatchString(d.ID) || d.Title == "" {
				continue
			}
		case 3:
			d.ID = firstGroup(acArticleIDRe, it.ShareURL)
			if d.ID == "" {
				d.ID = firstGroup(acShareIDRe, it.ShareURL)
			}
			d.Title = plainText(it.ArticleTitle)
			d.Text = plainText(it.Description)
			d.Body = it.ArticleBody
			d.Channel = plainText(it.Channel.Name)
			d.Cover = cleanCover(it.CoverURL)
			if d.Title == "" {
				continue
			}
		case 10:
			d.Text = plainText(firstNonEmpty(it.Moment.Text, it.Moment.ReplaceUbbText))
			for _, img := range it.Moment.Imgs {
				if src := cleanCover(firstNonEmpty(img.OriginURL, img.URL)); src != "" {
					d.Images = append(d.Images, src)
				}
			}
			if len(d.Images) > 4 {
				d.Images = d.Images[:4]
			}
			d.Cover = cleanCover(it.CoverURL)
			if d.Text == "" && len(d.Images) == 0 {
				continue
			}
		default:
			continue
		}
		out = append(out, d)
	}
	return out, strings.TrimSpace(env.Pcursor), nil
}

// Favorites lists the videos in the account's first 收藏夹.
func (c *Client) Favorites(ctx context.Context) ([]Video, error) {
	raw, err := c.postForm(ctx, "/rest/pc-direct/favorite/folder/list", url.Values{})
	if err != nil {
		return nil, err
	}
	var folders struct {
		Result   int    `json:"result"`
		ErrorMsg string `json:"error_msg"`
		DataList []struct {
			FolderID flexString `json:"folderId"`
			Name     string     `json:"name"`
		} `json:"dataList"`
	}
	if err := json.Unmarshal(raw, &folders); err != nil {
		return nil, err
	}
	if folders.Result != 0 {
		return nil, resultError("favorite folders", folders.Result, folders.ErrorMsg)
	}
	if len(folders.DataList) == 0 {
		return nil, nil
	}
	raw, err = c.postForm(ctx, "/rest/pc-direct/favorite/resource/dougaList", url.Values{
		"folderId": {folders.DataList[0].FolderID.String()},
		"page":     {"1"},
		"perpage":  {"50"},
	})
	if err != nil {
		return nil, err
	}
	var env struct {
		Result       int    `json:"result"`
		ErrorMsg     string `json:"error_msg"`
		FavoriteList []struct {
			ContentID    flexString `json:"contentId"`
			ContentTitle string     `json:"contentTitle"`
			ContentImg   string     `json:"contentImg"`
			Duration     flexString `json:"duration"`
			UserName     string     `json:"userName"`
			Views        flexString `json:"views"`
			Status       int        `json:"status"`
		} `json:"favoriteList"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, err
	}
	if env.Result != 0 {
		return nil, resultError("favorite videos", env.Result, env.ErrorMsg)
	}
	out := make([]Video, 0, len(env.FavoriteList))
	for _, it := range env.FavoriteList {
		if !videoIDRe.MatchString(it.ContentID.String()) {
			continue
		}
		out = append(out, Video{
			ID:       it.ContentID.String(),
			Title:    stdhtml.UnescapeString(it.ContentTitle),
			Cover:    cleanCover(it.ContentImg),
			Author:   stdhtml.UnescapeString(it.UserName),
			Duration: time.Duration(countOf(it.Duration)) * time.Millisecond,
			Views:    it.Views.String(),
			// AcFun keeps deleted videos in the folder with status 1.
			Invalid: it.Status != 0 || it.ContentTitle == "",
		})
	}
	return out, nil
}

// FavoriteArticles reads the first favorite folder's articles. AcFun keeps
// them beside the videos but serves them from articleList.
func (c *Client) FavoriteArticles(ctx context.Context) ([]Article, error) {
	raw, err := c.postForm(ctx, "/rest/pc-direct/favorite/folder/list", url.Values{})
	if err != nil {
		return nil, err
	}
	var folders struct {
		Result   int    `json:"result"`
		ErrorMsg string `json:"error_msg"`
		DataList []struct {
			FolderID flexString `json:"folderId"`
		} `json:"dataList"`
	}
	if err := json.Unmarshal(raw, &folders); err != nil {
		return nil, err
	}
	if folders.Result != 0 {
		return nil, resultError("favorite folders", folders.Result, folders.ErrorMsg)
	}
	if len(folders.DataList) == 0 {
		return nil, nil
	}
	raw, err = c.postForm(ctx, "/rest/pc-direct/favorite/articleList", url.Values{
		"folderId": {folders.DataList[0].FolderID.String()},
		"page":     {"1"},
		"perpage":  {"50"},
	})
	if err != nil {
		return nil, err
	}
	var env struct {
		Result       int    `json:"result"`
		ErrorMsg     string `json:"error_msg"`
		FavoriteList []struct {
			ContentID    flexString `json:"contentId"`
			ContentTitle string     `json:"contentTitle"`
			ContentImg   string     `json:"contentImg"`
			UserName     string     `json:"userName"`
			UserID       flexString `json:"userId"`
			Views        flexString `json:"views"`
			Comments     flexString `json:"comments"`
			Status       int        `json:"status"`
			ChannelInfo  struct {
				ChannelName string `json:"channelName"`
			} `json:"channelInfo"`
		} `json:"favoriteList"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, err
	}
	if env.Result != 0 {
		return nil, resultError("favorite articles", env.Result, env.ErrorMsg)
	}
	out := make([]Article, 0, len(env.FavoriteList))
	for _, it := range env.FavoriteList {
		if !videoIDRe.MatchString(it.ContentID.String()) {
			continue
		}
		out = append(out, Article{
			ID:       it.ContentID.String(),
			Title:    stdhtml.UnescapeString(it.ContentTitle),
			Cover:    cleanCover(it.ContentImg),
			Author:   stdhtml.UnescapeString(it.UserName),
			AuthorID: it.UserID.String(),
			Channel:  it.ChannelInfo.ChannelName,
			Views:    it.Views.String(),
			Comments: it.Comments.String(),
			// status 1 marks a deleted article, as with the videos.
			Invalid: it.Status != 0 || it.ContentTitle == "",
		})
	}
	return out, nil
}

// FollowedShows lists the series the account follows (追剧), newest first.
func (c *Client) FollowedShows(ctx context.Context) ([]Theater, error) {
	raw, err := c.postForm(ctx, "/rest/pc-direct/favorite/bangumiList", url.Values{
		"page":    {"1"},
		"perpage": {"50"},
	})
	if err != nil {
		return nil, err
	}
	var env struct {
		Result       int    `json:"result"`
		ErrorMsg     string `json:"error_msg"`
		FavoriteList []struct {
			BangumiID flexString `json:"bangumiId"`
			Title     string     `json:"bangumiTitle"`
			Cover     string     `json:"coverImage"`
			Intro     string     `json:"bangumiDesc"`
			LastItem  string     `json:"lastUpdateItemName"`
			ItemCount flexString `json:"itemCount"`
			Stows     flexString `json:"stows"`
		} `json:"favoriteList"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, err
	}
	if env.Result != 0 {
		return nil, resultError("favorite bangumi", env.Result, env.ErrorMsg)
	}
	out := make([]Theater, 0, len(env.FavoriteList))
	for _, it := range env.FavoriteList {
		if !videoIDRe.MatchString(it.BangumiID.String()) || it.Title == "" {
			continue
		}
		out = append(out, Theater{
			ID:        it.BangumiID.String(),
			Title:     stdhtml.UnescapeString(it.Title),
			Cover:     cleanCover(it.Cover),
			Status:    it.LastItem,
			Followers: it.Stows.String(),
		})
	}
	return out, nil
}

// SetTheaterShow follows (追剧) or unfollows a 剧场 series. AcFun stores it
// as favorite resourceType 1, keyed by the bangumi id.
func (c *Client) SetTheaterShow(ctx context.Context, bangumiID string, on bool) error {
	bangumiID = strings.TrimSpace(bangumiID)
	if bangumiID == "" {
		return errors.New("acfun: invalid bangumi id")
	}
	var (
		raw []byte
		err error
	)
	if on {
		raw, err = c.postForm(ctx, "/rest/pc-direct/favorite", url.Values{
			"resourceId":   {bangumiID},
			"resourceType": {"1"},
		})
	} else {
		raw, err = c.postForm(ctx, "/rest/pc-direct/unFavorite", url.Values{
			"resourceIds":  {bangumiID},
			"resourceType": {"1"},
		})
	}
	if err != nil {
		return err
	}
	var env struct {
		Result   int    `json:"result"`
		ErrorMsg string `json:"error_msg"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return err
	}
	if env.Result != 0 {
		if env.ErrorMsg == "" {
			env.ErrorMsg = "追剧失败"
		}
		return errors.New("acfun: " + env.ErrorMsg)
	}
	return nil
}

// Notices are the signed-in account's unread message counts.
type Notices struct {
	Comments int // 评论
	Contents int // 内容通知
	Mentions int // @我的
	Likes    int // 评论点赞
	Reacts   int // 动态互动
	Gifts    int // 礼物
	System   int // 系统通知
}

// Unread reads the account's unread message counts.
func (c *Client) Unread(ctx context.Context) (Notices, error) {
	raw, err := c.getJSON(ctx, "/rest/pc-direct/clock/r", url.Values{})
	if err != nil {
		return Notices{}, err
	}
	var env struct {
		Result      int `json:"result"`
		UnReadCount struct {
			Comments int `json:"new_comment"`
			Contents int `json:"new_content_notify"`
			Mentions int `json:"at_notify"`
			Likes    int `json:"new_comment_like"`
			Reacts   int `json:"new_reaction"`
			Gifts    int `json:"new_gift"`
			System   int `json:"new_system_notify"`
		} `json:"unReadCount"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return Notices{}, err
	}
	if env.Result != 0 {
		return Notices{}, errors.New("acfun: unread failed")
	}
	n := env.UnReadCount
	return Notices{
		Comments: n.Comments,
		Contents: n.Contents,
		Mentions: n.Mentions,
		Likes:    n.Likes,
		Reacts:   n.Reacts,
		Gifts:    n.Gifts,
		System:   n.System,
	}, nil
}

// Message kinds of the message center's lists.
const (
	MessageComments = iota // 评论了我的投稿
	MessageMentions        // @我的
	MessageLikes           // 赞
	MessageNotices         // 站内公告
)

// Message is one entry of the message center, as its server-rendered list
// shows it. Comment and mention entries carry the comment they answer, so
// they can be replied to in place.
type Message struct {
	Name       string
	Avatar     string
	Time       string
	Intro      string // e.g. 评论了你的视频《…》
	Text       string // the comment, @ or notice body
	Title      string // the video or article title
	TargetID   string // ac id of that video or article
	TargetKind int    // 2 视频, 3 文章, 0 none
	CommentID  int64  // replyToCommentId, 0 when not replyable
}

// Messages reads one list of the message center. AcFun renders these lists
// server-side behind the ajaxpipe fragment API.
func (c *Client) Messages(ctx context.Context, kind int) ([]Message, error) {
	var u string
	switch kind {
	case MessageMentions:
		u = "https://message.acfun.cn/atmine"
	case MessageLikes:
		u = "https://message.acfun.cn/like"
	case MessageNotices:
		u = "https://message.acfun.cn/sysmsg"
	default:
		u = "https://message.acfun.cn/"
	}
	raw, err := c.getRaw(ctx, u+"?ajaxpipe=1&quickViewId=upCollageMain")
	if err != nil {
		return nil, err
	}
	if i := bytes.Index(raw, []byte(fetchStreamMarker)); i >= 0 {
		raw = raw[:i]
	}
	var env struct {
		HTML string `json:"html"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, errors.New("acfun: message list unreadable")
	}
	switch kind {
	case MessageLikes:
		return parseLikeMessages(env.HTML), nil
	case MessageNotices:
		return parseNoticeMessages(env.HTML), nil
	default:
		return parseCommentMessages(env.HTML), nil
	}
}

var (
	msgCommentBlockRe = regexp.MustCompile(`(?s)<ul class="comment-item">(.*?)</ul>`)
	msgLikeBlockRe    = regexp.MustCompile(`(?s)<ul class="like-item">(.*?)</ul>`)
	msgNoticeBlockRe  = regexp.MustCompile(`(?s)<div class="main-block-msg-item">(.*?)(?:<div class="main-block-msg-item">|$)`)
	msgAvatarRe       = regexp.MustCompile(`<img class="avatar" src="([^"]+)"`)
	msgNameRe         = regexp.MustCompile(`<a class="name"[^>]*>([^<]*)</a>`)
	msgTimeRe         = regexp.MustCompile(`<span class="time">([^<]*)</span>`)
	msgIntroRe        = regexp.MustCompile(`(?s)<div class="intro">(.*?)</div>`)
	msgIntroTitleRe   = regexp.MustCompile(`(?s)<div class="intro">.*?<a[^>]*>(.*?)</a>`)
	msgInnerRe        = regexp.MustCompile(`(?s)<div class="inner"[^>]*>(.*?)</div>`)
	msgReplyHrefRe    = regexp.MustCompile(`<a class="msg-reply" href="([^"]+)"`)
	msgLikedHrefRe    = regexp.MustCompile(`<a class="replied" href="([^"]+)"`)
	msgLikeIntroRe    = regexp.MustCompile(`(?s)<a class="name"[^>]*>[^<]*</a>\s*<span>([^<]*)</span>`)
	msgTargetRe       = regexp.MustCompile(`//www\.acfun\.cn/([va])/ac(\d+)`)
	msgNcidRe         = regexp.MustCompile(`#ncid=(\d+)`)
	msgNoticeTimeRe   = regexp.MustCompile(`<div class="msg-item-time">([^<]*)</div>`)
	msgNoticeTextRe   = regexp.MustCompile(`(?s)<div>\s*(.*?)\s*</div>`)
)

// parseCommentMessages reads 评论 / @我的 blocks.
func parseCommentMessages(page string) []Message {
	var out []Message
	for _, m := range msgCommentBlockRe.FindAllStringSubmatch(page, -1) {
		block := m[1]
		msg := Message{
			Name:   stdhtml.UnescapeString(firstGroup(msgNameRe, block)),
			Avatar: stdhtml.UnescapeString(firstGroup(msgAvatarRe, block)),
			Time:   firstGroup(msgTimeRe, block),
			Intro:  plainText(stdhtml.UnescapeString(firstGroup(msgIntroRe, block))),
			Text:   plainText(stdhtml.UnescapeString(firstGroup(msgInnerRe, block))),
			Title:  plainText(stdhtml.UnescapeString(firstGroup(msgIntroTitleRe, block))),
		}
		msg.Title = strings.Trim(msg.Title, "《》")
		if href := firstGroup(msgReplyHrefRe, block); href != "" {
			msg.TargetID, msg.TargetKind = messageTarget(href)
			msg.CommentID, _ = strconv.ParseInt(firstGroup(msgNcidRe, href), 10, 64)
		}
		if msg.Name == "" && msg.Text == "" {
			continue
		}
		out = append(out, msg)
	}
	return out
}

// parseLikeMessages reads the 赞 blocks; they carry no comment to reply to.
func parseLikeMessages(page string) []Message {
	var out []Message
	for _, m := range msgLikeBlockRe.FindAllStringSubmatch(page, -1) {
		block := m[1]
		msg := Message{
			Name:   stdhtml.UnescapeString(firstGroup(msgNameRe, block)),
			Avatar: stdhtml.UnescapeString(firstGroup(msgAvatarRe, block)),
			Time:   firstGroup(msgTimeRe, block),
			Intro:  plainText(stdhtml.UnescapeString(firstGroup(msgLikeIntroRe, block))),
			Title:  plainText(stdhtml.UnescapeString(firstGroup(msgInnerRe, block))),
		}
		msg.Title = strings.Trim(msg.Title, "《》")
		if href := firstGroup(msgLikedHrefRe, block); href != "" {
			msg.TargetID, msg.TargetKind = messageTarget(href)
		}
		if msg.Name == "" {
			continue
		}
		out = append(out, msg)
	}
	return out
}

// parseNoticeMessages reads the 站内公告 blocks.
func parseNoticeMessages(page string) []Message {
	var out []Message
	for _, m := range msgNoticeBlockRe.FindAllStringSubmatch(page, -1) {
		block := m[1]
		parts := msgNoticeTextRe.FindAllStringSubmatch(block, -1)
		msg := Message{Time: firstGroup(msgNoticeTimeRe, block)}
		if len(parts) > 0 {
			msg.Title = plainText(stdhtml.UnescapeString(parts[0][1]))
		}
		if len(parts) > 1 {
			msg.Text = plainText(stdhtml.UnescapeString(parts[1][1]))
		}
		if msg.Title == "" && msg.Text == "" {
			continue
		}
		out = append(out, msg)
	}
	return out
}

// messageTarget reads the video (2) or article (3) an href points at.
func messageTarget(href string) (string, int) {
	m := msgTargetRe.FindStringSubmatch(href)
	if len(m) < 3 {
		return "", 0
	}
	kind := 2
	if m[1] == "a" {
		kind = 3
	}
	return m[2], kind
}

// UserFollows lists who userID follows (kind "following") or its 粉丝
// ("followed"), ten per page, as the space page renders them.
func (c *Client) UserFollows(ctx context.Context, userID, kind string, page int) ([]UserBrief, error) {
	userID = strings.TrimSpace(userID)
	if !videoIDRe.MatchString(userID) {
		return nil, errors.New("acfun: invalid user id")
	}
	kn := strings.TrimSpace(kind)
	quick := "ac-space-following-user-list"
	if kn == "followed" {
		quick = "ac-space-followed-user-list"
	} else {
		kn = "following"
	}
	if page < 1 {
		page = 1
	}
	q := url.Values{
		"quickViewId": {quick},
		"ajaxpipe":    {"1"},
		"reqID":       {"1"},
		"type":        {kn},
		"page":        {strconv.Itoa(page)},
		"pageSize":    {"10"},
	}
	raw, err := c.getJSON(ctx, "/u/"+userID, q)
	if err != nil {
		return nil, err
	}
	if i := bytes.Index(raw, fetchStreamMarker); i >= 0 {
		raw = raw[:i]
	}
	var env struct {
		HTML string `json:"html"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, err
	}
	// "#following" vs "#followed": the widget HTML has one <li> per user.
	out := make([]UserBrief, 0, 10)
	for _, m := range acFollowBlockRe.FindAllStringSubmatch(env.HTML, -1) {
		block := m[1]
		am := acFollowAvatarRe.FindStringSubmatch(block)
		if len(am) < 3 {
			continue
		}
		b := UserBrief{
			ID:     am[1],
			Avatar: cleanCover(stdhtml.UnescapeString(am[2])),
			Name:   plainText(stdhtml.UnescapeString(firstGroup(acFollowNameRe, block))),
			Bio:    strings.Join(strings.Fields(plainText(stdhtml.UnescapeString(firstGroup(acFollowDescRe, block)))), " "),
		}
		for _, cm := range acFollowCountRe.FindAllStringSubmatch(block, -1) {
			switch cm[1] {
			case "关注":
				b.Following = strings.TrimSpace(cm[2])
			case "粉丝":
				b.Fans = strings.TrimSpace(cm[2])
			case "投稿":
				b.Videos = strings.TrimSpace(cm[2])
			}
		}
		if !videoIDRe.MatchString(b.ID) || b.Name == "" {
			continue
		}
		out = append(out, b)
	}
	return out, nil
}

// ArticleFeed lists the 文章 channel's newest entries, twenty at a time;
// cursor is "" for the first page and the previous reply's cursor after that.
func (c *Client) ArticleFeed(ctx context.Context, cursor string) ([]Article, string, error) {
	if strings.TrimSpace(cursor) == "" {
		cursor = "first_page"
	}
	raw, err := c.postForm(ctx, "/rest/pc-direct/article/feed", url.Values{
		"cursor":   {cursor},
		"limit":    {"20"},
		"sortType": {"lastCommentTime"},
	})
	if err != nil {
		return nil, "", err
	}
	var env struct {
		Result int    `json:"result"`
		Cursor string `json:"cursor"`
		Data   []struct {
			ArticleID   int64  `json:"articleId"`
			Title       string `json:"title"`
			CreateTime  int64  `json:"createTime"`
			UserID      int64  `json:"userId"`
			UserName    string `json:"userName"`
			Description string `json:"description"`
			RealmName   string `json:"realmName"`
			ViewCount   string `json:"formatViewCount"`
			CommentNum  string `json:"formatCommentCount"`
			CoverInfo   struct {
				Thumbnail string `json:"thumbnailImageCdnUrl"`
			} `json:"coverImgInfo"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, "", err
	}
	if env.Result != 0 {
		return nil, "", errors.New("acfun: article feed failed")
	}
	out := make([]Article, 0, len(env.Data))
	for _, it := range env.Data {
		a := Article{
			ID:       strconv.FormatInt(it.ArticleID, 10),
			Title:    plainText(it.Title),
			Cover:    cleanCover(it.CoverInfo.Thumbnail),
			Author:   plainText(it.UserName),
			AuthorID: strconv.FormatInt(it.UserID, 10),
			Channel:  plainText(it.RealmName),
			Desc:     plainText(it.Description),
			Views:    strings.TrimSpace(it.ViewCount),
			Comments: strings.TrimSpace(it.CommentNum),
		}
		if it.CreateTime > 0 {
			a.Time = time.UnixMilli(it.CreateTime).Format("2006-01-02")
		}
		if !videoIDRe.MatchString(a.ID) || a.Title == "" {
			continue
		}
		out = append(out, a)
	}
	return out, strings.TrimSpace(env.Cursor), nil
}

// Article reads one 文章's title, author, tags and HTML body.
func (c *Client) Article(ctx context.Context, articleID string) (Article, error) {
	articleID = strings.TrimSpace(articleID)
	if !videoIDRe.MatchString(articleID) {
		return Article{}, errors.New("acfun: invalid article id")
	}
	raw, err := c.getJSON(ctx, "/rest/pc-direct/article/info", url.Values{"articleId": {articleID}})
	if err == nil {
		var env struct {
			Result      int        `json:"result"`
			ArticleID   string     `json:"articleId"`
			Title       string     `json:"title"`
			Description string     `json:"description"`
			CreateTime  string     `json:"createTime"`
			CoverURL    string     `json:"coverUrl"`
			Views       string     `json:"formatViewCount"`
			Comments    string     `json:"formatCommentCount"`
			LikeCount   flexString `json:"likeCount"`
			StowCount   flexString `json:"stowCount"`
			BananaCount flexString `json:"bananaCount"`
			IsLike      bool       `json:"isLike"`
			IsFavorite  bool       `json:"isFavorite"`
			IsBananaed  bool       `json:"isThrowBanana"`
			Channel     struct {
				Name string `json:"name"`
			} `json:"channel"`
			Realm struct {
				Name string `json:"realmName"`
			} `json:"realm"`
			User struct {
				ID          string     `json:"id"`
				Name        string     `json:"name"`
				Head        string     `json:"headUrl"`
				Avatar      string     `json:"avatarImage"`
				IsFollowing bool       `json:"isFollowing"`
				FanCount    flexString `json:"fanCountValue"`
				Follows     flexString `json:"followingCountValue"`
				Posts       flexString `json:"contributeCountValue"`
			} `json:"user"`
			TagList []struct {
				Name string `json:"name"`
			} `json:"tagList"`
			Parts []struct {
				Content string `json:"content"`
			} `json:"parts"`
		}
		if err := json.Unmarshal(raw, &env); err == nil && env.Result == 0 {
			return articleFromJSON(env, articleID), nil
		}
	}
	// Fallback: scrape the SSR /a/ac{id} page. AcFun's article/info JSON
	// endpoint has been flaky since the 快手 migration.
	return c.articleFromSSR(ctx, articleID)
}

// articleFromJSON converts the /rest/pc-direct/article/info response into an
// Article. Split out so the SSR fallback (see below) can reuse the shaping.
func articleFromJSON(env struct {
	Result      int        `json:"result"`
	ArticleID   string     `json:"articleId"`
	Title       string     `json:"title"`
	Description string     `json:"description"`
	CreateTime  string     `json:"createTime"`
	CoverURL    string     `json:"coverUrl"`
	Views       string     `json:"formatViewCount"`
	Comments    string     `json:"formatCommentCount"`
	LikeCount   flexString `json:"likeCount"`
	StowCount   flexString `json:"stowCount"`
	BananaCount flexString `json:"bananaCount"`
	IsLike      bool       `json:"isLike"`
	IsFavorite  bool       `json:"isFavorite"`
	IsBananaed  bool       `json:"isThrowBanana"`
	Channel     struct {
		Name string `json:"name"`
	} `json:"channel"`
	Realm struct {
		Name string `json:"realmName"`
	} `json:"realm"`
	User struct {
		ID          string     `json:"id"`
		Name        string     `json:"name"`
		Head        string     `json:"headUrl"`
		Avatar      string     `json:"avatarImage"`
		IsFollowing bool       `json:"isFollowing"`
		FanCount    flexString `json:"fanCountValue"`
		Follows     flexString `json:"followingCountValue"`
		Posts       flexString `json:"contributeCountValue"`
	} `json:"user"`
	TagList []struct {
		Name string `json:"name"`
	} `json:"tagList"`
	Parts []struct {
		Content string `json:"content"`
	} `json:"parts"`
}, articleID string) Article {
	a := Article{
		ID:       firstNonEmpty(env.ArticleID, articleID),
		Title:    plainText(env.Title),
		Cover:    cleanCover(env.CoverURL),
		Author:   plainText(env.User.Name),
		AuthorID: env.User.ID,
		Avatar:   cleanCover(firstNonEmpty(env.User.Head, env.User.Avatar)),
		Time:     strings.TrimSpace(env.CreateTime),
		Channel:  plainText(firstNonEmpty(env.Channel.Name, env.Realm.Name)),
		Desc:     plainText(env.Description),
		Views:    strings.TrimSpace(env.Views),
		Comments: strings.TrimSpace(env.Comments),

		AuthorFollowing:   env.User.IsFollowing,
		AuthorFans:        env.User.FanCount.String(),
		AuthorFollowCount: env.User.Follows.String(),
		AuthorPosts:       env.User.Posts.String(),
		LikeCount:         countOf(env.LikeCount),
		StowCount:         countOf(env.StowCount),
		BananaCount:       countOf(env.BananaCount),
		Liked:             env.IsLike,
		Favorited:         env.IsFavorite,
		Bananaed:          env.IsBananaed,
	}
	for _, t := range env.TagList {
		if n := plainText(t.Name); n != "" {
			a.Tags = append(a.Tags, n)
		}
	}
	var body strings.Builder
	for _, p := range env.Parts {
		if s := strings.TrimSpace(p.Content); s != "" {
			if body.Len() > 0 {
				body.WriteString("\n")
			}
			body.WriteString(s)
		}
	}
	a.Body = body.String()
	return a
}

// articleFromSSR scrapes /a/ac{id} and extracts the embedded
// articleInfo = {...} JSON block when the JSON API is down.
func (c *Client) articleFromSSR(ctx context.Context, articleID string) (Article, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, BaseURL+"/a/ac"+articleID, nil)
	if err != nil {
		return Article{}, err
	}
	c.headers(req)
	resp, err := c.client().Do(req)
	if err != nil {
		return Article{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return Article{}, fmt.Errorf("acfun: article %s: %w", articleID, statusError(resp.StatusCode))
	}
	html, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return Article{}, err
	}
	prefix := []byte("articleInfo = ")
	start := bytes.Index(html, prefix)
	if start < 0 {
		return Article{}, errors.New("acfun: no article data on page")
	}
	start += len(prefix)
	// Walk braces to find the closing }.
	depth := 0
	inString, escaped := false, false
	end := -1
	for j := start; j < len(html); j++ {
		ch := html[j]
		if inString {
			if escaped {
				escaped = false
			} else if ch == '\\' {
				escaped = true
			} else if ch == '"' {
				inString = false
			}
			continue
		}
		switch ch {
		case '"':
			inString = true
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				end = j + 1
			}
		}
		if end > 0 {
			break
		}
	}
	if end < 0 {
		return Article{}, errors.New("acfun: truncated article data")
	}
	var info struct {
		Result    int    `json:"result"`
		ArticleID int64  `json:"articleId"`
		Title     string `json:"title"`
		Desc      string `json:"description"`
		Create    string `json:"createTime"`
		CoverURL  string `json:"coverUrl"`
		Views     string `json:"formatViewCount"`
		Comments  string `json:"formatCommentCount"`
		Likes     int64  `json:"likeCount"`
		Stows     int64  `json:"stowCount"`
		Bananas   int64  `json:"bananaCount"`
		// SSR serves channel either as one object or as an array of them, and
		// encoding/json drops both fields when two share a tag, so take the
		// raw value and read whichever shape it is below.
		Channel json.RawMessage `json:"channel"`
		User    struct {
			Href   string `json:"href"`
			Name   string `json:"name"`
			Avatar string `json:"avatarImage"`
			Head   string `json:"headUrl"`
		} `json:"user"`
		Parts []struct {
			Content string `json:"content"`
		} `json:"parts"`
	}
	if err := json.Unmarshal(html[start:end], &info); err != nil {
		return Article{}, err
	}
	chName := articleChannelName(info.Channel)
	a := Article{
		ID:          strconv.FormatInt(info.ArticleID, 10),
		Title:       plainText(info.Title),
		Cover:       cleanCover(info.CoverURL),
		Author:      plainText(info.User.Name),
		AuthorID:    authorIDFromHref(info.User.Href),
		Avatar:      cleanCover(firstNonEmpty(info.User.Head, info.User.Avatar)),
		Time:        strings.TrimSpace(info.Create),
		Channel:     plainText(chName),
		Desc:        plainText(info.Desc),
		Views:       strings.TrimSpace(info.Views),
		Comments:    strings.TrimSpace(info.Comments),
		LikeCount:   info.Likes,
		StowCount:   info.Stows,
		BananaCount: info.Bananas,
	}
	var body strings.Builder
	for _, p := range info.Parts {
		if s := strings.TrimSpace(p.Content); s != "" {
			if body.Len() > 0 {
				body.WriteString("\n")
			}
			body.WriteString(s)
		}
	}
	a.Body = body.String()
	return a, nil
}

// articleChannelName reads the channel name out of the two shapes AcFun's
// article SSR state uses: a single {"name": ...} object, or an array of them.
func articleChannelName(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var one struct {
		Name       string `json:"name"`
		ParentName string `json:"parentName"`
	}
	if json.Unmarshal(raw, &one) == nil {
		return firstNonEmpty(one.Name, one.ParentName)
	}
	var many []struct {
		Name       string `json:"name"`
		ParentName string `json:"parentName"`
	}
	if json.Unmarshal(raw, &many) == nil && len(many) > 0 {
		return firstNonEmpty(many[0].Name, many[0].ParentName)
	}
	return ""
}

// authorIDFromHref extracts the numeric uid from the various href shapes
// AcFun returns: "/u/123", a full URL ending in /u/123, or a bare "123".
func authorIDFromHref(href string) string {
	href = strings.TrimSpace(href)
	if i := strings.LastIndex(href, "/u/"); i >= 0 {
		href = href[i+3:]
	}
	href = strings.Trim(href, "/")
	if i := strings.IndexAny(href, "?#"); i >= 0 {
		href = href[:i]
	}
	return href
}

var (
	userArticleRe     = regexp.MustCompile(`(?s)<article class="ac-space-article[^"]*"[^>]*>(.*?)</article>`)
	userArticleLinkRe = regexp.MustCompile(`<a class="title line" href="/a/ac(\d+)"[^>]*title="([^"]*)"`)
	userArticleInfoRe = regexp.MustCompile(`发布于\s*([^<]*?)\s*/\s*([0-9]*)\s*条评论\s*/\s*([0-9]*)\s*人围观`)
)

// UserArticles lists the articles a UP published, newest first, as the article
// page's 最新投稿 rail shows them.
func (c *Client) UserArticles(ctx context.Context, userID string) ([]Article, error) {
	userID = strings.TrimSpace(userID)
	if !videoIDRe.MatchString(userID) {
		return nil, errors.New("acfun: invalid user id")
	}
	q := url.Values{
		"quickViewId": {"ac-space-article-list"},
		"reqID":       {"1"},
		"ajaxpipe":    {"1"},
		"type":        {"article"},
		"order":       {"newest"},
		"page":        {"1"},
		"pageSize":    {"12"},
	}
	raw, err := c.getJSON(ctx, "/u/"+userID, q)
	if err != nil {
		return nil, err
	}
	if i := bytes.Index(raw, fetchStreamMarker); i >= 0 {
		raw = raw[:i]
	}
	var env struct {
		HTML string `json:"html"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, err
	}
	out := make([]Article, 0, 12)
	for _, m := range userArticleRe.FindAllStringSubmatch(env.HTML, -1) {
		block := m[1]
		lm := userArticleLinkRe.FindStringSubmatch(block)
		if len(lm) < 3 {
			continue
		}
		a := Article{ID: lm[1], Title: plainText(stdhtml.UnescapeString(lm[2])), Author: userID}
		if im := userArticleInfoRe.FindStringSubmatch(block); len(im) > 3 {
			a.Time = strings.ReplaceAll(strings.TrimSpace(im[1]), "/", "-")
			a.Comments = strings.TrimSpace(im[2])
			a.Views = strings.TrimSpace(im[3])
		}
		if !videoIDRe.MatchString(a.ID) || a.Title == "" {
			continue
		}
		out = append(out, a)
	}
	return out, nil
}

// SetArticleLike likes or unlikes an article.
func (c *Client) SetArticleLike(ctx context.Context, articleID string, like bool) error {
	articleID = strings.TrimSpace(articleID)
	if !videoIDRe.MatchString(articleID) {
		return errors.New("acfun: invalid article id")
	}
	tok, err := c.interactToken(ctx)
	if err != nil {
		return err
	}
	action := "add"
	if !like {
		action = "delete"
	}
	raw, err := c.postFormURL(ctx, "https://kuaishouzt.com/rest/zt/interact/"+action, url.Values{
		"objectId":               {articleID},
		"objectType":             {"3"},
		"userId":                 {tok.userID},
		"acfun.midground.api_st": {tok.token},
		"kpn":                    {"ACFUN_APP"},
		"kpf":                    {"PC_WEB"},
		"subBiz":                 {"mainApp"},
		"interactType":           {"1"},
	})
	if err != nil {
		return err
	}
	var env struct {
		Result   int    `json:"result"`
		ErrorMsg string `json:"error_msg"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return err
	}
	if env.Result != 1 {
		if env.ErrorMsg == "" {
			env.ErrorMsg = "点赞失败"
		}
		return errors.New("acfun: " + env.ErrorMsg)
	}
	return nil
}

// SetArticleFavorite adds an article to, or removes it from, the favorites.
func (c *Client) SetArticleFavorite(ctx context.Context, articleID string, favorite bool) error {
	articleID = strings.TrimSpace(articleID)
	if !videoIDRe.MatchString(articleID) {
		return errors.New("acfun: invalid article id")
	}
	path, form := "/rest/pc-direct/favorite", url.Values{
		"resourceId":   {articleID},
		"resourceType": {"3"},
	}
	if !favorite {
		path = "/rest/pc-direct/unFavorite"
		form = url.Values{"resourceIds": {articleID}, "resourceType": {"3"}}
	}
	raw, err := c.postForm(ctx, path, form)
	if err != nil {
		return err
	}
	var env struct {
		Result   int    `json:"result"`
		ErrorMsg string `json:"error_msg"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return err
	}
	if env.Result != 0 {
		if env.ErrorMsg == "" {
			env.ErrorMsg = "收藏失败"
		}
		return errors.New("acfun: " + env.ErrorMsg)
	}
	return nil
}

// ThrowArticleBanana feeds count bananas to an article.
func (c *Client) ThrowArticleBanana(ctx context.Context, articleID string, count int) (int, error) {
	articleID = strings.TrimSpace(articleID)
	if !videoIDRe.MatchString(articleID) {
		return 0, errors.New("acfun: invalid article id")
	}
	if count <= 0 {
		count = 1
	}
	if count > maxBananasPerThrow {
		count = maxBananasPerThrow
	}
	raw, err := c.postForm(ctx, "/rest/pc-direct/banana/throwBanana", url.Values{
		"resourceId":   {articleID},
		"count":        {strconv.Itoa(count)},
		"resourceType": {"3"},
	})
	if err != nil {
		return 0, err
	}
	var env struct {
		Result   int    `json:"result"`
		ErrorMsg string `json:"error_msg"`
		ExtData  struct {
			BananaRealCount int `json:"bananaRealCount"`
		} `json:"extData"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return 0, err
	}
	if env.Result != 0 {
		if env.ErrorMsg == "" {
			env.ErrorMsg = "投蕉失败"
		}
		return 0, errors.New("acfun: " + env.ErrorMsg)
	}
	n := env.ExtData.BananaRealCount
	if n <= 0 {
		n = count
	}
	return n, nil
}

// EmoticonPack is the site's built-in emoticon pack name, as comments encode
// its images as [emot=acfun,<id>/].
const EmoticonPack = "acfun"

// Emotions maps the site's newer "acfun" emoticon ids to their image URLs, as
// comments encode them as [emot=acfun,<id>/].
func (c *Client) Emotions(ctx context.Context) (map[string]string, error) {
	raw, err := c.postForm(ctx, "/rest/pc-direct/emotion/getUserEmotion", url.Values{})
	if err != nil {
		return nil, err
	}
	var env struct {
		Result int `json:"result"`
		Packs  []struct {
			Emotions []struct {
				ID    flexString `json:"id"`
				Small struct {
					ThumbnailURL string `json:"thumbnailImageCdnUrl"`
					Thumbnail    struct {
						CdnURLs []struct {
							URL string `json:"url"`
						} `json:"cdnUrls"`
					} `json:"thumbnailImage"`
				} `json:"smallImageInfo"`
			} `json:"emotions"`
		} `json:"emotionPackageList"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, err
	}
	if env.Result != 0 {
		return nil, errors.New("acfun: emotions failed")
	}
	out := map[string]string{}
	for _, p := range env.Packs {
		for _, e := range p.Emotions {
			src := e.Small.ThumbnailURL
			if src == "" && len(e.Small.Thumbnail.CdnURLs) > 0 {
				src = e.Small.Thumbnail.CdnURLs[0].URL
			}
			id := strings.TrimSpace(e.ID.String())
			if id != "" && src != "" {
				out[id] = cleanCover(strings.Replace(src, "http://", "https://", 1))
			}
		}
	}
	return out, nil
}

var (
	acShareIDRe      = regexp.MustCompile(`[?&]ac=([0-9]+)`)
	acArticleIDRe    = regexp.MustCompile(`/a/ac([0-9]+)`)
	acFollowBlockRe  = regexp.MustCompile(`(?s)<li>(.*?)</li>`)
	acFollowAvatarRe = regexp.MustCompile(`(?s)<a href="/u/([0-9]+)"[^>]*class="name">\s*<img src="([^"]+)"`)
	acFollowNameRe   = regexp.MustCompile(`<a href="/u/[0-9]+"[^>]*class="name">([^<]+)</a>`)
	acFollowCountRe  = regexp.MustCompile(`(关注|粉丝|投稿)<span class="nums">([^<]*)</span>`)
	acFollowDescRe   = regexp.MustCompile(`(?s)<p class="desc">(.*?)</p>`)
)

// MonkeyVideos reads the 猴子推荐 picks off AcFun's homepage.
func (c *Client) MonkeyVideos(ctx context.Context) ([]Video, error) {
	raw, err := c.getRaw(ctx, BaseURL+"/")
	if err != nil {
		return nil, err
	}
	s := strings.ReplaceAll(string(raw), `\"`, `"`)
	s = strings.ReplaceAll(s, `\/`, `/`)
	parts := strings.Split(s, `<div class="monkey-video log-item"`)
	out := make([]Video, 0, len(parts)-1)
	for _, part := range parts[1:] {
		id := firstGroup(monkeyIDRe, part)
		title := stdhtml.UnescapeString(firstGroup(monkeyTitleRe, part))
		cover := stdhtml.UnescapeString(firstGroup(monkeyCoverRe, part))
		author := stdhtml.UnescapeString(firstGroup(monkeyAuthorRe, part))
		if !videoIDRe.MatchString(id) || title == "" || cover == "" {
			continue
		}
		out = append(out, Video{
			ID:       id,
			Title:    title,
			Cover:    cleanCover(cover),
			Author:   author,
			Duration: parseClock(firstGroup(monkeyTimeRe, part)),
			Views:    parseWatchCount(firstGroup(monkeyClickRe, part)),
		})
	}
	return out, nil
}

// BananaItem is one entry of the 香蕉榜: a video (Kind 2) or an article
// (Kind 3), with the bananas it collected in the period.
type BananaItem struct {
	Kind     int
	ID       string
	Title    string
	Cover    string
	Author   string
	AuthorID string
	Views    string
	Bananas  int64
	Duration time.Duration
	Date     string
}

// BananaRank lists the 香蕉榜 of a period. AcFun ranks videos for it directly;
// the article ranking it serves is the 文章 channel's rank list, which is what
// kind 3 reads (and the caller re-sorts by bananas, as the site does not).
func (c *Client) BananaRank(ctx context.Context, kind int, period RankPeriod) ([]BananaItem, error) {
	switch period {
	case RankDay, RankThreeDays, RankWeek:
	default:
		period = RankDay
	}
	path := "/rest/pc-direct/rank/banana"
	q := url.Values{"rankPeriod": {string(period)}, "rankLimit": {"50"}}
	if kind == 3 {
		path = "/rest/pc-direct/rank/channel"
		q.Set("channelId", "63") // 文章
	}
	raw, err := c.getJSON(ctx, path, q)
	if err != nil {
		return nil, err
	}
	var env struct {
		Result   int `json:"result"`
		RankList []struct {
			ContentType   int        `json:"contentType"`
			ContentID     flexString `json:"contentId"`
			ResourceID    flexString `json:"resourceId"`
			DougaID       flexString `json:"dougaId"`
			ContentTitle  string     `json:"contentTitle"`
			VideoCover    string     `json:"videoCover"`
			CoverURL      string     `json:"coverUrl"`
			UserName      string     `json:"userName"`
			UserID        flexString `json:"userId"`
			AuthorID      flexString `json:"authorId"`
			Duration      int64      `json:"duration"`
			ViewCount     flexString `json:"viewCount"`
			ViewCountShow string     `json:"viewCountShow"`
			BananaCount   flexString `json:"bananaCount"`
			Contribute    int64      `json:"contributeTime"`
		} `json:"rankList"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, err
	}
	if env.Result != 0 {
		return nil, errors.New("acfun: banana rank failed")
	}
	out := make([]BananaItem, 0, len(env.RankList))
	seen := map[string]bool{}
	for _, it := range env.RankList {
		kind := it.ContentType
		if kind != 2 && kind != 3 {
			continue
		}
		id := firstNonEmpty(it.ResourceID.String(), it.ContentID.String(), it.DougaID.String())
		id = strings.TrimSpace(id)
		title := plainText(it.ContentTitle)
		cover := cleanCover(it.VideoCover)
		if cover == "" {
			cover = cleanCover(it.CoverURL)
		}
		authorID := firstNonEmpty(it.AuthorID.String(), it.UserID.String())
		views := strings.TrimSpace(it.ViewCountShow)
		if views == "" {
			views = formatCount(countOf(it.ViewCount))
		}
		if !videoIDRe.MatchString(id) || title == "" || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, BananaItem{
			Kind:     kind,
			ID:       id,
			Title:    title,
			Cover:    cover,
			Author:   plainText(it.UserName),
			AuthorID: authorID,
			Views:    views,
			Bananas:  countOf(it.BananaCount),
			Duration: time.Duration(it.Duration) * time.Millisecond,
			Date:     dateOfMillis(it.Contribute),
		})
	}
	return out, nil
}

var (
	monkeyIDRe     = regexp.MustCompile(`data-mediaid="(\d+)"`)
	monkeyTitleRe  = regexp.MustCompile(`data-title="([^"]*)"`)
	monkeyCoverRe  = regexp.MustCompile(`<img src="([^"]+)"`)
	monkeyAuthorRe = regexp.MustCompile(`class="monkey-up-name[^"]*"[^>]*title="([^"]*)"`)
	monkeyTimeRe   = regexp.MustCompile(`<span class="video-time">([^<]*)</span>`)
	monkeyClickRe  = regexp.MustCompile(`点击:([0-9.万]+)`)
)

// LiveRooms reads the rooms listed on AcFun's live homepage.
func (c *Client) LiveRooms(ctx context.Context) ([]LiveRoom, error) {
	raw, err := c.getRaw(ctx, LiveURL+"/")
	if err != nil {
		return nil, err
	}
	obj, err := jsonObjectAfter(raw, "__INITIAL_STATE__")
	if err != nil {
		return nil, err
	}
	var st struct {
		LiveList []struct {
			LiveID            string      `json:"liveId"`
			Title             string      `json:"title"`
			CoverUrls         []string    `json:"coverUrls"`
			FormatOnlineCount string      `json:"formatOnlineCount"`
			AuthorID          json.Number `json:"authorId"`
			User              struct {
				Name string `json:"name"`
			} `json:"user"`
		} `json:"liveList"`
	}
	if err := json.Unmarshal(obj, &st); err != nil {
		return nil, err
	}
	out := make([]LiveRoom, 0, len(st.LiveList))
	for _, it := range st.LiveList {
		if it.LiveID == "" || it.Title == "" {
			continue
		}
		cover := ""
		if len(it.CoverUrls) > 0 {
			cover = cleanCover(it.CoverUrls[0])
		}
		out = append(out, LiveRoom{
			ID:       it.LiveID,
			Title:    plainText(it.Title),
			Cover:    cover,
			User:     plainText(it.User.Name),
			Online:   it.FormatOnlineCount,
			AuthorID: it.AuthorID.String(),
		})
	}
	return out, nil
}

// FollowedLiveRooms lists the hosts the account follows who are streaming now.
func (c *Client) FollowedLiveRooms(ctx context.Context) ([]LiveRoom, error) {
	raw, err := c.postFormURL(ctx, "https://www.acfun.cn/rest/pc-direct/live/followLiveUsers", url.Values{})
	if err != nil {
		return nil, err
	}
	var env struct {
		Result    int    `json:"result"`
		ErrorMsg  string `json:"error_msg"`
		LiveUsers []struct {
			LiveID    string     `json:"liveId"`
			Title     string     `json:"title"`
			CoverURLs []string   `json:"coverUrls"`
			Online    string     `json:"formatOnlineCount"`
			AuthorID  flexString `json:"authorId"`
			Href      flexString `json:"href"`
			User      struct {
				Name string `json:"name"`
			} `json:"user"`
		} `json:"liveUsers"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, err
	}
	if env.Result != 0 {
		msg := firstNonEmpty(env.ErrorMsg, "加载关注直播失败")
		return nil, errors.New("acfun: " + msg)
	}
	out := make([]LiveRoom, 0, len(env.LiveUsers))
	for _, it := range env.LiveUsers {
		if it.LiveID == "" || it.Title == "" {
			continue
		}
		cover := ""
		if len(it.CoverURLs) > 0 {
			cover = cleanCover(it.CoverURLs[0])
		}
		authorID := it.AuthorID.String()
		if authorID == "" {
			authorID = it.Href.String()
		}
		out = append(out, LiveRoom{
			ID:       it.LiveID,
			Title:    plainText(it.Title),
			Cover:    cover,
			User:     plainText(it.User.Name),
			Online:   it.Online,
			AuthorID: authorID,
		})
	}
	return out, nil
}

// LivePlay resolves a live room's pull address. AcFun's rooms are Kuaishou
// streams: an anonymous visitor token gates startPlay, whose manifest lists
// FLV renditions; the media proxy serves those as HLS to the in-app player.
func (c *Client) LivePlay(ctx context.Context, authorID string) (Play, error) {
	authorID = strings.TrimSpace(authorID)
	if !videoIDRe.MatchString(authorID) {
		return Play{}, errors.New("acfun: invalid live author id")
	}
	did := newLiveDID()
	userID, tokenName, token, err := c.liveToken(ctx, did)
	if err != nil {
		return Play{}, err
	}
	q := url.Values{}
	q.Set("subBiz", "mainApp")
	q.Set("kpn", "ACFUN_APP")
	q.Set("kpf", "PC_WEB")
	q.Set("userId", userID)
	q.Set("did", did)
	q.Set(tokenName, token)
	form := url.Values{}
	form.Set("authorId", authorID)
	form.Set("pullStreamType", "FLV")
	raw, err := c.livePost(ctx, "https://api.kuaishouzt.com/rest/zt/live/web/startPlay", q, form, did)
	if err != nil {
		return Play{}, err
	}
	var sp struct {
		Result   int    `json:"result"`
		ErrorMsg string `json:"error_msg"`
		Data     struct {
			VideoPlayRes string `json:"videoPlayRes"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &sp); err != nil {
		return Play{}, err
	}
	if sp.Result != 1 {
		if sp.Result == 129004 {
			return Play{}, errors.New("acfun: 主播已下播")
		}
		msg := strings.TrimSpace(sp.ErrorMsg)
		if msg == "" {
			msg = "直播地址解析失败"
		}
		return Play{}, fmt.Errorf("acfun: %s (%d)", msg, sp.Result)
	}
	var manifest struct {
		LiveAdaptiveManifest []struct {
			AdaptationSet struct {
				Representation []struct {
					URL           string `json:"url"`
					Bitrate       int    `json:"bitrate"`
					Name          string `json:"name"`
					DefaultSelect bool   `json:"defaultSelect"`
				} `json:"representation"`
			} `json:"adaptationSet"`
		} `json:"liveAdaptiveManifest"`
	}
	if err := json.Unmarshal([]byte(sp.Data.VideoPlayRes), &manifest); err != nil {
		return Play{}, err
	}
	var sources []Source
	best := Play{}
	bestBitrate := -1
	bestDefault := false
	bestLabel := ""
	for _, m := range manifest.LiveAdaptiveManifest {
		for _, r := range m.AdaptationSet.Representation {
			u, ok := validMediaURL(r.URL)
			if !ok {
				continue
			}
			label := strings.TrimSpace(r.Name)
			if label == "" {
				if r.Bitrate > 0 {
					label = fmt.Sprintf("%dK", r.Bitrate/1000)
				} else {
					label = "默认"
				}
			}
			sources = append(sources, Source{Label: label, URL: u, Bitrate: r.Bitrate})
			better := best.URL == "" || (r.DefaultSelect && !bestDefault) ||
				(r.DefaultSelect == bestDefault && r.Bitrate > bestBitrate)
			if better {
				best = Play{URL: u}
				bestBitrate, bestDefault, bestLabel = r.Bitrate, r.DefaultSelect, label
			}
		}
	}
	if best.URL == "" {
		return Play{}, errors.New("acfun: no live address")
	}
	sort.SliceStable(sources, func(i, j int) bool { return sources[i].Bitrate > sources[j].Bitrate })
	best.Quality, best.Sources = bestLabel, sources
	return best, nil
}

// liveToken signs in anonymously: startPlay needs a token bound to the same
// device id, and a visitor is enough to watch.
func (c *Client) liveToken(ctx context.Context, did string) (userID, tokenName, token string, err error) {
	form := url.Values{}
	form.Set("sid", "acfun.api.visitor")
	raw, err := c.livePost(ctx, "https://id.app.acfun.cn/rest/app/visitor/login", nil, form, did)
	if err != nil {
		return "", "", "", err
	}
	var tok struct {
		Result int         `json:"result"`
		UserID json.Number `json:"userId"`
		Token  string      `json:"acfun.api.visitor_st"`
	}
	if err := json.Unmarshal(raw, &tok); err != nil {
		return "", "", "", err
	}
	if tok.Result != 0 || tok.Token == "" || tok.UserID.String() == "" {
		return "", "", "", fmt.Errorf("acfun: live token result %d", tok.Result)
	}
	return tok.UserID.String(), "acfun.api.visitor_st", tok.Token, nil
}

func (c *Client) livePost(ctx context.Context, endpoint string, query, form url.Values, did string) ([]byte, error) {
	if len(query) > 0 {
		endpoint += "?" + query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0 Safari/537.36")
	req.Header.Set("Accept", "application/json, text/plain, */*")
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", LiveURL)
	req.Header.Set("Referer", LiveURL+"/")
	req.Header.Set("Cookie", c.cookieHeaderWith(did))
	resp, err := c.client().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("acfun: live: %w", statusError(resp.StatusCode))
	}
	return io.ReadAll(io.LimitReader(resp.Body, 4<<20))
}

func newLiveDID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("web_%d", time.Now().UnixNano())
	}
	return "web_" + hex.EncodeToString(b[:])
}

// Theaters lists AcFun's 剧场 catalog, 42 series per page. kind is the type
// filter id: 60 all, 61 番剧, 62 电视剧, 63 真人短剧, 64 漫剧, 65 AI剧.
func (c *Client) Theaters(ctx context.Context, kind string, page int) ([]Theater, error) {
	if page < 1 {
		page = 1
	}
	kind = strings.TrimSpace(kind)
	if !videoIDRe.MatchString(kind) {
		kind = "60"
	}
	q := url.Values{}
	if page > 1 {
		// Later pages come from the page's bigPipe endpoint, which renders
		// just the list widget.
		q.Set("filters", kind)
		q.Set("pageNum", strconv.Itoa(page))
		q.Set("quickViewId", "bangumiList")
		q.Set("ajaxpipe", "1")
		q.Set("reqID", "1")
	} else if kind != "60" {
		q.Set("filters", kind)
	}
	raw, err := c.getJSON(ctx, "/bangumilist", q)
	if err != nil {
		return nil, err
	}
	html := string(raw)
	if page > 1 {
		body := raw
		if i := bytes.Index(body, []byte("/*<!-- fetch-stream -->*/")); i >= 0 {
			body = body[:i]
		}
		var env struct {
			HTML string `json:"html"`
		}
		if json.Unmarshal(body, &env) == nil && env.HTML != "" {
			html = env.HTML
		}
	}
	out := make([]Theater, 0, 48)
	for _, m := range theaterItemRe.FindAllStringSubmatch(html, -1) {
		id, block := m[1], m[2]
		title := stdhtml.UnescapeString(firstGroup(theaterTitleRe, block))
		cover := stdhtml.UnescapeString(firstGroup(theaterCoverRe, block))
		if !videoIDRe.MatchString(id) || title == "" || cover == "" {
			continue
		}
		out = append(out, Theater{
			ID:        id,
			Title:     title,
			Cover:     cleanCover(cover),
			Status:    stdhtml.UnescapeString(firstGroup(theaterStatusRe, block)),
			Followers: firstGroup(theaterFansRe, block),
		})
	}
	return out, nil
}

var (
	theaterItemRe   = regexp.MustCompile(`(?s)<li class="ac-mod-li"[^>]*data-aid="(\d+)"[^>]*>(.*?)</li>`)
	theaterTitleRe  = regexp.MustCompile(`<div class="ac-mod-title" title="([^"]*)"`)
	theaterCoverRe  = regexp.MustCompile(`<img src="([^"]+)" class="ac-mod-cover"`)
	theaterStatusRe = regexp.MustCompile(`<em>([^<]*)</em>`)
	theaterFansRe   = regexp.MustCompile(`class="ac-mod-cover-stats[^"]*">([^<]*)<`)
)

// TheaterSeries reads a 剧场 series page: its header and full episode list.
func (c *Client) TheaterSeries(ctx context.Context, bangumiID string) (TheaterSeries, error) {
	bangumiID = strings.TrimSpace(bangumiID)
	if !videoIDRe.MatchString(bangumiID) {
		return TheaterSeries{}, errors.New("acfun: invalid bangumi id")
	}
	raw, err := c.getBrowserHTML(ctx, BaseURL+"/bangumi/aa"+bangumiID)
	if err != nil {
		return TheaterSeries{}, err
	}
	obj, err := jsonObjectAfter(raw, "window.pageInfo = window.bangumiData")
	if err != nil {
		return TheaterSeries{}, err
	}
	var data struct {
		BangumiID          flexString `json:"bangumiId"`
		BangumiTitle       string     `json:"bangumiTitle"`
		BangumiIntro       string     `json:"bangumiIntro"`
		BangumiCoverImageV string     `json:"bangumiCoverImageV"`
		Image              string     `json:"image"`
		MKey               string     `json:"mkey"`
	}
	if err := json.Unmarshal(obj, &data); err != nil {
		return TheaterSeries{}, err
	}
	out := TheaterSeries{
		ID:    strings.TrimSpace(data.BangumiID.String()),
		Title: plainText(data.BangumiTitle),
		Intro: strings.TrimSpace(data.BangumiIntro),
		Cover: cleanCover(firstNonEmpty(data.BangumiCoverImageV, data.Image)),
		MKey:  data.MKey,
	}
	listObj, err := jsonObjectAfter(raw, "window.bangumiList")
	if err != nil {
		return TheaterSeries{}, err
	}
	var list struct {
		Items []struct {
			ItemID      int64  `json:"itemId"`
			VideoID     int64  `json:"videoId"`
			Title       string `json:"title"`
			EpisodeName string `json:"episodeName"`
		} `json:"items"`
	}
	if err := json.Unmarshal(listObj, &list); err != nil {
		return TheaterSeries{}, err
	}
	for _, it := range list.Items {
		if it.VideoID == 0 {
			continue
		}
		out.Episodes = append(out.Episodes, TheaterEpisode{
			ItemID:  strconv.FormatInt(it.ItemID, 10),
			VideoID: strconv.FormatInt(it.VideoID, 10),
			Title:   strings.TrimSpace(it.Title),
			Name:    strings.TrimSpace(it.EpisodeName),
		})
	}
	return out, nil
}

// TheaterPlay resolves one episode's HLS address through the play-info API.
func (c *Client) TheaterPlay(ctx context.Context, videoID, bangumiID, mkey string) (Play, error) {
	videoID = strings.TrimSpace(videoID)
	if !videoIDRe.MatchString(videoID) {
		return Play{}, errors.New("acfun: invalid video id")
	}
	raw, err := c.getJSON(ctx, "/rest/pc-direct/play/playInfo/ksPlayJson", url.Values{
		"videoId":      {videoID},
		"mkey":         {mkey},
		"resourceId":   {bangumiID},
		"resourceType": {"1"},
	})
	if err != nil {
		return Play{}, err
	}
	var env struct {
		Result   int    `json:"result"`
		ErrorMsg string `json:"error_msg"`
		PlayInfo struct {
			KsPlayJson     string `json:"ksPlayJson"`
			KsPlayJsonHevc string `json:"ksPlayJsonHevc"`
		} `json:"playInfo"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return Play{}, err
	}
	if env.Result != 0 {
		if env.ErrorMsg == "" {
			env.ErrorMsg = "播放地址解析失败"
		}
		return Play{}, errors.New("acfun: " + env.ErrorMsg)
	}
	ks := env.PlayInfo.KsPlayJson
	if strings.TrimSpace(ks) == "" {
		ks = env.PlayInfo.KsPlayJsonHevc
	}
	var parsed ksPlay
	if err := json.Unmarshal([]byte(ks), &parsed); err != nil {
		return Play{}, err
	}
	link, quality := pickStream(parsed.AdaptationSet)
	if _, ok := validMediaURL(link); !ok {
		return Play{}, errors.New("acfun: no play address")
	}
	return Play{URL: link, Quality: quality, VideoID: videoID, Sources: streamSources(parsed.AdaptationSet)}, nil
}

// BangumiEpisodeInfo scrapes the bangumi series page (with real-browser
// headers so AcFun serves the window.bangumiData blob) and returns the
// metadata for a specific episode identified by videoID.  Regular Play()
// won't work here because bangumi episodes don't have standalone /v/ac
// pages — they only exist inside the bangumi container.
func (c *Client) BangumiEpisodeInfo(ctx context.Context, bangumiID, videoID string) (Play, error) {
	bangumiID = strings.TrimSpace(bangumiID)
	videoID = strings.TrimSpace(videoID)
	if bangumiID == "" || videoID == "" {
		return Play{}, errors.New("acfun: bangumiID and videoID are both required")
	}
	if !videoIDRe.MatchString(bangumiID) || !videoIDRe.MatchString(videoID) {
		return Play{}, errors.New("acfun: invalid bangumi or video id")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, BaseURL+"/bangumi/aa"+bangumiID, nil)
	if err != nil {
		return Play{}, err
	}
	c.browserHeaders(req)
	resp, err := c.client().Do(req)
	if err != nil {
		return Play{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return Play{}, fmt.Errorf("acfun: bangumi page: %w", statusError(resp.StatusCode))
	}
	html, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if err != nil {
		return Play{}, err
	}

	// Parse bangumiData (the current-episode window variable that carries
	// full counters: playCount, commentCount, stowCount, bananaCount,
	// isLike, isFavorite, isThrowBanana, etc.).
	bangumiDataPrefix := []byte("window.pageInfo = window.bangumiData = ")
	start := bytes.Index(html, bangumiDataPrefix)
	if start < 0 {
		return Play{}, errors.New("acfun: bangumi page did not include bangumiData (anti-bot?)")
	}
	start += len(bangumiDataPrefix)
	depth, inString, escaped, end := 0, false, false, -1
	for j := start; j < len(html); j++ {
		ch := html[j]
		if escaped {
			escaped = false
			continue
		}
		if ch == '\\' {
			escaped = true
			continue
		}
		if ch == '"' {
			inString = !inString
			continue
		}
		if inString {
			continue
		}
		switch ch {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				end = j + 1
			}
		}
		if end > 0 {
			break
		}
	}
	if end < 0 {
		return Play{}, errors.New("acfun: truncated bangumi data")
	}
	var raw struct {
		VideoID       flexString      `json:"videoId"`
		ItemID        flexString      `json:"itemId"`
		Title         string          `json:"title"`
		EpisodeName   string          `json:"episodeName"`
		BangumiTitle  string          `json:"bangumiTitle"`
		Introduction  string          `json:"introduction"`
		BangumiIntro  string          `json:"bangumiIntro"`
		BangumiStyles []acfunTag      `json:"bangumiStyleList"`
		HotTags       json.RawMessage `json:"hotTags"`
		PlayCount     flexString      `json:"playCount"`
		CommentCount  int             `json:"commentCount"`
		StowCount     flexString      `json:"stowCount"`
		BananaCount   flexString      `json:"bananaCount"`
		IsLike        bool            `json:"isLike"`
		IsFavorite    bool            `json:"isFavorite"`
		IsThrowBanana bool            `json:"isThrowBanana"`
		Online        flexString      `json:"online"`
		// bangumi-series level counters — these are what AcFun's web UI
		// shows on the theater page; per-episode like/banana counters are
		// absent or tiny, so prefer the series-level values.
		BangumiLikeCount   flexString `json:"bangumiLikeCount"`
		BangumiBananaCount flexString `json:"bangumiBananaCount"`
		BangumiIsLike      bool       `json:"bangumiIsLike"`
		CurrentVideoInfo   struct {
			UploadTime       flexString `json:"uploadTime"`
			DanmakuCountShow flexString `json:"danmakuCountShow"`
		} `json:"currentVideoInfo"`
	}
	if err := json.Unmarshal(html[start:end], &raw); err != nil {
		return Play{}, err
	}

	// Prefer bangumi-series banana/like counters over per-episode ones,
	// because AcFun exposes per-episode values sparsely or with tiny
	// numbers while bangumiBananaCount / bangumiLikeCount are the
	// always-populated totals the web theater UI shows.
	bananaCount := countOf(raw.BananaCount)
	if v := countOf(raw.BangumiBananaCount); v > bananaCount {
		bananaCount = v
	}
	likeCount := countOf(raw.BangumiLikeCount)
	isLike := raw.BangumiIsLike

	// If the bangumiData's current video id doesn't match, we still have
	// what we need because bangumiData always mirrors the latest-played
	// episode's counters; callers only use this Play for metadata, not URL.
	tags := tagNames(raw.BangumiStyles)
	if len(tags) == 0 {
		tags = hotTagNames(raw.HotTags)
	}
	return Play{
		Title:        firstNonEmpty(strings.TrimSpace(raw.EpisodeName), strings.TrimSpace(raw.Title)),
		Description:  plainText(firstNonEmpty(raw.BangumiIntro, raw.Introduction)),
		Tags:         tags,
		VideoID:      strings.TrimSpace(raw.VideoID.String()),
		Views:        countOf(raw.PlayCount),
		Danmakus:     countOf(raw.CurrentVideoInfo.DanmakuCountShow),
		CommentCount: raw.CommentCount,
		Favorites:    countOf(raw.StowCount),
		Likes:        likeCount,
		Bananas:      bananaCount,
		Liked:        isLike,
		Collected:    raw.IsFavorite,
		Bananaed:     raw.IsThrowBanana,
		UploadTime:   strings.TrimSpace(raw.CurrentVideoInfo.UploadTime.String()),
	}, nil
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

// jsonObjectAfter finds marker and returns the JSON object that follows it.
func jsonObjectAfter(data []byte, marker string) ([]byte, error) {
	i := bytes.Index(data, []byte(marker))
	if i < 0 {
		return nil, errors.New("acfun: data not found")
	}
	j := bytes.IndexByte(data[i:], '{')
	if j < 0 {
		return nil, errors.New("acfun: data not found")
	}
	start := i + j
	depth := 0
	inStr, esc := false, false
	for k := start; k < len(data); k++ {
		switch {
		case inStr:
			if esc {
				esc = false
			} else if data[k] == '\\' {
				esc = true
			} else if data[k] == '"' {
				inStr = false
			}
		case data[k] == '"':
			inStr = true
		case data[k] == '{':
			depth++
		case data[k] == '}':
			depth--
			if depth == 0 {
				return data[start : k+1], nil
			}
		}
	}
	return nil, errors.New("acfun: bad json")
}

func firstGroup(re *regexp.Regexp, s string) string {
	if m := re.FindStringSubmatch(s); len(m) > 1 {
		return strings.TrimSpace(m[1])
	}
	return ""
}

// Follow follows or unfollows a user; AcFun's action is 1 for follow, 2 for
// unfollow. It needs the signed-in session cookies.
func (c *Client) Follow(ctx context.Context, userID string, follow bool) error {
	userID = strings.TrimSpace(userID)
	if !videoIDRe.MatchString(userID) {
		return errors.New("acfun: invalid user id")
	}
	action := "1"
	if !follow {
		action = "2"
	}
	raw, err := c.postForm(ctx, "/rest/pc-direct/relation/follow", url.Values{
		"toUserId": {userID},
		"action":   {action},
	})
	if err != nil {
		return err
	}
	var env struct {
		Result   int    `json:"result"`
		ErrorMsg string `json:"error_msg"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return err
	}
	if env.Result != 0 {
		if env.ErrorMsg == "" {
			env.ErrorMsg = "关注失败"
		}
		return errors.New("acfun: " + env.ErrorMsg)
	}
	return nil
}

// interactToken is the short-lived token the interaction service wants; the
// userId it returns goes with it.
type interactToken struct {
	userID string
	token  string
}

func (c *Client) interactToken(ctx context.Context) (interactToken, error) {
	raw, err := c.postFormURL(ctx, "https://id.app.acfun.cn/rest/web/token/get", url.Values{
		"sid": {"acfun.midground.api"},
	})
	if err != nil {
		return interactToken{}, err
	}
	var env struct {
		Result   int        `json:"result"`
		UserID   flexString `json:"userId"`
		Token    string     `json:"acfun.midground.api_st"`
		ErrorMsg string     `json:"error_msg"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return interactToken{}, err
	}
	if env.Result != 0 || strings.TrimSpace(env.Token) == "" {
		if env.ErrorMsg == "" {
			env.ErrorMsg = "请先登录"
		}
		return interactToken{}, errors.New("acfun: " + env.ErrorMsg)
	}
	return interactToken{userID: strings.TrimSpace(env.UserID.String()), token: env.Token}, nil
}

// SetLike adds or removes a like on a video.
func (c *Client) SetLike(ctx context.Context, videoID string, like bool) error {
	videoID = strings.TrimSpace(videoID)
	if !videoIDRe.MatchString(videoID) {
		return errors.New("acfun: invalid video id")
	}
	tok, err := c.interactToken(ctx)
	if err != nil {
		return err
	}
	action := "add"
	if !like {
		action = "delete"
	}
	raw, err := c.postFormURL(ctx, "https://kuaishouzt.com/rest/zt/interact/"+action, url.Values{
		"objectId":               {videoID},
		"objectType":             {"2"},
		"userId":                 {tok.userID},
		"acfun.midground.api_st": {tok.token},
		"kpn":                    {"ACFUN_APP"},
		"kpf":                    {"PC_WEB"},
		"subBiz":                 {"mainApp"},
		"interactType":           {"1"},
	})
	if err != nil {
		return err
	}
	var env struct {
		Result   int    `json:"result"`
		ErrorMsg string `json:"error_msg"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return err
	}
	if env.Result != 1 {
		if env.ErrorMsg == "" {
			env.ErrorMsg = "点赞失败"
		}
		return errors.New("acfun: " + env.ErrorMsg)
	}
	return nil
}

// SetFavorite adds a video to, or removes it from, the default favorites.
func (c *Client) SetFavorite(ctx context.Context, videoID string, favorite bool) error {
	videoID = strings.TrimSpace(videoID)
	if !videoIDRe.MatchString(videoID) {
		return errors.New("acfun: invalid video id")
	}
	path, form := "/rest/pc-direct/favorite", url.Values{
		"resourceId":   {videoID},
		"resourceType": {"9"},
	}
	if !favorite {
		path = "/rest/pc-direct/unFavorite"
		form = url.Values{"resourceIds": {videoID}, "resourceType": {"9"}}
	}
	raw, err := c.postForm(ctx, path, form)
	if err != nil {
		return err
	}
	var env struct {
		Result   int    `json:"result"`
		ErrorMsg string `json:"error_msg"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return err
	}
	if env.Result != 0 {
		if env.ErrorMsg == "" {
			env.ErrorMsg = "收藏失败"
		}
		return errors.New("acfun: " + env.ErrorMsg)
	}
	return nil
}

// ThrowBanana feeds count bananas to a video, returning how many landed.
func (c *Client) ThrowBanana(ctx context.Context, videoID string, count int) (int, error) {
	videoID = strings.TrimSpace(videoID)
	if !videoIDRe.MatchString(videoID) {
		return 0, errors.New("acfun: invalid video id")
	}
	if count <= 0 {
		count = 1
	}
	if count > maxBananasPerThrow {
		count = maxBananasPerThrow
	}
	raw, err := c.postForm(ctx, "/rest/pc-direct/banana/throwBanana", url.Values{
		"resourceId":   {videoID},
		"count":        {strconv.Itoa(count)},
		"resourceType": {"2"},
	})
	if err != nil {
		return 0, err
	}
	var env struct {
		Result   int    `json:"result"`
		ErrorMsg string `json:"error_msg"`
		ExtData  struct {
			BananaRealCount int `json:"bananaRealCount"`
		} `json:"extData"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return 0, err
	}
	if env.Result != 0 {
		if env.ErrorMsg == "" {
			env.ErrorMsg = "投蕉失败"
		}
		return 0, errors.New("acfun: " + env.ErrorMsg)
	}
	n := env.ExtData.BananaRealCount
	if n <= 0 {
		n = count
	}
	return n, nil
}

// SendComment posts a comment under a video or an episode.
func (c *Client) SendComment(ctx context.Context, videoID, content string) error {
	return c.SendCommentWithSource(ctx, videoID, "3", content)
}

// SendCommentWithSource posts a top-level comment under any source: "3" for a
// video or article, "2" for a 番剧 series, "4" for a 剧场 episode. Theater
// episodes have no /v/ac page, so their comments must not be filed as "3".
func (c *Client) SendCommentWithSource(ctx context.Context, sourceID, sourceType, content string) error {
	return c.ReplyComment(ctx, sourceID, sourceType, content, 0)
}

// ReplyComment posts a comment; replyTo > 0 answers that comment in its
// thread rather than starting a new root comment.
func (c *Client) ReplyComment(ctx context.Context, sourceID, sourceType, content string, replyTo int64) error {
	sourceID = strings.TrimSpace(sourceID)
	content = strings.TrimSpace(content)
	if !videoIDRe.MatchString(sourceID) {
		return errors.New("acfun: invalid video id")
	}
	switch sourceType {
	case "":
		sourceType = "3"
	case "2", "3", "4": // 番剧系列, 视频/文章, 剧场分集
	default:
		return errors.New("acfun: invalid comment source type")
	}
	if content == "" {
		return errors.New("acfun: empty comment")
	}
	if r := []rune(content); len(r) > maxCommentRunes {
		return fmt.Errorf("acfun: comment is %d characters, the limit is %d", len(r), maxCommentRunes)
	}
	form := url.Values{
		"sourceId":   {sourceID},
		"sourceType": {sourceType},
		"content":    {content},
	}
	if replyTo > 0 {
		form.Set("replyToCommentId", strconv.FormatInt(replyTo, 10))
	}
	raw, err := c.postForm(ctx, "/rest/pc-direct/comment/add", form)
	if err != nil {
		return err
	}
	var env struct {
		Result   int    `json:"result"`
		ErrorMsg string `json:"error_msg"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return err
	}
	if env.Result != 0 {
		if env.ErrorMsg == "" {
			env.ErrorMsg = "评论失败"
		}
		return errors.New("acfun: " + env.ErrorMsg)
	}
	return nil
}

// SetCommentLike 赞 or 取消赞 one comment. AcFun keeps the two directions on
// separate routes (/comment/like and /comment/unlike), both taking the comment,
// its source and the operator's identity from the session.
func (c *Client) SetCommentLike(ctx context.Context, sourceID, sourceType string, commentID int64, like bool) error {
	sourceID = strings.TrimSpace(sourceID)
	if !videoIDRe.MatchString(sourceID) {
		return errors.New("acfun: invalid source id")
	}
	if commentID <= 0 {
		return errors.New("acfun: invalid comment id")
	}
	if sourceType == "" {
		sourceType = "3"
	}
	path := "/rest/pc-direct/comment/unlike"
	if like {
		path = "/rest/pc-direct/comment/like"
	}
	form := url.Values{
		"commentId":  {strconv.FormatInt(commentID, 10)},
		"sourceId":   {sourceID},
		"sourceType": {sourceType},
	}
	raw, err := c.postForm(ctx, path, form)
	if err != nil {
		return err
	}
	var env struct {
		Result   int    `json:"result"`
		ErrorMsg string `json:"error_msg"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return err
	}
	if env.Result != 0 {
		if env.ErrorMsg == "" {
			env.ErrorMsg = onOffLike(like, "点赞失败", "取消赞失败")
		}
		return errors.New("acfun: " + env.ErrorMsg)
	}
	return nil
}

func onOffLike(on bool, yes, no string) string {
	if on {
		return yes
	}
	return no
}

// SendLiveComment posts a chat line into a live room. It signs in with the
// session, opens a short-lived startPlay under that identity, and speaks there.
func (c *Client) SendLiveComment(ctx context.Context, authorID, content string) error {
	content = strings.TrimSpace(content)
	if content == "" {
		return errors.New("acfun: empty comment")
	}
	userID, liveID, q, did, err := c.liveSession(ctx, authorID)
	if err != nil {
		return err
	}
	body := url.Values{}
	body.Set("visitorId", userID)
	body.Set("liveId", liveID)
	body.Set("content", content)
	return c.liveActionResult(ctx, "https://api.kuaishouzt.com/rest/zt/live/web/audience/action/comment",
		q, body, did, 1, "发送失败")
}

// liveSession signs in and opens a startPlay, yielding the liveId and query
// the signed-in audience endpoints want.
func (c *Client) liveSession(ctx context.Context, authorID string) (userID, liveID string, q url.Values, did string, err error) {
	authorID = strings.TrimSpace(authorID)
	if !videoIDRe.MatchString(authorID) {
		return "", "", nil, "", errors.New("acfun: invalid live author id")
	}
	did = c.Cookies()["_did"]
	if did == "" {
		did = newLiveDID()
	}
	var tokenName string
	userID, tokenName, token, err := c.signedLiveToken(ctx, did)
	if err != nil {
		return "", "", nil, "", err
	}
	q = url.Values{}
	q.Set("subBiz", "mainApp")
	q.Set("kpn", "ACFUN_APP")
	q.Set("kpf", "PC_WEB")
	q.Set("userId", userID)
	q.Set("did", did)
	q.Set(tokenName, token)
	form := url.Values{}
	form.Set("authorId", authorID)
	form.Set("pullStreamType", "FLV")
	raw, err := c.livePost(ctx, "https://api.kuaishouzt.com/rest/zt/live/web/startPlay", q, form, did)
	if err != nil {
		return "", "", nil, "", err
	}
	var sp struct {
		Result   int    `json:"result"`
		ErrorMsg string `json:"error_msg"`
		Data     struct {
			LiveID string `json:"liveId"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &sp); err != nil {
		return "", "", nil, "", err
	}
	if sp.Result != 1 || sp.Data.LiveID == "" {
		if sp.ErrorMsg == "" {
			sp.ErrorMsg = "直播会话建立失败"
		}
		return "", "", nil, "", errors.New("acfun: " + sp.ErrorMsg)
	}
	return userID, sp.Data.LiveID, q, did, nil
}

// liveActionResult posts a live audience action and checks its result code.
func (c *Client) liveActionResult(ctx context.Context, u string, q, body url.Values, did string, want int, fallback string) error {
	raw, err := c.livePost(ctx, u, q, body, did)
	if err != nil {
		return err
	}
	var env struct {
		Result   int    `json:"result"`
		ErrorMsg string `json:"error_msg"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return err
	}
	if env.Result != want {
		if env.ErrorMsg == "" {
			env.ErrorMsg = fallback
		}
		return errors.New("acfun: " + env.ErrorMsg)
	}
	return nil
}

// LikeLive sends a like burst to the room.
func (c *Client) LikeLive(ctx context.Context, authorID string, count int) error {
	if count <= 0 {
		count = 1
	}
	userID, liveID, q, did, err := c.liveSession(ctx, authorID)
	if err != nil {
		return err
	}
	body := url.Values{}
	body.Set("visitorId", userID)
	body.Set("liveId", liveID)
	body.Set("count", strconv.Itoa(count))
	body.Set("durationMs", "800")
	return c.liveActionResult(ctx, "https://api.kuaishouzt.com/rest/zt/live/web/audience/action/like",
		q, body, did, 1, "点赞失败")
}

// LiveGifts lists the gifts the room offers.
func (c *Client) LiveGifts(ctx context.Context, authorID string) ([]LiveGift, error) {
	userID, liveID, q, did, err := c.liveSession(ctx, authorID)
	if err != nil {
		return nil, err
	}
	body := url.Values{}
	body.Set("visitorId", userID)
	body.Set("liveId", liveID)
	body.Set("giftListHash", "")
	raw, err := c.livePost(ctx, "https://api.kuaishouzt.com/rest/zt/live/web/gift/list", q, body, did)
	if err != nil {
		return nil, err
	}
	var env struct {
		Result   int    `json:"result"`
		ErrorMsg string `json:"error_msg"`
		Data     struct {
			GiftList []struct {
				ID    int64  `json:"giftId"`
				Name  string `json:"giftName"`
				Price int    `json:"giftPrice"`
				Small []struct {
					URL string `json:"url"`
				} `json:"smallPngPicList"`
				Png []struct {
					URL string `json:"url"`
				} `json:"pngPicList"`
			} `json:"giftList"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, err
	}
	if env.Result != 1 {
		if env.ErrorMsg == "" {
			env.ErrorMsg = "礼物列表加载失败"
		}
		return nil, errors.New("acfun: " + env.ErrorMsg)
	}
	gifts := make([]LiveGift, 0, len(env.Data.GiftList))
	for _, g := range env.Data.GiftList {
		pic := ""
		if len(g.Small) > 0 {
			pic = g.Small[0].URL
		} else if len(g.Png) > 0 {
			pic = g.Png[0].URL
		}
		gifts = append(gifts, LiveGift{ID: g.ID, Name: g.Name, Pic: pic, Price: g.Price})
	}
	return gifts, nil
}

// SendGift sends giftID batch times into the room.
func (c *Client) SendGift(ctx context.Context, authorID string, giftID int64, batch int) error {
	if batch <= 0 {
		batch = 1
	}
	if batch > maxGiftBatch {
		batch = maxGiftBatch
	}
	userID, liveID, q, did, err := c.liveSession(ctx, authorID)
	if err != nil {
		return err
	}
	body := url.Values{}
	body.Set("visitorId", userID)
	body.Set("liveId", liveID)
	body.Set("giftId", strconv.FormatInt(giftID, 10))
	body.Set("batchSize", strconv.Itoa(batch))
	body.Set("comboKey", newLiveDID())
	return c.liveActionResult(ctx, "https://api.kuaishouzt.com/rest/zt/live/web/gift/send",
		q, body, did, 1, "送礼失败")
}

// LiveProfile reads a room host's public profile from the PC site.
func (c *Client) LiveProfile(ctx context.Context, userID string) (LiveProfile, error) {
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return LiveProfile{}, errors.New("acfun: empty user id")
	}
	raw, err := c.getJSON(ctx, "/rest/pc-direct/user/userInfo", url.Values{"userId": {userID}})
	if err != nil {
		return LiveProfile{}, err
	}
	var env struct {
		Result  int `json:"result"`
		Profile struct {
			Name        string     `json:"name"`
			HeadURL     string     `json:"headUrl"`
			Followed    flexString `json:"followed"`
			IsFollowing bool       `json:"isFollowing"`
		} `json:"profile"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return LiveProfile{}, err
	}
	if env.Result != 0 {
		return LiveProfile{}, errors.New("acfun: 主播信息加载失败")
	}
	avatar := env.Profile.HeadURL
	if i := strings.IndexByte(avatar, '?'); i >= 0 {
		avatar = avatar[:i]
	}
	return LiveProfile{
		Name:      plainText(env.Profile.Name),
		Avatar:    avatar,
		Fans:      strings.TrimSpace(env.Profile.Followed.String()),
		Following: env.Profile.IsFollowing,
	}, nil
}

// LiveCategory reads a room's section, e.g. "游戏直播 · 主机单机".
func (c *Client) LiveCategory(ctx context.Context, authorID string) (string, error) {
	authorID = strings.TrimSpace(authorID)
	if !videoIDRe.MatchString(authorID) {
		return "", errors.New("acfun: invalid live author id")
	}
	raw, err := c.getRaw(ctx, LiveURL+"/live/"+authorID)
	if err != nil {
		return "", err
	}
	obj, err := jsonObjectAfter(raw, "__INITIAL_STATE__")
	if err != nil {
		return "", err
	}
	var st struct {
		LiveInfo struct {
			Type struct {
				Name         string `json:"name"`
				CategoryName string `json:"categoryName"`
			} `json:"type"`
		} `json:"liveInfo"`
	}
	if err := json.Unmarshal(obj, &st); err != nil {
		return "", err
	}
	category := plainText(st.LiveInfo.Type.CategoryName)
	name := plainText(st.LiveInfo.Type.Name)
	switch {
	case category != "" && name != "" && category != name:
		return category + " · " + name, nil
	case name != "":
		return name, nil
	case category != "":
		return category, nil
	}
	return "", errors.New("acfun: 直播分区未知")
}

// SendDanmaku publishes a bullet at position on a video or an episode.
func (c *Client) SendDanmaku(ctx context.Context, dm DanmakuPost) error {
	dm.ACID = strings.TrimSpace(dm.ACID)
	dm.Body = strings.TrimSpace(dm.Body)
	if !videoIDRe.MatchString(dm.ACID) {
		return errors.New("acfun: invalid video id")
	}
	if dm.Body == "" {
		return errors.New("acfun: empty danmaku")
	}
	if r := []rune(dm.Body); len(r) > maxDanmakuRunes {
		return fmt.Errorf("acfun: danmaku is %d characters, the limit is %d", len(r), maxDanmakuRunes)
	}
	if dm.PositionMS < 0 {
		dm.PositionMS = 0
	}
	form := url.Values{}
	form.Set("body", dm.Body)
	form.Set("color", "16777215")
	form.Set("id", dm.ACID)
	form.Set("mode", "1")
	form.Set("position", strconv.FormatInt(dm.PositionMS, 10))
	form.Set("size", "25")
	form.Set("type", "douga")
	if dm.VideoID != "" {
		form.Set("videoId", dm.VideoID)
	}
	if dm.ChannelID != "" {
		form.Set("subChannelId", dm.ChannelID)
	}
	if dm.ChannelName != "" {
		form.Set("subChannelName", dm.ChannelName)
	}
	raw, err := c.postForm(ctx, "/rest/pc-direct/new-danmaku/add", form)
	if err != nil {
		return err
	}
	var env struct {
		Result   int    `json:"result"`
		ErrorMsg string `json:"error_msg"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return err
	}
	if env.Result != 0 {
		if env.ErrorMsg == "" {
			env.ErrorMsg = "弹幕发送失败"
		}
		return errors.New("acfun: " + env.ErrorMsg)
	}
	return nil
}

// signedLiveToken is the session's live token; unlike liveToken it does not
// settle for an anonymous visitor.
func (c *Client) signedLiveToken(ctx context.Context, did string) (userID, tokenName, token string, err error) {
	form := url.Values{}
	form.Set("sid", "acfun.midground.api")
	raw, err := c.livePost(ctx, "https://id.app.acfun.cn/rest/web/token/get", nil, form, did)
	if err != nil {
		return "", "", "", err
	}
	var tok struct {
		Result   int         `json:"result"`
		UserID   json.Number `json:"userId"`
		Token    string      `json:"acfun.midground.api_st"`
		ErrorMsg string      `json:"error_msg"`
	}
	if err := json.Unmarshal(raw, &tok); err != nil {
		return "", "", "", err
	}
	if tok.Result != 0 || tok.Token == "" || tok.UserID.String() == "" {
		if tok.ErrorMsg == "" {
			tok.ErrorMsg = "请先登录"
		}
		return "", "", "", errors.New("acfun: " + tok.ErrorMsg)
	}
	return tok.UserID.String(), "acfun.midground.api_st", tok.Token, nil
}
