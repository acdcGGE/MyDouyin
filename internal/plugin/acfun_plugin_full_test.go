// Copyright 2026 MyDouyin Authors
// SPDX-License-Identifier: Apache-2.0

package plugin

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

type acfunMockRecorder struct {
	mu           sync.Mutex
	commentForm  map[string]string
	favorite     map[string]string
	followForm   map[string]string
	bananaForm   map[string]string
	interactForm map[string]string
	liveLiked    bool
	liveGiftForm map[string]string
	billboard    map[string]string
}

func (r *acfunMockRecorder) recordComment(form map[string]string) {
	r.mu.Lock()
	r.commentForm = form
	r.mu.Unlock()
}
func (r *acfunMockRecorder) recordFavorite(form map[string]string) {
	r.mu.Lock()
	r.favorite = form
	r.mu.Unlock()
}
func (r *acfunMockRecorder) recordFollow(form map[string]string) {
	r.mu.Lock()
	r.followForm = form
	r.mu.Unlock()
}
func (r *acfunMockRecorder) recordBanana(form map[string]string) {
	r.mu.Lock()
	r.bananaForm = form
	r.mu.Unlock()
}
func (r *acfunMockRecorder) recordInteract(form map[string]string) {
	r.mu.Lock()
	r.interactForm = form
	r.mu.Unlock()
}
func (r *acfunMockRecorder) markLiveLiked() {
	r.mu.Lock()
	r.liveLiked = true
	r.mu.Unlock()
}
func (r *acfunMockRecorder) recordLiveGift(form map[string]string) {
	r.mu.Lock()
	r.liveGiftForm = form
	r.mu.Unlock()
}
func (r *acfunMockRecorder) recordBillboard(form map[string]string) {
	r.mu.Lock()
	r.billboard = form
	r.mu.Unlock()
}

func formMap(r *http.Request) map[string]string {
	_ = r.ParseForm()
	out := map[string]string{}
	for k, v := range r.PostForm {
		if len(v) > 0 {
			out[k] = v[0]
		}
	}
	return out
}

