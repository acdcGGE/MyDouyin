// Copyright 2026 MyDouyin Authors
// SPDX-License-Identifier: Apache-2.0

package plugin

import (
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// AcFun's login stores the session cookie for www.acfun.cn, but the token
// service lives on id.app.acfun.cn: interactions must carry the site's
// cookies there or every 点赞 answers HTTP 401, the way the Go client sends
// its whole cookie jar to every AcFun host. 剧场's 追剧 and 投蕉 post to
// www.acfun.cn but browse the episode list first, so they run through the
// same authenticated mock.
func TestAcFunPluginSendsSessionCookieToTokenHost(t *testing.T) {
	var mu sync.Mutex
	seen := map[string]string{} // "host path" -> Cookie header
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ck := r.Header.Get("Cookie")
		mu.Lock()
		seen[r.Host+" "+r.URL.Path] = ck
		mu.Unlock()
		if strings.HasPrefix(r.URL.Path, "/rest/") && !strings.Contains(ck, "acPasstoken=TOK") {
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = fmt.Fprint(w, `{"result":-401,"error_msg":"token value error"}`)
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		switch r.URL.Path {
		case "/rest/web/token/get":
			_, _ = fmt.Fprint(w, `{"result":0,"userId":"977590","acfun.midground.api_st":"ST"}`)
		case "/rest/zt/interact/add", "/rest/zt/interact/delete":
			_, _ = fmt.Fprint(w, `{"result":1}`)
		case "/rest/pc-direct/favorite":
			_, _ = fmt.Fprint(w, `{"result":0}`)
		case "/rest/pc-direct/banana/throwBanana":
			_, _ = fmt.Fprint(w, `{"result":0,"extData":{"bananaRealCount":1}}`)
		case "/bangumi/aa1001":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = fmt.Fprint(w, `<html><script>window.pageInfo = window.bangumiData = {"bangumiId":"1001","bangumiTitle":"剧场","bangumiLikeCount":3,"bangumiBananaCount":2,"bangumiIsLike":false,"isThrowBanana":false,"isFavorite":false}; window.bangumiList = {"items":[{"itemId":1,"videoId":2001,"title":"第1集"}]};</script></html>`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	inst, _ := openTestAcFun(t, "https://www.acfun.cn")
	if err := inst.net.sessions.importCookie("acPasstoken=TOK", "www.acfun.cn", "www.acfun.cn"); err != nil {
		t.Fatalf("importCookie: %v", err)
	}
	// Keep the real AcFun hosts in the URLs so cookie scoping is exercised,
	// and dial the mock TLS server for every one of them.
	addr := srv.Listener.Addr().String()
	tr := &http.Transport{
		DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, network, addr)
		},
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
	}
	defer tr.CloseIdleConnections()
	inst.net.tr = tr
	inst.net.h1 = tr

	ctx := context.Background()
	calls := []struct {
		work, action string
		on           bool
	}{
		{"12345", InteractLike, true},           // 视频点赞: id.app token + kuaishouzt
		{"article:4001", InteractLike, true},    // 文章点赞: id.app token + kuaishouzt
		{"theater:1001", InteractCollect, true}, // 剧场追剧: www favorite
		{"theater:1001", InteractBanana, true},  // 剧场投蕉: bangumi page + www banana
	}
	for _, c := range calls {
		if err := inst.Interact(ctx, c.work, c.action, c.on); err != nil {
			t.Errorf("Interact(%s %s): %v", c.work, c.action, err)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	for _, key := range []string{
		"id.app.acfun.cn /rest/web/token/get",
		"kuaishouzt.com /rest/zt/interact/add",
		"www.acfun.cn /rest/pc-direct/favorite",
		"www.acfun.cn /rest/pc-direct/banana/throwBanana",
	} {
		if !strings.Contains(seen[key], "acPasstoken=TOK") {
			t.Errorf("%s cookie = %q, want the site session", key, seen[key])
		}
	}
}
