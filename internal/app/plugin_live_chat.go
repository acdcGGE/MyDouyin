// Copyright 2026 MyDouyin Authors
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/orzogc/acfundanmu"

	"douyin/internal/plugin"
)

// pluginLiveChatMax bounds the live chat rail and its flying overlay.
const pluginLiveChatMax = 300

// pluginLiveChatEvent is one line the live room's chat feed pushes into the
// 弹幕 tab: a chat message (Fly, which also crosses the picture) or one of the
// room's notices (点赞, 进入, 关注, 礼物, 守护团, 分享).
type pluginLiveChatEvent struct {
	Author string
	Avatar string
	Text   string
	Fly    bool
}

// pluginLiveChat is a live room's chat feed state: key is its work id, gen
// fences updates from an earlier connection, and err is the connection line
// the 弹幕 tab shows.
type pluginLiveChat struct {
	key    string
	gen    int
	cancel context.CancelFunc
	err    string
}

// pluginInitLiveComments starts (or keeps) the live room's chat list. Live
// chat is fed by the room's feed, not the plugin's paged comments hook.
func (a *app) pluginInitLiveComments(pl *pluginPlayer) {
	if pl == nil {
		return
	}
	workID := pluginLiveWorkID(pl)
	if workID == "" {
		return
	}
	if pl.comments == nil {
		pl.comments = newPluginComments(workID)
	}
	cm := pl.comments
	cm.live = true
	if !cm.loading && len(cm.items) == 0 {
		cm.loaded = true
		cm.err = ""
	}
}

