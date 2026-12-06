package app

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"douyin/internal/acfun"
)

// acfunView draws the MyAcFun mode: rank tabs or search results, and the
// built-in player for the selected video.
func (a *app) acfunView(c *ui.Context, d *acfunApp) {
	if d == nil {
		return
	}
	if d.img != nil {
		defer d.img.sweep()
	}
	a.acfunEnsureLoaded(d)

	// 全屏 keeps the player alone; Escape or the control's button returns.
	if (a.theater || a.fullScreen()) && d.player != nil {
		ui.Column(c.Key("acfun-root")).Fill().Children(func() {
			a.mainVideo.background(c, pal.bg)
			ui.Column(c.Key("acfun-body")).Fill().Children(func() {
				a.acfunPlayerView(c, d)
			})
		})
		return
	}

	_, winH := c.Size()
	ui.Box(c.Key("acfun-root")).Fill().Children(func() {
		a.mainVideo.background(c, pal.bg)
		a.modeDock(c, "acfun-dock", winH, []modeDockItem{
			{key: "home", icon: iconCompass, label: "首页", active: !d.searching && d.section == 0},
			{key: "live", icon: iconLive, label: "直播", active: !d.searching && d.section == 1},
			{key: "theater", icon: iconGrid, label: "剧场", active: !d.searching && d.section == 3},
			{key: "monkey", icon: iconSpark, label: "猴子推荐", active: !d.searching && d.section == 2},
			{key: "search", icon: iconSearch, label: "搜索", active: d.searching},
		}, func(key string) {
			switch key {
			case "home":
				a.acfunSetSection(d, 0)
			case "live":
				a.acfunSetSection(d, 1)
			case "theater":
				a.acfunSetSection(d, 3)
			case "monkey":
				a.acfunSetSection(d, 2)
			case "search":
				a.acfunStopPlayer(d)
				d.user = nil
				d.focusSearch = true
			}
		})
		a.topRight(c)
		ui.Row(c.Key("acfun-main-row")).Fill().AlignItems(ui.Stretch).Children(func() {
			ui.Column(c.Key("acfun-main")).Grow(1).Children(func() {
				a.acfunTopBar(c, d)
				ui.Column(c.Key("acfun-body")).Grow(1).PaddingStart(contentLeft).Children(func() {
					if d.player != nil {
						a.acfunPlayerView(c, d)
					} else if d.user != nil {
						a.acfunUserView(c, d)
					} else if d.series != nil && !d.searching {
						a.acfunTheaterDetail(c, d)
					} else {
						a.acfunListView(c, d)
					}
				})
			})
		})
	})
}

func (a *app) acfunTopBar(c *ui.Context, d *acfunApp) {
	ui.Row(c.Key("acfun-topbar")).Height(topBarHeight).Padding(0, 8, 0, brandBarLeft()).Gap(4).AlignItems(ui.Center).DragWindow().Children(func() {
		a.topLeft(c, "acfun-top-left", func() {
			if a.acfunCanBack(d) {
				if iconButton(c.Key("acfun-back"), iconBack, 18, pal.muted, "返回").Clicked() {
					a.acfunBack(d)
				}
				ui.Text(c, tl(a.acfunTitle(d))).FontSize(15).FontWeight(600).TextColor(pal.text).SingleLine().Shrink(1).MinWidth(0).MaxWidth(260)
				return
			}
			a.brandSwitcher(c)
		})

		left, fieldW := a.searchField(c)
		field := ui.Row(c.Key("acfun-search-field")).Absolute().Top(10).Left(left).Width(fieldW).Height(36).Radius(12).PaddingStart(14).
			AlignItems(ui.Center).Background(pal.searchTint).Shadow(0, 6, 18, -8, pal.searchShadow)
		if c.Focused(d.searchBox) {
			field.Border(1, pal.focusBorder)
		} else {
			field.Border(1, pal.searchBorder)
		}
		field.Children(func() {
			in := ui.TextInputBase(c.Key("acfun-search"), &a.query).Bind(&d.searchBox).Grow(1).
				Placeholder(tl("搜索 AcFun 视频…")).FontSize(13.5).Label(tl("搜索"))
			if d.focusSearch {
				in.Focus()
				d.focusSearch = false
			}
			if in.Submitted() {
				a.acfunSearch(d, a.query)
			}
			if a.query != "" {
				if iconButton(c.Key("acfun-search-clear"), iconClose, 12, pal.muted, "清空搜索").Clicked() {
					a.query = ""
				}
			}
			ui.Box(c).Width(1).Height(16).Background(pal.hairline)
			if searchButton(c, "acfun-go", fieldW).Clicked() {
				a.acfunSearch(d, a.query)
			}
		})
	})
}

func (a *app) acfunListView(c *ui.Context, d *acfunApp) {
	if !d.searching {
		switch d.section {
		case 1:
			a.acfunLiveView(c, d)
			return
		case 2:
			a.acfunMonkeyView(c, d)
			return
		case 3:
			a.acfunTheaterView(c, d)
			return
		}
	}
	ui.Column(c.Key("acfun-list")).Fill().Children(func() {
		if !d.searching {
			ui.Row(c.Key("acfun-channels")).Padding(12, 24, 2, 24).Gap(8).Wrap().AlignItems(ui.Center).Children(func() {
				for _, ch := range acfunChannelList(d) {
					on := acfunChannelID(d) == ch.ID
					b := ui.ButtonBase(c.Key("acfun-channel:" + ch.ID)).Height(28).PaddingX(12).Radius(14).
						FocusRing(false).Label(tl(ch.Name))
					switch {
					case on:
						b.Background(pal.accent)
					case b.Hovered():
						b.Background(pal.hover).Border(1, pal.searchBorder)
					default:
						b.Background(pal.searchTint).Border(1, pal.searchBorder)
					}
					b.Children(func() {
						ui.Text(c, tl(ch.Name)).FontSize(12.5).FontWeight(onOff(on, 600, 500)).
							TextColor(onOff(on, white, pal.muted)).SingleLine()
					})
					if b.Clicked() && !on {
						a.acfunSetChannel(d, ch.ID)
					}
				}
			})
			if subs := acfunSubChannels(d); len(subs) > 0 {
				ui.Row(c.Key("acfun-subchannels")).Padding(0, 26, 2, 24).Gap(6).Wrap().AlignItems(ui.Center).Children(func() {
					options := append([]acfun.SubChannel{{ID: "0", Name: "全部"}}, subs...)
					for _, sc := range options {
						on := (d.subChannel == "" && sc.ID == "0") || d.subChannel == sc.ID
						b := ui.ButtonBase(c.Key("acfun-sub:" + sc.ID)).Height(24).PaddingX(9).Radius(12).
							FocusRing(false).Label(tl(sc.Name))
						switch {
						case on:
							b.Background(pal.accent.Alpha(0.1)).Border(1, pal.accent.Alpha(0.5))
						case b.Hovered():
							b.Background(pal.hover)
						}
						b.Children(func() {
							ui.Text(c, tl(sc.Name)).FontSize(11.5).FontWeight(onOff(on, 600, 500)).
								TextColor(onOff(on, pal.accent, pal.faint)).SingleLine()
						})
						if b.Clicked() && !on {
							a.acfunSetSubChannel(d, sc.ID)
						}
					}
				})
			}
			ui.Row(c.Key("acfun-period-row")).Height(46).Padding(0, 24, 10, 24).AlignItems(ui.Center).Gap(8).Children(func() {
				for i, tab := range acfunTabs {
					on := d.tab == i
					b := ui.ButtonBase(c.Key(fmt.Sprintf("acfun-tab:%d", i))).Height(28).PaddingX(12).Radius(8).
						FocusRing(false).Label(tl(tab.label))
					switch {
					case on:
						b.Background(pal.accent.Alpha(0.12))
					case b.Hovered():
						b.Background(pal.hover)
					}
					b.Children(func() {
						ui.Text(c, tl(tab.label)).FontSize(13).FontWeight(onOff(on, 700, 500)).
							TextColor(onOff(on, pal.accent, pal.muted)).SingleLine()
					})
					if b.Clicked() && !on {
						a.acfunSetTab(d, i)
					}
				}
				var sub string
				if d.tab == len(acfunTabs)-1 {
					if name := acfunChannelName(d); name == "全站综合" {
						sub = "全站综合全部内容"
					} else {
						sub = "分区全部内容 · " + name
					}
				} else {
					sub = []string{"今日热门", "本周热门", "近三日热门"}[d.tab]
					if name := acfunChannelName(d); name != "全站综合" {
						sub += " · " + name
					}
				}
				if name := acfunSubChannelName(d); name != "" {
					sub += " · " + name
				}
				ui.Text(c, tl(sub)).FontSize(12).TextColor(pal.faint).SingleLine()
				ui.Box(c).Grow(1)
				if d.tab == len(acfunTabs)-1 {
					page := max(1, d.feed.page)
					if page > 1 {
						if ui.Button(c.Key("acfun-top-prev"), tl("上一页")).Clicked() && !d.feed.loading {
							a.acfunLoadFeed(d, page-1)
						}
					}
					ui.Text(c, tl(fmt.Sprintf("第 %d 页", page))).FontSize(12).TextColor(pal.faint).SingleLine()
					if d.feed.hasMore {
						if ui.Button(c.Key("acfun-top-next"), tl("下一页")).Clicked() && !d.feed.loading {
							a.acfunLoadFeed(d, page+1)
						}
					}
				}
			})
		}

		l := &d.feed
		more := func() {}
		first := func() { a.acfunLoadFeed(d, 1) }
		var pageNav func(int)
		if d.searching {
			l = &d.search
			more = func() { a.acfunLoadSearch(d, l.page+1) }
			first = func() { a.acfunLoadSearch(d, 1) }
		} else {
			if d.tab == len(acfunTabs)-1 {
				pageNav = func(page int) { a.acfunLoadFeed(d, page) }
			}
		}
		a.acfunGrid(c, d, l, more, first, pageNav)
	})
}

