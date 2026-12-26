package app

import (
	"context"
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"douyin/internal/plugin"
)

// pluginLiveSide is the side rail of a live room: the lists of 观众, 贡献,
// 守护 and 礼物, loaded per tab on demand through the plugin's liveSide hook.
type pluginLiveSide struct {
	key      string
	gen      int
	tab      string // "dm", "viewers", "contributors", "guards" or "gifts"
	lists    map[string]*pluginLiveList
	scroll   ui.ScrollState
	giftBusy int64
}

type pluginLiveList struct {
	loaded  bool
	loading bool
	err     string
	users   []plugin.LiveUser
	gifts   []plugin.LiveGift
}

// pluginLiveWorkID is the live room's work id, e.g. "live:777".
func pluginLiveWorkID(pl *pluginPlayer) string {
	if pl == nil {
		return ""
	}
	return strings.TrimSpace(pluginFirstNonEmpty(
		pl.detail.Card.WorkID, pl.detail.Card.ID, pl.card.WorkID, pl.card.ID))
}

// pluginLiveRoom reports whether the player is an AcFun live room.
func pluginLiveRoom(pl *pluginPlayer) bool {
	return strings.HasPrefix(pluginLiveWorkID(pl), "live:")
}

// pluginLiveDrawer is a live room's side rail: the host's avatar, name, UID
// and follow state over tabs for 弹幕, 观众, 贡献, 守护 and 礼物.
func (a *app) pluginLiveDrawer(c *ui.Context, p *pluginApp, pl *pluginPlayer, prefix string, drawerW float32) {
	card := pluginVideoSideCard(pl)
	workID := pluginLiveWorkID(pl)
	authorID := strings.TrimPrefix(workID, "live:")
	authorName := "UP主"
	if len(card.Actors) > 0 && strings.TrimSpace(card.Actors[0]) != "" {
		authorName = strings.TrimSpace(card.Actors[0])
	}
	side := &pl.liveSide
	if side.key != workID {
		*side = pluginLiveSide{key: workID, gen: side.gen + 1}
	}
	if side.tab == "" {
		side.tab = "dm"
	}
	type liveTab struct {
		id    string
		label string
	}
	tabs := []liveTab{
		{"dm", "弹幕"},
		{"viewers", "观众"},
		{"contributors", "贡献"},
		{"guards", "守护"},
		{"gifts", "礼物"},
	}
	tab := side.tab
	known := false
	for _, t := range tabs {
		if t.id == tab {
			known = true
			break
		}
	}
	if !known {
		tab = "dm"
		side.tab = "dm"
	}
	if tab != "dm" {
		a.pluginEnsureLiveSide(p, pl, tab)
	}
	social := pl.detail.Social
	ui.Column(c.Key(prefix+"-live-drawer")).Width(drawerW).Shrink(0).MinHeight(0).Radius(12).
		Background(pal.raised).Border(1, pal.cardBorder).Clip().Children(func() {
		ui.Row(c.Key(prefix + "-live-head")).Height(54).PaddingX(10).Gap(9).AlignItems(ui.Center).Children(func() {
			a.pluginAvatar(c, p, card.AvatarURL, authorName, 36)
			ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(2).Children(func() {
				rawText(c, authorName).FontSize(13).FontWeight(600).TextColor(pal.strong).SingleLine()
				if authorID == "" {
					ui.Text(c, tl("载入中…")).FontSize(11).TextColor(pal.faint).SingleLine()
				} else {
					ui.Text(c, fmt.Sprintf("UID %s", authorID)).FontSize(11).TextColor(pal.faint).SingleLine()
				}
			})
			if _, canInteract := p.inst.(plugin.Interactor); canInteract && p.hasCap(plugin.CapInteract) {
				following := social != nil && social.Following
				lbl := onOff(following, "已关注", "关注")
				fb := ui.ButtonBase(c.Key(prefix + "-live-follow")).Height(26).PaddingX(10).Radius(13).Center().
					FocusRing(false).Disabled(pl.interactBusy[plugin.InteractFollow]).Label(tl(lbl))
				bg, fg := pal.accent, white
				if following {
					bg, fg = pal.well, pal.muted
				}
				fb.Background(bg).Children(func() {
					ui.Text(c, tl(lbl)).FontSize(11.5).FontWeight(600).TextColor(fg).SingleLine()
				})
				if fb.Clicked() {
					a.pluginPlayerInteract(p, pl, plugin.InteractFollow)
				}
			}
		})
		ui.Row(c.Key(prefix + "-live-tabs")).Height(40).PaddingX(10).Gap(4).AlignItems(ui.Center).Children(func() {
			for _, t := range tabs {
				on := t.id == tab
				b := ui.ButtonBase(c.Key(prefix + "-live-tab:" + t.id)).Grow(1).Basis(0).Height(30).
					Radius(8).FocusRing(false).Label(tl(t.label))
				switch {
				case on:
					b.Background(pal.accent.Alpha(0.1))
				case b.Hovered():
					b.Background(pal.hover)
				}
				b.Children(func() {
					ui.Text(c, tl(t.label)).FontSize(12.5).FontWeight(onOff(on, 700, 500)).
						TextColor(onOff(on, pal.accent, pal.muted)).SingleLine()
				})
				if b.Clicked() && side.tab != t.id {
					side.tab = t.id
					side.scroll = ui.ScrollState{}
				}
			}
			if iconButton(c.Key(prefix+"-live-drawer-close"), iconClose, 14, pal.muted, "收起侧栏").Clicked() {
				pl.drawerOpen = false
			}
		})
		ui.Box(c).Height(1).Background(pal.hairline)
		switch tab {
		case "dm":
			a.pluginEnsureLiveChat(p, pl)
			ui.Scroll(c.Key(prefix+"-live-dm")).Grow(1).MinHeight(0).Padding(10, 12, 12, 12).
				TrackScroll(&side.scroll).Children(func() {
				if pl.liveChat.err != "" {
					ui.Text(c, tl(pl.liveChat.err)).FontSize(11).TextColor(pal.danger).Margin(0, 0, 4, 0)
				}
				a.pluginCommentsSection(c, p, pl.comments, "")
			})
		case "gifts":
			a.pluginLiveGiftPane(c, p, pl, prefix+"-live-gifts", side)
		default:
			a.pluginLiveRankPane(c, p, pl, prefix+"-live-"+tab, tab, side)
		}
	})
}