// pluginEnsureLiveChat opens (or restarts) the live chat feed of pl's room
// once the room is open. A plugin without CapDanmaku has no live chat.
func (a *app) pluginEnsureLiveChat(p *pluginApp, pl *pluginPlayer) {
	if p == nil || pl == nil {
		return
	}
	workID := pluginLiveWorkID(pl)
	if !strings.HasPrefix(workID, "live:") {
		return
	}
	a.pluginInitLiveComments(pl)
	if !p.hasCap(plugin.CapDanmaku) {
		return
	}
	// Tests have no window and no network; a feed injected by a test is enough.
	if a.win == nil && a.pluginLiveChatOpen == nil {
		return
	}
	lc := &pl.liveChat
	if lc.key != workID {
		if lc.cancel != nil {
			lc.cancel()
			lc.cancel = nil
		}
		lc.key = workID
		lc.gen++
		lc.err = ""
	}
	if lc.cancel != nil {
		return
	}
	uid, err := strconv.ParseInt(strings.TrimPrefix(workID, "live:"), 10, 64)
	if err != nil || uid <= 0 {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	lc.cancel = cancel
	lc.gen++
	gen := lc.gen
	lc.err = ""
	if cm := pl.comments; cm != nil && len(cm.items) == 0 {
		cm.loading = true
		cm.loaded = false
		cm.err = ""
	}
	open := a.pluginLiveChatOpen
	go func() {
		if open != nil {
			emit := func(ev pluginLiveChatEvent) {
				a.pluginLiveChatDeliver(p, pl, ctx, gen, ev)
			}
			setState := func(connected bool, errText string) {
				a.pluginLiveChatState(p, pl, ctx, gen, connected, errText)
			}
			_ = open(ctx, uid, emit, setState)
			return
		}
		a.pluginLiveChatRun(ctx, p, pl, uid, gen)
	}()
}

// stopLiveChat cancels the chat feed when the player goes away and fences any
// update still queued from it.
func (pl *pluginPlayer) stopLiveChat() {
	if pl == nil {
		return
	}
	if pl.liveChat.cancel != nil {
		pl.liveChat.cancel()
		pl.liveChat.cancel = nil
	}
	pl.liveChat.gen++
}

// pluginLiveChatDeliver queues one feed line onto the UI thread.
func (a *app) pluginLiveChatDeliver(p *pluginApp, pl *pluginPlayer, ctx context.Context, gen int, ev pluginLiveChatEvent) {
	a.post(func() {
		if ctx.Err() != nil || !a.pluginAlive(p) || p.player != pl || pl.liveChat.gen != gen {
			return
		}
		a.pluginAppendLiveChatEvent(p, pl, ev)
	})
}

// pluginLiveChatState reflects the feed's connection state in the 弹幕 tab.
func (a *app) pluginLiveChatState(p *pluginApp, pl *pluginPlayer, ctx context.Context, gen int, connected bool, errText string) {
	a.post(func() {
		if !a.pluginAlive(p) || p.player != pl || pl.liveChat.gen != gen {
			return
		}
		if connected {
			pl.liveChat.err = ""
		} else {
			pl.liveChat.err = errText
		}
		cm := pl.comments
		if cm == nil || !cm.live {
			return
		}
		if connected {
			cm.loading = false
			cm.loaded = true
			cm.err = ""
			return
		}
		if errText == "" { // connecting
			if len(cm.items) == 0 {
				cm.loading = true
				cm.loaded = false
			}
			return
		}
		if len(cm.items) == 0 {
			cm.loading = false
			cm.loaded = true
		}
	})
}

// pluginAppendLiveChatEvent appends a feed line to the 弹幕 tab and, for a chat
// message with the overlay visible, launches it across the picture too.
func (a *app) pluginAppendLiveChatEvent(p *pluginApp, pl *pluginPlayer, ev pluginLiveChatEvent) {
	if pl == nil || pl.comments == nil || !pl.comments.live {
		return
	}
	cm := pl.comments
	author := strings.TrimSpace(ev.Author)
	if author == "" {
		author = "观众"
	}
	text := strings.TrimSpace(ev.Text)
	if text == "" {
		return
	}
	if ev.Fly && cm.consumeLivePending(author, text) {
		return
	}
	cm.addLiveItem(plugin.CommentItem{
		Author: author,
		Avatar: strings.TrimSpace(ev.Avatar),
		Text:   text,
	})
	if !ev.Fly || p == nil || a.dmHidden(p.mode()) {
		return
	}
	at := pl.at()
	if at < 0 {
		at = 0
	}
	pl.danmaku = append(pl.danmaku, dmBullet{
		At:   at,
		Text: author + "：" + text,
		Seq:  uint64(cm.liveSeq),
	})
	if n := len(pl.danmaku); n > pluginLiveChatMax {
		pl.danmaku = pl.danmaku[n-pluginLiveChatMax:]
	}
}

// pluginLiveChatRun connects to AcFun's live chat through acfundanmu and
// reconnects with a doubling delay, mirroring the built-in player.
func (a *app) pluginLiveChatRun(ctx context.Context, p *pluginApp, pl *pluginPlayer, uid int64, gen int) {
	retry := acfunLiveDmRetryMin
	for ctx.Err() == nil {
		ended := make(chan struct{}, 1)
		ac, err := acfundanmu.NewAcFunLive(acfundanmu.SetLiverUID(uid))
		if err != nil {
			a.pluginLiveChatState(p, pl, ctx, gen, false, "弹幕连接失败，将自动重试")
			select {
			case <-ctx.Done():
				return
			case <-time.After(retry):
			}
			retry = min(retry*2, acfunLiveDmRetryMax)
			continue
		}
		a.pluginLiveChatState(p, pl, ctx, gen, true, "")
		emit := func(ev pluginLiveChatEvent) {
			a.pluginLiveChatDeliver(p, pl, ctx, gen, ev)
		}
		ac.OnRecentComment(func(_ *acfundanmu.AcFunLive, cs []acfundanmu.Comment) {
			for _, c := range cs {
				user := strings.TrimSpace(c.Nickname)
				text := strings.TrimSpace(c.Content)
				if user == "" || text == "" {
					continue
				}
				emit(pluginLiveChatEvent{Author: user, Avatar: c.Avatar, Text: text})
			}
		})
		ac.OnComment(func(_ *acfundanmu.AcFunLive, c *acfundanmu.Comment) {
			if c == nil {
				return
			}
			user := strings.TrimSpace(c.Nickname)
			text := strings.TrimSpace(c.Content)
			if user == "" || text == "" {
				return
			}
			emit(pluginLiveChatEvent{Author: user, Avatar: c.Avatar, Text: text, Fly: true})
		})
		ac.OnLike(func(_ *acfundanmu.AcFunLive, lk *acfundanmu.Like) {
			if lk == nil {
				return
			}
			user := strings.TrimSpace(lk.Nickname)
			if user == "" {
				return
			}
			emit(pluginLiveChatEvent{Author: user, Avatar: lk.Avatar, Text: "点赞了 ❤️"})
		})
		ac.OnEnterRoom(func(_ *acfundanmu.AcFunLive, en *acfundanmu.EnterRoom) {
			if en == nil {
				return
			}
			user := strings.TrimSpace(en.Nickname)
			if user == "" {
				return
			}
			emit(pluginLiveChatEvent{Author: user, Avatar: en.Avatar, Text: "进入直播间"})
		})
		ac.OnFollowAuthor(func(_ *acfundanmu.AcFunLive, fo *acfundanmu.FollowAuthor) {
			if fo == nil {
				return
			}
			user := strings.TrimSpace(fo.Nickname)
			if user == "" {
				return
			}
			emit(pluginLiveChatEvent{Author: user, Avatar: fo.Avatar, Text: "关注了主播"})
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
			count := int(gt.Count)
			if count == 0 {
				count = 1
			}
			emit(pluginLiveChatEvent{Author: user, Avatar: gt.Avatar, Text: fmt.Sprintf("送出 %s ×%d", name, count)})
		})
		ac.OnJoinClub(func(_ *acfundanmu.AcFunLive, jc *acfundanmu.JoinClub) {
			if jc == nil {
				return
			}
			user := strings.TrimSpace(jc.FansInfo.Nickname)
			if user == "" {
				return
			}
			emit(pluginLiveChatEvent{Author: user, Avatar: jc.FansInfo.Avatar, Text: "加入了主播的守护团"})
		})
		ac.OnShareLive(func(_ *acfundanmu.AcFunLive, sh *acfundanmu.ShareLive) {
			if sh == nil {
				return
			}
			user := strings.TrimSpace(sh.Nickname)
			if user == "" {
				return
			}
			emit(pluginLiveChatEvent{Author: user, Avatar: sh.Avatar, Text: "分享了直播间"})
		})
		ac.OnDanmuStop(func(_ *acfundanmu.AcFunLive, err error) {
			if err != nil {
				a.pluginLiveChatState(p, pl, ctx, gen, false, "弹幕已断开")
			} else {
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
		a.pluginLiveChatState(p, pl, ctx, gen, false, "弹幕已断开")
		select {
		case <-ctx.Done():
			return
		case <-time.After(retry):
		}
		retry = min(retry*2, acfunLiveDmRetryMax)
	}
}