func (a *app) acfunGrid(c *ui.Context, d *acfunApp, l *acfunList, more, retry func(), pageNav func(int)) {
	w, _ := c.Size()
	inner := max(320, w-contentLeft-24-barGutter-16)
	cols := max(2, int((inner+16)/(240+16)))
	nRows := 0
	if len(l.items) > 0 {
		nRows = (len(l.items) + cols - 1) / cols
	}
	totalRows := nRows + 1
	gridKey := "rank"
	switch {
	case d.searching:
		gridKey = "search:" + d.searchQuery
	case d.user != nil:
		gridKey = "user:" + d.user.id
	case d.section == 2:
		gridKey = "monkey"
	}
	l.list.KeepOffset = true
	l.list.Key = func(row int) any {
		if row == nRows {
			return "foot"
		}
		return row
	}
	ui.List(c.Key("acfun-grid:"+gridKey), &l.list, totalRows, func(row int) {
		if row >= nRows-2 && l.hasMore && !l.loading && l.err == "" && nRows > 0 {
			more()
		}
		if row == nRows {
			ui.Column(c.Key("acfun-grid-foot")).Padding(24, 0, 32, 0).AlignItems(ui.Center).Gap(8).Children(func() {
				text := ""
				switch {
				case l.err != "":
					text = l.err
				case l.loading:
					text = "载入中…"
				case l.loaded && len(l.items) == 0 && d.user != nil:
					text = "TA 还没有视频"
				case l.loaded && len(l.items) == 0 && d.section == 2:
					text = "暂无推荐"
				case l.loaded && len(l.items) == 0:
					text = "没有找到相关视频"
				case l.loaded && !l.hasMore && (d.searching || d.user != nil):
					text = "没有更多了"
				}
				if text != "" {
					ui.Text(c, tl(text)).FontSize(12.5).TextColor(onOff(l.err != "", pal.accent, pal.faint)).MaxLines(2)
				}
				if l.err != "" {
					if ui.Button(c.Key("acfun-grid-retry"), tl("重试")).Clicked() {
						retry()
					}
				}
				if pageNav != nil {
					ui.Row(c.Key("acfun-pager")).Gap(8).AlignItems(ui.Center).Children(func() {
						if l.page > 1 {
							if ui.Button(c.Key("acfun-page-prev"), tl("上一页")).Clicked() && !l.loading {
								pageNav(l.page - 1)
							}
						}
						ui.Text(c, tl(fmt.Sprintf("第 %d 页", max(1, l.page)))).FontSize(12.5).TextColor(pal.faint).SingleLine()
						if l.hasMore {
							if ui.Button(c.Key("acfun-page-next"), tl("下一页")).Clicked() && !l.loading {
								pageNav(l.page + 1)
							}
						}
					})
				}
			})
			return
		}
		start := row * cols
		ui.Row(c).Padding(0, barGutter, 26, 24).Gap(16).AlignItems(ui.Start).Children(func() {
			for j := range cols {
				idx := start + j
				if idx < len(l.items) {
					a.acfunCard(c.Key(fmt.Sprintf("%d:%s", idx, l.items[idx].ID)), d, l.items[idx]).Grow(1).Basis(0).MinWidth(0)
				} else {
					ui.Box(c).Grow(1).Basis(0).MinWidth(0)
				}
			}
		})
	}).Grow(1).Padding(4, 0, 0, 0)
}

func (a *app) acfunCard(c *ui.Context, d *acfunApp, v acfun.Video) ui.Element {
	b := ui.ButtonBase(c).Column().AlignItems(ui.Stretch).Justify(ui.Start).Gap(8).FocusRing(false).Label(tl(v.Title))
	b.Children(func() {
		cover := ui.Box(c).AspectRatio(16.0 / 9.0).Radius(10).Clip().Background(pal.well)
		cover.Children(func() {
			if d.img != nil {
				if bmp := d.img.getSized(v.Cover, coverEdge); bmp != nil {
					ui.Image(c, bmp).Absolute().Top(0).Left(0).Right(0).Bottom(0).Fit(ui.Cover).Transition(coverFade)
				}
			}
			if b.Hovered() {
				ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Background(ui.RGBA(255, 255, 255, 0.06))
			}
			if v.Duration > 0 {
				ui.Row(c).Absolute().Right(6).Bottom(6).Height(20).PaddingX(6).Radius(5).
					AlignItems(ui.Center).Background(ui.RGBA(0, 0, 0, 0.72)).Children(func() {
					ui.Text(c, tl(clockShort(v.Duration))).FontSize(10.5).FontWeight(600).TextColor(white).SingleLine()
				})
			}
		})
		title := ui.Text(c, tl(v.Title)).FontSize(14).TextColor(pal.text).MaxLines(2)
		if b.Hovered() {
			title.TextColor(pal.strong)
		}
		sub := strings.TrimSpace(v.Author)
		if v.Views != "" {
			if sub != "" {
				sub += " · " + v.Views
			} else {
				sub = v.Views
			}
		}
		if sub != "" {
			ui.Text(c, tl(sub)).FontSize(12).TextColor(pal.faint).SingleLine()
		}
	})
	if b.Clicked() {
		a.acfunPlay(d, v)
	}
	return b
}

// acfunMonkeyView is the 猴子推荐 section: AcFun's daily hand-picked videos.
func (a *app) acfunMonkeyView(c *ui.Context, d *acfunApp) {
	ui.Column(c.Key("acfun-monkey")).Fill().Children(func() {
		ui.Row(c.Key("acfun-monkey-head")).Height(46).Padding(0, 24, 10, 24).Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Text(c, tl("猴子推荐")).FontSize(15).FontWeight(700).TextColor(pal.strong).SingleLine()
			ui.Text(c, tl("吃我五蕉啦！")).FontSize(12).TextColor(pal.faint).SingleLine()
			ui.Box(c).Grow(1)
			if ui.Button(c.Key("acfun-monkey-refresh"), tl("刷新")).Clicked() {
				a.acfunLoadMonkey(d, true)
			}
		})
		a.acfunGrid(c, d, &d.monkey, func() {}, func() { a.acfunLoadMonkey(d, true) }, nil)
	})
}

// acfunLiveView is the 直播 section. Rooms play in the built-in player; the
// media proxy turns their live FLV pull into HLS.
func (a *app) acfunLiveView(c *ui.Context, d *acfunApp) {
	w, _ := c.Size()
	inner := max(320, w-contentLeft-24-barGutter-16)
	cols := max(2, int((inner+16)/(260+16)))
	l := &d.live
	ui.Column(c.Key("acfun-live")).Fill().Children(func() {
		ui.Row(c.Key("acfun-live-head")).Height(46).Padding(0, 24, 10, 24).Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Text(c, tl("直播")).FontSize(15).FontWeight(700).TextColor(pal.strong).SingleLine()
			ui.Text(c, tl("点击直播间在应用内播放")).FontSize(12).TextColor(pal.faint).SingleLine()
			ui.Box(c).Grow(1)
			if ui.Button(c.Key("acfun-live-refresh"), tl("刷新")).Clicked() {
				a.acfunLoadLive(d, true)
			}
		})
		switch {
		case l.err != "" && len(l.items) == 0:
			ui.Column(c).Grow(1).Center().Gap(8).Children(func() {
				ui.Text(c, tl(l.err)).FontSize(12.5).TextColor(pal.faint).MaxLines(3).TextAlign(ui.Center)
				if ui.Button(c.Key("acfun-live-retry"), tl("重试")).Clicked() {
					a.acfunLoadLive(d, true)
				}
			})
		case len(l.items) == 0 && !l.loaded:
			ui.Column(c).Grow(1).Center().Children(func() {
				ui.Text(c, tl("载入直播中…")).FontSize(12.5).TextColor(pal.faint)
			})
		case len(l.items) == 0:
			ui.Column(c).Grow(1).Center().Children(func() {
				ui.Text(c, tl("暂无直播")).FontSize(12.5).TextColor(pal.faint)
			})
		default:
			nRows := (len(l.items) + cols - 1) / cols
			l.list.KeepOffset = true
			ui.List(c.Key("acfun-live-list"), &l.list, nRows, func(row int) {
				ui.Row(c).Padding(0, barGutter, 20, 24).Gap(16).AlignItems(ui.Start).Children(func() {
					for j := range cols {
						idx := row*cols + j
						if idx < len(l.items) {
							a.acfunLiveCard(c.Key(fmt.Sprintf("%d:%s", idx, l.items[idx].ID)), d, l.items[idx]).
								Grow(1).Basis(0).MinWidth(0)
						} else {
							ui.Box(c).Grow(1).Basis(0).MinWidth(0)
						}
					}
				})
			}).Grow(1).Padding(4, 0, 0, 0)
		}
	})
}

func (a *app) acfunLiveCard(c *ui.Context, d *acfunApp, r acfun.LiveRoom) ui.Element {
	b := ui.ButtonBase(c).Column().AlignItems(ui.Stretch).Justify(ui.Start).Gap(8).FocusRing(false).Label(tl(r.Title))
	b.Children(func() {
		cover := ui.Box(c).AspectRatio(16.0 / 9.0).Radius(10).Clip().Background(pal.well)
		cover.Children(func() {
			if d.img != nil {
				if bmp := d.img.getSized(r.Cover, coverEdge); bmp != nil {
					ui.Image(c, bmp).Absolute().Top(0).Left(0).Right(0).Bottom(0).Fit(ui.Cover).Transition(coverFade)
				}
			}
			ui.Row(c).Absolute().Left(6).Top(6).Height(20).PaddingX(6).Radius(5).
				AlignItems(ui.Center).Background(pal.accent).Children(func() {
				ui.Text(c, tl("直播中")).FontSize(10.5).FontWeight(700).TextColor(white).SingleLine()
			})
			if r.Online != "" {
				ui.Row(c).Absolute().Right(6).Bottom(6).Height(20).PaddingX(6).Radius(5).
					AlignItems(ui.Center).Background(ui.RGBA(0, 0, 0, 0.68)).Children(func() {
					ui.Text(c, tl(r.Online+" 在看")).FontSize(10.5).FontWeight(600).TextColor(white).SingleLine()
				})
			}
		})
		title := ui.Text(c, tl(r.Title)).FontSize(14).TextColor(pal.text).MaxLines(2)
		if b.Hovered() {
			title.TextColor(pal.strong)
		}
		if r.User != "" {
			ui.Text(c, tl(r.User)).FontSize(12).TextColor(pal.faint).SingleLine()
		}
	})
	if b.Clicked() {
		a.acfunPlayLive(d, r)
	}
	return b
}

// acfunTheaterView is the 剧场 section: AcFun's bangumi catalog with type
// filters and one page of series per screen. Series open in the app.
func (a *app) acfunTheaterView(c *ui.Context, d *acfunApp) {
	w, _ := c.Size()
	inner := max(320, w-contentLeft-24-barGutter-16)
	cols := max(2, int((inner+16)/(180+16)))
	l := &d.theater
	ui.Column(c.Key("acfun-theater")).Fill().Children(func() {
		ui.Row(c.Key("acfun-theater-head")).Height(46).Padding(0, 24, 10, 24).Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Text(c, tl("剧场")).FontSize(15).FontWeight(700).TextColor(pal.strong).SingleLine()
			ui.Text(c, tl("点击剧集在应用内播放")).FontSize(12).TextColor(pal.faint).SingleLine()
			ui.Box(c).Grow(1)
			page := max(1, l.page)
			if page > 1 {
				if ui.Button(c.Key("acfun-theater-prev"), tl("上一页")).Clicked() && !l.loading {
					a.acfunLoadTheater(d, page-1)
				}
			}
			ui.Text(c, tl(fmt.Sprintf("第 %d 页", page))).FontSize(12).TextColor(pal.faint).SingleLine()
			if l.hasMore {
				if ui.Button(c.Key("acfun-theater-next"), tl("下一页")).Clicked() && !l.loading {
					a.acfunLoadTheater(d, page+1)
				}
			}
			if ui.Button(c.Key("acfun-theater-refresh"), tl("刷新")).Clicked() {
				a.acfunLoadTheater(d, 1)
			}
		})
		ui.Row(c.Key("acfun-theater-kinds")).Padding(0, 24, 4, 24).Gap(6).Wrap().AlignItems(ui.Center).Children(func() {
			current := acfunTheaterKind(d)
			for _, k := range acfunTheaterKinds {
				on := current == k.id
				b := ui.ButtonBase(c.Key("acfun-kind:" + k.id)).Height(24).PaddingX(9).Radius(12).
					FocusRing(false).Label(tl(k.name))
				switch {
				case on:
					b.Background(pal.accent.Alpha(0.1)).Border(1, pal.accent.Alpha(0.5))
				case b.Hovered():
					b.Background(pal.hover)
				}
				b.Children(func() {
					ui.Text(c, tl(k.name)).FontSize(11.5).FontWeight(onOff(on, 600, 500)).
						TextColor(onOff(on, pal.accent, pal.faint)).SingleLine()
				})
				if b.Clicked() && !on {
					a.acfunSetTheaterKind(d, k.id)
				}
			}
		})
		switch {
		case l.err != "" && len(l.items) == 0:
			ui.Column(c).Grow(1).Center().Gap(8).Children(func() {
				ui.Text(c, tl(l.err)).FontSize(12.5).TextColor(pal.faint).MaxLines(3).TextAlign(ui.Center)
				if ui.Button(c.Key("acfun-theater-retry"), tl("重试")).Clicked() {
					a.acfunLoadTheater(d, 1)
				}
			})
		case len(l.items) == 0 && !l.loaded:
			ui.Column(c).Grow(1).Center().Children(func() {
				ui.Text(c, tl("载入剧场中…")).FontSize(12.5).TextColor(pal.faint)
			})
		case len(l.items) == 0:
			ui.Column(c).Grow(1).Center().Children(func() {
				ui.Text(c, tl("暂无剧集")).FontSize(12.5).TextColor(pal.faint)
			})
		default:
			nRows := (len(l.items) + cols - 1) / cols
			l.list.KeepOffset = true
			ui.List(c.Key("acfun-theater-list"), &l.list, nRows, func(row int) {
				ui.Row(c).Padding(0, barGutter, 18, 24).Gap(16).AlignItems(ui.Start).Children(func() {
					for j := range cols {
						idx := row*cols + j
						if idx < len(l.items) {
							a.acfunTheaterCard(c.Key(fmt.Sprintf("%d:%s", idx, l.items[idx].ID)), d, l.items[idx]).
								Grow(1).Basis(0).MinWidth(0)
						} else {
							ui.Box(c).Grow(1).Basis(0).MinWidth(0)
						}
					}
				})
			}).Grow(1).Padding(4, 0, 0, 0)
		}
	})
}