func newAcFunFullServer(t *testing.T) (*httptest.Server, *acfunMockRecorder) {
	t.Helper()
	rec := &acfunMockRecorder{}

	ksJSON := func(urls ...string) string {
		reps := ""
		for i, u := range urls {
			if i > 0 {
				reps += ","
			}
			reps += fmt.Sprintf(`{"qualityType":"%s","qualityLabel":"%s","url":"%s"}`,
				map[int]string{0: "1080p", 1: "720p"}[i], map[int]string{0: "1080P", 1: "720P"}[i], u)
		}
		b, _ := json.Marshal(`{"adaptationSet":[{"representation":[` + reps + `]}]}`)
		return string(b)
	}
	videoPage := func(tags int) string {
		info := fmt.Sprintf(`{"dougaId":"12345","currentVideoId":"12345","title":"测试视频","description":"简介","coverUrl":"https://cdn.acfun.cn/cover.jpg","durationMillis":185000,"tagList":[{"name":"动画"}],"user":{"name":"UP主","href":"/u/999","headUrl":"https://cdn.acfun.cn/a.png","fanCount":"1.2万","isFollowing":true},"currentVideoInfo":{"id":"998877","ksPlayJson":%s},"commentCount":3,"viewCount":12000,"danmakuCount":2,"likeCount":5,"stowCount":1,"bananaCount":3,"isLike":true,"isFavorite":false,"isThrowBanana":false,"createTime":"2026-01-01 00:00:00"}`, ksJSON("https://vod.acfun.cn/video/1080.m3u8", "https://vod.acfun.cn/video/720.m3u8"))
		_ = tags
		return "<html><script>window.pageInfo = window.videoInfo = " + info + ";</script></html>"
	}
	theaterPlayJSON := fmt.Sprintf(`{"result":0,"playInfo":{"ksPlayJson":%s}}`, ksJSON("https://vod.acfun.cn/theater/1.m3u8"))
	liveRes, _ := json.Marshal(`{"liveAdaptiveManifest":[{"adaptationSet":{"representation":[{"url":"https://live.kuaishouzt.com/xx.flv","bitrate":2000000,"name":"高清"}]}}]}`)
	liveStart := fmt.Sprintf(`{"result":1,"data":{"liveId":"L1","videoPlayRes":%s}}`, liveRes)

	bangumiHTML := `<html><script>window.pageInfo = window.bangumiData = {"bangumiId":"1001","bangumiTitle":"剧场剧名","bangumiIntro":"剧场简介","bangumiCoverImageV":"https://cdn.acfun.cn/b.jpg","mkey":"MK","bangumiLikeCount":"42","bangumiBananaCount":"7","bananaCount":"3","bangumiIsLike":true,"isThrowBanana":false,"isFavorite":true}; window.bangumiList = {"items":[{"itemId":1,"videoId":2001,"title":"第1集","episodeName":"EP1"},{"itemId":2,"videoId":2002,"title":"第2集","episodeName":"EP2"}]};</script></html>`
	theaterListHTML := `<html><ul><li class="ac-mod-li" data-aid="1001"><div class="ac-mod-title" title="剧场剧名"></div><img src="https://cdn.acfun.cn/b.jpg" class="ac-mod-cover"/><em>更新至第2集</em><span class="ac-mod-cover-stats">1.2万</span></li></ul></html>`

	searchBangumiHTML := `<div class="search-bangumi"><a href="/bangumi/aa1001"></a><div class="bangumi__main__title"><a>剧场剧名</a></div><div class="bangumi__cover"><img src="https://cdn.acfun.cn/b.jpg"></div><div class="episode-info">更新至第2集</div><span class="info__sub-count">1.2万</span></div>`
	pageletPayload, _ := json.Marshal(map[string]any{
		"id":   "pagelet_bangumi",
		"html": searchBangumiHTML,
	})
	searchPage := "<html><script>bigPipe.onPageletArrive(" + string(pageletPayload) + ");</script></html>"

	homeHTML := `<html><script>window.__INITIAL_STATE__ = {"liveList":[{"liveId":"L100","title":"直播标题","coverUrls":["https://cdn.acfun.cn/live.jpg"],"user":{"name":"主播"},"formatOnlineCount":"1.2万","authorId":"777"}]};</script>` +
		`<div class="monkey-video log-item" data-mediaid="555" data-title="猴子推荐视频"><img src="https://cdn.acfun.cn/m.jpg"/><span class="monkey-up-name" title="猴作者"></span><span class="video-time">01:23</span>点击:1.5万</div></html>`

	msgHTML := `<ul class="comment-item"><a class="name">路人甲</a><img class="avatar" src="https://cdn.acfun.cn/u.png"><span class="time">1小时前</span><div class="intro">评论了你的视频<a href="//www.acfun.cn/v/ac12345">《测试视频》</a></div><div class="inner">说得好</div><a class="msg-reply" href="//www.acfun.cn/v/ac12345#ncid=8888">回复</a></ul>`
	msgPayload, _ := json.Marshal(map[string]any{"html": msgHTML})

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		path := r.URL.Path
		q := r.URL.Query()

		switch path {
		case "/":
			if q.Get("ajaxpipe") == "1" && q.Get("quickViewId") == "upCollageMain" {
				_, _ = w.Write(msgPayload)
				return
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = fmt.Fprint(w, homeHTML)
		case "/atmine", "/like", "/sysmsg":
			_, _ = w.Write(msgPayload)
		case "/rest/pc-direct/page/queryNavigators":
			_, _ = fmt.Fprint(w, `{"result":0,"data":[{"cid":"1","navName":"动画","children":[{"cid":"10","navName":"番剧"}]}]}`)
		case "/rest/pc-direct/rank/channel":
			if q.Get("channelId") == "63" {
				_, _ = fmt.Fprint(w, `{"result":0,"rankList":[{"contentType":3,"resourceId":"4001","contentTitle":"香蕉文章","coverUrl":"https://cdn.acfun.cn/ban.jpg","userName":"作者","userId":"999","bananaCount":50,"contributeTime":1767225600000,"viewCount":12000}]}`)
				return
			}
			switch q.Get("rankPeriod") {
			case "DAY", "THREE_DAYS", "WEEK":
			default:
				_, _ = fmt.Fprint(w, `{"result":11,"error_msg":"bad rank period"}`)
				return
			}
			_, _ = fmt.Fprint(w, `{"result":0,"rankList":[{"dougaId":"12345","contentTitle":"测试视频","videoCover":"https://cdn.acfun.cn/c.jpg","userName":"UP主","userId":"999","contributeTime":1767225600000,"duration":185000,"viewCount":12000}]}`)
		case "/rest/pc-direct/rank/banana":
			switch q.Get("rankPeriod") {
			case "DAY", "THREE_DAYS", "WEEK":
			default:
				_, _ = fmt.Fprint(w, `{"result":11,"error_msg":"bad banana period"}`)
				return
			}
			_, _ = fmt.Fprint(w, `{"result":0,"rankList":[{"contentType":2,"resourceId":"555","contentTitle":"香蕉榜视频","videoCover":"https://cdn.acfun.cn/ban.jpg","userName":"作者","userId":"999","bananaCount":100,"duration":83000,"contributeTime":1767225600000,"viewCount":12000}]}`)
		case "/rest/pc-direct/channel/resource/query/match":
			_, _ = fmt.Fprint(w, `{"result":0,"total":40,"feed":[{"dougaId":"12345","title":"测试视频","coverUrl":"https://cdn.acfun.cn/c.jpg","user":{"name":"UP主","id":"999"},"createTimeMillis":1767225600000,"durationMillis":185000}]}`)
		case "/rest/pc-direct/search/video":
			_, _ = fmt.Fprint(w, `{"result":0,"pageNum":3,"videoList":[{"contentId":"12345","title":"测试视频","coverUrl":"https://cdn.acfun.cn/c.jpg","userName":"UP主","userId":"999","ctime":1767225600000,"playDuration":"03:05"}]}`)
		case "/rest/pc-direct/search/article":
			_, _ = fmt.Fprint(w, `{"result":0,"totalNum":1,"articleList":[{"contentId":"4001","title":"测试文章","userName":"文章作者","userId":"999","userImg":"https://cdn.acfun.cn/a.png","ctime":1767225600000}]}`)
		case "/rest/pc-direct/search/user":
			_, _ = fmt.Fprint(w, `{"result":0,"totalNum":1,"userList":[{"userId":"999","userName":"UP主","userImg":"https://cdn.acfun.cn/a.png","signature":"签名","fansCountStr":"1234"}]}`)
		case "/search":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = fmt.Fprint(w, searchPage)
		case "/v/ac12345":
			if q.Get("ajaxpipe") == "1" && q.Get("quickViewId") == "pagelet_newrecommend" {
				recHTML := `<noscript id="recommendList">[{"dougaFeedView":{"dougaId":"7001","caption":"推荐视频甲","coverUrl":"https://cdn.acfun.cn/r1.jpg","durationMillis":61000,"displayPlayCount":"2.3万","user":{"name":"推荐作者"}}},{"dougaFeedView":{"dougaId":"12345","caption":"测试视频","coverUrl":"https://cdn.acfun.cn/c.jpg","durationMillis":185000,"displayPlayCount":"12000","user":{"name":"UP主"}}}]</noscript>`
				payload, _ := json.Marshal(map[string]any{"html": recHTML})
				_, _ = w.Write(payload)
				return
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = fmt.Fprint(w, videoPage(0))
		case "/rest/pc-direct/new-danmaku/list":
			_, _ = fmt.Fprint(w, `{"result":0,"danmakus":[{"body":"前排","position":1200,"color":16777215,"mode":1}]}`)
		case "/rest/pc-direct/comment/list":
			st := q.Get("sourceType")
			sid := q.Get("sourceId")
			if (st != "3" && st != "2") || (sid != "12345" && sid != "4001" && sid != "1001") {
				_, _ = fmt.Fprint(w, `{"result":11,"error_msg":"bad comment source"}`)
				return
			}
			_, _ = fmt.Fprint(w, `{"result":0,"totalPage":2,"commentCount":25,"rootComments":[{"commentId":"c1","userName":"路人","avatarImage":"https://cdn.acfun.cn/u.png","content":"[emot=acfun,1/]好玩<br/>[img]https://cdn.acfun.cn/c.gif[/img]","postDate":"1小时前","likeCount":7,"subCommentCount":2,"floor":1}]}`)
		case "/rest/pc-direct/comment/sublist":
			_, _ = fmt.Fprint(w, `{"result":0,"totalPage":2,"subComments":[{"commentId":"r1","userName":"回复者","avatarImage":"https://cdn.acfun.cn/r.png","content":"回复内容","postDate":"刚刚","likeCount":1,"replyToUserName":"路人"}]}`)
		case "/rest/pc-direct/comment/add":
			rec.recordComment(formMap(r))
			_, _ = fmt.Fprint(w, `{"result":0}`)
		case "/rest/pc-direct/emotion/getUserEmotion":
			_, _ = fmt.Fprint(w, `{"result":0,"emotionPackageList":[{"emotions":[{"id":"1","smallImageInfo":{"thumbnailImageCdnUrl":"https://cdn.acfun.cn/e.png"}}]}]}`)
		case "/rest/pc-direct/banana/throwBanana":
			rec.recordBanana(formMap(r))
			_, _ = fmt.Fprint(w, `{"result":0,"extData":{"bananaRealCount":2}}`)
		case "/rest/pc-direct/relation/follow":
			rec.recordFollow(formMap(r))
			_, _ = fmt.Fprint(w, `{"result":0}`)
		case "/rest/zt/interact/add", "/rest/zt/interact/delete":
			rec.recordInteract(formMap(r))
			_, _ = fmt.Fprint(w, `{"result":1}`)
		case "/rest/pc-direct/favorite":
			rec.recordFavorite(formMap(r))
			_, _ = fmt.Fprint(w, `{"result":0}`)
		case "/rest/pc-direct/unFavorite":
			_, _ = fmt.Fprint(w, `{"result":0}`)
		case "/rest/pc-direct/user/signIn":
			_, _ = fmt.Fprint(w, `{"result":0}`)
		case "/rest/pc-direct/user/personalInfo":
			_, _ = fmt.Fprint(w, `{"result":0,"info":{"userId":"999","userName":"UP主","headUrl":"https://cdn.acfun.cn/a.png","signIn":true,"banana":123}}`)
		case "/rest/pc-direct/user/userInfo":
			uid := q.Get("userId")
			name := "UP主"
			following := false
			if uid == "777" {
				name = "主播"
				following = true
			}
			_, _ = fmt.Fprintf(w, `{"result":0,"profile":{"userId":%q,"name":%q,"headUrl":"https://cdn.acfun.cn/a.png","followed":"1234","following":"10","signature":"简介","ipLocation":"北京","isFollowing":%v}}`, uid, name, following)
		case "/rest/pc-direct/browse/history/list":
			_, _ = fmt.Fprint(w, `{"result":0,"totalCount":1,"histories":[{"resourceType":2,"resourceId":"12345","videoId":"998877","title":"测试视频","cover":"https://cdn.acfun.cn/c.jpg","playedSeconds":75,"browseTime":1767225600000}]}`)
		case "/rest/pc-direct/favorite/folder/list":
			_, _ = fmt.Fprint(w, `{"result":0,"dataList":[{"folderId":"11","name":"默认收藏夹","count":2}]}`)
		case "/rest/pc-direct/favorite/resource/dougaList":
			_, _ = fmt.Fprint(w, `{"result":0,"favoriteList":[{"contentId":"12345","contentTitle":"测试视频","contentImg":"https://cdn.acfun.cn/c.jpg","userName":"UP主","duration":185000,"views":"1万","status":0}]}`)
		case "/rest/pc-direct/favorite/articleList":
			_, _ = fmt.Fprint(w, `{"result":0,"favoriteList":[{"contentId":"4001","contentTitle":"测试文章","contentImg":"https://cdn.acfun.cn/art.jpg","userName":"文章作者","userId":"999","status":0}]}`)
		case "/rest/pc-direct/favorite/bangumiList":
			_, _ = fmt.Fprint(w, `{"result":0,"favoriteList":[{"bangumiId":"1001","bangumiTitle":"剧场剧名","coverImage":"https://cdn.acfun.cn/b.jpg","lastUpdateItemName":"更新至第2集","stows":"1.2万"}]}`)
		case "/rest/pc-direct/feed/followFeedV2":
			_, _ = fmt.Fprint(w, `{"result":0,"pcursor":"c2","feedList":[{"resourceType":2,"shareUrl":"https://www.acfun.cn/v/?ac=12345","caption":"动态视频","coverUrl":"https://cdn.acfun.cn/c.jpg","playDuration":"03:05","time":"2026-01-01","userInfo":{"href":"/u/999","name":"UP主","headUrl":"https://cdn.acfun.cn/a.png"}},{"resourceType":10,"time":"2026-01-01","moment":{"text":"今天心情不错","imgs":[{"originUrl":"https://cdn.acfun.cn/m1.jpg"}]},"userInfo":{"href":"/u/999","name":"UP主","headUrl":"https://cdn.acfun.cn/a.png"}}]}`)
		case "/rest/pc-direct/article/feed":
			_, _ = fmt.Fprint(w, `{"result":0,"cursor":"next","data":[{"articleId":4001,"title":"测试文章","coverImgInfo":{"thumbnailImageCdnUrl":"https://cdn.acfun.cn/art.jpg"},"userName":"文章作者","userId":999,"realmName":"动画","description":"文章摘要","formatViewCount":"1万","formatCommentCount":"2","createTime":1767225600000}]}`)
		case "/rest/pc-direct/article/info":
			if q.Get("articleId") != "4001" {
				_, _ = fmt.Fprint(w, `{"result":11,"error_msg":"no article"}`)
				return
			}
			_, _ = fmt.Fprint(w, `{"result":0,"articleId":"4001","title":"测试文章","coverUrl":"https://cdn.acfun.cn/art.jpg","description":"文章摘要","user":{"id":"999","name":"文章作者","headUrl":"https://cdn.acfun.cn/a.png","isFollowing":true},"createTime":"2026-01-01","channel":{"name":"动画"},"formatViewCount":"1万","formatCommentCount":"2","likeCount":5,"stowCount":3,"bananaCount":7,"isLike":true,"isFavorite":true,"isThrowBanana":true,"tagList":[{"name":"动画"}],"parts":[{"content":"<p>正文内容</p><img src=\"https://cdn.acfun.cn/p1.jpg\">"}]}`)
		case "/rest/pc-direct/live/followLiveUsers":
			_, _ = fmt.Fprint(w, `{"result":0,"liveUsers":[{"liveId":"L200","title":"关注的主播","coverUrls":["https://cdn.acfun.cn/l2.jpg"],"user":{"name":"关注主播"},"formatOnlineCount":"5万","authorId":"778"}]}`)
		case "/rest/app/visitor/login":
			_, _ = fmt.Fprint(w, `{"result":0,"userId":"888","acfun.api.visitor_st":"vitok"}`)
		case "/rest/web/token/get":
			_, _ = fmt.Fprint(w, `{"result":0,"userId":"999","acfun.midground.api_st":"midtok"}`)
		case "/rest/zt/live/web/startPlay":
			_, _ = fmt.Fprint(w, liveStart)
		case "/rest/zt/live/web/audience/action/comment":
			_, _ = fmt.Fprint(w, `{"result":1}`)
		case "/rest/zt/live/web/audience/action/like":
			rec.markLiveLiked()
			_, _ = fmt.Fprint(w, `{"result":1}`)
		case "/rest/zt/live/web/watchingList":
			_, _ = fmt.Fprint(w, `{"result":1,"data":{"list":[{"userId":1001,"nickname":"观众甲","avatar":[{"url":"https://cdn.acfun.cn/v.png"}],"displaySendAmount":"12AC币"}]}}`)
		case "/rest/zt/live/billboard":
			rec.recordBillboard(formMap(r))
			_, _ = fmt.Fprint(w, `{"result":1,"data":{"list":[{"userId":1002,"nickname":"贡献甲","avatar":[{"url":"https://cdn.acfun.cn/c.png"}],"displaySendAmount":"99AC币"}]}}`)
		case "/rest/zt/live/web/gift/list":
			_, _ = fmt.Fprint(w, `{"result":1,"data":{"giftList":[{"giftId":11,"giftName":"香蕉礼物","giftPrice":10,"smallPngPicList":[{"url":"https://cdn.acfun.cn/gift.png"}]}]}}`)
		case "/rest/zt/live/web/gift/send":
			rec.recordLiveGift(formMap(r))
			_, _ = fmt.Fprint(w, `{"result":1}`)
		case "/rest/pc-direct/fansClub/friendshipDegreeRankInfo":
			if q.Get("uperId") != "777" {
				_, _ = fmt.Fprint(w, `{"result":11,"error_msg":"bad uper"}`)
				return
			}
			_, _ = fmt.Fprint(w, `{"result":0,"friendshipDegreeRank":[{"userId":1003,"userInfo":{"name":"守护甲","headUrl":"https://cdn.acfun.cn/g.png"},"friendshipDegree":345,"medalLevel":12}]}`)
		case "/bangumilist":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = fmt.Fprint(w, theaterListHTML)
		case "/bangumi/aa1001":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = fmt.Fprint(w, bangumiHTML)
		case "/rest/pc-direct/play/playInfo/ksPlayJson":
			_, _ = fmt.Fprint(w, theaterPlayJSON)
		case "/u/999":
			quick := q.Get("quickViewId")
			var html string
			switch quick {
			case "ac-space-video-list":
				html = `<a href="/v/ac12345" class="ac-space-video"><p class="title" title="测试视频"></p><img src="https://cdn.acfun.cn/c.jpg"/><p class="play-info">观看 1.2万</p><p class="date">2026/1/1</p></a>`
			case "ac-space-article-list":
				html = `<article class="ac-space-article"><a class="title line" href="/a/ac4001" title="测试文章"></a>发布于 2026/1/1 / 2条评论 / 300人围观</article>`
			case "ac-space-following-user-list", "ac-space-followed-user-list":
				html = `<ul><li><a href="/u/888" class="name"><img src="https://cdn.acfun.cn/f.png"></a><a href="/u/888" class="name">关注的人</a><p class="desc">简介</p>粉丝<span class="nums">10</span></li></ul>`
			}
			payload, _ := json.Marshal(map[string]any{"html": html})
			_, _ = w.Write(payload)
		case "/u/999/dynamics":
			_, _ = fmt.Fprint(w, `{"result":0,"pcursor":"dyn2","feedList":[{"resourceType":10,"time":"2026-01-01","moment":{"text":"UP 主的动态","imgs":[{"originUrl":"https://cdn.acfun.cn/d.jpg"}]}}]}`)
		default:
			http.Error(w, "unexpected path "+r.URL.Path, http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	return srv, rec
}

func TestAcFunPluginFullCatalogDetailPlay(t *testing.T) {
	srv, _ := newAcFunFullServer(t)
	inst, _ := openTestAcFun(t, srv.URL)
	ctx := context.Background()

	// Home now aggregates the built-in 推荐 shelves (rank, channel, monkey,
	// live, theater, article) in parallel.
	hf, err := inst.HomeFeed(ctx, "")
	if err != nil {
		t.Fatalf("HomeFeed: %v", err)
	}
	ids := map[string]bool{}
	for _, sec := range hf.Sections {
		ids[sec.ID] = true
	}
	for _, want := range []string{"rank-day", "rank-3d", "rank-week", "channel-latest", "monkey", "live", "theater", "article"} {
		if !ids[want] {
			t.Errorf("HomeFeed sections missing %s (got %v)", want, ids)
		}
	}

	browse := func(q BrowseQuery) BrowsePage {
		t.Helper()
		pg, err := inst.BrowseCatalog(ctx, q)
		if err != nil {
			t.Fatalf("BrowseCatalog(%+v): %v", q, err)
		}
		return pg
	}
	cardIDs := func(pg BrowsePage) []string {
		out := make([]string, 0, len(pg.Cards))
		for _, c := range pg.Cards {
			out = append(out, c.ID)
		}
		return out
	}
	hasCard := func(pg BrowsePage, id string) bool {
		for _, c := range pg.Cards {
			if c.ID == id {
				return true
			}
		}
		return false
	}

	// Aggregated search returns videos, articles, UP 主 and 剧场 hits.
	sp := browse(BrowseQuery{Query: "测试"})
	for _, want := range []string{"12345", "article:4001", "user:999:videos", "theater:1001"} {
		if !hasCard(sp, want) {
			t.Errorf("search cards = %v, missing %s", cardIDs(sp), want)
		}
	}
	if !sp.HasMore {
		t.Error("search should report has_more from paged sources")
	}

	// rank / channel / all feeds
	if pg := browse(BrowseQuery{Kind: "rank", Filters: map[string]string{"period": "day", "channel": "0"}}); !hasCard(pg, "12345") {
		t.Errorf("rank cards = %v", cardIDs(pg))
	}
	if pg := browse(BrowseQuery{Kind: "channel", Filters: map[string]string{"period": "all", "channel": "1", "sort": "createTime"}}); !hasCard(pg, "12345") {
		t.Errorf("channel cards = %v", cardIDs(pg))
	}
	if pg := browse(BrowseQuery{Kind: "channel", Filters: map[string]string{"period": "all", "channel": "63"}}); !hasCard(pg, "article:4001") {
		t.Errorf("channel 63 (文章) cards = %v", cardIDs(pg))
	}

	// 动态: video + moment snapshot pending detail.
	dp := browse(BrowseQuery{Kind: "dynamic"})
	if !hasCard(dp, "12345") || !dp.HasMore {
		t.Errorf("dynamic page = %v has_more=%v", cardIDs(dp), dp.HasMore)
	}
	var momentID string
	for _, c := range dp.Cards {
		if strings.HasPrefix(c.ID, "moment:") {
			momentID = c.ID
			if c.ContentKind != ContentKindGallery {
				t.Errorf("moment card kind = %q", c.ContentKind)
			}
		}
	}
	if momentID == "" {
		t.Fatalf("dynamic page missing moment card: %v", cardIDs(dp))
	}
	md, err := inst.Detail(ctx, momentID)
	if err != nil {
		t.Fatalf("Detail(moment): %v", err)
	}
	if len(md.Images) != 1 || md.Images[0].URL != "https://cdn.acfun.cn/m1.jpg" || !strings.Contains(md.Description, "今天心情不错") {
		t.Errorf("moment detail = %+v", md)
	}

	// 直播: 全部 / 关注
	if pg := browse(BrowseQuery{Kind: "live", Filters: map[string]string{"liveTab": "all"}}); !hasCard(pg, "live:777") {
		t.Errorf("live cards = %v", cardIDs(pg))
	}
	if pg := browse(BrowseQuery{Kind: "live", Filters: map[string]string{"liveTab": "follow"}}); !hasCard(pg, "live:778") {
		t.Errorf("followed live cards = %v", cardIDs(pg))
	}

	// 剧场: list + detail + multi episode + resolve with prev/next.
	if pg := browse(BrowseQuery{Kind: "theater", Filters: map[string]string{"theaterKind": "61"}}); !hasCard(pg, "theater:1001") {
		t.Errorf("theater cards = %v", cardIDs(pg))
	}
	td, err := inst.Detail(ctx, "theater:1001")
	if err != nil || td.Card.Title != "剧场剧名" || td.TotalEpisodeCount != 2 {
		t.Fatalf("Detail(theater): %v, %+v", err, td)
	}
	if td.Social == nil || td.Social.Likes != 42 || td.Social.Bananas != 7 ||
		!td.Social.Liked || td.Social.Bananaed || !td.Social.Collected || !td.Social.Reactions {
		t.Fatalf("Detail(theater) social = %+v", td.Social)
	}
	teps, err := inst.Episodes(ctx, "theater:1001", 0, 10)
	if err != nil || len(teps.Episodes) != 2 || teps.TotalCount != 2 || teps.HasMore {
		t.Fatalf("Episodes(theater): %v, %+v", err, teps)
	}
	tok1, tok2 := teps.Episodes[0].Token, teps.Episodes[1].Token
	allEps, err := inst.AllEpisodes(ctx, "theater:1001")
	if err != nil || len(allEps) != 2 || allEps[0].Token != tok1 {
		t.Fatalf("AllEpisodes(theater): %v, %+v", err, allEps)
	}
	ep, err := inst.ResolveEpisode(ctx, tok1)
	if err != nil || ep.EpisodeID != "2001" || ep.EpisodeNumber != 1 || ep.PrevEpisodeToken != "" || ep.NextEpisodeToken != tok2 {
		t.Fatalf("ResolveEpisode(theater): %v, %+v", err, ep)
	}
	if !strings.Contains(ep.DisplayName, "剧场剧名") || len(ep.Lines) != 1 || ep.Lines[0].URLKind != "m3u8" {
		t.Fatalf("ResolveEpisode(theater) lines/name: %+v", ep)
	}
	tstream, err := inst.ResolvePlayable(ctx, tok1, "")
	if err != nil || tstream.EpisodeID != "2001" || !strings.Contains(tstream.StreamURL, "/theater/1.m3u8") || tstream.URLKind != "m3u8" {
		t.Fatalf("ResolvePlayable(theater): %v, %+v", err, tstream)
	}

	// 文章: feed + detail (gallery with parsed body images and tags).
	if pg := browse(BrowseQuery{Kind: "article"}); !hasCard(pg, "article:4001") || !pg.HasMore {
		t.Errorf("article cards = %v has_more=%v", cardIDs(pg), pg.HasMore)
	}
	ad, err := inst.Detail(ctx, "article:4001")
	if err != nil {
		t.Fatalf("Detail(article): %v", err)
	}
	if ad.Card.Title != "测试文章" || ad.Card.ContentKind != ContentKindGallery {
		t.Errorf("article card = %+v", ad.Card)
	}
	if len(ad.Images) != 1 || ad.Images[0].URL != "https://cdn.acfun.cn/p1.jpg" || !strings.Contains(ad.Description, "正文内容") {
		t.Errorf("article images/desc = %+v", ad)
	}
	if len(ad.Tags) != 1 || ad.Tags[0].Label != "动画" {
		t.Errorf("article tags = %+v", ad.Tags)
	}
	if ad.Social == nil || ad.Social.Likes != 5 || ad.Social.Collects != 3 || ad.Social.Bananas != 7 ||
		!ad.Social.Liked || !ad.Social.Collected || !ad.Social.Bananaed || !ad.Social.Following ||
		ad.Social.AuthorID != "999" || ad.Social.AuthorName != "文章作者" ||
		ad.Social.AuthorAvatar != "https://cdn.acfun.cn/a.png" {
		t.Errorf("article social = %+v", ad.Social)
	}

	// 猴子推荐 / 香蕉榜 / 文章香蕉榜
	if pg := browse(BrowseQuery{Kind: "monkey", Filters: map[string]string{"monkeyTab": "daily"}}); !hasCard(pg, "555") {
		t.Errorf("monkey cards = %v", cardIDs(pg))
	}
	if pg := browse(BrowseQuery{Kind: "monkey", Filters: map[string]string{"monkeyTab": "banana", "period": "week"}}); !hasCard(pg, "555") {
		t.Errorf("banana cards = %v", cardIDs(pg))
	}
	if pg := browse(BrowseQuery{Kind: "monkey_banana_article", Filters: map[string]string{"period": "day"}}); !hasCard(pg, "article:4001") {
		t.Errorf("banana article cards = %v", cardIDs(pg))
	}

	// 我的: 关注动态 / 历史 / 收藏（含收藏夹）/ 追剧 / 消息
	if pg := browse(BrowseQuery{Kind: "mine", Filters: map[string]string{"mineTab": "dynamic"}}); len(pg.Cards) == 0 {
		t.Errorf("mine dynamic cards = %v", cardIDs(pg))
	}
	if pg := browse(BrowseQuery{Kind: "mine", Filters: map[string]string{"mineTab": "history"}}); !hasCard(pg, "12345") {
		t.Errorf("history cards = %v", cardIDs(pg))
	}
	// 我的收藏 and 收藏夹 are merged: folder cards plus the first folder's items.
	if pg := browse(BrowseQuery{Kind: "mine", Filters: map[string]string{"mineTab": "favorites"}}); !hasCard(pg, "favfolder:11") || !hasCard(pg, "12345") || !hasCard(pg, "article:4001") {
		t.Errorf("favorites cards = %v", cardIDs(pg))
	}
	if pg := browse(BrowseQuery{Kind: "mine", Filters: map[string]string{"mineTab": "favfolders"}}); !hasCard(pg, "favfolder:11") || !hasCard(pg, "12345") {
		t.Errorf("favfolders alias should merge into favorites: %v", cardIDs(pg))
	}
	if pg := browse(BrowseQuery{Kind: "mine", Filters: map[string]string{"mineTab": "shows"}}); !hasCard(pg, "theater:1001") {
		t.Errorf("shows cards = %v", cardIDs(pg))
	}
	if pg := browse(BrowseQuery{Kind: "mine", Filters: map[string]string{"mineTab": "notices", "noticesKind": "comments"}}); !hasCard(pg, "12345") {
		t.Errorf("notices cards = %v", cardIDs(pg))
	}

	// More links and list cards resolve through Filters["list"].
	for _, list := range []string{
		"rank:day:0", "feed:all:createTime", "mine:favorites:comments", "theater:61",
		"monkey:banana:week", "favfolder:11", "messages:comments", "dynamic",
		"user:999:videos", "user:999:articles", "user:999:dynamics", "user:999:following",
		"related:12345",
	} {
		pg, err := inst.BrowseCatalog(ctx, BrowseQuery{Filters: map[string]string{"list": list}})
		if err != nil || len(pg.Cards) == 0 {
			t.Errorf("BrowseCatalog(list=%s): err=%v cards=%v", list, err, cardIDs(pg))
		}
	}
	// related: lists AcFun's 为你推荐 for the video, itself left out, and a
	// non-video work (直播) has none rather than an error.
	if pg, err := inst.BrowseCatalog(ctx, BrowseQuery{Filters: map[string]string{"list": "related:12345"}}); err != nil || len(pg.Cards) != 1 || pg.Cards[0].ID != "7001" || pg.Cards[0].Title != "推荐视频甲" {
		t.Errorf("BrowseCatalog(related:12345): err=%v cards=%+v", err, pg.Cards)
	}
	if pg, err := inst.BrowseCatalog(ctx, BrowseQuery{Filters: map[string]string{"list": "related:live:777"}}); err != nil || len(pg.Cards) != 0 {
		t.Errorf("BrowseCatalog(related:live): err=%v cards=%+v", err, pg.Cards)
	}
	if pg, err := inst.BrowseCatalog(ctx, BrowseQuery{Filters: map[string]string{"list": "unknown"}}); err == nil {
		_ = pg
		t.Error("unknown list should error")
	}

	// User space detail + profile + emojis
	ud, err := inst.Detail(ctx, "user:999:videos")
	if err != nil || ud.Card.ContentKind != ContentKindList || ud.Card.Title != "UP主" {
		t.Errorf("Detail(user): %v, %+v", err, ud.Card)
	}
	prof, err := inst.UserProfile(ctx, "user:999:videos")
	if err != nil || prof.Name != "UP主" || prof.Fans != 1234 || prof.Follows != 10 || prof.Location != "北京" || prof.Desc != "简介" {
		t.Errorf("UserProfile: %v, %+v", err, prof)
	}
	em, err := inst.Emojis(ctx)
	if err != nil || em["[1]"] != "https://cdn.acfun.cn/e.png" {
		t.Errorf("Emojis: %v, %+v", err, em)
	}

	// Video detail carries the viewer's like / collect / follow state.
	vd, err := inst.Detail(ctx, "12345")
	if err != nil {
		t.Fatalf("Detail(video): %v", err)
	}
	if vd.Social == nil || !vd.Social.Liked || vd.Social.Collected || !vd.Social.Following ||
		vd.Social.Likes != 5 || vd.Social.Collects != 1 || vd.Social.Comments != 3 || vd.Social.Views != 12000 ||
		vd.Social.AuthorID != "999" || vd.Social.AuthorName != "UP主" || vd.Social.AuthorAvatar != "https://cdn.acfun.cn/a.png" ||
		vd.Social.Bananas != 3 || vd.Social.Bananaed {
		t.Errorf("Detail(video) social = %+v", vd.Social)
	}

	// Video play: quality preference defaults to 1080p.
	veps, err := inst.Episodes(ctx, "12345", 0, 10)
	if err != nil || len(veps.Episodes) != 1 {
		t.Fatalf("Episodes(video): %v, %+v", err, veps)
	}
	vtok := veps.Episodes[0].Token
	vs, err := inst.ResolvePlayable(ctx, vtok, "")
	if err != nil || vs.URLKind != "m3u8" || vs.EpisodeID != "998877" || !strings.Contains(vs.StreamURL, "1080.m3u8") {
		t.Fatalf("ResolvePlayable(video): %v, %+v", err, vs)
	}
	if len(vs.Lines) != 2 {
		t.Fatalf("ResolvePlayable(video) lines = %+v", vs.Lines)
	}

	// Live: detail, single episode, is_live stream.
	if pg := browse(BrowseQuery{Kind: "live", Filters: map[string]string{"liveTab": "all"}}); !hasCard(pg, "live:777") {
		t.Fatalf("live card missing")
	}
	ld, err := inst.Detail(ctx, "live:777")
	if err != nil || ld.Card.Title != "直播标题" || len(ld.Card.Actors) != 1 || ld.Card.Actors[0] != "主播" ||
		ld.Card.AvatarURL != "https://cdn.acfun.cn/a.png" {
		t.Fatalf("Detail(live): %v, %+v", err, ld.Card)
	}
	leps, err := inst.Episodes(ctx, "live:777", 0, 10)
	if err != nil || len(leps.Episodes) != 1 || leps.Episodes[0].Token != "live|777" {
		t.Fatalf("Episodes(live): %v, %+v", err, leps)
	}
	lep, err := inst.ResolveEpisode(ctx, "live|777")
	if err != nil || lep.EpisodeID != "777" || len(lep.Lines) != 1 || lep.Lines[0].URLKind != "flv" {
		t.Fatalf("ResolveEpisode(live): %v, %+v", err, lep)
	}
	ls, err := inst.ResolvePlayable(ctx, "live|777", "")
	if err != nil || !ls.IsLive || ls.EpisodeID != "777" || !strings.Contains(ls.StreamURL, "xx.flv") {
		t.Fatalf("ResolvePlayable(live): %v, %+v", err, ls)
	}
	if ls.Headers["Referer"] == "" {
		t.Errorf("live stream headers = %+v", ls.Headers)
	}
	if ld.Social == nil || ld.Social.AuthorID != "777" || ld.Social.AuthorName != "主播" || !ld.Social.Following {
		t.Errorf("Detail(live) social = %+v", ld.Social)
	}
}

func TestAcFunPluginLiveSide(t *testing.T) {
	srv, rec := newAcFunFullServer(t)
	inst, _ := openTestAcFun(t, srv.URL)
	ctx := context.Background()

	viewers, err := inst.LiveSide(ctx, "live:777", "viewers")
	if err != nil || len(viewers.Users) != 1 {
		t.Fatalf("LiveSide(viewers): %v, %+v", err, viewers)
	}
	if u := viewers.Users[0]; u.ID != "1001" || u.Name != "观众甲" || u.Avatar != "https://cdn.acfun.cn/v.png" || u.Note != "12AC币" {
		t.Errorf("viewers[0] = %+v", u)
	}

	contributors, err := inst.LiveSide(ctx, "live:777", "contributors")
	if err != nil || len(contributors.Users) != 1 || contributors.Users[0].Name != "贡献甲" {
		t.Fatalf("LiveSide(contributors): %v, %+v", err, contributors)
	}
	rec.mu.Lock()
	bf := rec.billboard
	rec.mu.Unlock()
	if bf["authorId"] != "777" {
		t.Errorf("billboard form = %+v", bf)
	}

	guards, err := inst.LiveSide(ctx, "live:777", "guards")
	if err != nil || len(guards.Users) != 1 {
		t.Fatalf("LiveSide(guards): %v, %+v", err, guards)
	}
	if u := guards.Users[0]; u.ID != "1003" || u.Name != "守护甲" || u.Avatar != "https://cdn.acfun.cn/g.png" || u.Friendship != 345 || u.MedalLevel != 12 {
		t.Errorf("guards[0] = %+v", u)
	}

	gifts, err := inst.LiveSide(ctx, "live:777", "gifts")
	if err != nil || len(gifts.Gifts) != 1 {
		t.Fatalf("LiveSide(gifts): %v, %+v", err, gifts)
	}
	if g := gifts.Gifts[0]; g.ID != 11 || g.Name != "香蕉礼物" || g.Pic != "https://cdn.acfun.cn/gift.png" || g.Price != 10 {
		t.Errorf("gifts[0] = %+v", g)
	}

	if err := inst.SendLiveGift(ctx, "live:777", 11, 1); err != nil {
		t.Fatalf("SendLiveGift: %v", err)
	}
	rec.mu.Lock()
	gf := rec.liveGiftForm
	rec.mu.Unlock()
	if gf["giftId"] != "11" || gf["liveId"] != "L1" || gf["batchSize"] != "1" {
		t.Errorf("gift/send form = %+v", gf)
	}
}

func TestAcFunPluginCommentsInteractSettings(t *testing.T) {
	srv, rec := newAcFunFullServer(t)
	inst, _ := openTestAcFun(t, srv.URL)
	ctx := context.Background()
	cm := inst
	poster := inst

	// Article / theater comments map to AcFun sourceType 3 / 2. Rich comment
	// content keeps its emoticon as [id] and moves [img] pictures to Images.
	cp, err := cm.Comments(ctx, "article:4001", "1", "", "")
	if err != nil || len(cp.Comments) != 1 || cp.Comments[0].Text != "[1]好玩" || !cp.HasMore {
		t.Fatalf("Comments(article): %v, %+v", err, cp)
	}
	if imgs := cp.Comments[0].Images; len(imgs) != 1 || imgs[0] != "https://cdn.acfun.cn/c.gif" {
		t.Fatalf("Comments(article) images: %+v", imgs)
	}
	cp2, err := cm.Comments(ctx, "theater:1001", "1", "", "")
	if err != nil || len(cp2.Comments) != 1 {
		t.Fatalf("Comments(theater): %v, %+v", err, cp2)
	}

	ci, err := poster.PostComment(ctx, CommentPostInput{WorkID: "theater:1001", Text: "剧场评论"})
	if err != nil || ci.Text != "剧场评论" || ci.Author != "UP主" {
		t.Fatalf("PostComment(theater): %v, %+v", err, ci)
	}
	rec.mu.Lock()
	cf := rec.commentForm
	rec.mu.Unlock()
	if cf["sourceType"] != "2" || cf["sourceId"] != "1001" || cf["content"] != "剧场评论" {
		t.Errorf("comment/add form = %+v", cf)
	}

	ci, err = poster.PostComment(ctx, CommentPostInput{WorkID: "live:777", Text: "直播评论"})
	if err != nil || ci.Text != "直播评论" || ci.Author != "UP主" {
		t.Fatalf("PostComment(live): %v, %+v", err, ci)
	}
	// [id] emoticon keys the composer inserted go back as AcFun's UBB.
	ci, err = poster.PostComment(ctx, CommentPostInput{WorkID: "article:4001", Text: "[1] 来了"})
	if err != nil || ci.Text != "[1] 来了" {
		t.Fatalf("PostComment(emote): %v, %+v", err, ci)
	}
	rec.mu.Lock()
	cf = rec.commentForm
	rec.mu.Unlock()
	if cf["content"] != "[emot=acfun,1/] 来了" {
		t.Errorf("comment/add emote content = %q", cf["content"])
	}
	if _, err := poster.PostComment(ctx, CommentPostInput{WorkID: "moment:x", Text: "hi"}); err == nil {
		t.Error("snapshot comments should be rejected")
	}

	// Interactions: article collect, theater follow, user follow, live like, video collect.
	if err := inst.Interact(ctx, "article:4001", InteractCollect, true); err != nil {
		t.Fatalf("Interact(article collect): %v", err)
	}
	rec.mu.Lock()
	ff := rec.favorite
	rec.mu.Unlock()
	if ff["resourceType"] != "3" || ff["resourceId"] != "4001" {
		t.Errorf("favorite form (article) = %+v", ff)
	}
	if err := inst.Interact(ctx, "theater:1001", InteractFollow, true); err != nil {
		t.Fatalf("Interact(theater follow): %v", err)
	}
	rec.mu.Lock()
	ff = rec.favorite
	rec.mu.Unlock()
	if ff["resourceType"] != "1" || ff["resourceId"] != "1001" {
		t.Errorf("favorite form (theater) = %+v", ff)
	}
	if err := inst.Interact(ctx, "user:999:videos", InteractFollow, true); err != nil {
		t.Fatalf("Interact(user follow): %v", err)
	}
	rec.mu.Lock()
	fm := rec.followForm
	rec.mu.Unlock()
	if fm["toUserId"] != "999" || fm["action"] != "1" {
		t.Errorf("follow form = %+v", fm)
	}
	if err := inst.Interact(ctx, "live:777", InteractLike, true); err != nil {
		t.Fatalf("Interact(live like): %v", err)
	}
	rec.mu.Lock()
	liked := rec.liveLiked
	rec.mu.Unlock()
	if !liked {
		t.Error("live like endpoint was not called")
	}
	if err := inst.Interact(ctx, "live:777", InteractFollow, true); err != nil {
		t.Fatalf("Interact(live follow): %v", err)
	}
	rec.mu.Lock()
	fm = rec.followForm
	rec.mu.Unlock()
	if fm["toUserId"] != "777" || fm["action"] != "1" {
		t.Errorf("live follow form = %+v", fm)
	}
	if err := inst.Interact(ctx, "12345", InteractCollect, true); err != nil {
		t.Fatalf("Interact(video collect): %v", err)
	}
	rec.mu.Lock()
	ff = rec.favorite
	rec.mu.Unlock()
	if ff["resourceType"] != "9" || ff["resourceId"] != "12345" {
		t.Errorf("favorite form (video) = %+v", ff)
	}
	// 投蕉 and 鼓励 each hand the video one banana; 投蕉 on an article uses
	// resourceType 3; a 剧场 episode throws by its itemId with resourceType 18
	// (its videoId with type 2 is refused as "投蕉需要使用iPad或安卓小空").
	for _, tc := range []struct {
		work, action, resourceID, resourceType string
	}{
		{"12345", InteractBanana, "12345", "2"},
		{"12345", InteractEncourage, "12345", "2"},
		{"article:4001", InteractBanana, "4001", "3"},
		{"theater:1001", InteractBanana, "1", "18"},
	} {
		if err := inst.Interact(ctx, tc.work, tc.action, true); err != nil {
			t.Fatalf("Interact(%s %s): %v", tc.work, tc.action, err)
		}
		rec.mu.Lock()
		bf := rec.bananaForm
		rec.mu.Unlock()
		if bf["resourceId"] != tc.resourceID || bf["resourceType"] != tc.resourceType || bf["count"] != "1" {
			t.Errorf("banana form (%s %s) = %+v", tc.work, tc.action, bf)
		}
	}
	// 剧场 点赞 follows the episode playing (episode 2 is item 2).
	teps, err := inst.Episodes(ctx, "theater:1001", 0, 10)
	if err != nil || len(teps.Episodes) < 2 {
		t.Fatalf("Episodes(theater): %v, %+v", err, teps)
	}
	if _, err := inst.ResolvePlayable(ctx, teps.Episodes[1].Token, ""); err != nil {
		t.Fatalf("ResolvePlayable(theater ep2): %v", err)
	}
	if err := inst.Interact(ctx, "theater:1001", InteractLike, true); err != nil {
		t.Fatalf("Interact(theater like): %v", err)
	}
	rec.mu.Lock()
	lf := rec.interactForm
	rec.mu.Unlock()
	if lf["objectId"] != "2" || lf["objectType"] != "2" || lf["interactType"] != "1" {
		t.Errorf("theater like form = %+v", lf)
	}
	// Snapshot works ignore interactions.
	if err := inst.Interact(ctx, "moment:abc", InteractLike, true); err != nil {
		t.Errorf("Interact(moment): %v", err)
	}

	// Settings schema + actions.
	var cfg Configurable = inst
	if cfg == nil {
		t.Fatal("scriptInstance should implement Configurable")
	}
	schema, err := cfg.SettingsSchema(ctx)
	if err != nil {
		t.Fatalf("SettingsSchema: %v", err)
	}
	if schema.Title != "AcFun 插件版设置" || len(schema.Sections) != 4 {
		t.Fatalf("schema = %+v", schema)
	}
	if !strings.Contains(schema.Status, "已登录：UP主") || !strings.Contains(schema.Status, "香蕉 123") || !strings.Contains(schema.Status, "今日已签到") {
		t.Errorf("schema status = %q", schema.Status)
	}

	res, err := cfg.CallAction(ctx, "quality", map[string]string{"value": "720p"})
	if err != nil || !strings.Contains(res.Message, "720p") {
		t.Fatalf("CallAction(quality): %v, %+v", err, res)
	}
	veps, err := inst.Episodes(ctx, "12345", 0, 10)
	if err != nil {
		t.Fatalf("Episodes after quality: %v", err)
	}
	vs, err := inst.ResolvePlayable(ctx, veps.Episodes[0].Token, "")
	if err != nil || !strings.Contains(vs.StreamURL, "720.m3u8") {
		t.Fatalf("ResolvePlayable after quality=720p: %v, %+v", err, vs)
	}
	_, _ = cfg.CallAction(ctx, "quality", map[string]string{"value": "auto"})

	res, err = cfg.CallAction(ctx, "sign_in", nil)
	if err != nil || !strings.Contains(res.Message, "签到成功") {
		t.Fatalf("CallAction(sign_in): %v, %+v", err, res)
	}
	if _, err := cfg.CallAction(ctx, "banana_target", map[string]string{"value": "article:4001"}); err != nil {
		t.Fatalf("CallAction(banana_target): %v", err)
	}
	if _, err := cfg.CallAction(ctx, "banana_count", map[string]string{"value": "9"}); err != nil {
		t.Fatalf("CallAction(banana_count): %v", err)
	}
	res, err = cfg.CallAction(ctx, "throw_banana", map[string]string{
		"key": "throw_banana", "banana_target": "article:4001", "banana_count": "3",
	})
	if err != nil || !strings.Contains(res.Message, "2 根香蕉") {
		t.Fatalf("CallAction(throw_banana): %v, %+v", err, res)
	}
	rec.mu.Lock()
	bf := rec.bananaForm
	rec.mu.Unlock()
	if bf["resourceType"] != "3" || bf["resourceId"] != "4001" || bf["count"] != "3" {
		t.Errorf("throwBanana form = %+v", bf)
	}
	if _, err := cfg.CallAction(ctx, "throw_banana", map[string]string{
		"key": "throw_banana", "banana_target": "12345", "banana_count": "1",
	}); err != nil {
		t.Fatalf("CallAction(throw_banana video): %v", err)
	}
	res, err = cfg.CallAction(ctx, "refresh", nil)
	if err != nil || !res.Reload {
		t.Errorf("CallAction(refresh): %v, %+v", err, res)
	}
	res, err = cfg.CallAction(ctx, "logout", nil)
	if err != nil || !res.Reload {
		t.Errorf("CallAction(logout): %v, %+v", err, res)
	}
	if _, err := cfg.CallAction(ctx, "nope", nil); err == nil {
		t.Error("unknown action should error")
	}
}

func TestAcFunPluginQRLogin(t *testing.T) {
	var startHits, scanHits, acceptHits int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		q := r.URL.Query()
		switch r.URL.Path {
		case "/rest/pc-direct/qr/start":
			startHits++
			_, _ = fmt.Fprint(w, `{"result":0,"qrLoginToken":"QTOK","qrLoginSignature":"SIG1","imageData":"iVBORw0KGgo=","expireTime":120000}`)
		case "/rest/pc-direct/qr/scanResult":
			scanHits++
			if q.Get("qrLoginToken") != "QTOK" || q.Get("qrLoginSignature") != "SIG1" {
				_, _ = fmt.Fprint(w, `{"result":11,"error_msg":"bad scan token"}`)
				return
			}
			_, _ = fmt.Fprint(w, `{"result":0,"status":"SCANNED","qrLoginSignature":"SIG2"}`)
		case "/rest/pc-direct/qr/acceptResult":
			acceptHits++
			if q.Get("qrLoginSignature") != "SIG2" {
				_, _ = fmt.Fprint(w, `{"result":11,"error_msg":"stale signature"}`)
				return
			}
			w.Header().Set("Set-Cookie", "acPasstoken=abc123; Path=/; Domain=www.acfun.cn")
			w.Header().Add("Set-Cookie", "acfun.midground.api_st=mid123; Path=/; Domain=www.acfun.cn")
			_, _ = fmt.Fprint(w, `{"result":0,"status":"ACCEPTED"}`)
		case "/rest/pc-direct/user/personalInfo":
			_, _ = fmt.Fprint(w, `{"result":0,"info":{"userId":"999","userName":"扫码用户","headUrl":"https://cdn.acfun.cn/a.png"}}`)
		default:
			http.Error(w, "unexpected path "+r.URL.Path, http.StatusNotFound)
		}
	}))
	defer srv.Close()

	inst, _ := openTestAcFun(t, srv.URL)
	ctx := context.Background()
	var qa QRAuthenticator = inst
	if qa == nil {
		t.Fatal("scriptInstance should implement QRAuthenticator")
	}
	start, err := qa.QRSessionStart(ctx)
	if err != nil {
		t.Fatalf("QRSessionStart: %v", err)
	}
	if start.SessionID == "" || start.QRURL != "http://scan.acfun.cn/l/QTOK" || start.ExpiresInSec != 120 {
		t.Fatalf("QRSessionStart = %+v", start)
	}
	if startHits != 1 {
		t.Errorf("start hits = %d", startHits)
	}
	poll, err := qa.QRSessionPoll(ctx, start.SessionID)
	if err != nil || poll.Status != "scanned" {
		t.Fatalf("QRSessionPoll(scan): %v, %+v", err, poll)
	}
	if scanHits != 1 {
		t.Errorf("scan hits = %d", scanHits)
	}
	poll, err = qa.QRSessionPoll(ctx, start.SessionID)
	if err != nil || poll.Status != "confirmed" || poll.Account != "扫码用户" {
		t.Fatalf("QRSessionPoll(accept): %v, %+v", err, poll)
	}
	if acceptHits != 1 {
		t.Errorf("accept hits = %d", acceptHits)
	}
	// A fresh poll of the consumed session reports expired instead of erroring.
	poll, err = qa.QRSessionPoll(ctx, start.SessionID)
	if err != nil || poll.Status != "expired" {
		t.Fatalf("QRSessionPoll(consumed): %v, %+v", err, poll)
	}
	// Unknown session id also reports expired.
	other, err := qa.QRSessionPoll(ctx, "acfun-qr-unknown")
	if err != nil || other.Status != "expired" {
		t.Fatalf("QRSessionPoll(unknown): %v, %+v", err, other)
	}
}
