// Copyright 2026 MyDouyin Authors
// SPDX-License-Identifier: Apache-2.0

package plugin

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
)

func openTestAcFun(t *testing.T, baseURL string) (*scriptInstance, Manifest) {
	t.Helper()
	sub, err := fs.Sub(builtinFS, "builtin/myacfun")
	if err != nil {
		t.Fatalf("fs.Sub: %v", err)
	}
	m, err := readManifestFromFS(sub, true, "")
	if err != nil {
		t.Fatalf("readManifestFromFS: %v", err)
	}
	cp, err := compilePluginFS(m, sub)
	if err != nil {
		t.Fatalf("compilePluginFS: %v", err)
	}
	inst, err := newScriptInstance(m, RuntimeConfig{BaseURL: baseURL, Direct: true}, nil, cp)
	if err != nil {
		t.Fatalf("newScriptInstance: %v", err)
	}
	t.Cleanup(func() { _ = inst.Close() })
	return inst, m
}

type noCookieSession struct{}

func (noCookieSession) Cookies(*url.URL) ([]*http.Cookie, error) { return nil, nil }

func TestAcFunPluginBundleCompiles(t *testing.T) {
	b, ok := BuiltinBundle("myacfun")
	if !ok {
		t.Fatal("BuiltinBundle(myacfun) missing")
	}
	if len(b.ManifestJSON) == 0 {
		t.Error("bundle manifest.json missing")
	}
	for _, name := range []string{
		"plugin.ts", "core.ts", "api.ts", "api-user.ts", "api-mine.ts",
		"api-live.ts", "api-theater.ts", "api-extra.ts", "qrlogin.ts",
		"icon.png", "icon.svg",
	} {
		if len(b.Files[name]) == 0 {
			t.Errorf("bundle file %s missing or empty", name)
		}
	}
	inst, m := openTestAcFun(t, "https://www.acfun.cn")
	if m.ID != "myacfun" || m.Label != "AcFun 插件版" || m.Name != "MyAcFun" {
		t.Fatalf("unexpected manifest identity: id=%q name=%q label=%q", m.ID, m.Name, m.Label)
	}
	if m.EffectiveGroup() != GroupVideoCommunity {
		t.Errorf("group = %q, want %q", m.EffectiveGroup(), GroupVideoCommunity)
	}
	for _, capName := range []string{
		CapHome, CapCatalog, CapDetail, CapSearch, CapSuggest, CapDanmaku,
		CapComments, CapCommentPost, CapInteract, CapCookieAuth, CapQRLogin, CapSettings,
	} {
		if !m.HasCapability(capName) {
			t.Errorf("missing capability %q", capName)
		}
	}
	// web_login turns every plugin fetch into a stripped same-origin GET that
	// AcFun answers with 403; sign-in must go through cookie_auth's web login.
	if m.HasCapability(CapWebLogin) || inst.net.webLogin {
		t.Error("acfun must not declare web_login")
	}
	if LoginOrigin(m) != "" {
		t.Errorf("LoginOrigin(acfun) = %q, want empty", LoginOrigin(m))
	}
	if UseWebSession(inst, noCookieSession{}) {
		t.Error("UseWebSession must reject the acfun plugin")
	}
	for name, ok := range map[string]bool{
		"homeFeed":        inst.compiled.hooks.homeFeed.ok,
		"browseCatalog":   inst.compiled.hooks.browseCatalog.ok,
		"suggest":         inst.compiled.hooks.suggest.ok,
		"detail":          inst.compiled.hooks.detail.ok,
		"episodes":        inst.compiled.hooks.episodes.ok,
		"allEpisodes":     inst.compiled.hooks.allEpisodes.ok,
		"resolveEpisode":  inst.compiled.hooks.resolveEpisode.ok,
		"resolvePlayable": inst.compiled.hooks.resolvePlayable.ok,
		"danmaku":         inst.compiled.hooks.danmaku.ok,
		"comments":        inst.compiled.hooks.comments.ok,
		"postComment":     inst.compiled.hooks.postComment.ok,
		"interact":        inst.compiled.hooks.interact.ok,
		"userProfile":     inst.compiled.hooks.userProfile.ok,
		"emojis":          inst.compiled.hooks.emojis.ok,
		"authStatus":      inst.compiled.hooks.authStatus.ok,
		"importCookie":    inst.compiled.hooks.importCookie.ok,
		"logout":          inst.compiled.hooks.logout.ok,
		"qrStart":         inst.compiled.hooks.qrStart.ok,
		"qrPoll":          inst.compiled.hooks.qrPoll.ok,
		"settingsSchema":  inst.compiled.hooks.settingsSchema.ok,
		"callAction":      inst.compiled.hooks.callAction.ok,
	} {
		if !ok {
			t.Errorf("hook %q not resolved", name)
		}
	}
	// A single video's player side panel opts into the three columns.
	if !m.VideoColumns {
		t.Error("manifest videoColumns = false, want true for the UP/评论/为你推荐 side columns")
	}
	// The manifest keeps the built-in MyAcFun's channels alongside 推荐.
	var channelIDs []string
	for _, ch := range m.Channels {
		channelIDs = append(channelIDs, ch.ID)
	}
	for _, want := range []string{
		"home", "rank", "channel", "dynamic", "live", "theater",
		"article", "monkey", "mine",
	} {
		if !slices.Contains(channelIDs, want) {
			t.Errorf("manifest channels = %v, missing %s", channelIDs, want)
		}
	}
	// The dock splits the catalog into 视频 / 文章 / 直播 / 剧场 / 猴子推荐 / 我的
	// tabs; 猴子推荐 pulls the monkey sections out of 视频 and 版块 is gone.
	var tabIDs []string
	for _, tab := range m.CatalogTabs {
		tabIDs = append(tabIDs, tab.ID)
	}
	if got, want := tabIDs, []string{"video", "article", "live", "theater", "monkey", "mine"}; !slices.Equal(got, want) {
		t.Errorf("catalogTabs = %v, want %v", got, want)
	}
	if got := m.CatalogTabs[4].Filters; got["kind"] != "monkey" || got["monkeyTab"] != "daily" || got["period"] != "day" {
		t.Errorf("monkey tab filters = %v, want kind=monkey monkeyTab=daily period=day", got)
	}
	if mine, ok := m.CatalogTabs[5].Filters["kind"]; !ok || mine != "mine" {
		t.Errorf("mine tab filters = %v, want kind=mine", m.CatalogTabs[5].Filters)
	}
	if slices.Contains(m.CatalogTabs[0].ShowFilters, "kind") {
		t.Errorf("video tab should drop the 版块 filter row: %v", m.CatalogTabs[0].ShowFilters)
	}
	var groupKeys []string
	for _, fg := range m.CatalogFilters {
		groupKeys = append(groupKeys, fg.Key)
	}
	if slices.Contains(groupKeys, "kind") {
		t.Errorf("catalogFilters still declares 版块: %v", groupKeys)
	}
	for _, key := range []string{"monkeyTab", "period", "channel", "sort", "liveTab", "theaterKind", "mineTab"} {
		if !slices.Contains(groupKeys, key) {
			t.Errorf("catalogFilters groups = %v, missing %q for its tab's filter bar", groupKeys, key)
		}
	}
	var monkeyTabVals, mineTabVals []string
	for _, fg := range m.CatalogFilters {
		switch fg.Key {
		case "monkeyTab":
			for _, opt := range fg.Options {
				monkeyTabVals = append(monkeyTabVals, opt.Value)
			}
		case "mineTab":
			for _, opt := range fg.Options {
				mineTabVals = append(mineTabVals, opt.Value)
			}
		}
	}
	if got, want := monkeyTabVals, []string{"daily", "banana", "banana_article"}; !slices.Equal(got, want) {
		t.Errorf("monkeyTab options = %v, want %v", got, want)
	}
	// 我的收藏 merged with 收藏夹: five entries, no standalone favfolders option.
	if got, want := mineTabVals, []string{"dynamic", "history", "favorites", "shows", "notices"}; !slices.Equal(got, want) {
		t.Errorf("mineTab options = %v, want %v", got, want)
	}
	// 文章 is its own tab, so the 分区 filter no longer offers channel 63 文章.
	for _, fg := range m.CatalogFilters {
		if fg.Key != "channel" {
			continue
		}
		for _, opt := range fg.Options {
			if opt.Value == "63" || opt.Label == "文章" {
				t.Errorf("channel filter still offers 文章: %+v", opt)
			}
		}
	}
	if id, _, _, ok := m.MatchOpen("https://www.acfun.cn/v/ac12345678"); !ok || id != "12345678" {
		t.Errorf("MatchOpen = (%q, %v), want (12345678, true)", id, ok)
	}
	if !m.MatchesAlias("myacfun") || !m.MatchesAlias("acfun-plugin") {
		t.Error("expected myacfun / acfun-plugin aliases")
	}
}