func (a *app) acfunTheaterCard(c *ui.Context, d *acfunApp, t acfun.Theater) ui.Element {
	b := ui.ButtonBase(c).Column().AlignItems(ui.Stretch).Justify(ui.Start).Gap(8).FocusRing(false).Label(tl(t.Title))
	b.Children(func() {
		cover := ui.Box(c).AspectRatio(3.0 / 4.0).Radius(10).Clip().Background(pal.well)
		cover.Children(func() {
			if d.img != nil {
				if bmp := d.img.getSized(t.Cover, coverEdge); bmp != nil {
					ui.Image(c, bmp).Absolute().Top(0).Left(0).Right(0).Bottom(0).Fit(ui.Cover).Transition(coverFade)
				}
			}
			if t.Status != "" {
				ui.Row(c).Absolute().Right(6).Bottom(6).Height(20).PaddingX(6).Radius(5).
					AlignItems(ui.Center).Background(ui.RGBA(0, 0, 0, 0.68)).Children(func() {
					ui.Text(c, tl(t.Status)).FontSize(10.5).FontWeight(600).TextColor(white).SingleLine()
				})
			}
		})
		title := ui.Text(c, tl(t.Title)).FontSize(14).TextColor(pal.text).MaxLines(2)
		if b.Hovered() {
			title.TextColor(pal.strong)
		}
		sub := t.Status
		if t.Followers != "" {
			if sub != "" {
				sub += " · "
			}
			sub += t.Followers + " 追剧"
		}
		if sub != "" {
			ui.Text(c, tl(sub)).FontSize(12).TextColor(pal.faint).SingleLine()
		}
	})
	if b.Clicked() {
		a.acfunOpenTheater(a.ac, t)
	}
	return b
}

// acfunTheaterDetail is one series: header plus its episode buttons.
func (a *app) acfunTheaterDetail(c *ui.Context, d *acfunApp) {
	s := d.series
	if s == nil {
		return
	}
	w, _ := c.Size()
	inner := max(320, w-contentLeft-24-barGutter-16)
	perRow := max(4, int(inner/86))
	ui.Column(c.Key("acfun-series")).Fill().Children(func() {
		ui.Row(c.Key("acfun-series-head")).Padding(18, 24, 12, 24).Gap(16).AlignItems(ui.Start).Children(func() {
			cover := ui.Box(c.Key("acfun-series-cover")).Width(112).Height(149).Radius(10).Clip().Background(pal.well)
			cover.Children(func() {
				if d.img != nil {
					if bmp := d.img.getSized(s.cover, 224); bmp != nil {
						ui.Image(c, bmp).Absolute().Top(0).Left(0).Right(0).Bottom(0).Fit(ui.Cover)
					}
				}
			})
			ui.Column(c).Grow(1).MinWidth(0).Gap(6).Children(func() {
				ui.Text(c, tl(s.title)).FontSize(19).FontWeight(700).TextColor(pal.strong).MaxLines(2)
				if s.loaded {
					ui.Text(c, tl(fmt.Sprintf("共 %d 集", len(s.episodes)))).FontSize(12).TextColor(pal.faint).SingleLine()
				}
				if s.intro != "" {
					ui.Text(c, tl(s.intro)).FontSize(12.5).TextColor(pal.muted).MaxLines(5)
				}
				if s.loading {
					ui.Text(c, tl("载入剧集中…")).FontSize(12).TextColor(pal.faint).SingleLine()
				}
			})
		})
		ui.Row(c.Key("acfun-series-title")).Padding(2, 24, 8, 24).AlignItems(ui.Center).Children(func() {
			ui.Text(c, tl("选集")).FontSize(14).FontWeight(700).TextColor(pal.strong).SingleLine()
		})
		switch {
		case s.err != "":
			ui.Column(c).Grow(1).Center().Gap(8).Children(func() {
				ui.Text(c, tl(s.err)).FontSize(12.5).TextColor(pal.faint).MaxLines(3).TextAlign(ui.Center)
				if ui.Button(c.Key("acfun-series-retry"), tl("重试")).Clicked() {
					a.acfunLoadTheaterSeries(d, s)
				}
			})
		case !s.loaded:
			ui.Column(c).Grow(1).Center().Children(func() {
				ui.Text(c, tl("载入中…")).FontSize(12.5).TextColor(pal.faint)
			})
		case len(s.episodes) == 0:
			ui.Column(c).Grow(1).Center().Children(func() {
				ui.Text(c, tl("暂无剧集")).FontSize(12.5).TextColor(pal.faint)
			})
		default:
			nRows := (len(s.episodes) + perRow - 1) / perRow
			s.list.KeepOffset = true
			ui.List(c.Key("acfun-episode-list"), &s.list, nRows, func(row int) {
				ui.Row(c).Padding(0, 24, 8, 24).Gap(8).Children(func() {
					for j := 0; j < perRow; j++ {
						idx := row*perRow + j
						if idx >= len(s.episodes) {
							ui.Box(c).Width(72)
							continue
						}
						ep := s.episodes[idx]
						label := ep.Name
						if label == "" {
							label = ep.Title
						}
						if label == "" {
							label = fmt.Sprintf("第%d集", idx+1)
						}
						b := ui.ButtonBase(c.Key("acfun-ep:" + ep.ItemID)).Width(72).Height(32).Radius(8).
							Center().FocusRing(false).Label(tl(label))
						if b.Hovered() {
							b.Background(pal.hover).Border(1, pal.searchBorder)
						} else {
							b.Background(pal.raised).Border(1, pal.cardBorder)
						}
						b.Children(func() {
							ui.Text(c, tl(label)).FontSize(12).TextColor(pal.text).SingleLine()
						})
						if b.Clicked() {
							a.acfunPlayTheater(d, s, ep)
						}
					}
				})
			}).Grow(1).Padding(4, 0, 0, 0)
		}
	})
}

// acfunUserView is 视频主主页: their profile over the newest videos.
func (a *app) acfunUserView(c *ui.Context, d *acfunApp) {
	u := d.user
	if u == nil {
		return
	}
	ui.Column(c.Key("acfun-user")).Fill().Children(func() {
		ui.Row(c.Key("acfun-user-head")).Padding(18, 24, 12, 24).Gap(14).AlignItems(ui.Center).Children(func() {
			av := ui.Box(c.Key("acfun-user-avatar")).Width(56).Height(56).Radius(28).Clip().Background(pal.well)
			av.Children(func() {
				if d.img != nil {
					if bmp := d.img.getSized(u.avatar, 112); bmp != nil {
						ui.Image(c, bmp).Absolute().Top(0).Left(0).Right(0).Bottom(0).Fit(ui.Cover)
					}
				}
			})
			ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
				ui.Text(c, tl(u.name)).FontSize(18).FontWeight(700).TextColor(pal.strong).SingleLine()
				stats := ""
				if u.followingCount != "" {
					stats = "关注 " + u.followingCount
				}
				if u.fans != "" {
					if stats != "" {
						stats += " · "
					}
					stats += "粉丝 " + u.fans
				}
				if stats == "" {
					stats = "视频主"
				}
				ui.Text(c, tl(stats)).FontSize(12).TextColor(pal.faint).SingleLine()
				if u.bio != "" {
					ui.Text(c, tl(u.bio)).FontSize(12).TextColor(pal.muted).MaxLines(3)
				}
			})
			a.acfunFollowButton(c, "acfun-user-follow", acfunAuthor{ID: u.id, Name: u.name, Following: u.following}, false)
		})
		ui.Row(c.Key("acfun-user-title")).Padding(4, 24, 8, 24).AlignItems(ui.Center).Children(func() {
			ui.Text(c, tl("TA 的视频")).FontSize(14).FontWeight(700).TextColor(pal.strong).SingleLine()
		})
		a.acfunGrid(c, d, &u.list, func() { a.acfunLoadUserVideos(d, u.list.page+1) }, func() { a.acfunLoadUserVideos(d, 1) }, nil)
	})
}

// acfunFollowButton draws 关注/已关注 for an author, on the dark player or the
// light page.
func (a *app) acfunFollowButton(c *ui.Context, key string, author acfunAuthor, onDark bool) {
	label := onOff(author.Following, "已关注", "关注")
	b := ui.ButtonBase(c.Key(key)).Height(onOff(onDark, float32(24), float32(30))).PaddingX(12).
		Radius(onOff(onDark, float32(7), float32(9))).FocusRing(false).Label(tl(label))
	if author.Following {
		b.Background(onOff(onDark, ui.RGBA(255, 255, 255, 0.14), pal.raised)).
			Border(1, onOff(onDark, ui.RGBA(255, 255, 255, 0.3), pal.cardBorder))
	} else {
		b.Background(pal.accent)
	}
	b.Children(func() {
		ui.Text(c, tl(label)).FontSize(onOff(onDark, float32(12), float32(12.5))).FontWeight(600).
			TextColor(onOff(author.Following, onOff(onDark, ui.RGBA(255, 255, 255, 0.85), pal.muted), white)).SingleLine()
	})
	if b.Clicked() {
		a.acfunToggleFollow(a.ac, author)
	}
}

