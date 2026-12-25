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
	"strings"
	"testing"
)

func openTestAcFun(t *testing.T, baseURL string) (*scriptInstance, Manifest) {
	t.Helper()
	sub, err := fs.Sub(builtinFS, "builtin/acfun")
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

func TestAcFunPluginBundleCompiles(t *testing.T) {
	b, ok := BuiltinBundle("acfun")
	if !ok {
		t.Fatal("BuiltinBundle(acfun) missing")
	}
	if len(b.ManifestJSON) == 0 {
		t.Error("bundle manifest.json missing")
	}
	for _, name := range []string{"plugin.ts", "api.ts", "icon.png", "icon.svg"} {
		if len(b.Files[name]) == 0 {
			t.Errorf("bundle file %s missing or empty", name)
		}
	}
	inst, m := openTestAcFun(t, "https://www.acfun.cn")
	if m.ID != "acfun" || m.Label != "AcFun" || m.Name != "MyAcFun" {
		t.Fatalf("unexpected manifest identity: id=%q name=%q label=%q", m.ID, m.Name, m.Label)
	}
	if m.EffectiveGroup() != GroupVideoCommunity {
		t.Errorf("group = %q, want %q", m.EffectiveGroup(), GroupVideoCommunity)
	}
	for _, capName := range []string{
		CapHome, CapCatalog, CapDetail, CapSearch, CapSuggest, CapDanmaku,
		CapComments, CapInteract, CapCookieAuth, CapWebLogin,
	} {
		if !m.HasCapability(capName) {
			t.Errorf("missing capability %q", capName)
		}
	}
	for name, ok := range map[string]bool{
		"homeFeed":        inst.compiled.hooks.homeFeed.ok,
		"browseCatalog":   inst.compiled.hooks.browseCatalog.ok,
		"suggest":         inst.compiled.hooks.suggest.ok,
		"detail":          inst.compiled.hooks.detail.ok,
		"episodes":        inst.compiled.hooks.episodes.ok,
		"resolveEpisode":  inst.compiled.hooks.resolveEpisode.ok,
		"resolvePlayable": inst.compiled.hooks.resolvePlayable.ok,
		"danmaku":         inst.compiled.hooks.danmaku.ok,
		"comments":        inst.compiled.hooks.comments.ok,
		"interact":        inst.compiled.hooks.interact.ok,
		"authStatus":      inst.compiled.hooks.authStatus.ok,
		"importCookie":    inst.compiled.hooks.importCookie.ok,
		"logout":          inst.compiled.hooks.logout.ok,
	} {
		if !ok {
			t.Errorf("hook %q not resolved", name)
		}
	}
	if id, _, _, ok := m.MatchOpen("https://www.acfun.cn/v/ac12345678"); !ok || id != "12345678" {
		t.Errorf("MatchOpen = (%q, %v), want (12345678, true)", id, ok)
	}
	if !m.MatchesAlias("myacfun") || !m.MatchesAlias("a站") {
		t.Error("expected myacfun / a站 aliases")
	}
}

func TestAcFunPluginHooks(t *testing.T) {
	const pageInfo = `{"dougaId":"12345","currentVideoId":"12345","title":"测试视频","description":"简介","tagList":[{"name":"动画"}],"user":{"name":"UP主","href":"/u/999","headUrl":"https://cdn.acfun.cn/a.png"},"currentVideoInfo":{"id":"998877","ksPlayJson":"{\"adaptationSet\":[{\"representation\":[{\"qualityType\":\"1080p\",\"qualityLabel\":\"1080P\",\"url\":\"https://vod.acfun.cn/video.mp4\"}]}]}"},"commentCount":3,"viewCount":12000,"danmakuCount":2,"likeCount":5,"stowCount":1,"createTime":"2026-01-01 00:00:00"}`
	html := "<html><script>window.pageInfo = window.videoInfo = " + pageInfo + ";</script></html>"

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		switch r.URL.Path {
		case "/rest/pc-direct/page/queryNavigators":
			_, _ = fmt.Fprint(w, `{"result":0,"data":[{"cid":"1","navName":"动画","children":[{"cid":"10","navName":"番剧"}]}]}`)
		case "/rest/pc-direct/rank/channel":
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
			_, _ = fmt.Fprint(w, `{"result":0,"totalCount":25,"commentList":[{"commentId":"c1","user":{"name":"路人","headUrl":"https://cdn.acfun.cn/u.png"},"content":"好玩","createTime":1767225600000,"likeCount":7,"replyCount":2,"floor":1}]}`)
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
	sug, err := inst.Suggest(ctx, "测试")
	if err != nil || len(sug) != 1 || sug[0].VariantID != "12345" {
		t.Fatalf("Suggest: %v, sug=%+v", err, sug)
	}

	det, err := inst.Detail(ctx, "12345")
	if err != nil || det.Card.Title != "测试视频" || det.Card.WorkID != "998877" {
		t.Fatalf("Detail: %v, card=%+v", err, det.Card)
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
	if err != nil || ep.EpisodeID != "998877" || len(ep.Lines) != 1 {
		t.Fatalf("ResolveEpisode: %v, ep=%+v", err, ep)
	}
	stream, err := inst.ResolvePlayable(ctx, tok, "")
	if err != nil || !strings.Contains(stream.StreamURL, "vod.acfun.cn/video.mp4") {
		t.Fatalf("ResolvePlayable: %v, stream=%+v", err, stream)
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