// pluginEnsureLiveSide asks the plugin for one live side list the first time
// its tab shows.
func (a *app) pluginEnsureLiveSide(p *pluginApp, pl *pluginPlayer, tab string) {
	if p == nil || pl == nil || p.inst == nil || tab == "" || tab == "dm" {
		return
	}
	prov, ok := p.inst.(plugin.LiveSideProvider)
	if !ok {
		return
	}
	side := &pl.liveSide
	workID := pluginLiveWorkID(pl)
	if workID == "" || side.key != workID {
		return
	}
	if side.lists == nil {
		side.lists = map[string]*pluginLiveList{}
	}
	l := side.lists[tab]
	if l == nil {
		l = &pluginLiveList{}
		side.lists[tab] = l
	}
	if l.loaded || l.loading {
		return
	}
	l.loading = true
	gen := side.gen
	tabCopy := tab
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), pluginRequestTimeout)
		page, err := prov.LiveSide(ctx, workID, tabCopy)
		cancel()
		a.post(func() {
			if !a.pluginAlive(p) || p.player != pl || pl.liveSide.gen != gen {
				return
			}
			cur := pl.liveSide.lists[tabCopy]
			if cur == nil {
				return
			}
			cur.loading = false
			cur.loaded = true
			if err != nil {
				cur.err = err.Error()
				return
			}
			cur.err = ""
			cur.users = page.Users
			cur.gifts = page.Gifts
		})
	}()
}

func (a *app) pluginLiveRankPane(c *ui.Context, p *pluginApp, pl *pluginPlayer, key, tab string, side *pluginLiveSide) {
	l := side.lists[tab]
	empty := map[string]string{
		"viewers":      "暂无观众",
		"contributors": "暂无贡献",
		"guards":       "暂无守护",
	}[tab]
	switch {
	case l != nil && l.loading && !l.loaded:
		a.pluginLiveCenterNote(c, key+"-loading", "载入中…")
	case l != nil && l.err != "" && len(l.users) == 0:
		a.pluginLiveErrorCenter(c, key, l.err, func() {
			l.err, l.loaded, l.loading = "", false, false
			a.pluginEnsureLiveSide(p, pl, tab)
		})
	case l == nil || len(l.users) == 0:
		a.pluginLiveCenterNote(c, key+"-empty", empty)
	default:
		ui.Scroll(c.Key(key+"-scroll")).Grow(1).MinHeight(0).Padding(6, 8, 8, 8).Gap(2).
			TrackScroll(&side.scroll).Children(func() {
			for i, u := range l.users {
				a.pluginLiveUserRow(c, p, fmt.Sprintf("%s:%d:%s", key, i, u.ID), i, tab, u)
			}
		})
	}
}

func (a *app) pluginLiveUserRow(c *ui.Context, p *pluginApp, key string, rank int, tab string, u plugin.LiveUser) {
	name := pluginFirstNonEmpty(u.Name, u.ID)
	b := ui.ButtonBase(c.Key(key)).Row().FillWidth().Height(40).Padding(4, 8).Gap(8).Radius(8).
		AlignItems(ui.Center).Justify(ui.Start).FocusRing(false).Label(rawStr(name))
	if b.Hovered() {
		b.Background(pal.hover)
	}
	b.Children(func() {
		ui.Text(c, fmt.Sprintf("%d", rank+1)).Width(18).FontSize(11.5).
			TextColor(onOff(rank < 3, pal.accent, pal.faint)).SingleLine()
		a.pluginAvatar(c, p, u.Avatar, name, 24)
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(1).Children(func() {
			rawText(c, name).FontSize(12.5).TextColor(pal.text).SingleLine()
			if tab == "guards" && u.Friendship > 0 {
				ui.Text(c, tl(fmt.Sprintf("亲密度 %d", u.Friendship))).FontSize(10.5).TextColor(pal.faint).SingleLine()
			}
		})
		if u.Note != "" {
			rawText(c, u.Note).FontSize(10.5).TextColor(pal.faint).SingleLine()
		}
	})
	if b.Clicked() && u.ID != "" {
		a.pluginOpenUser(p, plugin.NoteUser{ID: u.ID, Name: u.Name})
	}
}