func (a *app) acfunPlayerView(c *ui.Context, d *acfunApp) {
	dp := d.player
	if dp == nil {
		return
	}
	at, dur := dp.position(), dp.duration()
	if !dp.paused && !dp.loading && dp.err == "" && !dp.finished && dur > 0 && at >= dur-300*time.Millisecond {
		dp.finished = true
	}
	if dp.finished && dp.loop && !dp.live {
		a.acfunOpenStream(d)
	}
	// Theater auto-next: if the user toggled the "连播" pill on the control
	// bar (dp.autoNext), hand off to the next episode when the current one
	// ends. Stays off by default — users opt in per session.
	if dp.finished && !dp.live && dp.autoNext && d.series != nil {
		a.post(func() {
			a.acfunStepTheater(d, 1)
		})
	}

	ui.Column(c.Key("acfun-player")).Fill().Children(func() {
		watch := ui.Row(c.Key("acfun-watch")).Fill().AlignItems(ui.Stretch)
		watch.Children(func() {
			stage := ui.Box(c.Key("acfun-stage")).Grow(1).Clip().Background(ui.RGB(0, 0, 0))
			// The bar's fade state is shared with the collapsed rail's button.
			var barAlpha float32
			var wantControls bool
			stage.Children(func() {
				// The bottom bar fades out once the pointer rests, and comes
				// back on move or hover. Menus, the composer's focus and a
				// paused or failed video keep it up.
				stageBounds := stage.Bounds()
				now := c.Now()
				px, py, over := stage.PointerPosition()
				overBar := over && stageBounds.H > 0 && py >= stageBounds.H-132
				pinned := dp.paused || dp.finished || dp.dragging || dp.loading || dp.err != "" ||
					dp.qualityOpen || dp.speedOpen || c.Focused(dp.dmBox) || overBar
				hudKey := dp.video.ID
				if dp.live {
					hudKey += ":live"
				}
				var hideIn time.Duration
				wantControls, hideIn = dp.hud.want(hudKey, now, px, py, over, pinned)
				if hideIn > 0 {
					c.After(hideIn)
				}
				barAlpha = stage.AnimateTo("acfun-controls-alpha", onOff(wantControls, float32(1), float32(0)),
					ui.Animation{Duration: 200 * time.Millisecond})
				if !wantControls {
					stage.Cursor(ui.CursorNone)
				}

				picture := ui.Box(c.Key("acfun-picture")).Absolute().Top(0).Left(0).Right(0).Bottom(0).
					HandleInput(func(ev ui.InputEvent) bool {
						switch {
						case ev.Kind == ui.InputPointerDown && ev.Button == 0:
							return true
						case ev.Kind == ui.InputPointerUp && !ev.Canceled && ev.Button == 0:
							if dp.qualityOpen || dp.speedOpen {
								dp.qualityOpen, dp.speedOpen = false, false
								return true
							}
							if dp.finished {
								a.acfunOpenStream(d)
								return true
							}
							a.acfunTogglePlay(d)
							return true
						}
						return false
					})
				picture.Children(func() {
					if dp.pl.vp != nil {
						a.mainVideo.video(c, dp.pl.vp, false, ui.Element{}, 0).Fill().Fit(ui.Contain)
					}
					// Until the first frame builds, cover the blank surface:
					// its empty NV12 buffer would show as green.
					if dp.pl.vp == nil || !videoPictureReady(dp.pl.vp) {
						ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).
							Background(ui.RGB(0, 0, 0)).Children(func() {
							if d.img != nil {
								if bmp, _ := d.img.getFull(dp.video.Cover); bmp != nil {
									ui.Image(c, bmp).Fill().Fit(ui.Cover)
								}
							}
						})
					}
				})
				a.acfunDanmakuOverlay(c, d, dp)
				if dp.loading {
					ui.Column(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Center().PassThrough().Children(func() {
						ui.Text(c, tl("正在打开…")).FontSize(13).TextColor(pal.muted)
					})
				} else if dp.err != "" {
					ui.Column(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Center().Gap(10).PassThrough().Children(func() {
						ui.Text(c, tl(dp.err)).FontSize(13).TextColor(white).MaxLines(3).TextAlign(ui.Center)
						if ui.Button(c.Key("acfun-player-retry"), tl("重试")).Clicked() {
							a.acfunOpenStream(d)
						}
						if ui.Button(c.Key("acfun-player-back"), tl("返回榜单")).Clicked() {
							a.acfunStopPlayer(d)
						}
					})
				} else if dp.finished {
					ui.Column(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Center().Gap(10).PassThrough().Children(func() {
						ui.Text(c, tl("播放完毕")).FontSize(13).TextColor(white)
						if ui.Button(c.Key("acfun-player-replay"), tl("重播")).Clicked() {
							a.acfunOpenStream(d)
						}
					})
				} else if dp.paused && dp.pl.vp != nil {
					ui.Column(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Center().PassThrough().Children(func() {
						ui.Icon(c, iconPlay).Size(60, 60).TextColor(white).Opacity(0.85)
					})
				}
				if dp.err == "" {
					// Title and author are part of the control HUD: they fade
					// with the bottom bar and take no clicks while hidden.
					ui.Column(c).Absolute().Left(24).Right(24).Top(18).PassThrough().
						Opacity(barAlpha).IgnoreInput(!wantControls).Children(func() {
						ui.Text(c, tl(dp.video.Title)).FontSize(14).FontWeight(600).TextColor(white).SingleLine()
					})
					if dp.author.ID != "" {
						a.acfunPlayerAuthor(c, d, dp, barAlpha, wantControls)
					}
				}
				controls := ui.Column(c.Key("acfun-controls")).Absolute().Left(0).Right(0).Bottom(0).
					Opacity(barAlpha).Gradient(ui.RGBA(0, 0, 0, 0), ui.RGBA(0, 0, 0, 0.55), 180)
				if !wantControls {
					controls.PassThrough()
				}
				controls.Children(func() {
					a.acfunPlayerStats(c, d, dp)
					if !dp.live {
						ui.Row(c).Padding(8, 12, 0, 12).Children(func() {
							a.acfunProgress(c, dp, at, dur)
						})
						a.acfunDanmakuComposer(c, d)
					}
					ui.Row(c).Height(44).PaddingX(10).Gap(6).AlignItems(ui.Center).Children(func() {
						// Back to the rank list keeps 全屏: only the player is
						// dropped, so browsing stays in the same window state.
						if iconButton(c.Key("acfun-ctrl-back"), iconBack, 16, white, "返回榜单").Clicked() {
							a.acfunStopPlayer(d)
						}
						playIcon, playLabel := iconPause, "暂停"
						if dp.paused || dp.finished {
							playIcon, playLabel = iconPlay, "播放"
						}
						if iconButton(c.Key("acfun-ctrl-play"), playIcon, 16, white, playLabel).Clicked() {
							if dp.finished {
								a.acfunOpenStream(d)
							} else {
								a.acfunTogglePlay(d)
							}
						}
						if dp.bangumiID != "" {
							if iconButton(c.Key("acfun-ctrl-prevep"), iconPrevEp, 16, white, "上一集").Clicked() {
								a.acfunStepTheater(d, -1)
							}
							if iconButton(c.Key("acfun-ctrl-nextep"), iconNextEp, 16, white, "下一集").Clicked() {
								a.acfunStepTheater(d, 1)
							}
						}
						if !dp.live {
							a.acfunSeekButton(d, dp, iconButton(c.Key("acfun-ctrl-back5"), iconRewind, 16, white, "后退 5 秒"), -1)
							a.acfunSeekButton(d, dp, iconButton(c.Key("acfun-ctrl-fwd5"), iconForward, 16, white, "前进 5 秒"), 1)
							if iconButton(c.Key("acfun-ctrl-save"), iconDownload, 16, white, "下载").Clicked() {
								a.acfunDownload(d, dp)
							}
							if iconButton(c.Key("acfun-ctrl-loop"), iconLoop, 16, onOff(dp.loop, pal.accent, white),
								onOff(dp.loop, "关闭循环", "循环播放")).Clicked() {
								dp.loop = !dp.loop
							}
							// Theater-only "连播" pill: auto-advance to the next
							// episode when playback ends. Independent from dp.loop
							// (which just replays the current episode) and scoped
							// to this theater session rather than global settings.
							if dp.bangumiID != "" {
								if ytHudPill(c, "acfun-ctrl-autonext", "连播", dp.autoNext) {
									dp.autoNext = !dp.autoNext
								}
							}
						}
						if len(dp.sources) > 0 {
							qLabel := dp.quality
							if qLabel == "" {
								qLabel = "清晰度"
							}
							if ytHudPill(c, "acfun-ctrl-quality", qLabel, dp.qualityOpen) {
								dp.qualityOpen = !dp.qualityOpen
								dp.speedOpen = false
							}
						}
						if !dp.live && ytHudPill(c, "acfun-ctrl-speed", fmt.Sprintf("%gx", a.playSpeed()), dp.speedOpen) {
							dp.speedOpen = !dp.speedOpen
							dp.qualityOpen = false
						}
						ui.Text(c, tl(dp.video.Author)).FontSize(12).FontWeight(500).TextColor(ui.RGBA(255, 255, 255, 0.85)).SingleLine().MaxWidth(180)
						ui.Box(c).Grow(1)
						// Like / Favorite / Banana / Share — 放到播放时间左边，
						// 和其他播放控制按钮同列；带当前计数。
						action := func(key string, icon *ui.SVG, count string, inactive ui.Color, hover bool, click func()) {
							b := ui.ButtonBase(c.Key(key)).Height(24).PaddingX(5).Radius(6).Gap(3).
								FocusRing(false).Cursor(ui.CursorPointer).Label(tl(key))
							bg := ui.RGBA(0, 0, 0, 0)
							if hover {
								bg = ui.RGBA(255, 255, 255, 0.12)
							}
							b.Background(bg).Children(func() {
								ui.Icon(c, icon).Size(12, 12).TextColor(onOff(b.Hovered(), white, inactive))
								if count != "" {
									ui.Text(c, tl(count)).FontSize(10.5).TextColor(onOff(b.Hovered(), white, inactive)).SingleLine()
								}
							})
							if b.Clicked() {
								click()
							}
						}
						likes := ""
						if n := dp.stats.likes; n > 0 {
							likes = biliCount(n)
						}
						favs := ""
						if n := dp.stats.favorites; n > 0 {
							favs = biliCount(n)
						}
						bananas := ""
						if n := dp.stats.bananas; n > 0 {
							bananas = biliCount(n)
						}
						action("acfun-ctrl-like", iconHeart, likes, pal.accent, dp.liked, func() { a.acfunToggleLike(d) })
						action("acfun-ctrl-fav", iconStar, favs, pal.accent, dp.collected, func() { a.acfunToggleFavorite(d) })
						if !dp.live {
							action("acfun-ctrl-banana", iconBanana, bananas, pal.accent, dp.bananaed, func() { a.acfunThrowBanana(d) })
						}
						action("acfun-ctrl-share", iconShare, "", white, false, func() { a.acfunShare(d) })
						clock := biliClock(at) + " / " + biliClock(dur)
						if dp.live {
							clock = "直播中"
						}
						ui.Text(c, tl(clock)).FontSize(12).FontWeight(500).TextColor(ui.RGBA(255, 255, 255, 0.85)).SingleLine()
						if iconButton(c.Key("acfun-ctrl-full"), onOff(a.fullScreen(), iconShrink, iconExpand), 16, white,
							onOff(a.fullScreen(), "退出全屏", "全屏")).Clicked() {
							a.toggleFullScreen()
						}
					})
				})
				a.acfunStagePopovers(c, d)
				// Collapsed, the rail's button floats over the video's edge
				// rather than taking a column of its own.
				if dp.railClosed {
					a.acfunRailLauncher(c, d, stageBounds.H, barAlpha, wantControls)
				}
			})
			if !dp.railClosed {
				switch {
				case dp.live:
					a.acfunLiveRail(c, d)
				case dp.bangumiID != "":
					a.acfunTheaterRail(c, d)
				default:
					a.acfunRelatedPane(c, d)
				}
			}
		})
	})
}

// acfunDanmakuComposer is the line under the controls where a bullet is written.
func (a *app) acfunDanmakuComposer(c *ui.Context, d *acfunApp) {
	dp := d.player
	if dp == nil {
		return
	}
	ui.Row(c.Key("acfun-dm-compose")).FillWidth().Height(40).PaddingX(12).Gap(8).
		AlignItems(ui.Center).Justify(ui.Center).Children(func() {
		in := ui.TextInputBase(c.Key("acfun-dm-input"), &dp.dmDraft).Bind(&dp.dmBox).Width(360).Height(28).Radius(8).
			PaddingX(8).Background(ui.RGBA(255, 255, 255, 0.12)).Placeholder(tl("发一条弹幕吧")).
			PlaceholderColor(ui.RGBA(255, 255, 255, 0.45)).TextColor(white).FontSize(12.5).Label(tl("弹幕内容"))
		if in.Submitted() {
			a.acfunSendDanmaku(d)
		}
		ready := strings.TrimSpace(dp.dmDraft) != ""
		b := ui.ButtonBase(c.Key("acfun-dm-send")).Height(28).PaddingX(12).Radius(8).Center().
			FocusRing(false).Label(tl("发送弹幕"))
		b.Background(onOff(ready, pal.accent, ui.RGBA(255, 255, 255, 0.14))).Children(func() {
			ui.Text(c, tl("发送")).FontSize(12).FontWeight(600).TextColor(onOff(ready, white, ui.RGBA(255, 255, 255, 0.5)))
		})
		if b.Clicked() {
			a.acfunSendDanmaku(d)
		}
		// 弹幕开关移到这里，和发送按钮同一行
		dmColor := onOff(dp.danmaku.on, white, ui.RGBA(255, 255, 255, 0.45))
		if iconButton(c.Key("acfun-ctrl-dm"), iconComment, 16, dmColor, onOff(dp.danmaku.on, "关闭弹幕", "开启弹幕")).Clicked() {
			a.acfunToggleDanmaku(d)
		}
	})
}

// acfunStagePopovers draws the quality and speed menus above the controls.
func (a *app) acfunStagePopovers(c *ui.Context, d *acfunApp) {
	dp := d.player
	if dp == nil || (!dp.qualityOpen && !dp.speedOpen) {
		return
	}
	panel := func(key string, right, width float32) ui.Element {
		return ui.Column(c.Key(key)).Absolute().Right(right).Bottom(62).Width(width).Padding(6).Gap(3).Radius(10).
			Background(ui.RGBA(20, 22, 28, 0.94)).Border(1, ui.RGBA(255, 255, 255, 0.12)).ZIndex(24)
	}
	opt := func(key, label string, on bool) ui.Element {
		b := ui.ButtonBase(c.Key(key)).Height(28).PaddingX(10).Radius(6).
			Justify(ui.Start).AlignItems(ui.Center).FocusRing(false).Label(tl(label))
		switch {
		case on:
			b.Background(pal.accent.Alpha(0.25))
		case b.Hovered():
			b.Background(ui.RGBA(255, 255, 255, 0.10))
		}
		b.Children(func() {
			ui.Text(c, tl(label)).FontSize(12.5).FontWeight(onOff(on, 600, 400)).TextColor(onOff(on, pal.accent, white)).SingleLine()
		})
		return b
	}
	if dp.qualityOpen {
		pop := panel("acfun-quality-pop", 150, 120)
		pop.Children(func() {
			for i, src := range dp.sources {
				if opt(fmt.Sprintf("acfun-q:%d", i), src.Label, src.Label == dp.quality).Clicked() {
					a.acfunSetQuality(d, src.Label)
				}
			}
		})
	}
	if dp.speedOpen {
		pop := panel("acfun-speed-pop", 110, 92)
		pop.Children(func() {
			for i, sp := range speeds {
				lbl := fmt.Sprintf("%gx", sp)
				if opt(fmt.Sprintf("acfun-sp:%d", i), lbl, a.playSpeed() == sp).Clicked() {
					dp.speedOpen = false
					a.setSpeed(modeAcfun, sp)
				}
			}
		})
	}
}

// acfunRailLauncher is the collapsed rail's button, floating over the video's
// right edge so it never squeezes the picture. It fades with the bottom bar.
func (a *app) acfunRailLauncher(c *ui.Context, d *acfunApp, stageH, alpha float32, active bool) {
	dp := d.player
	// Only the button itself is laid out, at mid height and inside the edge:
	// a taller hit box would swallow clicks meant for the control bar.
	const side = 28
	top := (stageH - side) / 2
	if top < 8 {
		top = 8
	}
	b := ui.ButtonBase(c.Key("acfun-rail-open")).Absolute().Top(top).Right(16).
		Size(side, side).Center().Radius(14).Opacity(alpha).
		Background(pal.accent).FocusRing(false).Cursor(ui.CursorPointer).Label(tl("展开侧栏"))
	if !active {
		b.PassThrough()
	}
	b.Children(func() {
		ui.Icon(c, iconBack).Size(14, 14).TextColor(white)
	})
	if b.Clicked() {
		dp.railClosed = false
	}
}

// acfunPlayerAuthor is the clickable 上传者 row over the video, with follow.
func (a *app) acfunPlayerAuthor(c *ui.Context, d *acfunApp, dp *acfunPlayer, alpha float32, active bool) {
	ui.Row(c.Key("acfun-player-author")).Absolute().Left(24).Top(44).Height(30).Gap(8).AlignItems(ui.Center).
		Opacity(alpha).IgnoreInput(!active).Children(func() {
		av := ui.ButtonBase(c.Key("acfun-author-avatar")).Width(28).Height(28).Radius(14).Clip().
			FocusRing(false).Background(ui.RGBA(255, 255, 255, 0.16)).Label(tl(dp.author.Name))
		av.Children(func() {
			if d.img != nil {
				if bmp := d.img.getSized(dp.author.Avatar, 56); bmp != nil {
					ui.Image(c, bmp).Absolute().Top(0).Left(0).Right(0).Bottom(0).Fit(ui.Cover)
				}
			}
		})
		if av.Clicked() {
			a.acfunOpenUser(d, dp.author)
		}
		name := ui.ButtonBase(c.Key("acfun-author-name")).Height(26).PaddingX(2).FocusRing(false).
			Cursor(ui.CursorPointer).Label(tl(dp.author.Name))
		name.Children(func() {
			ui.Text(c, tl(dp.author.Name)).FontSize(12).FontWeight(500).
				TextColor(onOff(name.Hovered(), white, ui.RGBA(255, 255, 255, 0.8))).SingleLine()
		})
		if name.Clicked() {
			a.acfunOpenUser(d, dp.author)
		}
		a.acfunFollowButton(c, "acfun-author-follow", dp.author, true)
	})
}

// acfunPlayerStats is the date and counter line under the player's title.
func (a *app) acfunPlayerStats(c *ui.Context, d *acfunApp, dp *acfunPlayer) {
	text := ui.RGBA(255, 255, 255, 0.72)
	if dp.live {
		if dp.online == "" {
			return
		}
	}
	label := func(key, s string) {
		if s == "" {
			return
		}
		ui.Text(c.Key(key), tl(s)).FontSize(11).TextColor(text).SingleLine()
	}
	ui.Row(c.Key("acfun-player-stats")).FillWidth().Padding(8, 12, 0, 12).Height(18).Gap(14).
		AlignItems(ui.Center).PassThrough().Children(func() {
		if dp.live {
			label("acfun-stats-online", dp.online+" 人在线")
			return
		}
		label("acfun-stats-upload", dp.stats.upload)
		if n := dp.stats.views; n > 0 {
			label("acfun-stats-views", biliCount(n)+"播放")
		}
		if n := dp.stats.danmakus; n > 0 {
			label("acfun-stats-danmaku", biliCount(n)+"弹幕")
		}
		if n := int64(dp.commentCount); n > 0 {
			label("acfun-stats-comments", biliCount(n)+"评论")
		}
	})
}

// acfunDanmakuOverlay flies the video's bullet comments across the stage.
func (a *app) acfunDanmakuOverlay(c *ui.Context, d *acfunApp, dp *acfunPlayer) {
	if !dp.danmaku.on || dp.err != "" {
		return
	}
	overlay := ui.Box(c.Key("acfun-danmaku")).Absolute().Top(0).Left(0).Right(0).Bottom(0).Clip().PassThrough()
	overlay.Draw(func(p *ui.Painter, rect ui.Rect) {
		dp.danmaku.stageW = rect.W
		if !dp.paused && !dp.finished && (dp.pl.vp != nil || dp.live) {
			p.AnimationFrameRate(60)
		}
	})
	overlay.Children(func() {
		switch {
		case dp.danmaku.loading:
			ui.Text(c, tl("弹幕加载中…")).Absolute().Right(18).Top(18).FontSize(11).TextColor(ui.RGBA(255, 255, 255, 0.6)).SingleLine()
			return
		case dp.danmaku.err != "":
			ui.Text(c, tl(dp.danmaku.err)).Absolute().Right(18).Top(18).FontSize(11).
				TextColor(ui.RGBA(255, 90, 90, 0.9)).MaxWidth(240).MaxLines(2)
			return
		}
		w := dp.danmaku.stageW
		if w <= 0 {
			return
		}
		var now float64
		if dp.live {
			now = float64(time.Since(dp.liveSince) / time.Millisecond)
		} else {
			now = float64(dp.position()) / float64(time.Millisecond)
		}
		shown := 0
		for _, dm := range dp.danmaku.items {
			start := float64(dm.Position) / float64(time.Millisecond)
			elapsed := (now - start) / 1000
			if elapsed < 0 || elapsed > 9 {
				continue
			}
			textW := float32(len([]rune(dm.Body))) * 16
			x := w - float32(elapsed/9)*(w+textW)
			lane := int(dm.ID % 9)
			if lane < 0 {
				lane = -lane
			}
			ui.Text(c, tl(dm.Body)).Absolute().Left(x).Top(8 + float32(lane)*26).
				FontSize(16).FontWeight(600).TextColor(danmakuColor(dm.Color)).SingleLine()
			shown++
			if shown >= 60 {
				break
			}
		}
	})
}

func danmakuColor(v int) ui.Color {
	if v <= 0 || v > 0xFFFFFF {
		return ui.RGBA(255, 255, 255, 0.92)
	}
	return ui.RGBA(uint8(v>>16), uint8(v>>8), uint8(v), 0.92)
}

// acfunLiveRail lists the live room's danmaku beside the player.
func (a *app) acfunLiveRail(c *ui.Context, d *acfunApp) {
	const sideW float32 = 320
	dp := d.player
	if dp == nil {
		return
	}
	s := &dp.side
	ui.Column(c.Key("acfun-live-rail")).Width(sideW).MinHeight(0).Clip().
		Background(pal.raised).Border(1, pal.cardBorder).Radius(12).Children(func() {
		ui.Row(c.Key("acfun-live-profile")).FillWidth().Padding(12, 12, 6, 12).Gap(8).
			AlignItems(ui.Center).Children(func() {
			av := ui.ButtonBase(c.Key("acfun-live-avatar")).Width(40).Height(40).Radius(20).Clip().
				FocusRing(false).Background(pal.well).Cursor(ui.CursorPointer).Label(tl(s.name))
			av.Children(func() {
				if d.img != nil && s.avatar != "" {
					if bmp := d.img.getSized(s.avatar, 80); bmp != nil {
						ui.Image(c, bmp).Absolute().Top(0).Left(0).Right(0).Bottom(0).Fit(ui.Cover)
					}
				}
			})
			if av.Clicked() && dp.liveAuthorID != "" {
				a.acfunOpenUser(d, acfunAuthor{
					ID:        dp.liveAuthorID,
					Name:      s.name,
					Avatar:    s.avatar,
					Fans:      s.fans,
					Following: s.following,
				})
			}
			ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
				ui.Text(c, tl(s.name)).FontSize(13).FontWeight(700).TextColor(pal.strong).SingleLine()
				meta := "直播"
				if s.fans != "" {
					meta = "粉丝 " + s.fans
				}
				ui.Text(c, tl(meta)).FontSize(11).TextColor(pal.faint).SingleLine()
			})
			fb := ui.ButtonBase(c.Key("acfun-live-follow")).Height(26).PaddingX(10).Radius(13).Center().
				FocusRing(false).Label(tl("关注"))
			fb.Background(onOff(!s.following, pal.accent, pal.well)).Children(func() {
				ui.Text(c, tl(onOff(s.following, "已关注", "+ 关注"))).FontSize(11.5).FontWeight(600).
					TextColor(onOff(s.following, pal.muted, white))
			})
			if fb.Clicked() {
				a.acfunToggleLiveFollow(d)
			}
			if iconButton(c.Key("acfun-rail-close"), iconNext, 12, pal.faint, "收起侧栏").Clicked() {
				dp.railClosed = true
			}
		})
		ui.Row(c.Key("acfun-live-stats")).FillWidth().Padding(0, 12, 8, 12).Gap(8).
			AlignItems(ui.Center).Children(func() {
			if s.category != "" {
				ui.Text(c, tl(s.category)).FontSize(11.5).TextColor(pal.muted).SingleLine().Shrink(1)
			}
			online := s.watching
			if online == "" {
				online = dp.online
			}
			if online != "" {
				ui.Text(c, tl(online+" 人在线")).FontSize(11.5).TextColor(pal.faint).SingleLine()
			}
			if dp.liveDmErr != "" {
				ui.Text(c, tl(dp.liveDmErr)).FontSize(11).TextColor(ui.RGBA(255, 90, 90, 0.9)).SingleLine()
			}
			ui.Box(c).Grow(1)
			if iconButton(c.Key("acfun-live-like"), iconHeart, 14, onOff(s.likeBusy, pal.accent, white), "点赞").Clicked() {
				a.acfunLikeLive(d)
			}
			likes := s.likes
			if likes == "" {
				likes = "0"
			}
			ui.Text(c, tl(likes)).FontSize(11.5).TextColor(pal.muted).SingleLine()
			if iconButton(c.Key("acfun-live-share"), iconShare, 14, white, "分享").Clicked() {
				a.acfunShareLive(d)
			}
		})
		ui.Box(c).FillWidth().Height(1).Background(pal.hairline)
		tabs := []string{"弹幕", "观众", "贡献", "守护", "礼物"}
		ui.Row(c.Key("acfun-live-tabs")).Height(34).PaddingX(6).Gap(2).AlignItems(ui.Center).Children(func() {
			for i, tab := range tabs {
				on := s.tab == i
				b := ui.ButtonBase(c.Key(fmt.Sprintf("acfun-live-tab:%d", i))).Grow(1).Basis(0).Height(26).
					Radius(6).Center().FocusRing(false).Label(tl(tab))
				switch {
				case on:
					b.Background(pal.accent.Alpha(0.1))
				case b.Hovered():
					b.Background(pal.hover)
				}
				b.Children(func() {
					ui.Text(c, tl(tab)).FontSize(11.5).FontWeight(onOff(on, 700, 500)).
						TextColor(onOff(on, pal.accent, pal.muted)).SingleLine()
				})
				if b.Clicked() {
					s.tab = i
				}
			}
		})
		ui.Box(c).FillWidth().Height(1).Background(pal.hairline)
		switch s.tab {
		case 0:
			a.acfunLiveChats(c, d)
			a.acfunLiveComposer(c, d)
		case 1:
			a.acfunLiveRankList(c, d, s.viewers, "暂无观众")
		case 2:
			a.acfunLiveRankList(c, d, s.contributors, "暂无贡献")
		case 3:
			a.acfunLiveRankList(c, d, s.guards, "暂无守护")
		default:
			a.acfunLiveGiftGrid(c, d)
		}
	})
}

// acfunLiveChats is the scrolling chat list under the live rail's tabs.
//
// Each chat line may be a regular danmaku, a like, an enter-room notice,
// a follow, a gift, a join-club or a share event — this function styles
// them differently so the room feels lively like the AcFun web chat.
func (a *app) acfunLiveChats(c *ui.Context, d *acfunApp) {
	dp := d.player
	if dp == nil {
		return
	}
	if len(dp.liveChat) == 0 {
		ui.Column(c).Grow(1).Center().Padding(0, 16).Children(func() {
			ui.Text(c, tl("等待弹幕…")).FontSize(12.5).TextColor(pal.faint)
		})
		return
	}
	dp.liveChatList.KeepOffset = true
	dp.liveChatList.FollowEnd = true
	ui.List(c.Key("acfun-live-chat"), &dp.liveChatList, len(dp.liveChat), func(i int) {
		if i >= len(dp.liveChat) {
			return
		}
		m := dp.liveChat[i]
		ui.Row(c).Padding(9, 12, 4, 12).Gap(6).AlignItems(ui.Start).Children(func() {
			a.acfunLiveChatDecor(c, &m)
			a.acfunLiveChatBody(c, &m)
		})
	}).Grow(1).MinHeight(0)
}

// acfunLiveChatDecor renders medals (level circle + club name), manager badge,
// and the user nickname with the kind-appropriate color weight.
func (a *app) acfunLiveChatDecor(c *ui.Context, m *acfunLiveChat) {
	kindColor := pal.accent
	kindWeight := 600
	switch m.Kind {
	case acfunLiveChatDanmaku:
		kindColor = pal.accent
	case acfunLiveChatLike:
		kindColor = ui.Hex("#fe7a97") // soft pink for 点赞 ❤️
	case acfunLiveChatEnter:
		kindColor = pal.muted
		kindWeight = 500
	case acfunLiveChatFollow:
		kindColor = ui.Hex("#ffc857") // gold for 关注
	case acfunLiveChatGift:
		kindColor = ui.Hex("#ff9f43") // warm orange for 礼物
	case acfunLiveChatJoinClub:
		kindColor = ui.Hex("#a78bfa") // purple for 守护团
	case acfunLiveChatShare:
		kindColor = pal.muted
		kindWeight = 500
	}

	ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
		// Medal level circle + club name (web shows these before the nickname).
		if m.MedalClub != "" || m.MedalLevel > 0 {
			if m.MedalLevel > 0 {
				// Small circled-number "tag" like ⑰.
				ui.Text(c, tl(circledNumber(m.MedalLevel))).
					FontSize(11).FontWeight(700).
					TextColor(ui.Hex("#ffffff")).
					Background(ui.Hex("#4a90e2")).
					Padding(0, 5).Radius(5).
					SingleLine()
			}
			if m.MedalClub != "" {
				ui.Text(c, tl(m.MedalClub)).
					FontSize(10.5).FontWeight(600).
					TextColor(ui.Hex("#ffffff")).
					Background(ui.Hex("#e74c3c")).
					Padding(0, 5).Radius(5).
					SingleLine()
			}
		}
		// Manager badge — small 房管 tag before the name.
		if m.Manager {
			ui.Text(c, tl("房管")).
				FontSize(10).FontWeight(700).
				TextColor(ui.Hex("#ffffff")).
				Background(ui.Hex("#2ecc71")).
				Padding(0, 5).Radius(5).
				SingleLine()
		}
		// The nickname itself.
		name := m.User
		colon := ":"
		switch m.Kind {
		case acfunLiveChatLike:
			colon = ""
		case acfunLiveChatEnter:
			colon = ""
		case acfunLiveChatFollow:
			colon = ""
		case acfunLiveChatGift:
			colon = ""
		case acfunLiveChatJoinClub:
			colon = ""
		case acfunLiveChatShare:
			colon = ""
		}
		ui.Text(c, tl(name+colon)).
			FontSize(12).FontWeight(kindWeight).
			TextColor(kindColor).
			SingleLine()
	})
}