func TestAcFunPluginHooks(t *testing.T) {
	const pageInfo = `{"dougaId":"12345","currentVideoId":"12345","title":"测试视频","description":"简介","coverUrl":"https://cdn.acfun.cn/cover.jpg","durationMillis":185000,"tagList":[{"name":"动画"}],"user":{"name":"UP主","href":"/u/999","headUrl":"https://cdn.acfun.cn/a.png"},"currentVideoInfo":{"id":"998877","ksPlayJson":"{\"adaptationSet\":[{\"representation\":[{\"qualityType\":\"1080p\",\"qualityLabel\":\"1080P\",\"url\":\"https://vod.acfun.cn/video/index.m3u8?pkey=abc\"}]}]}"},"commentCount":3,"viewCount":12000,"danmakuCount":2,"likeCount":5,"stowCount":1,"createTime":"2026-01-01 00:00:00"}`
	html := "<html><script>window.pageInfo = window.videoInfo = " + pageInfo + ";</script></html>"

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		switch r.URL.Path {
		case "/rest/pc-direct/page/queryNavigators":
			_, _ = fmt.Fprint(w, `{"result":0,"data":[{"cid":"1","navName":"动画","children":[{"cid":"10","navName":"番剧"}]}]}`)
		case "/rest/pc-direct/rank/channel":
			switch r.URL.Query().Get("rankPeriod") {
			case "DAY", "THREE_DAYS", "WEEK":
			default:
				_, _ = fmt.Fprint(w, `{"result":11,"error_msg":"bad rank period"}`)
				return
			}
			_, _ = fmt.Fprint(w, `{"result":0,"rankList":[{"dougaId":"12345","contentTitle":"测试视频","videoCover":"https://cdn.acfun.cn/c.jpg","userName":"UP主","userId":"999","contributeTime":1767225600000,"duration":185000,"viewCount":12000}]}`)
		case "/rest/pc-direct/channel/resource/query/match":
			_, _ = fmt.Fprint(w, `{"result":0,"total":40,"feed":[{"dougaId":"12345","title":"测试视频","coverUrl":"https://cdn.acfun.cn/c.jpg","user":{"name":"UP主","id":"999"},"createTimeMillis":1767225600000,"durationMillis":185000}]}`)
		case "/rest/pc-direct/search/video":
			_, _ = fmt.Fprint(w, `{"result":0,"pageNum":3,"videoList":[{"contentId":"12345","title":"测试视频","coverUrl":"https://cdn.acfun.cn/c.jpg","userName":"UP主","userId":"999","ctime":1767225600000,"playDuration":"03:05"}]}`)
		case "/v/ac12345":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = fmt.Fprint(w, html)
		case "/rest/pc-direct/new-danmaku/list":
			_, _ = fmt.Fprint(w, `{"result":0,"danmakus":[{"body":"前排","position":1200,"color":16777215,"mode":1}]}`)
		case "/rest/pc-direct/comment/list":
			if r.URL.Query().Get("sourceType") != "3" || r.URL.Query().Get("sourceId") != "12345" {
				_, _ = fmt.Fprint(w, `{"result":11,"error_msg":"bad comment source"}`)
				return
			}
			_, _ = fmt.Fprint(w, `{"result":0,"totalPage":2,"commentCount":25,"rootComments":[{"commentId":"c1","userName":"路人","avatarImage":"https://cdn.acfun.cn/u.png","content":"好玩","postDate":"1小时前","likeCount":7,"subCommentCount":2,"floor":1}]}`)
		case "/rest/pc-direct/comment/sublist":
			if r.URL.Query().Get("rootCommentId") != "c1" || r.URL.Query().Get("sourceType") != "3" {
				_, _ = fmt.Fprint(w, `{"result":11,"error_msg":"bad reply source"}`)
				return
			}
			_, _ = fmt.Fprint(w, `{"result":0,"totalPage":2,"subComments":[{"commentId":"r1","userName":"回复者","avatarImage":"https://cdn.acfun.cn/r.png","content":"回复内容","postDate":"刚刚","likeCount":1,"replyToUserName":"路人"}]}`)
		case "/rest/pc-direct/user/personalInfo":
			_, _ = fmt.Fprint(w, `{"result":0,"info":{"userId":"999","userName":"UP主","headUrl":"https://cdn.acfun.cn/a.png"}}`)
		default:
			http.Error(w, "unexpected path "+r.URL.Path, http.StatusNotFound)
		}
	}))
	defer srv.Close()

	inst, _ := openTestAcFun(t, srv.URL)
	ctx := context.Background()

	hf, err := inst.HomeFeed(ctx, "")
	if err != nil || len(hf.Sections) == 0 {
		t.Fatalf("HomeFeed: %v, sections=%d", err, len(hf.Sections))
	}
	var sectionIDs []string
	for _, sec := range hf.Sections {
		sectionIDs = append(sectionIDs, sec.ID)
	}
	for _, want := range []string{"rank-day", "rank-3d", "rank-week", "channel-latest"} {
		if !slices.Contains(sectionIDs, want) {
			t.Errorf("HomeFeed sections = %v, missing %s", sectionIDs, want)
		}
	}
	found := false
	for _, sec := range hf.Sections {
		for _, c := range sec.Cards {
			if c.ID == "12345" && c.Title == "测试视频" && c.PosterURL != "" {
				found = true
			}
		}
	}
	if !found {
		t.Fatalf("HomeFeed cards missing expected video: %+v", hf.Sections)
	}

	bp, err := inst.BrowseCatalog(ctx, BrowseQuery{Query: "测试"})
	if err != nil || len(bp.Cards) != 1 || bp.Cards[0].ID != "12345" {
		t.Fatalf("BrowseCatalog: %v, cards=%+v", err, bp.Cards)
	}
	// A home section's 查看全部 opens the list named by More via Filters["list"].
	for _, list := range []string{"rank", "channel"} {
		pg, lerr := inst.BrowseCatalog(ctx, BrowseQuery{Filters: map[string]string{"list": list}})
		if lerr != nil || len(pg.Cards) != 1 {
			t.Errorf("BrowseCatalog(list=%s): err=%v cards=%d", list, lerr, len(pg.Cards))
		}
	}
	sug, err := inst.Suggest(ctx, "测试")
	if err != nil || len(sug) != 1 || sug[0].VariantID != "12345" {
		t.Fatalf("Suggest: %v, sug=%+v", err, sug)
	}

	det, err := inst.Detail(ctx, "12345")
	if err != nil || det.Card.Title != "测试视频" || det.Card.ID != "12345" || det.Card.WorkID != "12345" {
		t.Fatalf("Detail: %v, card=%+v", err, det.Card)
	}
	if det.Card.PosterURL != "https://cdn.acfun.cn/cover.jpg" || det.Card.DurationSec != 185 {
		t.Fatalf("Detail cover/duration: %+v", det.Card)
	}
	if det.Social == nil || det.Social.Likes != 5 || det.Social.Collects != 1 || det.Social.Comments != 3 || det.Social.AuthorID != "999" {
		t.Fatalf("Detail social: %+v", det.Social)
	}
	if _, err := inst.Detail(ctx, "12/../bad"); err == nil {
		t.Fatal("Detail with a malformed video id should fail")
	}
	if len(det.Variants) != 0 {
		t.Fatalf("Detail variants should be empty, got %+v", det.Variants)
	}
	if len(det.Tags) != 1 || det.Tags[0].Label != "动画" {
		t.Fatalf("Detail tags: %+v", det.Tags)
	}
	eps, err := inst.Episodes(ctx, "12345", 0, 10)
	if err != nil || len(eps.Episodes) != 1 || eps.Episodes[0].ID != "998877" {
		t.Fatalf("Episodes: %v, eps=%+v", err, eps.Episodes)
	}
	tok := eps.Episodes[0].Token
	ep, err := inst.ResolveEpisode(ctx, tok)
	if err != nil || ep.EpisodeID != "998877" || len(ep.Lines) != 1 || ep.Lines[0].URLKind != "m3u8" {
		t.Fatalf("ResolveEpisode: %v, ep=%+v", err, ep)
	}
	stream, err := inst.ResolvePlayable(ctx, tok, "")
	if err != nil || !strings.Contains(stream.StreamURL, "vod.acfun.cn/video/index.m3u8") {
		t.Fatalf("ResolvePlayable: %v, stream=%+v", err, stream)
	}
	if stream.URLKind != "m3u8" || stream.EpisodeID != "998877" || stream.EpisodeToken != tok {
		t.Fatalf("ResolvePlayable kind/episode: %+v", stream)
	}
	if !strings.Contains(stream.Headers["User-Agent"], "Chrome/") || stream.Headers["Referer"] == "" {
		t.Fatalf("ResolvePlayable headers: %+v", stream.Headers)
	}
	dm, err := inst.Danmaku(ctx, DanmakuRequest{EpisodeID: "998877"})
	if err != nil || len(dm) != 1 || dm[0].Text != "前排" || dm[0].TimeMs != 1200 {
		t.Fatalf("Danmaku: %v, dm=%+v", err, dm)
	}
	var cm Commenter = inst
	cp, err := cm.Comments(ctx, "12345", "1", "", "")
	if err != nil || len(cp.Comments) != 1 || cp.Comments[0].Text != "好玩" {
		t.Fatalf("Comments: %v, cp=%+v", err, cp)
	}
	if !cp.HasMore || cp.Cursor != "2" || cp.Comments[0].Author != "路人" || cp.Comments[0].Avatar != "https://cdn.acfun.cn/u.png" || cp.Comments[0].ReplyCount != 2 {
		t.Fatalf("Comments page: %+v", cp)
	}
	rep, err := cm.Comments(ctx, "12345", "", "c1", "")
	if err != nil || len(rep.Comments) != 0 || len(rep.Replies) != 1 || rep.Replies[0].Text != "回复内容" || rep.Replies[0].ReplyTo != "路人" || !rep.ReplyHasMore || rep.ReplyCursor != "2" {
		t.Fatalf("CommentReplies: %v, rep=%+v", err, rep)
	}
	var ia Interactor = inst
	if err := ia.Interact(ctx, "12345", InteractLike, true); err != nil {
		// setLike needs a live AcFun token endpoint; only local paths are asserted here.
		if !strings.Contains(err.Error(), "404") && !strings.Contains(err.Error(), "HTTP") {
			t.Fatalf("Interact: %v", err)
		}
	}
	auth, err := inst.AuthStatus(ctx)
	if err != nil || !auth.SignedIn || auth.UserID != "999" {
		t.Fatalf("AuthStatus: %v, auth=%+v", err, auth)
	}
	raw, _ := json.Marshal(hf)
	if !strings.Contains(string(raw), "测试视频") {
		t.Fatalf("HomeFeed marshal: %s", raw)
	}
}

func TestAcFunPluginHomeFeedErrorKeepsReason(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "blocked", http.StatusForbidden)
	}))
	defer srv.Close()
	inst, _ := openTestAcFun(t, srv.URL)
	_, err := inst.HomeFeed(context.Background(), "")
	if err == nil || !strings.Contains(err.Error(), "首页加载失败") || !strings.Contains(err.Error(), "HTTP 403") {
		t.Fatalf("HomeFeed error = %v, want 首页加载失败 with HTTP 403 reason", err)
	}
}