func (a *app) pluginLiveGiftPane(c *ui.Context, p *pluginApp, pl *pluginPlayer, key string, side *pluginLiveSide) {
	l := side.lists["gifts"]
	switch {
	case l != nil && l.loading && !l.loaded:
		a.pluginLiveCenterNote(c, key+"-loading", "载入中…")
	case l != nil && l.err != "" && len(l.gifts) == 0:
		a.pluginLiveErrorCenter(c, key, l.err, func() {
			l.err, l.loaded, l.loading = "", false, false
			a.pluginEnsureLiveSide(p, pl, "gifts")
		})
	case l == nil || len(l.gifts) == 0:
		a.pluginLiveCenterNote(c, key+"-empty", "暂无礼物")
	default:
		const cols = 3
		gifts := l.gifts
		ui.Scroll(c.Key(key+"-scroll")).Grow(1).MinHeight(0).Padding(8, 8, 10, 8).Gap(4).
			TrackScroll(&side.scroll).Children(func() {
			for i := 0; i < len(gifts); i += cols {
				ui.Row(c.Key(fmt.Sprintf("%s-row:%d", key, i))).Gap(4).Children(func() {
					for j := 0; j < cols; j++ {
						idx := i + j
						if idx >= len(gifts) {
							ui.Box(c).Grow(1).Basis(0)
							continue
						}
						g := gifts[idx]
						b := ui.ButtonBase(c.Key(fmt.Sprintf("%s-gift:%d", key, g.ID))).Grow(1).Basis(0).
							Height(88).Radius(8).Center().Gap(2).FocusRing(false).Disabled(side.giftBusy != 0).
							Label(rawStr(g.Name))
						if b.Hovered() {
							b.Background(pal.hover)
						}
						b.Children(func() {
							box := ui.Box(c).Width(42).Height(42)
							box.Children(func() {
								if g.Pic != "" && p.img != nil {
									if bmp := p.img.getSized(g.Pic, 84); bmp != nil {
										ui.Image(c, bmp).Absolute().Top(0).Left(0).Right(0).Bottom(0).Fit(ui.Contain)
									}
								}
							})
							rawText(c, g.Name).FontSize(10.5).TextColor(pal.muted).SingleLine().MaxWidth(84)
							if g.Price > 0 {
								ui.Text(c, tl(fmt.Sprintf("%d AC币", g.Price))).FontSize(9.5).TextColor(pal.faint).SingleLine()
							}
						})
						if b.Clicked() {
							a.pluginSendLiveGift(p, pl, g)
						}
					}
				})
			}
		})
	}
}

func (a *app) pluginLiveCenterNote(c *ui.Context, key, text string) {
	ui.Column(c.Key(key)).Grow(1).Center().Padding(0, 16).Children(func() {
		ui.Text(c, tl(text)).FontSize(12.5).TextColor(pal.faint)
	})
}

func (a *app) pluginLiveErrorCenter(c *ui.Context, key, errMsg string, retry func()) {
	ui.Column(c.Key(key+"-err")).Grow(1).Center().Padding(0, 16).Gap(8).Children(func() {
		rawText(c, errMsg).FontSize(11.5).TextColor(pal.faint).MaxLines(3)
		if ui.Button(c.Key(key+"-retry"), tl("重试")).Clicked() {
			retry()
		}
	})
}

func (a *app) pluginSendLiveGift(p *pluginApp, pl *pluginPlayer, gift plugin.LiveGift) {
	if p == nil || pl == nil || p.inst == nil || pl.liveSide.giftBusy != 0 || gift.ID <= 0 {
		return
	}
	gf, ok := p.inst.(plugin.LiveGifter)
	if !ok {
		return
	}
	workID := pluginLiveWorkID(pl)
	if workID == "" {
		return
	}
	pl.liveSide.giftBusy = gift.ID
	name := gift.Name
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), pluginRequestTimeout)
		err := gf.SendLiveGift(ctx, workID, gift.ID, 1)
		cancel()
		a.post(func() {
			if !a.pluginAlive(p) || p.player != pl {
				return
			}
			pl.liveSide.giftBusy = 0
			if err != nil {
				a.toast = fmt.Sprintf("送礼失败：%s", err.Error())
				return
			}
			a.toast = fmt.Sprintf("已送出 %s", name)
		})
	}()
}