// acfunLiveChatBody renders the event-specific text after the nickname.
func (a *app) acfunLiveChatBody(c *ui.Context, m *acfunLiveChat) {
	bodyColor := pal.strong
	bodyWeight := 400
	switch m.Kind {
	case acfunLiveChatDanmaku:
		bodyColor = pal.strong
		bodyWeight = 400
	case acfunLiveChatLike:
		bodyColor = ui.Hex("#fe7a97")
	case acfunLiveChatEnter:
		bodyColor = pal.muted
	case acfunLiveChatFollow:
		bodyColor = ui.Hex("#ffc857")
	case acfunLiveChatGift:
		bodyColor = ui.Hex("#ff9f43")
	case acfunLiveChatJoinClub:
		bodyColor = ui.Hex("#a78bfa")
	case acfunLiveChatShare:
		bodyColor = pal.muted
	}

	ui.Column(c).Grow(1).Children(func() {
		ui.Text(c, tl(m.Text)).
			FontSize(12.5).FontWeight(bodyWeight).
			TextColor(bodyColor).
			MaxLines(3)
	})
}

// acfunLiveRankList is one audience or rank tab.
func (a *app) acfunLiveRankList(c *ui.Context, d *acfunApp, users []acfunLiveUser, empty string) {
	s := &d.player.side
	if len(users) == 0 {
		text := empty
		if s.loading {
			text = "载入中…"
		}
		ui.Column(c).Grow(1).Center().Children(func() {
			ui.Text(c, tl(text)).FontSize(12.5).TextColor(pal.faint)
		})
		return
	}
	s.rankList.KeepOffset = true
	ui.List(c.Key("acfun-live-rank"), &s.rankList, len(users), func(i int) {
		if i >= len(users) {
			return
		}
		u := users[i]
		ui.Row(c).Padding(6, 12, 6, 12).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, fmt.Sprintf("%d", i+1)).Width(18).FontSize(11.5).
				TextColor(onOff(i < 3, pal.accent, pal.faint)).SingleLine()
			av := ui.ButtonBase(c.Key(fmt.Sprintf("acfun-live-user-avatar:%d", i))).Width(22).Height(22).Radius(11).Clip().
				FocusRing(false).Cursor(ui.CursorPointer).Background(pal.well).Label(tl(u.Name))
			av.Children(func() {
				if d.img != nil && u.Avatar != "" {
					if bmp := d.img.getSized(u.Avatar, 44); bmp != nil {
						ui.Image(c, bmp).Absolute().Top(0).Left(0).Right(0).Bottom(0).Fit(ui.Cover)
					}
				}
			})
			if av.Clicked() && u.ID != "" {
				a.acfunOpenUser(d, acfunAuthor{ID: u.ID, Name: u.Name, Avatar: u.Avatar})
			}
			// Medal decoration — level circle + club name, same style as chat rail.
			if u.MedalLevel > 0 || u.MedalClub != "" {
				if u.MedalLevel > 0 {
					ui.Text(c, tl(circledNumber(u.MedalLevel))).FontSize(9.5).FontWeight(700).
						TextColor(ui.Hex("#ffffff")).Background(ui.Hex("#4a90e2")).
						Padding(0, 4).Radius(4).SingleLine()
				}
				if u.MedalClub != "" {
					ui.Text(c, tl(u.MedalClub)).FontSize(9).FontWeight(600).
						TextColor(ui.Hex("#ffffff")).Background(ui.Hex("#e74c3c")).
						Padding(0, 4).Radius(4).SingleLine()
				}
			}
			nameBtn := ui.ButtonBase(c.Key(fmt.Sprintf("acfun-live-user-name:%d", i))).Height(18).PaddingX(2).
				FocusRing(false).Cursor(ui.CursorPointer).Label(tl(u.Name))
			nameBtn.Children(func() {
				ui.Text(c, tl(u.Name)).FontSize(12).TextColor(pal.text).SingleLine().Shrink(1)
			})
			if nameBtn.Clicked() && u.ID != "" {
				a.acfunOpenUser(d, acfunAuthor{ID: u.ID, Name: u.Name, Avatar: u.Avatar})
			}
			ui.Box(c).Grow(1)
			if u.Note != "" {
				// Guards tab: Note is "亲密度 N" → keep it slightly dimmer.
				// Viewers/contributors: Note is "128AC币" → slightly warmer.
				noteColor := pal.faint
				if strings.HasSuffix(u.Note, "AC币") {
					noteColor = ui.Hex("#ff9f43")
				}
				ui.Text(c, tl(u.Note)).FontSize(10.5).TextColor(noteColor).SingleLine()
			}
		})
	}).Grow(1).MinHeight(0)
}

// acfunLiveGiftGrid shows the room's gifts; a click sends one.
func (a *app) acfunLiveGiftGrid(c *ui.Context, d *acfunApp) {
	s := &d.player.side
	if len(s.gifts) == 0 {
		text := "暂无礼物"
		if s.loading {
			text = "载入中…"
		}
		ui.Column(c).Grow(1).Center().Children(func() {
			ui.Text(c, tl(text)).FontSize(12.5).TextColor(pal.faint)
		})
		return
	}
	const cols = 4
	rows := (len(s.gifts) + cols - 1) / cols
	s.giftList.KeepOffset = true
	ui.List(c.Key("acfun-live-gifts"), &s.giftList, rows, func(r int) {
		ui.Row(c).FillWidth().Padding(3, 6, 3, 6).Gap(3).Children(func() {
			for i := 0; i < cols; i++ {
				idx := r*cols + i
				if idx >= len(s.gifts) {
					ui.Box(c).Grow(1).Basis(0)
					continue
				}
				g := s.gifts[idx]
				b := ui.ButtonBase(c.Key(fmt.Sprintf("acfun-live-gift:%d", g.ID))).Grow(1).Basis(0).
					Height(74).Radius(8).Center().Gap(2).FocusRing(false).Label(tl(g.Name))
				if b.Hovered() {
					b.Background(pal.hover)
				}
				b.Children(func() {
					box := ui.Box(c).Width(38).Height(38)
					box.Children(func() {
						if d.img != nil && g.Pic != "" {
							if bmp := d.img.getSized(g.Pic, 72); bmp != nil {
								ui.Image(c, bmp).Absolute().Top(0).Left(0).Right(0).Bottom(0).Fit(ui.Contain)
							}
						}
					})
					ui.Text(c, tl(g.Name)).FontSize(10.5).TextColor(pal.muted).SingleLine()
					ui.Text(c, tl(fmt.Sprintf("%d AC币", g.Price))).FontSize(9.5).TextColor(pal.faint).SingleLine()
				})
				if b.Clicked() {
					a.acfunSendGiftTo(d, g)
				}
			}
		})
	}).Grow(1).MinHeight(0)
}

// acfunLiveComposer is the live rail's input line, under the chat.
func (a *app) acfunLiveComposer(c *ui.Context, d *acfunApp) {
	dp := d.player
	if dp == nil {
		return
	}
	ui.Row(c.Key("acfun-live-compose")).FillWidth().Height(46).Padding(8, 10, 8, 10).Gap(8).
		AlignItems(ui.Center).Border(1, pal.hairline).Children(func() {
		in := ui.TextInputBase(c.Key("acfun-live-input"), &dp.liveDraft).Grow(1).MinWidth(0).Height(30).
			Placeholder(tl("发一条弹幕吧")).PlaceholderColor(pal.faint).TextColor(pal.strong).
			FontSize(12.5).Label(tl("弹幕内容"))
		if in.Submitted() {
			a.acfunSubmitLiveComment(d)
		}
		ready := strings.TrimSpace(dp.liveDraft) != ""
		b := ui.ButtonBase(c.Key("acfun-live-send")).Height(30).PaddingX(12).Radius(8).Center().
			FocusRing(false).Label(tl("发送弹幕"))
		b.Background(onOff(ready, pal.accent, pal.well)).Children(func() {
			ui.Text(c, tl("发送")).FontSize(12).FontWeight(600).TextColor(onOff(ready, white, pal.faint))
		})
		if b.Clicked() {
			a.acfunSubmitLiveComment(d)
		}
	})
}

// acfunTheaterRail draws the rail beside an episode: its 选集 and comments.
func (a *app) acfunTheaterRail(c *ui.Context, d *acfunApp) {
	const sideW float32 = 320
	dp := d.player
	ui.Column(c.Key("acfun-theater-rail")).Width(sideW).MinHeight(0).Clip().
		Background(pal.raised).Border(1, pal.cardBorder).Radius(12).Children(func() {
		ui.Row(c.Key("acfun-theater-tabs")).Height(44).PaddingX(10).Gap(6).AlignItems(ui.Center).Children(func() {
			for i, tab := range []string{"选集", "评论"} {
				label := tab
				if i == 0 && d.series != nil && len(d.series.episodes) > 0 {
					label = fmt.Sprintf("选集 %d", len(d.series.episodes))
				}
				if i == 1 && dp != nil && dp.commentCount > 0 {
					label = fmt.Sprintf("评论 %d", dp.commentCount)
				}
				on := d.railTab == i
				b := ui.ButtonBase(c.Key(fmt.Sprintf("acfun-theater-tab:%d", i))).Grow(1).Basis(0).Height(30).
					Radius(8).FocusRing(false).Label(tl(label))
				switch {
				case on:
					b.Background(pal.accent.Alpha(0.1))
				case b.Hovered():
					b.Background(pal.hover)
				}
				b.Children(func() {
					ui.Text(c, tl(label)).FontSize(13).FontWeight(onOff(on, 700, 500)).
						TextColor(onOff(on, pal.accent, pal.muted)).SingleLine()
				})
				if b.Clicked() {
					d.railTab = i
					if i == 1 {
						a.acfunEnsureComments(d)
					}
				}
			}
			if iconButton(c.Key("acfun-theater-rail-close"), iconNext, 12, pal.faint, "收起侧栏").Clicked() {
				dp.railClosed = true
			}
		})
		ui.Box(c).FillWidth().Height(1).Background(pal.hairline)
		if d.railTab == 1 {
			a.acfunCommentsPane(c, d)
		} else {
			a.acfunEpisodePane(c, d)
		}
	})
}

// acfunEpisodePane lists the series' episodes, the one playing highlighted.
func (a *app) acfunEpisodePane(c *ui.Context, d *acfunApp) {
	s := d.series
	dp := d.player
	if s == nil {
		return
	}
	switch {
	case s.err != "" && len(s.episodes) == 0:
		ui.Column(c).Grow(1).Center().Gap(8).Padding(0, 14).Children(func() {
			ui.Text(c, tl(s.err)).FontSize(12).TextColor(pal.faint).MaxLines(3).TextAlign(ui.Center)
			if ui.Button(c.Key("acfun-rail-ep-retry"), tl("重试")).Clicked() {
				a.acfunLoadTheaterSeries(d, s)
			}
		})
	case !s.loaded && len(s.episodes) == 0:
		ui.Column(c).Grow(1).Center().Children(func() {
			ui.Text(c, tl("载入剧集中…")).FontSize(12.5).TextColor(pal.faint)
		})
	case len(s.episodes) == 0:
		ui.Column(c).Grow(1).Center().Children(func() {
			ui.Text(c, tl("暂无剧集")).FontSize(12.5).TextColor(pal.faint)
		})
	default:
		s.list.KeepOffset = true
		ui.List(c.Key("acfun-rail-episodes"), &s.list, len(s.episodes), func(i int) {
			if i >= len(s.episodes) {
				return
			}
			ep := s.episodes[i]
			label := ep.Name
			if label == "" {
				label = ep.Title
			}
			if label == "" {
				label = fmt.Sprintf("第%d集", i+1)
			}
			on := dp != nil && ep.VideoID != "" && ep.VideoID == dp.itemVideoID
			text := fmt.Sprintf("%d. %s", i+1, label)
			b := ui.ButtonBase(c.Key("acfun-rail-ep:" + ep.ItemID)).FillWidth().Height(34).PaddingX(10).
				Radius(6).Justify(ui.Start).AlignItems(ui.Center).FocusRing(false).Label(tl(text))
			switch {
			case on:
				b.Background(pal.accent.Alpha(0.12))
			case b.Hovered():
				b.Background(pal.hover)
			}
			b.Children(func() {
				ui.Text(c, tl(text)).FontSize(12.5).FontWeight(onOff(on, 700, 500)).
					TextColor(onOff(on, pal.accent, pal.text)).SingleLine()
			})
			if b.Clicked() {
				a.acfunPlayTheater(d, s, ep)
			}
		}).Grow(1).Padding(4, 6, 12, 6)
	}
}

// acfunRelatedPane draws the rail beside the player: AcFun's 为你推荐 and the
// video's comments, split by tabs.
func (a *app) acfunRelatedPane(c *ui.Context, d *acfunApp) {
	const sideW float32 = 320
	ui.Column(c.Key("acfun-related")).Width(sideW).MinHeight(0).Clip().
		Background(pal.raised).Border(1, pal.cardBorder).Radius(12).Children(func() {
		ui.Row(c.Key("acfun-rail-tabs")).Height(44).PaddingX(10).Gap(6).AlignItems(ui.Center).Children(func() {
			dp := d.player
			for i, tab := range []string{"为你推荐", "评论"} {
				label := tab
				if i == 1 && dp != nil && dp.commentCount > 0 {
					label = fmt.Sprintf("评论 %d", dp.commentCount)
				}
				on := d.railTab == i
				b := ui.ButtonBase(c.Key(fmt.Sprintf("acfun-rail-tab:%d", i))).Grow(1).Basis(0).Height(30).
					Radius(8).FocusRing(false).Label(tl(label))
				switch {
				case on:
					b.Background(pal.accent.Alpha(0.1))
				case b.Hovered():
					b.Background(pal.hover)
				}
				b.Children(func() {
					ui.Text(c, tl(label)).FontSize(13).FontWeight(onOff(on, 700, 500)).
						TextColor(onOff(on, pal.accent, pal.muted)).SingleLine()
				})
				if b.Clicked() {
					d.railTab = i
					if i == 1 {
						a.acfunEnsureComments(d)
					}
				}
			}
			if iconButton(c.Key("acfun-rail-close"), iconNext, 12, pal.faint, "收起侧栏").Clicked() {
				dp.railClosed = true
			}
		})
		ui.Box(c).FillWidth().Height(1).Background(pal.hairline)
		if d.railTab == 1 {
			a.acfunCommentsPane(c, d)
		} else {
			a.acfunRecommendPane(c, d, sideW)
		}
	})
}

// acfunRecommendPane is the 为你推荐 tab of the rail.
func (a *app) acfunRecommendPane(c *ui.Context, d *acfunApp, sideW float32) {
	l := &d.related
	switch {
	case l.loading && len(l.items) == 0:
		ui.Column(c).Grow(1).Center().Children(func() {
			ui.Text(c, tl("载入中…")).FontSize(12.5).TextColor(pal.faint)
		})
	case l.err != "":
		ui.Column(c).Grow(1).Center().Gap(8).Padding(0, 14).Children(func() {
			ui.Text(c, tl(l.err)).FontSize(12).TextColor(pal.faint).MaxLines(3).TextAlign(ui.Center)
			if ui.Button(c.Key("acfun-related-retry"), tl("重试")).Clicked() && d.player != nil {
				a.acfunLoadRelated(d, d.player.video.ID)
			}
		})
	case len(l.items) == 0:
		ui.Column(c).Grow(1).Center().Children(func() {
			ui.Text(c, tl("暂无推荐")).FontSize(12.5).TextColor(pal.faint)
		})
	default:
		l.list.KeepOffset = true
		ui.List(c.Key("acfun-related-list"), &l.list, len(l.items), func(i int) {
			if i >= len(l.items) {
				return
			}
			v := l.items[i]
			var bmp *ui.Bitmap
			if d.img != nil {
				bmp = d.img.getSized(v.Cover, thumbEdge)
			}
			sub := strings.TrimSpace(v.Author)
			if v.Views != "" {
				if sub != "" {
					sub += " · "
				}
				sub += v.Views
			}
			clicked := sideRow(c, "acfun-rel:"+v.ID, v.Title, v.Cover != "", bmp, clockShort(v.Duration), sideW, false, func() {
				if sub != "" {
					ui.Text(c, tl(sub)).FontSize(12).TextColor(pal.faint).SingleLine()
				}
			}).Clicked()
			if clicked {
				a.acfunPlay(d, v)
			}
		}).Grow(1).Padding(4, 6, 12, 6)
	}
}

// acfunCommentsPane is the 视频评论 tab of the rail.
func (a *app) acfunCommentsPane(c *ui.Context, d *acfunApp) {
	dp := d.player
	if dp == nil {
		return
	}
	ui.Column(c.Key("acfun-comments-col")).Grow(1).MinHeight(0).Children(func() {
		a.acfunCommentList(c, d)
		a.acfunCommentComposer(c, d)
	})
}

// acfunCommentComposer is the rail's input line, under the comments.
func (a *app) acfunCommentComposer(c *ui.Context, d *acfunApp) {
	dp := d.player
	if dp == nil {
		return
	}
	ui.Row(c.Key("acfun-comment-compose")).FillWidth().Height(46).Padding(8, 10, 8, 10).Gap(8).
		AlignItems(ui.Center).Border(1, pal.hairline).Children(func() {
		in := ui.TextInputBase(c.Key("acfun-comment-input"), &dp.commentDraft).Grow(1).MinWidth(0).Height(30).
			Placeholder(tl("发一条评论吧")).PlaceholderColor(pal.faint).TextColor(pal.strong).
			FontSize(12.5).Label(tl("评论内容"))
		if in.Submitted() {
			a.acfunSubmitComment(d)
		}
		ready := strings.TrimSpace(dp.commentDraft) != ""
		b := ui.ButtonBase(c.Key("acfun-comment-send")).Height(30).PaddingX(12).Radius(8).Center().
			FocusRing(false).Label(tl("发送评论"))
		b.Background(onOff(ready, pal.accent, pal.well)).Children(func() {
			ui.Text(c, tl("发送")).FontSize(12).FontWeight(600).TextColor(onOff(ready, white, pal.faint))
		})
		if b.Clicked() {
			a.acfunSubmitComment(d)
		}
	})
}

// acfunCommentList is the scrollable comment thread itself.
func (a *app) acfunCommentList(c *ui.Context, d *acfunApp) {
	dp := d.player
	if dp == nil {
		return
	}
	cm := &dp.comments
	switch {
	case cm.err != "" && len(cm.items) == 0:
		ui.Column(c).Grow(1).Center().Gap(8).Padding(0, 14).Children(func() {
			ui.Text(c, tl(cm.err)).FontSize(12).TextColor(pal.faint).MaxLines(3).TextAlign(ui.Center)
			if ui.Button(c.Key("acfun-comments-retry"), tl("重试")).Clicked() {
				a.acfunLoadComments(d, 1)
			}
		})
	case len(cm.items) == 0 && !cm.loaded:
		ui.Column(c).Grow(1).Center().Children(func() {
			ui.Text(c, tl("载入评论中…")).FontSize(12.5).TextColor(pal.faint)
		})
	case len(cm.items) == 0:
		ui.Column(c).Grow(1).Center().Children(func() {
			ui.Text(c, tl("暂无评论")).FontSize(12.5).TextColor(pal.faint)
		})
	default:
		cm.list.KeepOffset = true
		total := len(cm.items)
		if cm.hasMore || cm.loading {
			total++
		}
		ui.List(c.Key("acfun-comment-list"), &cm.list, total, func(i int) {
			if i >= len(cm.items) {
				if cm.hasMore && !cm.loading && cm.err == "" {
					a.acfunLoadComments(d, cm.page+1)
				}
				ui.Column(c.Key("acfun-comment-foot")).Padding(12, 12, 16, 12).AlignItems(ui.Center).Gap(6).Children(func() {
					text := "载入更多…"
					switch {
					case cm.loading:
						text = "载入中…"
					case cm.err != "":
						text = cm.err
					}
					ui.Text(c, tl(text)).FontSize(11.5).TextColor(onOff(cm.err != "", pal.accent, pal.faint)).MaxLines(2)
					if cm.err != "" {
						if ui.Button(c.Key("acfun-comment-more"), tl("重试")).Clicked() {
							a.acfunLoadComments(d, cm.page+1)
						}
					}
				})
				return
			}
			a.acfunCommentRow(c, d, cm.items[i])
		}).Grow(1)
	}
}

func (a *app) acfunCommentRow(c *ui.Context, d *acfunApp, cm acfun.Comment) {
	ui.Column(c.Key(fmt.Sprintf("acfun-comment:%d", cm.ID))).FillWidth().Padding(10, 12, 10, 12).Gap(5).Children(func() {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			who := ui.ButtonBase(c.Key(fmt.Sprintf("acfun-comment-user:%d", cm.ID))).Height(22).Padding(0).Gap(8).
				FocusRing(false).Cursor(ui.CursorPointer).Label(tl(cm.User))
			who.Children(func() {
				av := ui.Box(c).Width(22).Height(22).Radius(11).Clip().Background(pal.well)
				av.Children(func() {
					if d.img != nil {
						if bmp := d.img.getSized(cm.Avatar, 44); bmp != nil {
							ui.Image(c, bmp).Absolute().Top(0).Left(0).Right(0).Bottom(0).Fit(ui.Cover)
						}
					}
				})
				ui.Text(c, tl(cm.User)).FontSize(12).FontWeight(600).TextColor(pal.muted).SingleLine().Shrink(1)
				if cm.IsUp {
					ui.Text(c, "UP").FontSize(9.5).FontWeight(700).TextColor(pal.accent).
						Padding(2, 4).Radius(4).Background(pal.accent.Alpha(0.12))
				}
			})
			if who.Clicked() && cm.UserID != "" {
				a.acfunOpenUser(d, acfunAuthor{ID: cm.UserID, Name: cm.User})
			}
			ui.Box(c).Grow(1)
			ui.Text(c, tl(cm.Date)).FontSize(11).TextColor(pal.faint).SingleLine()
		})
		ui.Text(c, tl(cm.Text)).FontSize(12.5).TextColor(pal.text).MaxLines(4)
		if cm.Likes > 0 {
			ui.Text(c, tl(fmt.Sprintf("赞 %d", cm.Likes))).FontSize(11).TextColor(pal.faint).SingleLine()
		}
	})
}

func (a *app) acfunProgress(c *ui.Context, dp *acfunPlayer, at, dur time.Duration) {
	if dp == nil {
		return
	}
	bar := ui.Box(c.Key("acfun-progress")).Grow(1).Height(18).Cursor(ui.CursorPointer).Label(tl("进度"))
	w := bar.Bounds().W
	frac := func(x float32) float32 {
		if w <= 0 {
			return 0
		}
		return max(0, min(1, x/w))
	}
	bar.HandleInput(func(ev ui.InputEvent) bool {
		switch {
		case ev.Kind == ui.InputPointerDown && ev.Button == 0 && dur > 0 && dp.pl.vp != nil:
			dp.dragging, dp.dragAt = true, frac(ev.X)
			return true
		case ev.Kind == ui.InputPointerMove && dp.dragging:
			dp.dragAt = frac(ev.X)
			return true
		case ev.Kind == ui.InputPointerUp && dp.dragging:
			dp.dragging = false
			if !ev.Canceled {
				a.acfunSeekPlayer(dp, time.Duration(float64(dur)*float64(frac(ev.X))))
			}
			return true
		}
		return false
	})
	px, _, over := bar.PointerPosition()
	hot := over || dp.dragging
	pointer := onOff(dp.dragging, dp.dragAt, frac(px))
	bar.Draw(func(p *ui.Painter, rect ui.Rect) {
		f := float32(0)
		switch {
		case dp.dragging:
			f = dp.dragAt
		case dur > 0:
			f = min(1, float32(at)/float32(dur))
			if !dp.paused && dp.pl.vp != nil {
				p.AnimationFrameRate(progressFPS)
			}
		}
		h := onOff(hot, float32(5), 3)
		y := rect.Y + rect.H/2 - h/2
		p.Fill(ui.Rect{X: rect.X - 1, Y: y - 1, W: rect.W + 2, H: h + 2}, ui.RGBA(0, 0, 0, 0.25), h/2+1)
		p.Fill(ui.Rect{X: rect.X, Y: y, W: rect.W, H: h}, ui.RGBA(128, 128, 128, 0.3), h/2)
		if hot && !dp.dragging && pointer > f {
			p.Fill(ui.Rect{X: rect.X, Y: y, W: rect.W * pointer, H: h}, ui.RGBA(128, 128, 128, 0.5), h/2)
		}
		p.Fill(ui.Rect{X: rect.X, Y: y, W: rect.W * f, H: h}, pal.accent, h/2)
		if hot {
			const k = 13
			p.Fill(ui.Rect{X: rect.X + rect.W*f - k/2, Y: y + h/2 - k/2, W: k, H: k}, white, k/2)
		}
	})
}

// clockShort renders a duration without hours for cover badges.
func clockShort(d time.Duration) string {
	s := int(d.Round(time.Second).Seconds())
	if s >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", s/3600, s/60%60, s%60)
	}
	return fmt.Sprintf("%02d:%02d", s/60, s%60)
}
