package app

import (
	"fmt"
	"html"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"douyin/internal/acfun"
	"douyin/internal/dy"
)

// acfunView draws the MyAcFun mode: rank tabs or search results, and the
// built-in player for the selected video.
func (a *app) acfunView(c *ui.Context, d *acfunApp) {
	if d == nil {
		return
	}
	// d.img is swept once a frame by sweepModeImages like every other mode's
	// cache: sweeping it here too advanced its frame counter twice, and the
	// second sweep released a cover's CPU pixels before the GPU had uploaded
	// them, which made the grid's thumbnails blink black (#acfun-feed).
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
		a.modeDock(c, "acfun-dock", modeAcfun, acfunDockCatalog(), winH, pal.accent, a.acfunDockState(d))
		a.topRight(c)
		ui.Row(c.Key("acfun-main-row")).Fill().AlignItems(ui.Stretch).Children(func() {
			ui.Column(c.Key("acfun-main")).Grow(1).MinHeight(0).Children(func() {
				a.acfunTopBar(c, d)
				ui.Column(c.Key("acfun-body")).Grow(1).MinHeight(0).PaddingStart(contentLeft).Children(func() {
					if d.player != nil {
						a.acfunPlayerView(c, d)
					} else if d.article != nil {
						a.acfunArticleView(c, d)
					} else if d.user != nil {
						a.acfunUserView(c, d)
					} else if d.feedOpen && !d.searching {
						a.acfunFeedView(c, d)
					} else if d.historyOpen && !d.searching {
						a.acfunMineView(c, d)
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
				ui.Text(c, tl(a.acfunTitle(d))).FontSize(15).FontWeight(boldWeight(600)).TextColor(pal.text).SingleLine().Shrink(1).MinWidth(0).MaxWidth(260)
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
				a.acfunTopSearch(d)
			}
			if a.query != "" {
				if iconButton(c.Key("acfun-search-clear"), iconClose, 12, pal.muted, "清空搜索").Clicked() {
					a.query = ""
				}
			}
			ui.Box(c).Width(1).Height(16).Background(pal.hairline)
			if searchButton(c, "acfun-go", fieldW, pal.text, pal.hover).Clicked() {
				a.acfunTopSearch(d)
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
						ui.Text(c, tl(ch.Name)).FontSize(12.5).FontWeight(boldWeight(onOff(on, 600, 500))).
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
							ui.Text(c, tl(sc.Name)).FontSize(11.5).FontWeight(boldWeight(onOff(on, 600, 500))).
								TextColor(onOff(on, pal.accent, pal.faint)).SingleLine()
						})
						if b.Clicked() && !on {
							a.acfunSetSubChannel(d, sc.ID)
						}
					}
				})
			}
			if !d.searching && acfunChannelID(d) == "63" {
				a.acfunArticleFeedView(c, d)
				return
			}
			allTab := acfunTabPeriod(d) == acfun.RankAll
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
						ui.Text(c, tl(tab.label)).FontSize(13).FontWeight(boldWeight(onOff(on, 700, 500))).
							TextColor(onOff(on, pal.accent, pal.muted)).SingleLine()
					})
					if b.Clicked() && !on {
						a.acfunSetTab(d, i)
					}
				}
				var sub string
				if allTab {
					if name := acfunChannelName(d); name == "全站综合" {
						sub = "全站综合全部内容"
					} else {
						sub = "分区全部内容 · " + name
					}
				} else {
					switch acfunTabPeriod(d) {
					case acfun.RankDay:
						sub = "今日热门"
					case acfun.RankWeek:
						sub = "本周热门"
					default:
						sub = "近三日热门"
					}
					if name := acfunChannelName(d); name != "全站综合" {
						sub += " · " + name
					}
				}
				if name := acfunSubChannelName(d); name != "" {
					sub += " · " + name
				}
				ui.Text(c, tl(sub)).FontSize(12).TextColor(pal.faint).SingleLine()
				if allTab {
					a.acfunFeedSortBar(c, d)
				}
				ui.Box(c).Grow(1)
				if allTab {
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

		if d.searching {
			if u, ok := acfunSearchIDUser(d); ok {
				a.acfunSearchUserBanner(c, d, u)
			}
			ui.Row(c.Key("acfun-search-tabs")).Height(44).Padding(0, 24, 0, 24).Gap(8).AlignItems(ui.Center).Children(func() {
				for i, label := range []string{"视频", "文章", "UP主", "剧场", "直播"} {
					res := chip(c.Key(fmt.Sprintf("acfun-search-tab:%d", i)), label, d.searchTab == i)
					if res.Clicked() && d.searchTab != i {
						d.searchTab = i
						switch {
						case i == 1 && !d.searchArticles.loaded && !d.searchArticles.loading:
							a.acfunLoadSearchArticles(d, 1)
						case i == 2 && !d.searchUsers.loaded && !d.searchUsers.loading:
							a.acfunLoadSearchUsers(d, 1)
						case i == 3 && !d.searchTheaters.loaded && !d.searchTheaters.loading:
							a.acfunLoadSearchTheaters(d)
						case i == 4 && !d.searchLive.loaded && !d.searchLive.loading:
							a.acfunLoadSearchLive(d)
						}
					}
				}
			})
			switch d.searchTab {
			case 1:
				a.acfunSearchArticlesView(c, d)
				return
			case 2:
				a.acfunSearchUsersView(c, d)
				return
			case 3:
				a.acfunSearchTheatersView(c, d)
				return
			case 4:
				a.acfunSearchLiveView(c, d)
				return
			}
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
			if acfunTabPeriod(d) == acfun.RankAll {
				pageNav = func(page int) { a.acfunLoadFeed(d, page) }
			}
		}
		a.acfunGrid(c, d, l, more, first, pageNav)
	})
}

// acfunFeedSortBar appends the 全部 tab's order control to the period row,
// right after the section summary; the rank tabs list a fixed period and have
// no sort selector.
func (a *app) acfunFeedSortBar(c *ui.Context, d *acfunApp) {
	cur := acfunFeedSort(d)
	for _, opt := range acfunFeedSorts {
		on := cur == opt.sort
		b := ui.ButtonBase(c.Key("acfun-sort:" + string(opt.sort))).Height(26).PaddingX(10).Radius(13).
			FocusRing(false).Label(tl(opt.label))
		switch {
		case on:
			b.Background(pal.accent.Alpha(0.12)).Border(1, pal.accent.Alpha(0.5))
		case b.Hovered():
			b.Background(pal.hover)
		}
		b.Children(func() {
			ui.Text(c, tl(opt.label)).FontSize(12).FontWeight(boldWeight(onOff(on, 600, 500))).
				TextColor(onOff(on, pal.accent, pal.muted)).SingleLine()
		})
		if b.Clicked() && !on {
			a.acfunSetSort(d, opt.sort)
		}
	}
}

// acfunArticleFeedView is the 文章 channel: its newest entries, cursored.
func (a *app) acfunArticleFeedView(c *ui.Context, d *acfunApp) {
	l := &d.articles
	ui.Row(c.Key("acfun-article-feed-head")).Height(40).Padding(0, 24, 4, 24).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, tl("文章")).FontSize(15).FontWeight(boldWeight(700)).TextColor(pal.strong).SingleLine()
		ui.Text(c, tl("最新更新")).FontSize(12).TextColor(pal.faint).SingleLine()
	})
	n := len(l.items)
	l.list.KeepOffset = true
	l.list.Key = func(row int) any {
		if row == n {
			return "foot"
		}
		return row
	}
	ui.List(c.Key("acfun-article-feed"), &l.list, n+1, func(row int) {
		if row >= n-3 && l.cursor != "" && !l.loading && l.err == "" && n > 0 {
			a.acfunLoadArticles(d, l.cursor, false)
		}
		if row == n {
			ui.Column(c.Key("acfun-article-foot")).Padding(20, 0, 28, 0).AlignItems(ui.Center).Gap(8).Children(func() {
				text := ""
				switch {
				case l.err != "":
					text = l.err
				case l.loading:
					text = "载入中…"
				case l.loaded && n == 0:
					text = "暂无文章"
				case l.loaded && l.cursor == "":
					text = "没有更多了"
				}
				if text != "" {
					ui.Text(c, tl(text)).FontSize(12.5).TextColor(onOff(l.err != "", pal.accent, pal.faint)).MaxLines(2)
				}
				if l.err != "" {
					if ui.Button(c.Key("acfun-article-retry"), tl("重试")).Clicked() {
						a.acfunLoadArticles(d, "", true)
					}
				}
			})
			return
		}
		a.acfunArticleRow(c, d, l.items[row], row)
	}).Grow(1).Padding(4, 24, 0, 24)
}

// acfunSearchArticlesView is the 文章 half of the search results.
func (a *app) acfunSearchArticlesView(c *ui.Context, d *acfunApp) {
	l := &d.searchArticles
	n := len(l.items)
	l.list.KeepOffset = true
	l.list.Key = func(row int) any {
		if row == n {
			return "foot"
		}
		return row
	}
	ui.List(c.Key("acfun-search-articles"), &l.list, n+1, func(row int) {
		if row >= n-3 && l.hasMore && !l.loading && l.err == "" && n > 0 {
			a.acfunLoadSearchArticles(d, l.page+1)
		}
		if row == n {
			ui.Column(c.Key("acfun-search-articles-foot")).Padding(20, 0, 28, 0).AlignItems(ui.Center).Gap(8).Children(func() {
				text := ""
				switch {
				case l.err != "":
					text = l.err
				case l.loading:
					text = "载入中…"
				case l.loaded && n == 0:
					text = "没有找到相关文章"
				case l.loaded && !l.hasMore:
					text = "没有更多了"
				}
				if text != "" {
					ui.Text(c, tl(text)).FontSize(12.5).TextColor(onOff(l.err != "", pal.accent, pal.faint)).MaxLines(2)
				}
				if l.err != "" {
					if ui.Button(c.Key("acfun-search-articles-retry"), tl("重试")).Clicked() {
						a.acfunLoadSearchArticles(d, 1)
					}
				}
			})
			return
		}
		a.acfunArticleRow(c, d, l.items[row], row)
	}).Grow(1).Padding(4, 24, 0, 24)
}

// acfunSearchIDUser is the searched UP主 when the query is their numeric id
// and the user search found them.
func acfunSearchIDUser(d *acfunApp) (acfun.UserBrief, bool) {
	q := strings.TrimSpace(d.searchQuery)
	if q == "" {
		return acfun.UserBrief{}, false
	}
	for _, r := range q {
		if r < '0' || r > '9' {
			return acfun.UserBrief{}, false
		}
	}
	for _, u := range d.searchUsers.items {
		if u.ID == q {
			return u, true
		}
	}
	return acfun.UserBrief{}, false
}

// acfunUserMeta is a searched UP主's 粉丝 / 投稿 line.
func acfunUserMeta(u acfun.UserBrief) string {
	meta := ""
	if u.Fans != "" {
		meta = "粉丝 " + u.Fans
	}
	if u.Videos != "" {
		if meta != "" {
			meta += " · "
		}
		meta += "投稿 " + u.Videos
	}
	return meta
}

// acfunSearchUserBanner pins the UP主 whose id was searched above the tabs.
func (a *app) acfunSearchUserBanner(c *ui.Context, d *acfunApp, u acfun.UserBrief) {
	b := ui.ButtonBase(c.Key("acfun-search-user-banner:"+u.ID)).FillWidth().Padding(10, 24, 10, 24).
		FocusRing(false).Label(tl(u.Name))
	b.Children(func() {
		card := ui.Row(c).FillWidth().Padding(10, 12, 10, 12).Gap(12).Radius(12).
			AlignItems(ui.Center).Background(pal.raised).Border(1, pal.cardBorder)
		if b.Hovered() {
			card.Background(pal.hover)
		}
		card.Children(func() {
			av := ui.Box(c).Width(44).Height(44).Radius(22).Clip().Background(pal.well)
			av.Children(func() {
				if d.img != nil && u.Avatar != "" {
					if bmp := d.img.getSized(u.Avatar, 88); bmp != nil {
						ui.Image(c, bmp).Absolute().Top(0).Left(0).Right(0).Bottom(0).Fit(ui.Cover)
					}
				}
			})
			ui.Column(c).Grow(1).Gap(2).Children(func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Text(c, tl("UP主")).FontSize(10.5).FontWeight(boldWeight(700)).TextColor(pal.accent).SingleLine()
					ui.Text(c, tl("ID "+u.ID)).FontSize(11).TextColor(pal.faint).SingleLine()
				})
				ui.Text(c, tl(u.Name)).FontSize(15).FontWeight(boldWeight(700)).TextColor(pal.strong).SingleLine()
				if meta := acfunUserMeta(u); meta != "" {
					ui.Text(c, tl(meta)).FontSize(11.5).TextColor(pal.muted).SingleLine()
				}
			})
			ui.Text(c, tl("进入主页")).FontSize(12).TextColor(pal.accent).SingleLine()
		})
	})
	if b.Clicked() {
		a.acfunOpenUser(d, acfunAuthor{ID: u.ID, Name: u.Name, Avatar: u.Avatar, Fans: u.Fans})
	}
}

// acfunSearchUsersView is the UP主 half of the search results.
func (a *app) acfunSearchUsersView(c *ui.Context, d *acfunApp) {
	l := &d.searchUsers
	items := l.items
	if u, ok := acfunSearchIDUser(d); ok {
		filtered := make([]acfun.UserBrief, 0, len(items))
		for _, it := range items {
			if it.ID != u.ID {
				filtered = append(filtered, it)
			}
		}
		items = filtered
	}
	n := len(items)
	l.list.KeepOffset = true
	l.list.Key = func(row int) any {
		if row == n {
			return "foot"
		}
		return row
	}
	ui.List(c.Key("acfun-search-users"), &l.list, n+1, func(row int) {
		if row >= n-3 && l.hasMore && !l.loading && l.err == "" && n > 0 {
			a.acfunLoadSearchUsers(d, l.page+1)
		}
		if row == n {
			ui.Column(c.Key("acfun-search-users-foot")).Padding(20, 0, 28, 0).AlignItems(ui.Center).Gap(8).Children(func() {
				text := ""
				switch {
				case l.err != "":
					text = l.err
				case l.loading:
					text = "载入中…"
				case l.loaded && n == 0:
					text = "没有找到相关UP主"
				case l.loaded && !l.hasMore:
					text = "没有更多了"
				}
				if text != "" {
					ui.Text(c, tl(text)).FontSize(12.5).TextColor(onOff(l.err != "", pal.accent, pal.faint)).MaxLines(2)
				}
				if l.err != "" {
					if ui.Button(c.Key("acfun-search-users-retry"), tl("重试")).Clicked() {
						a.acfunLoadSearchUsers(d, 1)
					}
				}
			})
			return
		}
		a.acfunSearchUserRow(c, d, items[row], row)
	}).Grow(1).Padding(4, 24, 12, 24)
}

// acfunSearchUserRow is one UP主 of the search results.
func (a *app) acfunSearchUserRow(c *ui.Context, d *acfunApp, u acfun.UserBrief, i int) {
	b := ui.ButtonBase(c.Key(fmt.Sprintf("acfun-search-user:%d", i))).FillWidth().Height(64).
		Row().AlignItems(ui.Center).Gap(12).FocusRing(false).Label(tl(u.Name))
	b.Children(func() {
		av := ui.Box(c).Width(40).Height(40).Radius(20).Clip().Background(pal.well)
		av.Children(func() {
			if d.img != nil && u.Avatar != "" {
				if bmp := d.img.getSized(u.Avatar, 80); bmp != nil {
					ui.Image(c, bmp).Absolute().Top(0).Left(0).Right(0).Bottom(0).Fit(ui.Cover)
				}
			}
		})
		ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, tl(u.Name)).FontSize(13.5).FontWeight(boldWeight(600)).TextColor(pal.text).SingleLine().Shrink(1)
				ui.Text(c, tl("ID "+u.ID)).FontSize(11).TextColor(pal.faint).SingleLine()
			})
			if meta := acfunUserMeta(u); meta != "" {
				ui.Text(c, tl(meta)).FontSize(11.5).TextColor(pal.faint).SingleLine()
			}
			if u.Bio != "" {
				ui.Text(c, tl(u.Bio)).FontSize(11.5).TextColor(pal.muted).SingleLine()
			}
		})
	})
	if b.Clicked() {
		a.acfunOpenUser(d, acfunAuthor{ID: u.ID, Name: u.Name, Avatar: u.Avatar, Fans: u.Fans})
	}
}

// acfunSearchTheatersView is the 剧场 half of the search results.
func (a *app) acfunSearchTheatersView(c *ui.Context, d *acfunApp) {
	l := &d.searchTheaters
	w, _ := c.Size()
	inner := max(320, w-contentLeft-24-barGutter-16)
	cols := max(2, int((inner+16)/(180+16)))
	ui.Column(c.Key("acfun-search-theaters")).Fill().Children(func() {
		switch {
		case l.err != "" && len(l.items) == 0:
			ui.Column(c).Grow(1).Center().Gap(8).Children(func() {
				ui.Text(c, tl(l.err)).FontSize(12.5).TextColor(pal.faint).MaxLines(3).TextAlign(ui.Center)
				if ui.Button(c.Key("acfun-search-theaters-retry"), tl("重试")).Clicked() {
					a.acfunLoadSearchTheaters(d)
				}
			})
		case !l.loaded:
			ui.Column(c).Grow(1).Center().Children(func() {
				ui.Text(c, tl("载入中…")).FontSize(12.5).TextColor(pal.faint)
			})
		case len(l.items) == 0:
			ui.Column(c).Grow(1).Center().Children(func() {
				ui.Text(c, tl("没有找到相关剧集")).FontSize(12.5).TextColor(pal.faint)
			})
		default:
			nRows := (len(l.items) + cols - 1) / cols
			l.list.KeepOffset = true
			ui.List(c.Key("acfun-search-theater-list"), &l.list, nRows, func(row int) {
				ui.Row(c).Padding(0, barGutter, 18, 24).Gap(16).AlignItems(ui.Start).Children(func() {
					for j := range cols {
						idx := row*cols + j
						if idx < len(l.items) {
							a.acfunTheaterCard(c.Key(fmt.Sprintf("search:%d:%s", idx, l.items[idx].ID)), d, l.items[idx]).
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

// acfunSearchLiveView is the 直播 half of the search results. AcFun has no
// public live-search endpoint, so the live homepage's rooms are filtered by
// the query on their titles and streamer names.
func (a *app) acfunSearchLiveView(c *ui.Context, d *acfunApp) {
	l := &d.searchLive
	q := strings.ToLower(strings.TrimSpace(d.searchQuery))
	var items []acfun.LiveRoom
	for _, r := range l.items {
		if q == "" || strings.Contains(strings.ToLower(r.Title), q) || strings.Contains(strings.ToLower(r.User), q) {
			items = append(items, r)
		}
	}
	w, _ := c.Size()
	inner := max(320, w-contentLeft-24-barGutter-16)
	cols := max(2, int((inner+16)/(260+16)))
	ui.Column(c.Key("acfun-search-live")).Fill().Children(func() {
		if l.loaded && l.err == "" {
			ui.Row(c.Key("acfun-search-live-head")).Height(34).Padding(0, 24, 2, 24).
				Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, tl("仅搜索当前正在直播的房间")).FontSize(12).TextColor(pal.faint).SingleLine()
				ui.Box(c).Grow(1)
				ui.Text(c, tl(fmt.Sprintf("%d 个结果", len(items)))).FontSize(12).TextColor(pal.faint).SingleLine()
			})
		}
		switch {
		case l.err != "" && len(l.items) == 0:
			ui.Column(c).Grow(1).Center().Gap(8).Children(func() {
				ui.Text(c, tl(l.err)).FontSize(12.5).TextColor(pal.faint).MaxLines(3).TextAlign(ui.Center)
				if ui.Button(c.Key("acfun-search-live-retry"), tl("重试")).Clicked() {
					a.acfunLoadSearchLive(d)
				}
			})
		case !l.loaded:
			ui.Column(c).Grow(1).Center().Children(func() {
				ui.Text(c, tl("载入中…")).FontSize(12.5).TextColor(pal.faint)
			})
		case len(items) == 0:
			ui.Column(c).Grow(1).Center().Children(func() {
				ui.Text(c, tl("没有找到相关直播间")).FontSize(12.5).TextColor(pal.faint)
			})
		default:
			nRows := (len(items) + cols - 1) / cols
			l.list.KeepOffset = true
			ui.List(c.Key("acfun-search-live-list"), &l.list, nRows, func(row int) {
				ui.Row(c).Padding(0, barGutter, 20, 24).Gap(16).AlignItems(ui.Start).Children(func() {
					for j := range cols {
						idx := row*cols + j
						if idx < len(items) {
							a.acfunLiveCard(c.Key(fmt.Sprintf("search:%d:%s", idx, items[idx].ID)), d, items[idx]).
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

// acfunMineView is 我的: 观看历史 / 稍后再看 / 我的收藏 / 我的追剧 /
// 我的点赞 / 我的消息.
func (a *app) acfunMineView(c *ui.Context, d *acfunApp) {
	ui.Column(c.Key("acfun-mine")).Fill().Children(func() {
		ui.Row(c.Key("acfun-mine-tabs")).Height(44).Padding(0, 24, 0, 24).Gap(8).AlignItems(ui.Center).Children(func() {
			for i, label := range []string{"观看历史", "稍后再看", "我的收藏", "我的追剧", "我的点赞", "我的消息"} {
				res := chip(c.Key(fmt.Sprintf("acfun-mine-tab:%d", i)), label, d.mineTab == i)
				if res.Clicked() && (d.mineTab != i || i == 0) {
					a.acfunOpenMine(d, i)
				}
			}
		})
		switch d.mineTab {
		case 1:
			a.acfunLaterView(c, d)
		case 2:
			a.acfunFavoritesView(c, d)
		case 3:
			a.acfunShowsView(c, d)
		case 4:
			a.acfunLikesView(c, d)
		case 5:
			a.acfunNoticesView(c, d)
		default:
			a.acfunHistoryList(c, d)
		}
	})
}

// acfunHistoryList is 观看历史's list.
func (a *app) acfunHistoryList(c *ui.Context, d *acfunApp) {
	l := &d.history
	ui.Column(c.Key("acfun-history")).Fill().Children(func() {
		videos, articles := 0, 0
		rows := make([]int, 0, len(l.items))
		for i := range l.items {
			if l.items[i].Kind == 3 {
				articles++
				if l.tab == 1 {
					rows = append(rows, i)
				}
				continue
			}
			videos++
			if l.tab == 0 {
				rows = append(rows, i)
			}
		}
		ui.Row(c.Key("acfun-history-tabs")).Height(38).Padding(0, 0, 2, 0).Gap(8).AlignItems(ui.Center).Children(func() {
			for i, label := range []string{"视频", "文章"} {
				count := videos
				if i == 1 {
					count = articles
				}
				res := chip(c.Key(fmt.Sprintf("acfun-history-tab:%d", i)), fmt.Sprintf("%s %d", tl(label), count), l.tab == i)
				if res.Clicked() && l.tab != i {
					l.tab = i
					l.list = ui.ListState{}
				}
			}
		})
		n := len(rows)
		l.list.KeepOffset = true
		l.list.Key = func(row int) any {
			if row == n {
				return "foot"
			}
			return row
		}
		ui.List(c.Key("acfun-history-list"), &l.list, n+1, func(row int) {
			if row >= n-3 && l.hasMore && !l.loading && l.err == "" && n > 0 {
				a.acfunLoadHistory(d, l.page+1)
			}
			if row == n {
				ui.Column(c.Key("acfun-history-foot")).Padding(20, 0, 28, 0).AlignItems(ui.Center).Gap(8).Children(func() {
					text := ""
					switch {
					case l.err != "":
						text = l.err
					case l.loading:
						text = "载入中…"
					case l.loaded && n == 0 && l.tab == 1:
						text = "暂无观看的文章"
					case l.loaded && n == 0:
						text = "暂无观看记录"
					case l.loaded && !l.hasMore:
						text = "没有更多了"
					}
					if text != "" {
						ui.Text(c, tl(text)).FontSize(12.5).TextColor(onOff(l.err != "", pal.accent, pal.faint)).MaxLines(2)
					}
					if l.err != "" {
						if ui.Button(c.Key("acfun-history-retry"), tl("重试")).Clicked() {
							a.acfunLoadHistory(d, 1)
						}
					}
				})
				return
			}
			a.acfunHistoryRow(c, d, l.items[rows[row]], row)
		}).Grow(1).Padding(4, 0, 12, 0)
	})
}

// acfunLaterView is 稍后再看, kept on this machine.
func (a *app) acfunLaterView(c *ui.Context, d *acfunApp) {
	items := a.acfunLater
	n := len(items)
	if n == 0 {
		ui.Column(c.Key("acfun-later-empty")).Grow(1).Center().Children(func() {
			ui.Text(c, tl("暂无稍后再看")).FontSize(12.5).TextColor(pal.faint)
		})
		return
	}
	ui.List(c.Key("acfun-later-list"), &d.laterList, n, func(row int) {
		it := items[row]
		b := ui.ButtonBase(c.Key(fmt.Sprintf("acfun-later:%d", row))).FillWidth().Height(76).
			Row().AlignItems(ui.Center).Gap(12).FocusRing(false).Label(rawStr(it.Title))
		b.Children(func() {
			cover := ui.Box(c).Width(112).Height(63).Radius(8).Clip().Background(pal.well)
			cover.Children(func() {
				if d.img != nil && it.Cover != "" {
					if bmp := d.img.getSized(it.Cover, 224); bmp != nil {
						ui.Image(c, bmp).Absolute().Top(0).Left(0).Right(0).Bottom(0).Fit(ui.Cover)
					}
				}
			})
			ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
				ui.Text(c, rawStr(it.Title)).FontSize(13.5).FontWeight(boldWeight(600)).TextColor(pal.text).MaxLines(2)
				if it.Author != "" {
					ui.Text(c, tl(it.Author)).FontSize(11.5).TextColor(pal.faint).SingleLine()
				}
			})
			remove := ui.ButtonBase(c.Key(fmt.Sprintf("acfun-later-remove:%d", row))).Height(24).PaddingX(8).
				Radius(12).FocusRing(false).Label(tl("移出"))
			if remove.Hovered() {
				remove.Background(pal.hover)
			}
			remove.Children(func() {
				ui.Text(c, tl("移出")).FontSize(11.5).TextColor(pal.faint).SingleLine()
			})
			if remove.Clicked() {
				a.acfunRemoveLater(d, it.ID, false)
			}
		})
		if b.Clicked() {
			if it.BangumiID != "" {
				a.acfunOpenTheaterLater(d, it)
				return
			}
			a.acfunPlay(d, it)
		}
	}).Grow(1).Padding(4, 24, 12, 24)
}

// acfunFavoritesView is 我的收藏: the folder's videos and 文章.
func (a *app) acfunFavoritesView(c *ui.Context, d *acfunApp) {
	l := &d.favorites
	ui.Column(c.Key("acfun-favorites")).Fill().Children(func() {
		ui.Row(c.Key("acfun-fav-tabs")).Height(38).Padding(0, 0, 2, 0).Gap(8).AlignItems(ui.Center).Children(func() {
			for i, label := range []string{"视频", "文章"} {
				count := len(l.items)
				if i == 1 {
					count = len(l.articles)
				}
				text := fmt.Sprintf("%s %d", tl(label), count)
				res := chip(c.Key(fmt.Sprintf("acfun-fav-tab:%d", i)), text, l.tab == i)
				if res.Clicked() && l.tab != i {
					l.tab = i
					l.list = ui.ListState{}
				}
			}
		})
		var n int
		if l.tab == 1 {
			n = len(l.articles)
		} else {
			n = len(l.items)
		}
		if l.err != "" && n == 0 {
			ui.Column(c.Key("acfun-fav-error")).Grow(1).Center().Gap(8).Children(func() {
				ui.Text(c, tl(l.err)).FontSize(12.5).TextColor(pal.accent).MaxLines(2)
				if ui.Button(c.Key("acfun-fav-retry"), tl("重试")).Clicked() {
					a.acfunLoadFavorites(d)
				}
			})
			return
		}
		if !l.loaded {
			ui.Column(c.Key("acfun-fav-loading")).Grow(1).Center().Children(func() {
				ui.Text(c, tl("载入中…")).FontSize(12.5).TextColor(pal.faint)
			})
			return
		}
		if n == 0 {
			ui.Column(c.Key("acfun-fav-empty")).Grow(1).Center().Children(func() {
				if l.tab == 1 {
					ui.Text(c, tl("暂无收藏的文章")).FontSize(12.5).TextColor(pal.faint)
				} else {
					ui.Text(c, tl("暂无收藏的视频")).FontSize(12.5).TextColor(pal.faint)
				}
			})
			return
		}
		ui.List(c.Key("acfun-fav-list"), &l.list, n, func(row int) {
			if l.tab == 1 {
				a.acfunMineArticleRow(c, d, l.articles[row], fmt.Sprintf("acfun-fav-article:%d", row))
				return
			}
			a.acfunMineVideoRow(c, d, l.items[row], fmt.Sprintf("acfun-fav:%d", row))
		}).Grow(1).Padding(4, 0, 12, 0)
	})
}

// acfunMineVideoRow is one video in a 我的 list.
func (a *app) acfunMineVideoRow(c *ui.Context, d *acfunApp, it acfun.Video, key string) {
	b := ui.ButtonBase(c.Key(key)).FillWidth().Height(76).
		Row().AlignItems(ui.Center).Gap(12).FocusRing(false).Label(rawStr(it.Title))
	b.Children(func() {
		cover := ui.Box(c).Width(112).Height(63).Radius(8).Clip().Background(pal.well)
		cover.Children(func() {
			if d.img != nil && it.Cover != "" {
				if bmp := d.img.getSized(it.Cover, 224); bmp != nil {
					ui.Image(c, bmp).Absolute().Top(0).Left(0).Right(0).Bottom(0).Fit(ui.Cover)
				}
			}
			if it.Invalid {
				ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Background(ui.RGBA(0, 0, 0, 0.55))
				ui.Row(c).Absolute().Left(6).Top(6).Height(18).PaddingX(5).Radius(4).
					AlignItems(ui.Center).Background(ui.RGBA(0, 0, 0, 0.72)).Children(func() {
					ui.Text(c, tl("失效")).FontSize(10).FontWeight(boldWeight(700)).TextColor(white).SingleLine()
				})
			}
		})
		ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
			ui.Text(c, rawStr(it.Title)).FontSize(13.5).FontWeight(boldWeight(600)).
				TextColor(onOff(it.Invalid, pal.faint, pal.text)).MaxLines(2)
			if it.Invalid {
				ui.Text(c, tl("视频已失效")).FontSize(11.5).TextColor(pal.faint).SingleLine()
			} else if it.Author != "" {
				ui.Text(c, tl(it.Author)).FontSize(11.5).TextColor(pal.faint).SingleLine()
			}
		})
	})
	if b.Clicked() {
		if it.Invalid {
			a.toast = "视频已失效"
			return
		}
		if it.BangumiID != "" {
			a.acfunOpenTheaterLater(d, it)
			return
		}
		a.acfunPlay(d, it)
	}
}

// acfunMineArticleRow is one article in a 我的 list.
func (a *app) acfunMineArticleRow(c *ui.Context, d *acfunApp, it acfun.Article, key string) {
	b := ui.ButtonBase(c.Key(key)).FillWidth().Height(76).
		Row().AlignItems(ui.Center).Gap(12).FocusRing(false).Label(rawStr(it.Title))
	b.Children(func() {
		cover := ui.Box(c).Width(112).Height(63).Radius(8).Clip().Background(pal.well)
		cover.Children(func() {
			if d.img != nil && it.Cover != "" {
				if bmp := d.img.getSized(it.Cover, 224); bmp != nil {
					ui.Image(c, bmp).Absolute().Top(0).Left(0).Right(0).Bottom(0).Fit(ui.Cover)
				}
			}
			if it.Invalid {
				ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Background(ui.RGBA(0, 0, 0, 0.55))
				ui.Row(c).Absolute().Left(6).Top(6).Height(18).PaddingX(5).Radius(4).
					AlignItems(ui.Center).Background(ui.RGBA(0, 0, 0, 0.72)).Children(func() {
					ui.Text(c, tl("失效")).FontSize(10).FontWeight(boldWeight(700)).TextColor(white).SingleLine()
				})
			}
		})
		ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
			ui.Text(c, rawStr(it.Title)).FontSize(13.5).FontWeight(boldWeight(600)).
				TextColor(onOff(it.Invalid, pal.faint, pal.text)).MaxLines(2)
			if it.Invalid {
				ui.Text(c, tl("文章已失效")).FontSize(11.5).TextColor(pal.faint).SingleLine()
				return
			}
			meta := it.Author
			if it.Views != "" {
				if meta != "" {
					meta += " · "
				}
				meta += it.Views
			}
			if meta != "" {
				ui.Text(c, tl(meta)).FontSize(11.5).TextColor(pal.faint).SingleLine()
			}
		})
	})
	if b.Clicked() {
		if it.Invalid {
			a.toast = "文章已失效"
			return
		}
		a.acfunOpenArticleItem(d, it)
	}
}

// acfunShowsView is 我的追剧: the account's followed 剧场 series.
func (a *app) acfunShowsView(c *ui.Context, d *acfunApp) {
	l := &d.shows
	items := l.items
	if !d.signedIn {
		items = a.acfunShows
	}
	switch {
	case d.signedIn && l.err != "" && len(items) == 0:
		ui.Column(c.Key("acfun-shows-error")).Grow(1).Center().Gap(8).Children(func() {
			ui.Text(c, tl(l.err)).FontSize(12.5).TextColor(pal.accent).MaxLines(2)
			if ui.Button(c.Key("acfun-shows-retry"), tl("重试")).Clicked() {
				a.acfunLoadShows(d)
			}
		})
		return
	case d.signedIn && !l.loaded && len(items) == 0:
		ui.Column(c.Key("acfun-shows-loading")).Grow(1).Center().Children(func() {
			ui.Text(c, tl("载入中…")).FontSize(12.5).TextColor(pal.faint)
		})
		return
	case len(items) == 0:
		ui.Column(c.Key("acfun-shows-empty")).Grow(1).Center().Children(func() {
			ui.Text(c, tl("还没有追剧")).FontSize(12.5).TextColor(pal.faint)
		})
		return
	}
	ui.List(c.Key("acfun-shows-list"), &l.list, len(items), func(i int) {
		t := items[i]
		b := ui.ButtonBase(c.Key(fmt.Sprintf("acfun-show:%s", t.ID))).FillWidth().Height(76).
			Row().AlignItems(ui.Center).Gap(12).FocusRing(false).Label(tl(t.Title))
		b.Children(func() {
			cover := ui.Box(c).Width(56).Height(75).Radius(8).Clip().Background(pal.well)
			cover.Children(func() {
				if d.img != nil && t.Cover != "" {
					if bmp := d.img.getSized(t.Cover, 150); bmp != nil {
						ui.Image(c, bmp).Absolute().Top(0).Left(0).Right(0).Bottom(0).Fit(ui.Cover)
					}
				}
			})
			ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
				ui.Text(c, tl(t.Title)).FontSize(13.5).FontWeight(boldWeight(600)).TextColor(pal.text).MaxLines(2)
				sub := "已追剧"
				if t.Status != "" {
					sub = "更新至 " + t.Status
				}
				ui.Text(c, tl(sub)).FontSize(11.5).TextColor(pal.faint).SingleLine()
			})
		})
		if b.Clicked() {
			a.acfunOpenTheater(d, t)
		}
	}).Grow(1).Padding(4, 24, 12, 24)
}

// acfunLikesView is 我的点赞: what the account liked in MyAcFun.
func (a *app) acfunLikesView(c *ui.Context, d *acfunApp) {
	nv, na := len(a.acfunLikeVideos), len(a.acfunLikeArticles)
	ui.Column(c.Key("acfun-likes")).Fill().Children(func() {
		ui.Row(c.Key("acfun-likes-tabs")).Height(38).Padding(0, 0, 2, 0).Gap(8).AlignItems(ui.Center).Children(func() {
			for i, label := range []string{"视频", "文章"} {
				count := nv
				if i == 1 {
					count = na
				}
				res := chip(c.Key(fmt.Sprintf("acfun-likes-tab:%d", i)), fmt.Sprintf("%s %d", tl(label), count), d.likedTab == i)
				if res.Clicked() && d.likedTab != i {
					d.likedTab = i
					d.likedList = ui.ListState{}
				}
			}
			ui.Box(c).Grow(1)
			if d.likedSync.scanning {
				ui.Text(c, tl(fmt.Sprintf("扫描中… %d/%d", d.likedSync.progress, d.likedSync.total))).
					FontSize(11.5).TextColor(pal.faint).SingleLine()
			} else if d.signedIn {
				if ui.Button(c.Key("acfun-likes-scan"), tl("扫描历史点赞")).Clicked() {
					a.acfunScanLikes(d, true)
				}
			}
		})
		n := nv
		if d.likedTab == 1 {
			n = na
		}
		if n == 0 {
			ui.Column(c.Key("acfun-likes-empty")).Grow(1).Center().Children(func() {
				if d.likedSync.scanning {
					ui.Text(c, tl("扫描中…")).FontSize(12.5).TextColor(pal.faint)
					return
				}
				if d.likedTab == 1 {
					ui.Text(c, tl("还没有点赞的文章")).FontSize(12.5).TextColor(pal.faint)
				} else {
					ui.Text(c, tl("还没有点赞的视频")).FontSize(12.5).TextColor(pal.faint)
				}
			})
			return
		}
		ui.List(c.Key("acfun-likes-list"), &d.likedList, n, func(row int) {
			if d.likedTab == 1 {
				a.acfunMineArticleRow(c, d, a.acfunLikeArticles[row], fmt.Sprintf("acfun-like-article:%d", row))
				return
			}
			a.acfunMineVideoRow(c, d, a.acfunLikeVideos[row], fmt.Sprintf("acfun-like-video:%d", row))
		}).Grow(1).Padding(4, 0, 12, 0)
	})
}

// acfunNoticesView is 我的消息: the account's unread counts.
func (a *app) acfunNoticesView(c *ui.Context, d *acfunApp) {
	if !d.signedIn {
		ui.Column(c.Key("acfun-notice-signin")).Grow(1).Center().Children(func() {
			ui.Text(c, tl("登录后查看我的消息")).FontSize(12.5).TextColor(pal.faint)
		})
		return
	}
	l := &d.notices
	ui.Column(c.Key("acfun-notices")).Fill().Children(func() {
		ui.Row(c.Key("acfun-notice-tabs")).Height(40).Padding(0, 24, 2, 24).
			Gap(8).AlignItems(ui.Center).Children(func() {
			for i, label := range []string{"评论", "@我的", "赞", "通知"} {
				if chip(c.Key(fmt.Sprintf("acfun-notice-tab:%d", i)), label, l.tab == i).Clicked() {
					a.acfunSetNoticeTab(d, i)
				}
			}
		})
		switch {
		case l.err != "" && len(l.items) == 0:
			ui.Column(c.Key("acfun-notice-error")).Grow(1).Center().Gap(8).Children(func() {
				ui.Text(c, tl(l.err)).FontSize(12.5).TextColor(pal.accent).MaxLines(2)
				if ui.Button(c.Key("acfun-notice-retry"), tl("重试")).Clicked() {
					a.acfunLoadNotices(d)
				}
			})
		case !l.loaded:
			ui.Column(c.Key("acfun-notice-loading")).Grow(1).Center().Children(func() {
				ui.Text(c, tl("载入中…")).FontSize(12.5).TextColor(pal.faint)
			})
		case len(l.items) == 0:
			ui.Column(c.Key("acfun-notice-empty")).Grow(1).Center().Children(func() {
				ui.Text(c, tl("暂无消息")).FontSize(12.5).TextColor(pal.faint)
			})
		default:
			ui.List(c.Key("acfun-notice-list"), &l.list, len(l.items), func(i int) {
				a.acfunNoticeRow(c, d, l.items[i], i)
			}).Grow(1).Padding(0, 24, 8, 24)
		}
	})
}

// acfunNoticeRow is one message: its sender, what it refers to, the text and,
// for comments and mentions, a reply box that answers it in its thread.
func (a *app) acfunNoticeRow(c *ui.Context, d *acfunApp, m acfun.Message, i int) {
	l := &d.notices
	ui.Column(c.Key(fmt.Sprintf("acfun-msg:%d", i))).FillWidth().Padding(10, 0, 10, 0).Gap(6).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			if m.Avatar != "" || m.Name != "" {
				av := ui.Box(c).Width(30).Height(30).Radius(15).Clip().Background(pal.well)
				av.Children(func() {
					if d.img != nil && m.Avatar != "" {
						if bmp := d.img.getSized(m.Avatar, 60); bmp != nil {
							ui.Image(c, bmp).Absolute().Top(0).Left(0).Right(0).Bottom(0).Fit(ui.Cover)
						}
					}
				})
			}
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					if m.Name != "" {
						ui.Text(c, tl(m.Name)).FontSize(12.5).FontWeight(boldWeight(600)).TextColor(pal.text).SingleLine().Shrink(1)
					}
					if m.Time != "" {
						ui.Text(c, tl(m.Time)).FontSize(11).TextColor(pal.faint).SingleLine()
					}
				})
				if m.Intro != "" {
					ui.Text(c, tl(m.Intro)).FontSize(11.5).TextColor(pal.muted).MaxLines(2)
				}
			})
		})
		if m.Title != "" && !strings.Contains(m.Intro, m.Title) {
			ui.Text(c, tl(m.Title)).FontSize(13).FontWeight(boldWeight(600)).TextColor(pal.strong).MaxLines(2)
		}
		if m.Text != "" {
			ui.Text(c, rawStr(m.Text)).FontSize(12.5).TextColor(pal.text).MaxLines(6)
		}
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			if m.TargetID != "" {
				if ui.Button(c.Key(fmt.Sprintf("acfun-msg-open:%d", i)), tl("查看原帖")).Clicked() {
					if m.TargetKind == 3 {
						a.acfunOpenArticleItem(d, acfun.Article{ID: m.TargetID, Title: m.Title})
					} else {
						a.acfunPlay(d, acfun.Video{ID: m.TargetID, Title: m.Title})
					}
				}
			}
			if m.CommentID > 0 && m.TargetID != "" {
				label := "回复"
				if l.replyCommentID == m.CommentID {
					label = "收起回复"
				}
				if ui.Button(c.Key(fmt.Sprintf("acfun-msg-reply:%d", i)), tl(label)).Clicked() {
					if l.replyCommentID == m.CommentID {
						l.replyCommentID, l.draft = 0, ""
					} else {
						l.replyCommentID, l.draft = m.CommentID, ""
					}
				}
			}
		})
		if l.replyCommentID == m.CommentID && m.CommentID > 0 {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				in := ui.TextInputBase(c.Key("acfun-msg-reply-input"), &l.draft).Grow(1).Height(32).
					Placeholder(tl("回复 @" + m.Name)).FontSize(12.5)
				if in.Submitted() {
					a.acfunSendNoticeReply(d, m)
				}
				label := "发送"
				if l.sending {
					label = "发送中…"
				}
				if ui.Button(c.Key("acfun-msg-send"), tl(label)).Clicked() && !l.sending {
					in.Focus()
					a.acfunSendNoticeReply(d, m)
				}
			})
		}
		ui.Box(c).Height(1).Background(pal.hairline)
	})
}

// acfunFeedView is 动态: the followed UPs' newest videos, articles and moments.
func (a *app) acfunFeedView(c *ui.Context, d *acfunApp) {
	a.acfunEnsureEmotions(d)
	if !d.signedIn {
		ui.Column(c.Key("acfun-feed-signin")).Grow(1).Center().Children(func() {
			ui.Text(c, tl("登录后查看关注动态")).FontSize(12.5).TextColor(pal.faint)
		})
		return
	}
	l := &d.follow
	n := len(l.items)
	rooms := d.followLive.items
	// The followed hosts' live rooms sit above the feed, header included.
	offset := 0
	if len(rooms) > 0 {
		offset = len(rooms) + 1
	}
	total := offset + n
	l.list.KeepOffset = true
	l.list.Key = func(row int) any {
		if row == total {
			return "foot"
		}
		if row < offset {
			return fmt.Sprintf("live:%d", row)
		}
		return row - offset
	}
	ui.List(c.Key("acfun-feed-list"), &l.list, total+1, func(row int) {
		if row < offset {
			if row == 0 {
				ui.Row(c.Key("acfun-feed-live-head")).Height(34).Padding(6, 0, 2, 0).
					Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Text(c, tl("关注直播")).FontSize(12.5).FontWeight(boldWeight(700)).TextColor(pal.accent).SingleLine()
					ui.Text(c, tl(fmt.Sprintf("%d 个直播间", len(rooms)))).FontSize(11.5).TextColor(pal.faint).SingleLine()
				})
				return
			}
			a.acfunFeedLiveRow(c, d, rooms[row-1], row-1)
			return
		}
		idx := row - offset
		if idx < n && row >= offset && idx >= n-3 && l.cursor != "" && !l.loading && l.err == "" && n > 0 {
			a.acfunLoadFeedPage(d, l.cursor)
		}
		if idx == n {
			ui.Column(c.Key("acfun-feed-foot")).Padding(20, 0, 28, 0).AlignItems(ui.Center).Gap(8).Children(func() {
				text := ""
				switch {
				case l.err != "":
					text = l.err
				case l.loading:
					text = "载入中…"
				case l.loaded && n == 0:
					text = "暂无动态"
				case l.loaded && l.cursor == "":
					text = "没有更多了"
				}
				if text != "" {
					ui.Text(c, tl(text)).FontSize(12.5).TextColor(onOff(l.err != "", pal.accent, pal.faint)).MaxLines(2)
				}
				if l.err != "" {
					if ui.Button(c.Key("acfun-feed-retry"), tl("重试")).Clicked() {
						a.acfunLoadFeedPage(d, "")
					}
				}
			})
			return
		}
		a.acfunFeedCard(c, d, l.items[idx], idx)
	}).Grow(1).Padding(4, 24, 12, 24)
}

// acfunFeedLiveRow is one followed host's live room at the top of 动态.
func (a *app) acfunFeedLiveRow(c *ui.Context, d *acfunApp, r acfun.LiveRoom, i int) {
	b := ui.ButtonBase(c.Key(fmt.Sprintf("acfun-feed-live:%s", r.ID))).FillWidth().Height(62).
		Row().AlignItems(ui.Center).Gap(10).FocusRing(false).Label(tl(r.Title))
	b.Children(func() {
		cover := ui.Box(c).Width(92).Height(52).Radius(7).Clip().Background(pal.well)
		cover.Children(func() {
			if d.img != nil && r.Cover != "" {
				if bmp := d.img.getSized(r.Cover, 184); bmp != nil {
					ui.Image(c, bmp).Absolute().Top(0).Left(0).Right(0).Bottom(0).Fit(ui.Cover)
				}
			}
			ui.Row(c).Absolute().Left(4).Top(4).Height(17).PaddingX(4).Radius(4).
				AlignItems(ui.Center).Background(pal.accent).Children(func() {
				ui.Text(c, tl("直播中")).FontSize(9.5).FontWeight(boldWeight(700)).TextColor(white).SingleLine()
			})
		})
		ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
			ui.Text(c, tl(r.Title)).FontSize(13).FontWeight(boldWeight(600)).TextColor(pal.text).SingleLine()
			meta := r.User
			if r.Online != "" {
				if meta != "" {
					meta += " · "
				}
				meta += r.Online + " 在看"
			}
			if meta != "" {
				ui.Text(c, tl(meta)).FontSize(11.5).TextColor(pal.faint).SingleLine()
			}
		})
	})
	if b.Clicked() {
		a.acfunPlayLive(d, r)
	}
}

// acfunFeedCard is one 动态 post with its author above it.
func (a *app) acfunFeedCard(c *ui.Context, d *acfunApp, it acfun.UserDynamic, i int) {
	ui.Column(c.Key(fmt.Sprintf("acfun-feed-card:%d", i))).FillWidth().Padding(10, 0, 10, 0).Gap(6).Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			if it.UserName != "" {
				b := ui.ButtonBase(c.Key(fmt.Sprintf("acfun-feed-author:%d", i))).Height(24).PaddingX(4).
					Radius(12).FocusRing(false).Label(tl(it.UserName))
				if b.Hovered() {
					b.Background(pal.hover)
				}
				b.Children(func() {
					av := ui.Box(c).Width(20).Height(20).Radius(10).Clip().Background(pal.well)
					av.Children(func() {
						if d.img != nil && it.Avatar != "" {
							if bmp := d.img.getSized(it.Avatar, 40); bmp != nil {
								ui.Image(c, bmp).Absolute().Top(0).Left(0).Right(0).Bottom(0).Fit(ui.Cover)
							}
						}
					})
					ui.Text(c, tl(it.UserName)).FontSize(11.5).FontWeight(boldWeight(600)).TextColor(pal.muted).SingleLine()
				})
				if b.Clicked() {
					a.acfunOpenUser(d, acfunAuthor{ID: it.UserID, Name: it.UserName, Avatar: it.Avatar})
				}
			}
			ui.Box(c).Grow(1)
			if it.Time != "" {
				ui.Text(c, tl(it.Time)).FontSize(11).TextColor(pal.faint).SingleLine()
			}
		})
		switch it.Kind {
		case 2:
			b := ui.ButtonBase(c.Key(fmt.Sprintf("acfun-feed-video:%d", i))).FillWidth().Height(78).
				Row().AlignItems(ui.Center).Gap(12).FocusRing(false).Label(rawStr(it.Title))
			b.Children(func() {
				cover := ui.Box(c).Width(120).Height(68).Radius(8).Clip().Background(pal.well)
				cover.Children(func() {
					if d.img != nil && it.Cover != "" {
						if bmp := d.img.getSized(it.Cover, thumbEdge); bmp != nil {
							ui.Image(c, bmp).Absolute().Top(0).Left(0).Right(0).Bottom(0).Fit(ui.Cover)
						}
					}
					if it.Duration > 0 {
						ui.Row(c).Absolute().Right(6).Bottom(6).Height(20).PaddingX(6).Radius(5).
							AlignItems(ui.Center).Background(ui.RGBA(0, 0, 0, 0.72)).Children(func() {
							ui.Text(c, tl(clockShort(it.Duration))).FontSize(10.5).FontWeight(boldWeight(600)).TextColor(white).SingleLine()
						})
					}
				})
				ui.Column(c).Grow(1).Gap(6).Children(func() {
					ui.Text(c, rawStr(it.Title)).FontSize(13.5).FontWeight(boldWeight(600)).TextColor(pal.text).MaxLines(2)
					if it.Text != "" {
						a.acfunRichText(c, d, it.Text, 12, 2)
					}
				})
			})
			if b.Clicked() {
				a.acfunPlay(d, acfun.Video{ID: it.ID, Title: it.Title, Cover: it.Cover, Author: it.UserName, Duration: it.Duration})
			}
		case 3:
			a.acfunDynArticle(c, d, it, i)
		default:
			a.acfunDynMoment(c, d, it, i)
		}
		ui.Box(c).Height(1).Background(pal.hairline)
	})
}

// acfunHistoryRow is one 观看历史 entry.
func (a *app) acfunHistoryRow(c *ui.Context, d *acfunApp, h acfun.HistoryItem, i int) {
	b := ui.ButtonBase(c.Key(fmt.Sprintf("acfun-history:%d", i))).FillWidth().Height(76).
		Row().AlignItems(ui.Center).Gap(12).FocusRing(false).Label(tl(h.Title))
	b.Children(func() {
		cover := ui.Box(c).Width(112).Height(63).Radius(8).Clip().Background(pal.well)
		cover.Children(func() {
			if d.img != nil && h.Cover != "" {
				if bmp := d.img.getSized(h.Cover, 224); bmp != nil {
					ui.Image(c, bmp).Absolute().Top(0).Left(0).Right(0).Bottom(0).Fit(ui.Cover)
				}
			}
			if h.Played > 0 {
				ui.Row(c).Absolute().Right(4).Bottom(4).Height(16).PaddingX(4).Radius(4).
					AlignItems(ui.Center).Background(ui.RGBA(0, 0, 0, 0.66)).Children(func() {
					ui.Text(c, tl(biliClock(time.Duration(h.Played)*time.Second))).FontSize(10).TextColor(white).SingleLine()
				})
			}
		})
		ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
			ui.Text(c, tl(h.Title)).FontSize(13.5).FontWeight(boldWeight(600)).TextColor(pal.text).MaxLines(2)
			meta := acfunHistoryKind(h.Kind)
			if h.Episode != "" {
				meta += " · " + h.Episode
			}
			if h.Played > 0 {
				meta += " · " + fmt.Sprintf("看到 %s", biliClock(time.Duration(h.Played)*time.Second))
			}
			if h.Browsed > 0 {
				meta += " · " + time.UnixMilli(h.Browsed).Format("2006-01-02")
			}
			ui.Text(c, tl(meta)).FontSize(11.5).TextColor(pal.faint).SingleLine()
		})
	})
	if b.Clicked() {
		a.acfunOpenHistoryItem(d, h)
	}
}

// acfunHistoryKind is a 观看历史 row's 视频 / 剧场 / 文章 tag.
func acfunHistoryKind(kind int) string {
	switch kind {
	case 1:
		return "剧场"
	case 3:
		return "文章"
	default:
		return "视频"
	}
}

// acfunArticleRow is one article of the 文章 channel feed.
func (a *app) acfunArticleRow(c *ui.Context, d *acfunApp, it acfun.Article, i int) {
	b := ui.ButtonBase(c.Key(fmt.Sprintf("acfun-article:%d", i))).FillWidth().Row().
		AlignItems(ui.Start).Gap(14).Padding(12, 0, 12, 0).FocusRing(false).Label(rawStr(it.Title))
	b.Children(func() {
		if it.Cover != "" {
			cover := ui.Box(c).Width(168).Height(96).Radius(8).Clip().Background(pal.well)
			cover.Children(func() {
				if d.img != nil {
					if bmp := d.img.getSized(it.Cover, coverEdge); bmp != nil {
						ui.Image(c, bmp).Absolute().Top(0).Left(0).Right(0).Bottom(0).Fit(ui.Cover)
					}
				}
				if b.Hovered() {
					ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Background(ui.RGBA(255, 255, 255, 0.06))
				}
			})
		}
		ui.Column(c).Grow(1).Gap(6).Children(func() {
			title := ui.Text(c, rawStr(it.Title)).FontSize(15).FontWeight(boldWeight(600)).TextColor(pal.text).MaxLines(2)
			if b.Hovered() {
				title.TextColor(pal.strong)
			}
			if it.Desc != "" {
				ui.Text(c, tl(it.Desc)).FontSize(12.5).TextColor(pal.muted).MaxLines(2)
			}
			meta := it.Author
			for _, part := range []string{it.Time, it.Channel} {
				if strings.TrimSpace(part) == "" {
					continue
				}
				if meta != "" {
					meta += " · "
				}
				meta += part
			}
			if it.Views != "" {
				if meta != "" {
					meta += " · "
				}
				meta += it.Views + " 阅读"
			}
			if meta != "" {
				ui.Text(c, tl(meta)).FontSize(12).TextColor(pal.faint).SingleLine()
			}
		})
	})
	if b.Clicked() {
		a.acfunOpenArticleItem(d, it)
	}
}

// acfunGridOpts customises acfunGrid for a filtered list: the scroll key, the
// footer's empty message and an optional button that loads more videos.
type acfunGridOpts struct {
	key       string
	emptyText string
	loadText  string
	onMore    func() // the footer button's loader; other than more's auto cap
}

func (a *app) acfunGrid(c *ui.Context, d *acfunApp, l *acfunList, more, retry func(), pageNav func(int), opts ...acfunGridOpts) {
	var opt acfunGridOpts
	if len(opts) > 0 {
		opt = opts[0]
	}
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
	case opt.key != "":
		gridKey = opt.key
	case d.user != nil:
		gridKey = "user:" + d.user.id
		if d.user.search != "" {
			gridKey += ":" + d.user.search
		}
	case d.searching:
		gridKey = "search:" + d.searchQuery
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
				case l.loaded && len(l.items) == 0 && opt.emptyText != "":
					text = opt.emptyText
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
				if opt.loadText != "" && l.hasMore && !l.loading {
					if ui.Button(c.Key("acfun-grid-more"), tl(opt.loadText)).Clicked() {
						if opt.onMore != nil {
							opt.onMore()
						} else {
							more()
						}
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
	ownPage := d.user != nil // the UP's own page hides their name under each title
	col := ui.Column(c).AlignItems(ui.Stretch).Justify(ui.Start).Gap(8)
	col.Children(func() {
		cover := ui.ButtonBase(c.Key("cover")).AspectRatio(16.0 / 9.0).Radius(10).Clip().
			FocusRing(false).Label(tl(v.Title))
		cover.Children(func() {
			if d.img != nil {
				if bmp := d.img.getSized(v.Cover, coverEdge); bmp != nil {
					ui.Image(c, bmp).Absolute().Top(0).Left(0).Right(0).Bottom(0).Fit(ui.Cover).Transition(coverFade)
				}
			}
			if cover.Hovered() {
				ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Background(ui.RGBA(255, 255, 255, 0.06))
			}
			if v.Views != "" {
				ui.Row(c).Absolute().Left(6).Bottom(6).Height(20).PaddingX(6).Radius(5).
					AlignItems(ui.Center).Background(ui.RGBA(0, 0, 0, 0.72)).Children(func() {
					ui.Text(c, tl(v.Views)).FontSize(10.5).FontWeight(boldWeight(600)).TextColor(white).SingleLine()
				})
			}
			if v.Duration > 0 {
				ui.Row(c).Absolute().Right(6).Bottom(6).Height(20).PaddingX(6).Radius(5).
					AlignItems(ui.Center).Background(ui.RGBA(0, 0, 0, 0.72)).Children(func() {
					ui.Text(c, tl(clockShort(v.Duration))).FontSize(10.5).FontWeight(boldWeight(600)).TextColor(white).SingleLine()
				})
			}
		})
		if cover.Clicked() {
			a.acfunPlay(d, v)
		}

		titleBtn := ui.ButtonBase(c.Key("title")).FillWidth().FocusRing(false).Label(tl(v.Title))
		titleBtn.Children(func() {
			t := ui.Text(c, tl(v.Title)).FontSize(14).TextColor(pal.text).MaxLines(2)
			if cover.Hovered() || titleBtn.Hovered() {
				t.TextColor(pal.strong)
			}
		})
		if titleBtn.Clicked() {
			a.acfunPlay(d, v)
		}

		if ownPage {
			if v.Date != "" {
				ui.Text(c, tl(v.Date)).FontSize(12).TextColor(pal.faint).SingleLine()
			}
			return
		}
		ui.Row(c.Key("meta")).Gap(6).AlignItems(ui.Center).Children(func() {
			if v.Date != "" {
				ui.Text(c, tl(v.Date)).FontSize(12).TextColor(pal.faint).SingleLine()
				ui.Text(c, "·").FontSize(12).TextColor(pal.faint).SingleLine()
			}
			if v.Author == "" {
				return
			}
			if v.AuthorID == "" {
				ui.Text(c, tl(v.Author)).FontSize(12).TextColor(pal.faint).SingleLine()
				return
			}
			link := ui.ButtonBase(c.Key("author")).Padding(0, 0, 0, 0).FocusRing(false).Label(tl("打开 UP 主主页"))
			link.Children(func() {
				u := ui.Text(c, tl(v.Author)).FontSize(12).TextColor(pal.faint).SingleLine()
				if link.Hovered() {
					u.TextColor(pal.accent)
				}
			})
			if link.Clicked() {
				a.acfunOpenUser(d, acfunAuthor{ID: v.AuthorID, Name: v.Author})
			}
		})
	})
	return col
}

// acfunMonkeyView is the 猴子推荐 section: AcFun's daily hand-picked videos,
// with the 香蕉榜 beside them as a second tab.
func (a *app) acfunMonkeyView(c *ui.Context, d *acfunApp) {
	ui.Column(c.Key("acfun-monkey")).Fill().Children(func() {
		ui.Row(c.Key("acfun-monkey-head")).Height(46).Padding(0, 24, 10, 24).Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Text(c, tl("猴子推荐")).FontSize(15).FontWeight(boldWeight(700)).TextColor(pal.strong).SingleLine()
			ui.Text(c, tl("吃我五蕉啦！")).FontSize(12).TextColor(pal.faint).SingleLine()
			for i, label := range []string{"每日推荐", "香蕉榜"} {
				on := d.monkeyTab == i
				b := ui.ButtonBase(c.Key(fmt.Sprintf("acfun-monkey-tab:%d", i))).Height(26).PaddingX(10).Radius(8).
					FocusRing(false).Label(tl(label))
				switch {
				case on:
					b.Background(pal.accent.Alpha(0.12))
				case b.Hovered():
					b.Background(pal.hover)
				}
				b.Children(func() {
					ui.Text(c, tl(label)).FontSize(12.5).FontWeight(boldWeight(onOff(on, 700, 500))).
						TextColor(onOff(on, pal.accent, pal.muted)).SingleLine()
				})
				if b.Clicked() && !on {
					d.monkeyTab = i
					if i == 0 {
						a.acfunLoadMonkey(d, false)
					} else {
						a.acfunLoadBanana(d, d.bananaKind, false)
					}
				}
			}
			ui.Box(c).Grow(1)
			if ui.Button(c.Key("acfun-monkey-refresh"), tl("刷新")).Clicked() {
				if d.monkeyTab == 0 {
					a.acfunLoadMonkey(d, true)
				} else {
					a.acfunLoadBanana(d, d.bananaKind, true)
				}
			}
		})
		if d.monkeyTab == 1 {
			a.acfunBananaView(c, d)
			return
		}
		a.acfunGrid(c, d, &d.monkey, func() {}, func() { a.acfunLoadMonkey(d, true) }, nil)
	})
}

// acfunBananaView is the 香蕉榜 tab: AcFun's banana ranking for videos and,
// through the 文章 rank list, for articles.
func (a *app) acfunBananaView(c *ui.Context, d *acfunApp) {
	kind := d.bananaKind
	if kind < 0 || kind > 1 {
		kind = 0
	}
	l := &d.banana[kind]
	if kind == 0 && len(l.items) == 0 && !l.loading && l.err == "" && l.gen == 0 {
		a.acfunLoadBanana(d, kind, false)
	}
	ui.Row(c.Key("acfun-banana-filters")).Height(40).Padding(0, 24, 6, 24).Gap(8).AlignItems(ui.Center).Children(func() {
		for i, label := range []string{"视频", "文章"} {
			on := kind == i
			b := ui.ButtonBase(c.Key(fmt.Sprintf("acfun-banana-kind:%d", i))).Height(26).PaddingX(12).Radius(13).
				FocusRing(false).Label(tl(label))
			switch {
			case on:
				b.Background(pal.accent)
			case b.Hovered():
				b.Background(pal.hover).Border(1, pal.searchBorder)
			default:
				b.Background(pal.searchTint).Border(1, pal.searchBorder)
			}
			b.Children(func() {
				ui.Text(c, tl(label)).FontSize(12.5).FontWeight(boldWeight(onOff(on, 600, 500))).
					TextColor(onOff(on, white, pal.muted)).SingleLine()
			})
			if b.Clicked() && !on {
				d.bananaKind = i
				a.acfunLoadBanana(d, i, false)
			}
		}
		ui.Box(c).Width(10)
		for _, p := range []struct {
			period acfun.RankPeriod
			label  string
		}{{acfun.RankDay, "日榜"}, {acfun.RankThreeDays, "三日榜"}, {acfun.RankWeek, "周榜"}} {
			on := l.period == p.period || (l.period == "" && p.period == acfun.RankDay)
			b := ui.ButtonBase(c.Key("acfun-banana-period:" + string(p.period))).Height(26).PaddingX(10).Radius(8).
				FocusRing(false).Label(tl(p.label))
			switch {
			case on:
				b.Background(pal.accent.Alpha(0.12))
			case b.Hovered():
				b.Background(pal.hover)
			}
			b.Children(func() {
				ui.Text(c, tl(p.label)).FontSize(12.5).FontWeight(boldWeight(onOff(on, 700, 500))).
					TextColor(onOff(on, pal.accent, pal.muted)).SingleLine()
			})
			if b.Clicked() && l.period != p.period {
				l.period = p.period
				l.loaded = false
				l.err = ""
				a.acfunLoadBanana(d, kind, true)
			}
		}
	})

	switch {
	case l.err != "" && len(l.items) == 0:
		ui.Column(c).Grow(1).Center().Gap(8).Children(func() {
			ui.Text(c, tl(l.err)).FontSize(12.5).TextColor(pal.faint).MaxLines(3).TextAlign(ui.Center)
			if ui.Button(c.Key("acfun-banana-retry"), tl("重试")).Clicked() {
				a.acfunLoadBanana(d, kind, true)
			}
		})
	case len(l.items) == 0 && !l.loaded:
		ui.Column(c).Grow(1).Center().Children(func() {
			ui.Text(c, tl("载入香蕉榜中…")).FontSize(12.5).TextColor(pal.faint)
		})
	case len(l.items) == 0:
		ui.Column(c).Grow(1).Center().Children(func() {
			ui.Text(c, tl("这个榜单还没有内容")).FontSize(12.5).TextColor(pal.faint)
		})
	default:
		n := len(l.items)
		l.list.KeepOffset = true
		l.list.Key = func(row int) any { return row }
		ui.List(c.Key("acfun-banana-list"), &l.list, n, func(row int) {
			a.acfunBananaRow(c, d, l.items[row], row)
		}).Grow(1).Padding(4, 24, 0, 24)
	}
}

// acfunBananaRow is one ranked entry: its place, the cover, the title with its
// UP, and the bananas that put it there.
func (a *app) acfunBananaRow(c *ui.Context, d *acfunApp, it acfun.BananaItem, i int) {
	b := ui.ButtonBase(c.Key(fmt.Sprintf("acfun-banana:%d:%d", it.Kind, i))).FillWidth().Row().
		AlignItems(ui.Start).Gap(12).Padding(10, 0, 10, 0).FocusRing(false).Label(rawStr(it.Title))
	b.Children(func() {
		ui.Box(c).Width(26).Height(26).Radius(13).Center().
			Background(onOff(i < 3, pal.accent.Alpha(0.16), pal.searchTint)).Children(func() {
			ui.Text(c, fmt.Sprintf("%d", i+1)).FontSize(12.5).FontWeight(boldWeight(700)).
				TextColor(onOff(i < 3, pal.accent, pal.faint))
		})
		if it.Cover != "" {
			cover := ui.Box(c).Width(140).Height(80).Radius(8).Clip().Background(pal.well)
			cover.Children(func() {
				if d.img != nil {
					if bmp := d.img.getSized(it.Cover, coverEdge); bmp != nil {
						ui.Image(c, bmp).Absolute().Top(0).Left(0).Right(0).Bottom(0).Fit(ui.Cover)
					}
				}
				if b.Hovered() {
					ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Background(ui.RGBA(255, 255, 255, 0.06))
				}
			})
		}
		ui.Column(c).Grow(1).Gap(5).Children(func() {
			title := ui.Text(c, rawStr(it.Title)).FontSize(14.5).FontWeight(boldWeight(600)).TextColor(pal.text).MaxLines(2)
			if b.Hovered() {
				title.TextColor(pal.strong)
			}
			meta := it.Author
			views := ""
			if it.Views != "" {
				views = it.Views + tl(onOff(it.Kind == 3, " 阅读", " 播放"))
			}
			for _, part := range []string{it.Date, views} {
				if strings.TrimSpace(part) == "" {
					continue
				}
				if meta != "" {
					meta += " · "
				}
				meta += part
			}
			if meta != "" {
				ui.Text(c, tl(meta)).FontSize(12).TextColor(pal.faint).SingleLine()
			}
		})
		ui.Row(c.Key("acfun-banana-count")).Gap(4).AlignItems(ui.Center).Children(func() {
			ui.Text(c, tl("香蕉")).FontSize(11.5).TextColor(pal.faint).SingleLine()
			ui.Text(c, rawStr(acfunCountLabel(it.Bananas))).FontSize(13).FontWeight(boldWeight(700)).TextColor(pal.accent).SingleLine()
		})
	})
	if b.Clicked() {
		if it.Kind == 3 {
			a.acfunOpenArticleItem(d, acfun.Article{
				ID: it.ID, Title: it.Title, Cover: it.Cover, Author: it.Author,
				AuthorID: it.AuthorID, Views: it.Views, Time: it.Date,
			})
			return
		}
		a.acfunPlay(d, acfun.Video{
			ID: it.ID, Title: it.Title, Cover: it.Cover, Author: it.Author,
			AuthorID: it.AuthorID, Views: it.Views, Duration: it.Duration,
		})
	}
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
			ui.Text(c, tl("直播")).FontSize(15).FontWeight(boldWeight(700)).TextColor(pal.strong).SingleLine()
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
				ui.Text(c, tl("直播中")).FontSize(10.5).FontWeight(boldWeight(700)).TextColor(white).SingleLine()
			})
			if r.Online != "" {
				ui.Row(c).Absolute().Right(6).Bottom(6).Height(20).PaddingX(6).Radius(5).
					AlignItems(ui.Center).Background(ui.RGBA(0, 0, 0, 0.68)).Children(func() {
					ui.Text(c, tl(r.Online+" 在看")).FontSize(10.5).FontWeight(boldWeight(600)).TextColor(white).SingleLine()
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
			ui.Text(c, tl("剧场")).FontSize(15).FontWeight(boldWeight(700)).TextColor(pal.strong).SingleLine()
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
					ui.Text(c, tl(k.name)).FontSize(11.5).FontWeight(boldWeight(onOff(on, 600, 500))).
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
					ui.Text(c, tl(t.Status)).FontSize(10.5).FontWeight(boldWeight(600)).TextColor(white).SingleLine()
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
	followed := false
	for _, t := range a.acfunShows {
		if t.ID == s.id {
			followed = true
			break
		}
	}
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
				ui.Text(c, tl(s.title)).FontSize(19).FontWeight(boldWeight(700)).TextColor(pal.strong).MaxLines(2)
				if s.loaded {
					ui.Text(c, tl(fmt.Sprintf("共 %d 集", len(s.episodes)))).FontSize(12).TextColor(pal.faint).SingleLine()
				}
				ui.Row(c).Gap(8).Children(func() {
					if ui.Button(c.Key("acfun-series-follow"), tl(onOff(followed, "已追剧", "追剧"))).Clicked() {
						a.acfunToggleShow(d)
					}
					if ui.Button(c.Key("acfun-series-report"), tl("举报")).Clicked() {
						a.acfunOpenWebPage(d, "举报剧集", acfunReportURL(1, s.title, s.id, "",
							"https://www.acfun.cn/bangumi/"+s.id))
					}
				})
				if s.intro != "" {
					ui.Text(c, tl(s.intro)).FontSize(12.5).TextColor(pal.muted).MaxLines(5)
				}
				if s.loading {
					ui.Text(c, tl("载入剧集中…")).FontSize(12).TextColor(pal.faint).SingleLine()
				}
			})
		})
		ui.Row(c.Key("acfun-series-title")).Padding(2, 24, 8, 24).AlignItems(ui.Center).Children(func() {
			ui.Text(c, tl("选集")).FontSize(14).FontWeight(boldWeight(700)).TextColor(pal.strong).SingleLine()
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
	a.acfunEnsureEmotions(d)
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
				ui.Text(c, tl(u.name)).FontSize(18).FontWeight(boldWeight(700)).TextColor(pal.strong).SingleLine()
				if u.id != "" {
					ui.Text(c, tl("ID "+u.id)).FontSize(11.5).TextColor(pal.faint).SingleLine()
				}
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
				if u.ipLocation != "" {
					ui.Text(c, tl(fmt.Sprintf("IP属地：%s", u.ipLocation))).FontSize(11).TextColor(pal.faint).SingleLine()
				}
				if u.bio != "" {
					ui.Text(c, tl(u.bio)).FontSize(12).TextColor(pal.muted).MaxLines(3)
				}
			})
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				a.acfunFollowButton(c, "acfun-user-follow", acfunAuthor{ID: u.id, Name: u.name, Following: u.following}, false)
				if ui.Button(c.Key("acfun-user-msg"), tl("私信")).Clicked() && u.id != "" {
					a.acfunOpenWebPage(d, "私信 "+u.name, acfunMessageURL(u.id))
				}
				if ui.Button(c.Key("acfun-user-report"), tl("举报")).Clicked() && u.id != "" {
					a.acfunOpenWebPage(d, "举报 UP 主", acfunReportURL(5, "", u.id, u.id,
						"https://www.acfun.cn/u/"+u.id))
				}
				if ui.Button(c.Key("acfun-user-share"), tl("分享")).Clicked() && u.id != "" {
					a.acfunShareUser(d)
				}
			})
		})
		ui.Row(c.Key("acfun-user-tabs")).Padding(0, 24, 10, 24).Gap(6).AlignItems(ui.Center).Children(func() {
			for i, label := range []string{"TA 的视频", "动态", "关注", "粉丝"} {
				text := tl(label)
				if i == 2 && u.followingCount != "" {
					text += " " + u.followingCount
				}
				if i == 3 && u.fans != "" {
					text += " " + u.fans
				}
				on := u.tab == i
				b := ui.ButtonBase(c.Key(fmt.Sprintf("acfun-user-tab:%d", i))).Height(30).PaddingX(12).Radius(15).
					FocusRing(false).Label(tl(text))
				switch {
				case on:
					b.Background(pal.accent.Alpha(0.12))
				case b.Hovered():
					b.Background(pal.hover)
				}
				b.Children(func() {
					ui.Text(c, tl(text)).FontSize(13).FontWeight(boldWeight(onOff(on, 700, 500))).TextColor(onOff(on, pal.accent, pal.muted)).SingleLine()
				})
				if b.Clicked() && !on {
					u.tab = i
					switch i {
					case 1:
						if !u.dyn.loaded && !u.dyn.loading {
							a.acfunLoadUserDynamics(d)
						}
					case 2:
						if !u.followingList.loaded && !u.followingList.loading {
							a.acfunLoadUserFollows(d, false, 1)
						}
					case 3:
						if !u.fansList.loaded && !u.fansList.loading {
							a.acfunLoadUserFollows(d, true, 1)
						}
					}
				}
			}
		})
		switch u.tab {
		case 1:
			a.acfunUserDynamics(c, d, u)
		case 2:
			a.acfunUserFollows(c, d, u, false)
		case 3:
			a.acfunUserFollows(c, d, u, true)
		default:
			if u.search != "" {
				a.acfunUserSearchGrid(c, d, u)
				return
			}
			a.acfunGrid(c, d, &u.list, func() { a.acfunLoadUserVideos(d, u.list.page+1) }, func() { a.acfunLoadUserVideos(d, 1) }, nil)
		}
	})
}

// acfunUserSearchGrid shows the UP's videos whose titles match the keyword
// typed in the top bar, loading further pages as the list is scrolled.
func (a *app) acfunUserSearchGrid(c *ui.Context, d *acfunApp, u *acfunUserPage) {
	q := strings.ToLower(strings.TrimSpace(u.search))
	var items []acfun.Video
	for _, v := range u.list.items {
		if strings.Contains(strings.ToLower(v.Title), q) {
			items = append(items, v)
		}
	}
	ui.Column(c.Key("acfun-user-search")).Fill().Children(func() {
		ui.Row(c.Key("acfun-user-search-head")).Height(38).Padding(0, 24, 4, 24).
			Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, tl(fmt.Sprintf("在 TA 的投稿中搜索「%s」", u.search))).FontSize(12.5).
				TextColor(pal.muted).SingleLine().Shrink(1).MinWidth(0)
			ui.Text(c, tl(fmt.Sprintf("%d 个结果", len(items)))).FontSize(12).TextColor(pal.faint).SingleLine()
			ui.Box(c).Grow(1)
			if ui.Button(c.Key("acfun-user-search-clear"), tl("清除搜索")).Clicked() {
				u.search = ""
				u.searchList = acfunList{}
			}
		})
		sl := &u.searchList
		sl.items = items
		sl.page = u.list.page
		sl.hasMore = u.list.hasMore
		sl.loading = u.list.loading
		sl.loaded = u.list.loaded
		sl.err = u.list.err
		// Load a few pages on its own so matches beyond the first page show
		// up; the footer button goes on past that cap.
		autoMore := func() {
			if u.list.page < 5 {
				a.acfunLoadUserVideos(d, u.list.page+1)
			}
		}
		more := func() { a.acfunLoadUserVideos(d, u.list.page+1) }
		a.acfunGrid(c, d, sl, autoMore,
			func() { a.acfunLoadUserVideos(d, 1) }, nil,
			acfunGridOpts{key: "user-search:" + u.id + ":" + q, emptyText: "没有找到相关投稿",
				loadText: "继续加载该UP主的投稿", onMore: more})
	})
}

// acfunUserDynamics is the UP's 动态 tab: one row per uploaded video.
func (a *app) acfunUserDynamics(c *ui.Context, d *acfunApp, u *acfunUserPage) {
	l := &u.dyn
	switch {
	case l.loading && len(l.items) == 0:
		ui.Column(c).Fill().Center().Children(func() {
			ui.Text(c, tl("载入中…")).FontSize(12.5).TextColor(pal.faint)
		})
	case l.err != "" && len(l.items) == 0:
		ui.Column(c).Fill().Center().Gap(8).Children(func() {
			ui.Text(c, tl(l.err)).FontSize(12).TextColor(pal.faint).MaxLines(3)
			if ui.Button(c.Key("acfun-dyn-retry"), tl("重试")).Clicked() {
				a.acfunLoadUserDynamics(d)
			}
		})
	case l.loaded && len(l.items) == 0:
		ui.Column(c).Fill().Center().Children(func() {
			ui.Text(c, tl("暂无动态")).FontSize(12.5).TextColor(pal.faint)
		})
	default:
		l.list.KeepOffset = true
		ui.List(c.Key("acfun-user-dyn"), &l.list, len(l.items)+1, func(i int) {
			if i >= len(l.items) {
				if l.cursor != "" && !l.loading && l.err == "" {
					a.acfunLoadUserDynamics(d)
				}
				ui.Row(c).Height(44).Center().Children(func() {
					text := ""
					switch {
					case l.loading:
						text = "载入中…"
					case l.cursor == "":
						text = "没有更多了"
					}
					if text != "" {
						ui.Text(c, tl(text)).FontSize(12).TextColor(pal.faint)
					}
				})
				return
			}
			it := l.items[i]
			switch it.Kind {
			case 2:
				b := ui.ButtonBase(c.Key(fmt.Sprintf("acfun-dyn:%d", i))).FillWidth().Height(84).
					Row().AlignItems(ui.Center).Gap(12).FocusRing(false).Label(rawStr(it.Title))
				b.Children(func() {
					cover := ui.Box(c).Width(120).Height(68).Radius(8).Clip().Background(pal.well)
					cover.Children(func() {
						if d.img != nil {
							if bmp := d.img.getSized(it.Cover, thumbEdge); bmp != nil {
								ui.Image(c, bmp).Absolute().Top(0).Left(0).Right(0).Bottom(0).Fit(ui.Cover)
							}
						}
						if it.Duration > 0 {
							ui.Row(c).Absolute().Right(6).Bottom(6).Height(20).PaddingX(6).Radius(5).
								AlignItems(ui.Center).Background(ui.RGBA(0, 0, 0, 0.72)).Children(func() {
								ui.Text(c, tl(clockShort(it.Duration))).FontSize(10.5).FontWeight(boldWeight(600)).TextColor(white).SingleLine()
							})
						}
					})
					ui.Column(c).Grow(1).Gap(6).Children(func() {
						ui.Text(c, rawStr(it.Title)).FontSize(13.5).FontWeight(boldWeight(600)).TextColor(pal.text).MaxLines(2)
						ui.Text(c, tl(it.Time)).FontSize(11.5).TextColor(pal.faint).SingleLine()
					})
				})
				if b.Clicked() {
					a.acfunPlay(d, acfun.Video{ID: it.ID, Title: it.Title, Cover: it.Cover, Author: u.name, Duration: it.Duration})
				}
			case 3:
				a.acfunDynArticle(c, d, it, i)
			default:
				a.acfunDynMoment(c, d, it, i)
			}
		}).Grow(1).Padding(6, 24, 12, 24)
	}
}

// acfunDynArticle is one 文章 entry of the UP's 动态; clicking opens the reader.
func (a *app) acfunDynArticle(c *ui.Context, d *acfunApp, it acfun.UserDynamic, i int) {
	b := ui.ButtonBase(c.Key(fmt.Sprintf("acfun-dyn-article:%d", i))).FillWidth().Column().
		AlignItems(ui.Stretch).Padding(10, 0, 10, 0).Gap(6).FocusRing(false).Label(rawStr(it.Title))
	b.Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, tl("文章")).FontSize(11).FontWeight(boldWeight(600)).TextColor(pal.accent).SingleLine()
			ui.Text(c, tl(it.Time)).FontSize(11.5).TextColor(pal.faint).SingleLine()
		})
		ui.Row(c).Gap(12).AlignItems(ui.Start).Children(func() {
			if it.Cover != "" {
				cover := ui.Box(c).Width(120).Height(68).Radius(8).Clip().Background(pal.well)
				cover.Children(func() {
					if d.img != nil {
						if bmp := d.img.getSized(it.Cover, thumbEdge); bmp != nil {
							ui.Image(c, bmp).Absolute().Top(0).Left(0).Right(0).Bottom(0).Fit(ui.Cover)
						}
					}
				})
			}
			ui.Column(c).Grow(1).Gap(4).Children(func() {
				ui.Text(c, rawStr(it.Title)).FontSize(13.5).FontWeight(boldWeight(600)).TextColor(pal.text).MaxLines(2)
				if it.Text != "" {
					ui.Text(c, tl(it.Text)).FontSize(12).TextColor(pal.muted).MaxLines(2)
				}
			})
		})
	})
	if b.Clicked() {
		a.acfunOpenArticle(d, it)
	}
}

// acfunDynMoment is one 文字/图片 entry of the UP's 动态.
func (a *app) acfunDynMoment(c *ui.Context, d *acfunApp, it acfun.UserDynamic, i int) {
	ui.Column(c.Key(fmt.Sprintf("acfun-dyn-moment:%d", i))).FillWidth().Padding(10, 0, 10, 0).Gap(8).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, tl("动态")).FontSize(11).FontWeight(boldWeight(600)).TextColor(pal.accent).SingleLine()
			ui.Text(c, tl(it.Time)).FontSize(11.5).TextColor(pal.faint).SingleLine()
		})
		if it.Text != "" {
			// Moments carry [img], [at] and [emot] UBB like comments do.
			a.acfunRichText(c, d, it.Text, 13, 4)
		}
		if len(it.Images) > 0 {
			ui.Row(c).Gap(6).Children(func() {
				for j, src := range it.Images {
					btn := ui.ButtonBase(c.Key(fmt.Sprintf("acfun-dyn-img:%d:%d", i, j))).Width(96).Height(96).
						Radius(6).Clip().FocusRing(false).Label(tl("查看大图"))
					btn.Children(func() {
						if d.img == nil {
							return
						}
						if bmp, player := d.img.getMotion("acfun-dyn:"+src, src, 192); bmp != nil {
							if player != nil {
								ui.Video(c, player).Size(96, 96)
							} else {
								ui.Image(c, bmp).Absolute().Top(0).Left(0).Right(0).Bottom(0).Fit(ui.Cover)
							}
						}
					})
					if btn.Clicked() {
						a.acfunOpenDynImages(d, it.Images, j)
					}
				}
			})
		}
	})
}

// acfunArticleView shows one 文章 with the author/interaction/comment rail.
func (a *app) acfunArticleView(c *ui.Context, d *acfunApp) {
	ar := d.article
	if ar == nil {
		return
	}
	a.acfunEnsureEmotions(d)
	ui.Row(c.Key("acfun-article")).Fill().AlignItems(ui.Stretch).MinHeight(0).Clip().Children(func() {
		ui.Column(c.Key("acfun-article-main")).Grow(1).MinWidth(0).MinHeight(0).Clip().Children(func() {
			ui.Row(c.Key("acfun-article-head")).Shrink(0).Padding(18, 24, 8, 24).Gap(10).AlignItems(ui.Start).Children(func() {
				if iconButton(c.Key("acfun-article-back"), iconBack, 18, pal.muted, "返回").Clicked() {
					d.article = nil
				}
				ui.Column(c).Grow(1).Gap(6).Children(func() {
					ui.Text(c, tl(ar.title)).FontSize(20).FontWeight(boldWeight(700)).TextColor(pal.strong).MaxLines(3)
					meta := ar.author
					for _, part := range []string{ar.time, ar.channel} {
						if part != "" {
							meta += " · " + part
						}
					}
					if ar.views != "" {
						meta += " · " + ar.views + " 阅读"
					}
					if ar.commentCount != "" {
						meta += " · " + ar.commentCount + " 评论"
					}
					ui.Text(c, tl(meta)).FontSize(12).TextColor(pal.faint).SingleLine()
					if len(ar.tags) > 0 {
						ui.Row(c.Key("acfun-article-tags")).Gap(6).Wrap().Children(func() {
							for i, tag := range ar.tags {
								b := ui.ButtonBase(c.Key(fmt.Sprintf("acfun-article-tag:%d", i))).Height(22).
									PaddingX(9).Radius(11).FocusRing(false).Background(pal.searchTint).
									Border(1, pal.searchBorder).Cursor(ui.CursorPointer).Label(tl(tag))
								b.Children(func() {
									ui.Text(c, tl("#"+tag)).FontSize(11).
										TextColor(onOff(b.Hovered(), pal.accent, pal.muted)).SingleLine()
								})
								if b.Clicked() {
									// A tag searches AcFun for itself, leaving the reader.
									d.article = nil
									a.acfunSearch(d, tag)
								}
							}
						})
					}
				})
			})
			if len(ar.blocks) == 0 {
				text := ""
				switch {
				case ar.err != "":
					text = ar.err
				case ar.loading:
					text = "载入中…"
				default:
					text = "没有内容"
				}
				ui.Column(c.Key("acfun-article-status")).Grow(1).MinHeight(0).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
					ui.Text(c, tl(text)).FontSize(13).TextColor(onOff(ar.err != "", pal.accent, pal.faint)).MaxLines(2)
				})
				return
			}
			ar.list.KeepOffset = true
			ui.List(c.Key("acfun-article-body"), &ar.list, len(ar.blocks), func(i int) {
				blk := ar.blocks[i]
				ui.Row(c).FillWidth().Justify(ui.Center).Children(func() {
					if blk.Image != "" {
						a.acfunArticleImage(c, d, ar, blk.Image, i)
						return
					}
					ui.Row(c).Width(760).Padding(8, 20, 8, 20).Children(func() {
						a.acfunRichText(c, d, blk.Text, 14.5, 0)
					})
				})
			}).Grow(1).MinHeight(0)
		})
		a.acfunArticleRail(c, d, ar)
	})
}

// acfunArticleRail is the article's right column: author, actions, and the
// 最新投稿 / 评论 tabs, as AcFun's own article page puts them.
func (a *app) acfunArticleRail(c *ui.Context, d *acfunApp, ar *acfunArticle) {
	ui.Column(c.Key("acfun-article-rail-wrap")).Width(344).FillHeight().MinHeight(0).Clip().Padding(8, 4, 12, 12).Children(func() {
		ui.Column(c.Key("acfun-article-rail")).Fill().MinHeight(0).Clip().
			Background(pal.raised).Border(1, pal.cardBorder).Radius(12).Children(func() {
			a.acfunArticleUpCard(c, d, ar)
			a.acfunArticleActions(c, d, ar)
			labels := []string{"最新投稿", "评论"}
			if ar.commentCount != "" {
				labels[1] += " " + ar.commentCount
			} else if n := len(ar.comments.items); n > 0 {
				labels[1] += " " + fmt.Sprintf("%d", n)
			}
			ui.Row(c.Key("acfun-article-rail-tabs")).FillWidth().Height(42).PaddingX(8).Gap(6).
				AlignItems(ui.Center).Children(func() {
				for i, label := range labels {
					on := ar.railTab == i
					b := ui.ButtonBase(c.Key(fmt.Sprintf("acfun-article-tab:%d", i))).Grow(1).Basis(0).Height(30).
						Radius(8).FocusRing(false).Label(tl(label))
					switch {
					case on:
						b.Background(pal.accent.Alpha(0.1))
					case b.Hovered():
						b.Background(pal.hover)
					}
					b.Children(func() {
						ui.Text(c, tl(label)).FontSize(12.5).FontWeight(boldWeight(onOff(on, 700, 500))).
							TextColor(onOff(on, pal.accent, pal.muted)).SingleLine()
					})
					if b.Clicked() {
						ar.railTab = i
					}
				}
			})
			ui.Box(c).FillWidth().Height(1).Background(pal.hairline)
			if ar.railTab == 1 {
				a.acfunArticleCommentsPane(c, d, ar)
			} else {
				a.acfunArticlePostsPane(c, d, ar)
			}
		})
	})
}

// acfunArticlePostsPane is the rail's 最新投稿 page.
func (a *app) acfunArticlePostsPane(c *ui.Context, d *acfunApp, ar *acfunArticle) {
	n := len(ar.posts.items)
	ar.posts.list.KeepOffset = true
	ui.List(c.Key("acfun-article-post-list"), &ar.posts.list, n+1, func(i int) {
		if i == n {
			ui.Column(c.Key("acfun-article-post-foot")).Padding(16, 12, 20, 12).AlignItems(ui.Center).Children(func() {
				text := ""
				switch {
				case ar.posts.err != "":
					text = ar.posts.err
				case ar.posts.loading:
					text = "载入中…"
				case ar.posts.loaded && n == 0:
					text = "暂无投稿"
				}
				if text != "" {
					ui.Text(c, tl(text)).FontSize(11.5).TextColor(onOff(ar.posts.err != "", pal.accent, pal.faint)).MaxLines(2)
				}
			})
			return
		}
		a.acfunArticlePostRow(c, d, ar.posts.items[i])
	}).Grow(1).MinHeight(0)
}

// acfunArticleCommentsPane is the rail's 评论 page, with its composer pinned.
func (a *app) acfunArticleCommentsPane(c *ui.Context, d *acfunApp, ar *acfunArticle) {
	ui.Column(c.Key("acfun-article-cm-pane")).Grow(1).MinHeight(0).Children(func() {
		n := len(ar.comments.items)
		ar.comments.list.KeepOffset = true
		ui.List(c.Key("acfun-article-cm-list"), &ar.comments.list, n+1, func(i int) {
			if i >= n-2 && ar.comments.hasMore && !ar.comments.loading && ar.comments.err == "" && n > 0 {
				a.acfunLoadArticleComments(d, ar, ar.comments.page+1)
			}
			if i == n {
				ui.Column(c.Key("acfun-article-cm-foot")).Padding(16, 12, 20, 12).AlignItems(ui.Center).Gap(6).Children(func() {
					text := ""
					switch {
					case ar.comments.err != "":
						text = ar.comments.err
					case ar.comments.loading:
						text = "载入中…"
					case !ar.comments.loaded:
						text = "载入评论中…"
					case n == 0:
						text = "暂无评论"
					}
					if text != "" {
						ui.Text(c, tl(text)).FontSize(11.5).TextColor(onOff(ar.comments.err != "", pal.accent, pal.faint)).MaxLines(2)
					}
					if ar.comments.err != "" {
						if ui.Button(c.Key("acfun-article-cm-retry"), tl("重试")).Clicked() {
							a.acfunLoadArticleComments(d, ar, 1)
						}
					}
				})
				return
			}
			a.acfunCommentRow(c, d, &ar.comments.items[i], &ar.comments)
		}).Grow(1).MinHeight(0)
		ui.Column(c.Key("acfun-article-compose-box")).FillWidth().Children(func() {
			a.acfunReplyBanner(c, d, &ar.comments, func() {
				ar.draft = ""
			})
			ui.Row(c.Key("acfun-article-compose")).FillWidth().Height(46).Padding(8, 10, 8, 10).Gap(8).
				AlignItems(ui.Center).Border(1, pal.hairline).Children(func() {
				in := ui.TextInputBase(c.Key("acfun-article-comment-input"), &ar.draft).Grow(1).MinWidth(0).Height(30).
					Placeholder(tl(acfunCommentPlaceholder(&ar.comments))).PlaceholderColor(pal.faint).TextColor(pal.strong).
					FontSize(12.5).Label(tl("评论内容"))
				if in.Submitted() {
					a.acfunArticleSubmitComment(d)
				}
				ready := strings.TrimSpace(ar.draft) != ""
				b := ui.ButtonBase(c.Key("acfun-article-comment-send")).Height(30).PaddingX(12).Radius(8).Center().
					FocusRing(false).Label(tl("发送评论"))
				b.Background(onOff(ready, pal.accent, pal.well)).Children(func() {
					ui.Text(c, tl("发送")).FontSize(12).FontWeight(boldWeight(600)).TextColor(onOff(ready, white, pal.faint))
				})
				if b.Clicked() {
					a.acfunArticleSubmitComment(d)
				}
			})
		})
	})
}

// acfunArticleUpCard is the rail's author box with a follow button.
func (a *app) acfunArticleUpCard(c *ui.Context, d *acfunApp, ar *acfunArticle) {
	ui.Column(c.Key("acfun-article-up")).FillWidth().Padding(12, 12, 10, 12).Gap(8).Children(func() {
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			av := ui.ButtonBase(c.Key("acfun-article-up-avatar")).Width(44).Height(44).Radius(22).Clip().
				FocusRing(false).Background(pal.well).Label(tl("打开 UP 主主页"))
			av.Children(func() {
				if d.img != nil {
					if bmp := d.img.getSized(ar.authorAvatar, 88); bmp != nil {
						ui.Image(c, bmp).Absolute().Top(0).Left(0).Right(0).Bottom(0).Fit(ui.Cover)
					}
				}
			})
			if av.Clicked() && ar.authorID != "" {
				a.acfunOpenUser(d, acfunAuthor{ID: ar.authorID, Name: ar.author, Avatar: ar.authorAvatar, Following: ar.authorFollow})
			}
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				name := ar.author
				if name == "" {
					name = ar.authorID
				}
				link := ui.ButtonBase(c.Key("acfun-article-up-name")).Height(20).Padding(0, 0, 0, 0).FocusRing(false).Label(tl("打开 UP 主主页"))
				link.Children(func() {
					u := ui.Text(c, tl(name)).FontSize(13.5).FontWeight(boldWeight(700)).TextColor(pal.strong).SingleLine()
					if link.Hovered() {
						u.TextColor(pal.accent)
					}
				})
				if link.Clicked() && ar.authorID != "" {
					a.acfunOpenUser(d, acfunAuthor{ID: ar.authorID, Name: ar.author, Avatar: ar.authorAvatar, Following: ar.authorFollow})
				}
				ui.Text(c, tl(ar.channel)).FontSize(11).TextColor(pal.faint).SingleLine()
			})
		})
		ui.Row(c).Gap(16).Children(func() {
			for _, st := range []struct{ label, value string }{
				{"投稿", ar.authorPosts}, {"关注", ar.authorFollows}, {"粉丝", ar.authorFans},
			} {
				ui.Column(c).Gap(1).Children(func() {
					ui.Text(c, tl(st.value)).FontSize(13).FontWeight(boldWeight(700)).TextColor(pal.strong).SingleLine()
					ui.Text(c, tl(st.label)).FontSize(10.5).TextColor(pal.faint).SingleLine()
				})
			}
		})
		if ar.authorID != "" {
			b := ui.ButtonBase(c.Key("acfun-article-follow")).FillWidth().Height(30).Radius(8).Center().
				FocusRing(false).Label(tl("关注"))
			b.Background(onOff(ar.authorFollow, pal.well, pal.accent)).Children(func() {
				ui.Text(c, tl(onOff(ar.authorFollow, "已关注", "+ 关注"))).FontSize(12.5).FontWeight(boldWeight(600)).
					TextColor(onOff(ar.authorFollow, pal.muted, white))
			})
			if b.Clicked() {
				a.acfunToggleFollow(d, acfunAuthor{ID: ar.authorID, Name: ar.author, Following: ar.authorFollow})
			}
		}
	})
}

// acfunArticleActions is the rail's 点赞 / 收藏 / 投蕉 row.
func (a *app) acfunArticleActions(c *ui.Context, d *acfunApp, ar *acfunArticle) {
	ui.Row(c.Key("acfun-article-actions")).FillWidth().Padding(10, 12, 10, 12).Gap(8).Children(func() {
		act := func(key string, icon *ui.SVG, count int64, on bool, label string, click func()) {
			b := ui.ButtonBase(c.Key(key)).Grow(1).Basis(0).Height(32).Radius(8).Center().FocusRing(false).Label(tl(label))
			b.Background(onOff(on, pal.accent.Alpha(0.12), pal.well)).Children(func() {
				ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, icon).Size(14, 14).TextColor(onOff(on, pal.accent, pal.text))
					if count > 0 {
						ui.Text(c, tl(biliCount(count))).FontSize(11.5).TextColor(onOff(on, pal.accent, pal.text)).SingleLine()
					}
				})
			})
			if b.Clicked() {
				click()
			}
		}
		act("acfun-article-like", iconHeart, ar.likes, ar.liked, "点赞", func() { a.acfunArticleToggleLike(d) })
		act("acfun-article-stow", iconStar, ar.stows, ar.favorited, "收藏", func() { a.acfunArticleToggleFavorite(d) })
		act("acfun-article-banana", iconBanana, ar.bananas, ar.bananaed, "投蕉", func() { a.acfunArticleThrowBanana(d) })
		act("acfun-article-report", iconFlag, 0, false, "举报", func() {
			a.acfunOpenWebPage(d, "举报文章", acfunReportURL(3, ar.title, ar.id, ar.authorID,
				"https://www.acfun.cn/a/ac"+ar.id))
		})
	})
}

// acfunArticlePostRow is one 最新投稿 entry in the rail.
func (a *app) acfunArticlePostRow(c *ui.Context, d *acfunApp, p acfun.Article) {
	b := ui.ButtonBase(c.Key("acfun-article-post:"+p.ID)).FillWidth().Padding(8, 12, 8, 12).
		Column().AlignItems(ui.Stretch).Gap(3).FocusRing(false).Label(tl(p.Title))
	b.Children(func() {
		ui.Text(c, tl(p.Title)).FontSize(12.5).FontWeight(boldWeight(600)).TextColor(pal.text).MaxLines(2)
		meta := ""
		if p.Time != "" {
			meta = p.Time
		}
		if p.Views != "" {
			meta += onOff(meta != "", " · ", "") + p.Views + " 阅读"
		}
		if p.Comments != "" {
			meta += onOff(meta != "", " · ", "") + p.Comments + " 评论"
		}
		if meta != "" {
			ui.Text(c, tl(meta)).FontSize(11).TextColor(pal.faint).SingleLine()
		}
	})
	if b.Clicked() {
		a.acfunOpenArticleItem(d, p)
	}
}

// acfunRichText draws a comment or paragraph, turning [emot=pack,id/] and
// [img=标题]URL[/img] into the pictures AcFun's web client shows.
func (a *app) acfunRichText(c *ui.Context, d *acfunApp, text string, size float32, maxLines int) {
	// Comments also carry [font]/[size]/[color] styling codes; drop them and
	// decode entities so the words themselves show. Older ones break lines
	// with <br/>, which becomes a newline instead of showing as text.
	text = acfunStyleTagRe.ReplaceAllString(text, "")
	text = strings.ReplaceAll(html.UnescapeString(text), "\uFFFC", "")
	text = strings.TrimSpace(acfunBrTagRe.ReplaceAllString(text, "\n"))
	if !acfunRichRe.MatchString(text) {
		t := ui.Text(c, rawStr(text)).FontSize(size).TextColor(pal.text)
		if maxLines > 0 {
			t.MaxLines(maxLines)
		}
		return
	}
	ui.Row(c).Wrap().AlignItems(ui.Center).Gap(2).Children(func() {
		addText := func(s string) {
			if s == "" {
				return
			}
			t := ui.Text(c, rawStr(s)).FontSize(size).TextColor(pal.text).Wrap().Shrink(1).MinWidth(0)
			if maxLines > 0 {
				t.MaxLines(maxLines)
			}
		}
		last := 0
		for _, m := range acfunRichRe.FindAllStringSubmatchIndex(text, -1) {
			addText(text[last:m[0]])
			if m[6] >= 0 {
				a.acfunRichImage(c, d, text[m[6]:m[7]])
				last = m[1]
				continue
			}
			if m[8] >= 0 {
				href, label := text[m[8]:m[9]], text[m[10]:m[11]]
				link := ui.ButtonBase(c.Key("acfun-link:"+href)).Padding(0, 0, 0, 0).FocusRing(false).Label(tl(label))
				link.Children(func() {
					u := ui.Text(c, tl(label)).FontSize(size).TextColor(pal.accent).Wrap().Shrink(1).MinWidth(0)
					if maxLines > 0 {
						u.MaxLines(maxLines)
					}
					if link.Hovered() {
						u.TextColor(pal.strong)
					}
				})
				if link.Clicked() {
					a.acfunHandleRichURL(d, href)
				}
				last = m[1]
				continue
			}
			if m[12] >= 0 {
				a.acfunRichResource(c, d, text[m[12]:m[13]], text[m[14]:m[15]], size)
				last = m[1]
				continue
			}
			if m[16] >= 0 {
				uid, name := text[m[16]:m[17]], text[m[18]:m[19]]
				// AcFun 的 [at] 标签文字常自带前导 "@"，去掉避免渲染成 "@@名字"。
				name = strings.TrimPrefix(strings.TrimSpace(name), "@")
				at := ui.ButtonBase(c.Key("acfun-at:"+uid+"#"+name)).Padding(0, 0, 0, 0).FocusRing(false).Label(tl("打开 UP 主主页"))
				at.Children(func() {
					u := ui.Text(c, tl("@"+name)).FontSize(size).TextColor(pal.accent).SingleLine()
					if at.Hovered() {
						u.TextColor(pal.strong)
					}
				})
				if at.Clicked() && uid != "" {
					a.acfunOpenUser(d, acfunAuthor{ID: uid, Name: name})
				}
				last = m[1]
				continue
			}
			pack, id := text[m[2]:m[3]], text[m[4]:m[5]]
			src := ""
			if pack == acfun.EmoticonPack {
				if d != nil {
					src = d.emo[id]
				}
			} else {
				src = "https://cdn.aixifan.com/dotnet/20130418/umeditor/dialogs/emotion/images/" + pack + "/" + id + ".gif"
			}
			drawn := false
			if src != "" && d != nil && d.img != nil {
				if bmp, player := d.img.getMotion("acfun-emot:"+src, src, 40); bmp != nil {
					if player != nil {
						ui.Video(c, player).Width(18).Height(18)
					} else {
						ui.Image(c, bmp).Width(18).Height(18)
					}
					drawn = true
				}
			}
			if !drawn {
				addText(text[m[0]:m[1]])
			}
			last = m[1]
		}
		addText(text[last:])
	})
}

// acfunRichImage draws one [img]...[/img] picture, scaled to a thumbnail and
// opening the lightbox when clicked.
func (a *app) acfunRichImage(c *ui.Context, d *acfunApp, src string) {
	if src == "" || d == nil || d.img == nil {
		return
	}
	bmp, player := d.img.getMotion("acfun-rich:"+src, src, 480)
	if bmp == nil {
		return // it shows on the next frame, once loaded
	}
	w, h := bmp.Size()
	fw, fh := float32(w), float32(h)
	const maxW, maxH = float32(200), float32(150)
	if fw > maxW {
		fh, fw = fh*maxW/fw, maxW
	}
	if fh > maxH {
		fw, fh = fw*maxH/fh, maxH
	}
	if fw < 60 {
		fw, fh = 60, 60
	}
	b := ui.ButtonBase(c.Key("acfun-rich-img:" + src)).Width(fw).Height(fh).Radius(6).Clip().
		FocusRing(false).Label(tl("查看大图"))
	b.Children(func() {
		if player != nil {
			ui.Video(c, player).Size(fw, fh).Clip().Radius(6)
			return
		}
		ui.Image(c, bmp).Absolute().Top(0).Left(0).Right(0).Bottom(0).Fit(ui.Cover)
	})
	if b.Clicked() {
		a.openPicViewer(d.img, []dy.CommentPic{{Thumb: src, Origin: src}}, 0)
	}
}

// acfunRichResource draws a comment's [resource ...]...[/resource] as the link
// card AcFun's web client shows: its icon and title; a video plays in-app.
func (a *app) acfunRichResource(c *ui.Context, d *acfunApp, attrs, label string, size float32) {
	label = strings.TrimSpace(label)
	id, typ, icon := "", "", ""
	if m := acfunResIDRe.FindStringSubmatch(attrs); len(m) > 1 {
		id = m[1]
	}
	if m := acfunResTypeRe.FindStringSubmatch(attrs); len(m) > 1 {
		typ = m[1]
	}
	if m := acfunResIconRe.FindStringSubmatch(attrs); len(m) > 1 {
		icon = m[1]
	}
	if label == "" {
		label = id
	}
	b := ui.ButtonBase(c.Key("acfun-res:"+id+"#"+label)).Row().AlignItems(ui.Center).Gap(6).
		Padding(3, 8, 3, 8).Radius(6).Background(pal.well).FocusRing(false).Label(tl(label))
	b.Children(func() {
		if icon != "" && d != nil && d.img != nil {
			if bmp := d.img.getSized(icon, 40); bmp != nil {
				ui.Image(c, bmp).Width(18).Height(18).Radius(3)
			}
		}
		ui.Text(c, tl(label)).FontSize(size).TextColor(onOff(b.Hovered(), pal.strong, pal.accent)).MaxLines(2)
	})
	if b.Clicked() && id != "" {
		switch {
		case strings.HasSuffix(label, "的主页"): // 分享的用户空间卡片
			a.acfunOpenUser(d, acfunAuthor{ID: id, Name: strings.TrimSuffix(label, "的主页")})
		case typ == "2": // a video
			a.acfunPlay(d, acfun.Video{ID: id, Title: label})
		case typ == "1": // 用户空间
			a.acfunOpenUser(d, acfunAuthor{ID: id, Name: label})
		default: // article / 动态 / 其他
			a.acfunOpenArticle(d, acfun.UserDynamic{ID: id, Kind: 3})
		}
	}
}

// acfunArticleImage is one picture in the article body, scaled to its aspect;
// a GIF or an animated WebP plays in place.
func (a *app) acfunArticleImage(c *ui.Context, d *acfunApp, ar *acfunArticle, src string, i int) {
	var bmp *ui.Bitmap
	var player *ui.VideoPlayer
	if d.img != nil {
		bmp, player = d.img.getMotion("acfun-article:"+src, src, 900)
	}
	w, h := float32(720), float32(405)
	if bmp != nil {
		if bw, bh := bmp.Size(); bw > 0 && bh > 0 {
			h = w * float32(bh) / float32(bw)
			if h > 880 {
				h = 880
				w = h * float32(bw) / float32(bh)
			}
		}
	}
	btn := ui.ButtonBase(c.Key(fmt.Sprintf("acfun-article-img:%d", i))).Width(w).Height(h).Radius(8).
		Clip().FocusRing(false).Label(tl("查看大图"))
	btn.Children(func() {
		switch {
		case player != nil:
			ui.Video(c, player).Size(w, h)
		case bmp != nil:
			ui.Image(c, bmp).Absolute().Top(0).Left(0).Right(0).Bottom(0).Fit(ui.Contain)
		}
	})
	if btn.Clicked() {
		idx := 0
		for k, u := range ar.images {
			if u == src {
				idx = k
				break
			}
		}
		a.acfunOpenDynImages(d, ar.images, idx)
	}
}

// acfunOpenDynImages shows a 动态's pictures in the lightbox.
func (a *app) acfunOpenDynImages(d *acfunApp, urls []string, idx int) {
	if d == nil || d.img == nil || len(urls) == 0 {
		return
	}
	pics := make([]dy.CommentPic, 0, len(urls))
	for _, u := range urls {
		pics = append(pics, dy.CommentPic{Thumb: u, Origin: u})
	}
	a.picViewer.label = "查看动态图片"
	a.picViewer.saveTitle = "保存图片"
	a.picViewer.saveBase = "dynamic"
	a.openPicViewer(d.img, pics, idx)
}

// acfunUserFollows is the UP's 关注 or 粉丝 tab, one row per user.
func (a *app) acfunUserFollows(c *ui.Context, d *acfunApp, u *acfunUserPage, fans bool) {
	l, empty := &u.followingList, "TA 还没有关注任何人"
	if fans {
		l, empty = &u.fansList, "TA 还没有粉丝"
	}
	switch {
	case l.loading && len(l.items) == 0:
		ui.Column(c).Fill().Center().Children(func() {
			ui.Text(c, tl("载入中…")).FontSize(12.5).TextColor(pal.faint)
		})
	case l.err != "" && len(l.items) == 0:
		ui.Column(c).Fill().Center().Gap(8).Children(func() {
			ui.Text(c, tl(l.err)).FontSize(12).TextColor(pal.faint).MaxLines(3)
			if ui.Button(c.Key("acfun-follows-retry"), tl("重试")).Clicked() {
				a.acfunLoadUserFollows(d, fans, 1)
			}
		})
	case l.loaded && len(l.items) == 0:
		ui.Column(c).Fill().Center().Children(func() {
			ui.Text(c, tl(empty)).FontSize(12.5).TextColor(pal.faint)
		})
	default:
		l.list.KeepOffset = true
		ui.List(c.Key(fmt.Sprintf("acfun-user-follows:%v", fans)), &l.list, len(l.items)+1, func(i int) {
			if i >= len(l.items) {
				if l.hasMore && !l.loading && l.err == "" {
					a.acfunLoadUserFollows(d, fans, l.page+1)
				}
				ui.Row(c).Height(44).Center().Children(func() {
					text := ""
					switch {
					case l.loading:
						text = "载入中…"
					case !l.hasMore:
						text = "没有更多了"
					}
					if text != "" {
						ui.Text(c, tl(text)).FontSize(12).TextColor(pal.faint)
					}
				})
				return
			}
			b := l.items[i]
			row := ui.ButtonBase(c.Key(fmt.Sprintf("acfun-follow-row:%d", i))).FillWidth().Height(64).
				Row().AlignItems(ui.Center).Gap(12).FocusRing(false).Label(tl(b.Name))
			row.Children(func() {
				av := ui.Box(c).Width(40).Height(40).Radius(20).Clip().Background(pal.well)
				av.Children(func() {
					if d.img != nil {
						if bmp := d.img.getSized(b.Avatar, 80); bmp != nil {
							ui.Image(c, bmp).Absolute().Top(0).Left(0).Right(0).Bottom(0).Fit(ui.Cover)
						}
					}
				})
				ui.Column(c).Grow(1).Gap(3).Children(func() {
					ui.Text(c, tl(b.Name)).FontSize(13.5).FontWeight(boldWeight(600)).TextColor(pal.text).SingleLine()
					stats := ""
					for _, s := range []struct{ label, count string }{
						{"关注", b.Following}, {"粉丝", b.Fans}, {"投稿", b.Videos},
					} {
						if s.count == "" {
							continue
						}
						if stats != "" {
							stats += " · "
						}
						stats += s.label + " " + s.count
					}
					if stats != "" {
						ui.Text(c, tl(stats)).FontSize(11.5).TextColor(pal.faint).SingleLine()
					}
					if b.Bio != "" {
						ui.Text(c, tl(b.Bio)).FontSize(11.5).TextColor(pal.muted).SingleLine()
					}
				})
			})
			if row.Clicked() {
				a.acfunOpenUser(d, acfunAuthor{ID: b.ID, Name: b.Name, Avatar: b.Avatar, Fans: b.Fans})
			}
		}).Grow(1).Padding(6, 24, 12, 24)
	}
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
		ui.Text(c, tl(label)).FontSize(onOff(onDark, float32(12), float32(12.5))).FontWeight(boldWeight(600)).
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
	//
	// stepped makes the hand-off run once per episode: on the last episode
	// (or when the current item is not in the series) acfunStepTheater does
	// nothing and leaves finished set, so an unguarded post here would queue
	// another update every frame — a permanent repaint loop.
	if dp.finished && !dp.live && dp.autoNext && !dp.stepped && d.series != nil {
		dp.stepped = true
		a.post(func() {
			// The user may have opened another video before this ran.
			if d.player == dp {
				a.acfunStepTheater(d, 1)
			}
		})
	}

	ui.Column(c.Key("acfun-player")).Fill().Children(func() {
		watch := ui.Row(c.Key("acfun-watch")).Fill().AlignItems(ui.Stretch)
		watch.Children(func() {
			stage := ui.Box(c.Key("acfun-stage")).Grow(1).Clip().Background(ui.RGB(0, 0, 0))
			// The bar's fade state is shared with the collapsed rail's button.
			var barAlpha float32
			var wantControls bool
			// The quality and speed buttons' rects anchor their menus above them.
			var qualityRect, speedRect ui.Rect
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
				var hideIn time.Duration
				wantControls, hideIn = dp.hud.want(now, px, py, over, pinned)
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
								// The end card covers the picture and owns the
								// clicks; a tap on the bare backdrop does nothing.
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
					a.acfunEndScreen(c, d, dp, stageBounds)
				} else if dp.paused && dp.pl.vp != nil {
					ui.Column(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Center().PassThrough().Children(func() {
						ui.Icon(c, iconPlay).Size(60, 60).TextColor(white).Opacity(0.85)
					})
				}
				// The UP card moved to the rail's top when the video ends, so
				// the HUD's title and author step aside for the end card.
				if dp.err == "" && !dp.finished {
					// Title and author are part of the control HUD: they fade
					// with the bottom bar and take no clicks while hidden.
					ui.Column(c).Absolute().Left(24).Right(24).Top(18).PassThrough().
						Opacity(barAlpha).IgnoreInput(!wantControls).Children(func() {
						ui.Text(c, tl(dp.video.Title)).FontSize(14).FontWeight(boldWeight(600)).TextColor(white).SingleLine()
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
					if dp.live {
						a.acfunPlayerStats(c, d, dp)
					} else {
						// 播放/评论数与弹幕输入同一排，进度条在下方。
						ui.Row(c.Key("acfun-player-topline")).FillWidth().Height(40).PaddingX(12).Gap(8).
							AlignItems(ui.Center).Children(func() {
							a.acfunPlayerStats(c, d, dp)
							ui.Box(c).Grow(1)
							a.acfunDanmakuComposer(c, d)
							ui.Box(c).Grow(1)
						})
						ui.Row(c).Padding(2, 12, 0, 12).Children(func() {
							a.acfunProgress(c, dp, at, dur)
						})
						a.acfunPlayerIntro(c, d, dp)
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
								if acfunHudPillToggle(c, "acfun-ctrl-autonext", "连播", dp.autoNext) {
									dp.autoNext = !dp.autoNext
								}
							}
						}
						if len(dp.sources) > 0 {
							qLabel := dp.quality
							if qLabel == "" {
								qLabel = "清晰度"
							}
							qb := acfunHudPill(c, "acfun-ctrl-quality", qLabel, dp.qualityOpen)
							qualityRect = qb.Bounds()
							if qb.Clicked() {
								dp.qualityOpen = !dp.qualityOpen
								dp.speedOpen = false
							}
						}
						if !dp.live {
							sb := acfunHudPill(c, "acfun-ctrl-speed", fmt.Sprintf("%gx", a.playSpeed()), dp.speedOpen)
							speedRect = sb.Bounds()
							if sb.Clicked() {
								dp.speedOpen = !dp.speedOpen
								dp.qualityOpen = false
							}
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
						if !dp.live {
							action("acfun-ctrl-like", iconHeart, likes, onOff(dp.liked, pal.accent, white), dp.liked, func() { a.acfunToggleLike(d) })
							if dp.bangumiID != "" {
								followed := false
								for _, t := range a.acfunShows {
									if t.ID == dp.bangumiID {
										followed = true
										break
									}
								}
								action("acfun-ctrl-follow", iconStar, onOff(followed, "已追剧", "追剧"),
									onOff(followed, pal.accent, white), followed, func() { a.acfunToggleShow(d) })
							} else {
								action("acfun-ctrl-fav", iconStar, favs, onOff(dp.collected, pal.accent, white), dp.collected, func() { a.acfunToggleFavorite(d) })
							}
							action("acfun-ctrl-banana", iconBanana, bananas, onOff(dp.bananaed, pal.accent, white), dp.bananaed, func() { a.acfunThrowBanana(d) })
							inLater := false
							for _, v := range a.acfunLater {
								if v.ID == dp.video.ID {
									inLater = true
									break
								}
							}
							action("acfun-ctrl-later", onOff(inLater, iconLaterOn, iconLater), "", white, inLater, func() { a.acfunToggleLater(d) })
						}
						action("acfun-ctrl-share", iconShare, "", white, false, func() { a.acfunShare(d) })
						action("acfun-ctrl-report", iconFlag, "", white, false, func() { a.acfunReportPlayer(d) })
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
				// The HUD is drawn over the stage; remember how much of the
				// picture its bottom bar takes so the end card's centring
				// can subtract it.
				if h := controls.Bounds().H; h > 0 && (stageBounds.H <= 0 || h < stageBounds.H) {
					dp.controlsH = h
				}
				a.acfunStagePopovers(c, d, stageBounds, qualityRect, speedRect)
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

// acfunEndScreen replaces the picture once a video ends: the first six 为你推荐
// covers in a 3×2 grid, each playing on click. The UP's own card sits at the top
// of the rail, so it is not repeated here.
func (a *app) acfunEndScreen(c *ui.Context, d *acfunApp, dp *acfunPlayer, stage ui.Rect) {
	if dp.live {
		return
	}
	// 全屏 and 剧场 hide the rail, so 为你推荐 may not have been asked for yet.
	if len(d.related.items) == 0 && !d.related.loading && !d.related.loaded && d.related.err == "" {
		a.acfunLoadRelated(d, dp.video.ID)
	}
	// The bottom HUD (stats/composer row, progress, intro and transport row)
	// is drawn above the end card. Keep the header and the grid clear of it
	// and centre them in the remaining picture, so a short window does not
	// push the thumbnails down over the date/play/danmaku/comment line.
	controlsH := dp.controlsH
	if controlsH < 0 {
		controlsH = 0
	}
	over := ui.Column(c.Key("acfun-end")).Absolute().Top(0).Left(0).Right(0).Bottom(0).
		Background(ui.RGBA(0, 0, 0, 0.86)).Padding(16, 34, 16+controlsH, 34).Gap(12)
	items := d.related.items
	if len(items) > 6 {
		items = items[:6]
	}
	w := stage.W - 68
	if w <= 0 {
		w = 860
	}
	const gap = 14
	cellW := (w - 2*gap) / 3
	// The grid must also fit the picture's height left above the HUD: two rows
	// of a 16:9 cover plus the two title lines under it, inside the card's
	// padding and the header row.
	availH := stage.H - controlsH
	if stage.H > 0 && availH > 0 {
		byHeight := ((availH-32-34-12-gap)/2 - 36) * 16 / 9
		if byHeight < cellW {
			cellW = byHeight
		}
	}
	if cellW < 84 {
		cellW = 84
	}
	// The header and the grid are one block, centred in the picture: the action
	// row spans exactly the grid's width instead of the whole stage.
	gridW := cellW*3 + 2*gap
	over.Children(func() {
		ui.Column(c.Key("acfun-end-block")).FillWidth().Grow(1).AlignItems(ui.Center).
			Justify(ui.Center).Gap(12).Children(func() {
			ui.Row(c.Key("acfun-end-head")).Width(gridW).Height(34).Gap(16).AlignItems(ui.Center).Children(func() {
				ui.Text(c, tl("播放完毕")).FontSize(12.5).TextColor(ui.RGBA(255, 255, 255, 0.6)).SingleLine()
				ui.Box(c).Grow(1)
				a.acfunEndAction(c, "acfun-end-replay", iconPlay, "重播", false, func() { a.acfunOpenStream(d) })
				a.acfunEndAction(c, "acfun-end-like", iconHeart, "点赞", dp.liked, func() { a.acfunToggleLike(d) })
				a.acfunEndAction(c, "acfun-end-fav", iconStar, "收藏", dp.collected, func() { a.acfunToggleFavorite(d) })
				a.acfunEndAction(c, "acfun-end-banana", iconBanana, "投蕉", dp.bananaed, func() { a.acfunThrowBanana(d) })
				a.acfunEndAction(c, "acfun-end-share", iconShare, "分享", false, func() { a.acfunShare(d) })
			})
			if len(items) == 0 {
				ui.Text(c, tl(onOff(d.related.err != "", "加载推荐失败", "载入为你推荐中…"))).FontSize(12.5).
					TextColor(ui.RGBA(255, 255, 255, 0.5))
				return
			}
			ui.Column(c.Key("acfun-end-grid")).Width(gridW).Gap(gap).Children(func() {
				for row := 0; row < 2; row++ {
					ui.Row(c.Key(fmt.Sprintf("acfun-end-row:%d", row))).Width(gridW).Gap(gap).
						AlignItems(ui.Start).Children(func() {
						for col := 0; col < 3; col++ {
							i := row*3 + col
							if i >= len(items) {
								ui.Box(c).Width(cellW)
								continue
							}
							a.acfunEndThumb(c, d, items[i], cellW, i)
						}
					})
				}
			})
		})
	})
}

// acfunEndAction is one icon-over-label button of the end card's action row.
func (a *app) acfunEndAction(c *ui.Context, key string, icon *ui.SVG, label string, on bool, click func()) {
	b := ui.ButtonBase(c.Key(key)).Width(46).Gap(4).AlignItems(ui.Center).FocusRing(false).Label(tl(label))
	b.Children(func() {
		ui.Icon(c, icon).Size(18, 18).TextColor(onOff(on, pal.accent, onOff(b.Hovered(), white, ui.RGBA(255, 255, 255, 0.8))))
		ui.Text(c, tl(label)).FontSize(11).
			TextColor(onOff(on, pal.accent, onOff(b.Hovered(), white, ui.RGBA(255, 255, 255, 0.62)))).SingleLine()
	})
	if b.Clicked() {
		click()
	}
}

// acfunEndThumb is one 为你推荐 cover on the end card: its picture with the view
// and duration badges, then the title under it.
func (a *app) acfunEndThumb(c *ui.Context, d *acfunApp, v acfun.Video, w float32, i int) {
	b := ui.ButtonBase(c.Key(fmt.Sprintf("acfun-end-thumb:%d", i))).Width(w).Column().
		AlignItems(ui.Stretch).Justify(ui.Start).Gap(6).FocusRing(false).Label(tl(acfunTitleText(v.Title)))
	b.Children(func() {
		cover := ui.Box(c).AspectRatio(16.0 / 9.0).Radius(8).Clip().
			Background(ui.RGBA(255, 255, 255, 0.08))
		cover.Children(func() {
			if d.img != nil {
				if bmp := d.img.getSized(v.Cover, coverEdge); bmp != nil {
					ui.Image(c, bmp).Absolute().Top(0).Left(0).Right(0).Bottom(0).Fit(ui.Cover)
				}
			}
			if b.Hovered() {
				ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Background(ui.RGBA(255, 255, 255, 0.1))
			}
			if v.Views != "" {
				ui.Row(c).Absolute().Left(6).Bottom(6).Height(20).PaddingX(6).Radius(5).
					AlignItems(ui.Center).Background(ui.RGBA(0, 0, 0, 0.72)).Children(func() {
					ui.Text(c, tl(v.Views)).FontSize(10.5).FontWeight(boldWeight(600)).TextColor(white).SingleLine()
				})
			}
			if v.Duration > 0 {
				ui.Row(c).Absolute().Right(6).Bottom(6).Height(20).PaddingX(6).Radius(5).
					AlignItems(ui.Center).Background(ui.RGBA(0, 0, 0, 0.72)).Children(func() {
					ui.Text(c, tl(clockShort(v.Duration))).FontSize(10.5).FontWeight(boldWeight(600)).TextColor(white).SingleLine()
				})
			}
		})
		ui.Text(c, tl(acfunTitleText(v.Title))).FontSize(12.5).
			TextColor(onOff(b.Hovered(), white, ui.RGBA(255, 255, 255, 0.86))).MaxLines(2)
	})
	if b.Clicked() {
		a.acfunPlay(d, v)
	}
}

// acfunDanmakuComposer is the line under the controls where a bullet is written.
func (a *app) acfunDanmakuComposer(c *ui.Context, d *acfunApp) {
	dp := d.player
	if dp == nil {
		return
	}
	ui.Row(c.Key("acfun-dm-compose")).Height(40).Gap(8).AlignItems(ui.Center).Children(func() {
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
			ui.Text(c, tl("发送")).FontSize(12).FontWeight(boldWeight(600)).TextColor(onOff(ready, white, ui.RGBA(255, 255, 255, 0.5)))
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
// acfunStagePopovers draws the quality and speed menus above the buttons that
// opened them.
func (a *app) acfunStagePopovers(c *ui.Context, d *acfunApp, stage, qualityBtn, speedBtn ui.Rect) {
	dp := d.player
	if dp == nil || (!dp.qualityOpen && !dp.speedOpen) {
		return
	}
	// anchor turns a button's window rect into the menu's right and bottom
	// offsets inside the stage, keeping the panel on screen.
	anchor := func(btn ui.Rect, width, fallbackRight, fallbackBottom float32) (float32, float32) {
		if btn.W <= 0 || stage.W <= 0 {
			return fallbackRight, fallbackBottom
		}
		right := stage.W - (btn.X - stage.X + btn.W)
		bottom := stage.H - (btn.Y - stage.Y) + 6
		if right < 6 {
			right = 6
		}
		if right+width > stage.W-6 {
			right = stage.W - width - 6
		}
		if right < 0 {
			right = 0
		}
		return right, bottom
	}
	panel := func(key string, right, bottom, width float32) ui.Element {
		return ui.Column(c.Key(key)).Absolute().Right(right).Bottom(bottom).Width(width).Padding(6).Gap(3).Radius(10).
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
			ui.Text(c, tl(label)).FontSize(12.5).FontWeight(boldWeight(onOff(on, 600, 400))).TextColor(onOff(on, pal.accent, white)).SingleLine()
		})
		return b
	}
	if dp.qualityOpen {
		right, bottom := anchor(qualityBtn, 120, 150, 62)
		pop := panel("acfun-quality-pop", right, bottom, 120)
		pop.Children(func() {
			for i, src := range dp.sources {
				if opt(fmt.Sprintf("acfun-q:%d", i), src.Label, src.Label == dp.quality).Clicked() {
					a.acfunSetQuality(d, src.Label)
				}
			}
		})
	}
	if dp.speedOpen {
		right, bottom := anchor(speedBtn, 92, 110, 62)
		pop := panel("acfun-speed-pop", right, bottom, 92)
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

// acfunHudPill is the control bar's text pill, returning its element so the
// menu it opens can sit above it.
func acfunHudPill(c *ui.Context, key, label string, active bool) ui.Element {
	btn := ui.ButtonBase(c.Key(key)).Height(26).PaddingX(9).Radius(6).Center().FocusRing(false).Label(tl(label))
	bg := ui.RGBA(255, 255, 255, 0.12)
	if active {
		bg = pal.accent.Alpha(0.85)
	} else if btn.Hovered() {
		bg = ui.RGBA(255, 255, 255, 0.22)
	}
	btn.Background(bg).Children(func() {
		ui.Text(c, tl(label)).FontSize(12).FontWeight(boldWeight(600)).TextColor(white).SingleLine()
	})
	return btn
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

// acfunPlayerIntro shows the video's 简介 and 标签 under the danmaku composer,
// inside the control HUD so it fades with it.
func (a *app) acfunPlayerIntro(c *ui.Context, d *acfunApp, dp *acfunPlayer) {
	if dp == nil || (dp.desc == "" && len(dp.tags) == 0) {
		return
	}
	ui.Column(c.Key("acfun-player-intro")).FillWidth().Padding(2, 12, 2, 12).Gap(5).Children(func() {
		if dp.desc != "" {
			ui.Text(c, tl(dp.desc)).FontSize(12).TextColor(ui.RGBA(255, 255, 255, 0.75)).MaxLines(2)
		}
		if len(dp.tags) > 0 {
			ui.Row(c.Key("acfun-player-tags")).Gap(6).Wrap().Children(func() {
				for i, tag := range dp.tags {
					b := ui.ButtonBase(c.Key(fmt.Sprintf("acfun-player-tag:%d", i))).Height(22).PaddingX(9).Radius(11).
						FocusRing(false).Background(ui.RGBA(255, 255, 255, 0.14)).Cursor(ui.CursorPointer).Label(tl(tag))
					b.Children(func() {
						ui.Text(c, tl("#"+tag)).FontSize(11).TextColor(onOff(b.Hovered(), white, ui.RGBA(255, 255, 255, 0.85))).SingleLine()
					})
					if b.Clicked() {
						// A tag searches AcFun for itself, dropping the player but
						// keeping the window as it is (全屏 stays 全屏).
						a.acfunStopPlayer(d)
						a.acfunSearch(d, tag)
					}
				}
			})
		}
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
	ui.Row(c.Key("acfun-player-stats")).Height(18).Gap(14).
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
			ui.Text(c, rawStr(dm.Body)).Absolute().Left(x).Top(8 + float32(lane)*26).
				FontSize(16).FontWeight(boldWeight(600)).TextColor(danmakuColor(dm.Color)).SingleLine()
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
				ui.Text(c, tl(s.name)).FontSize(13).FontWeight(boldWeight(700)).TextColor(pal.strong).SingleLine()
				meta := "直播"
				if s.fans != "" {
					meta = "粉丝 " + s.fans
				}
				ui.Text(c, tl(meta)).FontSize(11).TextColor(pal.faint).SingleLine()
			})
			fb := ui.ButtonBase(c.Key("acfun-live-follow")).Height(26).PaddingX(10).Radius(13).Center().
				FocusRing(false).Label(tl("关注"))
			fb.Background(onOff(!s.following, pal.accent, pal.well)).Children(func() {
				ui.Text(c, tl(onOff(s.following, "已关注", "+ 关注"))).FontSize(11.5).FontWeight(boldWeight(600)).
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
					ui.Text(c, tl(tab)).FontSize(11.5).FontWeight(boldWeight(onOff(on, 700, 500))).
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
					FontSize(11).FontWeight(boldWeight(700)).
					TextColor(ui.Hex("#ffffff")).
					Background(ui.Hex("#4a90e2")).
					Padding(0, 5).Radius(5).
					SingleLine()
			}
			if m.MedalClub != "" {
				ui.Text(c, tl(m.MedalClub)).
					FontSize(10.5).FontWeight(boldWeight(600)).
					TextColor(ui.Hex("#ffffff")).
					Background(ui.Hex("#e74c3c")).
					Padding(0, 5).Radius(5).
					SingleLine()
			}
		}
		// Manager badge — small 房管 tag before the name.
		if m.Manager {
			ui.Text(c, tl("房管")).
				FontSize(10).FontWeight(boldWeight(700)).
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
			FontSize(12).FontWeight(boldWeight(kindWeight)).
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
		ui.Text(c, rawStr(m.Text)).
			FontSize(12.5).FontWeight(boldWeight(bodyWeight)).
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
					ui.Text(c, tl(circledNumber(u.MedalLevel))).FontSize(9.5).FontWeight(boldWeight(700)).
						TextColor(ui.Hex("#ffffff")).Background(ui.Hex("#4a90e2")).
						Padding(0, 4).Radius(4).SingleLine()
				}
				if u.MedalClub != "" {
					ui.Text(c, tl(u.MedalClub)).FontSize(9).FontWeight(boldWeight(600)).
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
			ui.Text(c, tl("发送")).FontSize(12).FontWeight(boldWeight(600)).TextColor(onOff(ready, white, pal.faint))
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
			for i, tab := range []string{"选集", "评论", "弹幕"} {
				label := tab
				if i == 0 && d.series != nil && len(d.series.episodes) > 0 {
					label = fmt.Sprintf("选集 %d", len(d.series.episodes))
				}
				if i == 1 && dp != nil && dp.commentCount > 0 {
					label = fmt.Sprintf("评论 %d", dp.commentCount)
				}
				if i == 2 && dp != nil {
					if n := acfunDanmakuCount(dp); n > 0 {
						label = fmt.Sprintf("弹幕 %d", n)
					}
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
					ui.Text(c, tl(label)).FontSize(13).FontWeight(boldWeight(onOff(on, 700, 500))).
						TextColor(onOff(on, pal.accent, pal.muted)).SingleLine()
				})
				if b.Clicked() {
					d.railTab = i
					switch i {
					case 1:
						a.acfunEnsureComments(d)
					case 2:
						a.acfunEnsureDanmaku(d)
					}
				}
			}
			if iconButton(c.Key("acfun-theater-rail-close"), iconNext, 12, pal.faint, "收起侧栏").Clicked() {
				dp.railClosed = true
			}
		})
		ui.Box(c).FillWidth().Height(1).Background(pal.hairline)
		switch d.railTab {
		case 1:
			a.acfunCommentsPane(c, d)
		case 2:
			a.acfunDanmakuPane(c, d)
		default:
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
				ui.Text(c, tl(text)).FontSize(12.5).FontWeight(boldWeight(onOff(on, 700, 500))).
					TextColor(onOff(on, pal.accent, pal.text)).SingleLine()
			})
			if b.Clicked() {
				a.acfunPlayTheater(d, s, ep)
			}
		}).Grow(1).Padding(4, 6, 12, 6)
	}
}

// acfunRailAuthor is the UP's card at the top of the rail: avatar, name, fans
// and 关注, so the player's own HUD need not repeat them.
func (a *app) acfunRailAuthor(c *ui.Context, d *acfunApp, dp *acfunPlayer) {
	if dp == nil || dp.live || dp.author.Name == "" {
		return
	}
	ui.Column(c.Key("acfun-rail-author")).Shrink(0).Children(func() {
		ui.Row(c).Padding(8, 10, 8, 10).Gap(9).AlignItems(ui.Center).Children(func() {
			av := ui.ButtonBase(c.Key("acfun-rail-avatar")).Width(34).Height(34).Radius(17).Clip().
				FocusRing(false).Background(pal.well).Label(tl(dp.author.Name))
			av.Children(func() {
				if d.img != nil {
					if bmp := d.img.getSized(dp.author.Avatar, 68); bmp != nil {
						ui.Image(c, bmp).Absolute().Top(0).Left(0).Right(0).Bottom(0).Fit(ui.Cover)
					}
				}
			})
			if av.Clicked() {
				a.acfunOpenUser(d, dp.author)
			}
			ui.Column(c.Key("acfun-rail-namecol")).Grow(1).MinWidth(0).Gap(2).Children(func() {
				name := ui.ButtonBase(c.Key("acfun-rail-name")).FocusRing(false).Justify(ui.Start).
					Cursor(ui.CursorPointer).Label(tl(dp.author.Name))
				name.Children(func() {
					ui.Text(c, tl(dp.author.Name)).FontSize(12.5).FontWeight(boldWeight(600)).
						TextColor(onOff(name.Hovered(), pal.accent, pal.strong)).SingleLine()
				})
				if name.Clicked() {
					a.acfunOpenUser(d, dp.author)
				}
				if dp.author.Fans != "" {
					ui.Text(c, tl(dp.author.Fans+" 粉丝")).FontSize(11).TextColor(pal.faint).SingleLine()
				}
			})
			a.acfunFollowButton(c, "acfun-rail-follow", dp.author, false)
		})
		// 鼓励 hands the UP a banana, as the site's end card offers; it gets a
		// line of its own so the rail's 320px does not squeeze the name.
		ui.Row(c.Key("acfun-rail-encourage-row")).Height(26).Padding(0, 10, 4, 10).AlignItems(ui.Center).Children(func() {
			enc := ui.ButtonBase(c.Key("acfun-rail-encourage")).Height(20).PaddingX(8).Radius(10).
				FocusRing(false).Label(tl("鼓励"))
			enc.Background(pal.searchTint).Border(1, pal.searchBorder).Children(func() {
				ui.Text(c, tl("鼓励")).FontSize(11).
					TextColor(onOff(enc.Hovered(), pal.accent, pal.muted)).SingleLine()
			})
			if enc.Clicked() {
				a.acfunThrowBanana(d)
			}
			ui.Text(c, tl("送一根香蕉给 UP 主")).FontSize(10.5).TextColor(pal.faint).SingleLine()
		})
		ui.Box(c).FillWidth().Height(1).Background(pal.hairline)
	})
}

// acfunRelatedPane draws the rail beside the player: AcFun's 为你推荐 and the
// video's comments, split by tabs.
func (a *app) acfunRelatedPane(c *ui.Context, d *acfunApp) {
	const sideW float32 = 320
	ui.Column(c.Key("acfun-related")).Width(sideW).MinHeight(0).Clip().
		Background(pal.raised).Border(1, pal.cardBorder).Radius(12).Children(func() {
		a.acfunRailAuthor(c, d, d.player)
		ui.Row(c.Key("acfun-rail-tabs")).Height(44).PaddingX(10).Gap(6).AlignItems(ui.Center).Children(func() {
			dp := d.player
			for i, tab := range []string{"为你推荐", "评论", "弹幕"} {
				label := tab
				if i == 1 && dp != nil && dp.commentCount > 0 {
					label = fmt.Sprintf("评论 %d", dp.commentCount)
				}
				if i == 2 && dp != nil {
					if n := acfunDanmakuCount(dp); n > 0 {
						label = fmt.Sprintf("弹幕 %d", n)
					}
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
					ui.Text(c, tl(label)).FontSize(13).FontWeight(boldWeight(onOff(on, 700, 500))).
						TextColor(onOff(on, pal.accent, pal.muted)).SingleLine()
				})
				if b.Clicked() {
					d.railTab = i
					switch i {
					case 1:
						a.acfunEnsureComments(d)
					case 2:
						a.acfunEnsureDanmaku(d)
					}
				}
			}
			if iconButton(c.Key("acfun-rail-close"), iconNext, 12, pal.faint, "收起侧栏").Clicked() {
				dp.railClosed = true
			}
		})
		ui.Box(c).FillWidth().Height(1).Background(pal.hairline)
		switch d.railTab {
		case 1:
			a.acfunCommentsPane(c, d)
		case 2:
			a.acfunDanmakuPane(c, d)
		default:
			a.acfunRecommendPane(c, d, sideW)
		}
	})
}

// acfunTitleText drops the invisible characters AcFun titles sometimes trail,
// like "sweetie  fox️️️" whose variation selectors no font draws, so they came
// out as hollow boxes after the text. Emoji themselves stay: the system's
// emoji font draws them.
func acfunTitleText(s string) string {
	clean := true
	for _, r := range s {
		if acfunInvisible(r) {
			clean = false
			break
		}
	}
	if clean {
		return s
	}
	var b strings.Builder
	for _, r := range s {
		if acfunInvisible(r) {
			continue
		}
		b.WriteRune(r)
	}
	if out := strings.TrimSpace(b.String()); out != "" {
		return out
	}
	return s
}

// acfunInvisible tells variation selectors, joiners and bidi marks, which take
// no room of their own and which fonts draw as a missing glyph.
func acfunInvisible(r rune) bool {
	switch r {
	case 0xFE0E, 0xFE0F, 0xFEFF, // variation selectors, byte order mark
		0x200B, 0x200C, 0x200D, 0x200E, 0x200F, // zero-width and marks
		0x202A, 0x202B, 0x202C, 0x202D, 0x202E, // bidi embeddings
		0x2060, 0x2061, 0x2062, 0x2063, 0x2064, // invisible operators
		0x2066, 0x2067, 0x2068, 0x2069: // bidi isolates
		return true
	}
	return false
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
					// A no-break space keeps the dot with the name instead of
					// letting it start the wrapped line.
					sub += "\u00a0· "
				}
				sub += v.Views
			}
			clicked := a.sideRow(c, "acfun-rel:"+v.ID, acfunTitleText(v.Title), v.Cover != "", bmp,
				clockShort(v.Duration), 0, sideW, false, func() {
					if sub != "" {
						// A long UP name plus its 播放数 wraps rather than
						// truncating at the rail's edge.
						ui.Text(c, tl(sub)).FontSize(12).TextColor(pal.faint).LineHeight(1.35).MaxLines(2)
					}
				}).Clicked()
			if clicked {
				a.acfunPlay(d, v)
			}
		}).Grow(1).Padding(4, 6, 12, 6)
	}
}

// acfunDanmakuPane is the rail's 弹幕 tab: every bullet with its timecode,
// newest ordering by time; clicking one seeks the picture to that moment.
func (a *app) acfunDanmakuPane(c *ui.Context, d *acfunApp) {
	dp := d.player
	if dp == nil {
		return
	}
	dm := &dp.danmaku
	// Opening the tab loads the list, even with the overlay switched off.
	if !dm.loaded && !dm.loading && dm.err == "" {
		a.acfunEnsureDanmaku(d)
	}
	switch {
	case dm.err != "" && len(dm.items) == 0:
		ui.Column(c.Key("acfun-dm-col")).Grow(1).Center().Gap(8).Padding(0, 14).Children(func() {
			ui.Text(c, tl(dm.err)).FontSize(12).TextColor(pal.faint).MaxLines(3).TextAlign(ui.Center)
			if ui.Button(c.Key("acfun-dm-retry"), tl("重试")).Clicked() {
				a.acfunLoadDanmaku(d, dp, dm.videoID)
			}
		})
	case dm.loading && len(dm.items) == 0:
		ui.Column(c.Key("acfun-dm-col")).Grow(1).Center().Children(func() {
			ui.Text(c, tl("弹幕加载中…")).FontSize(12.5).TextColor(pal.faint)
		})
	case !dm.loaded && len(dm.items) == 0:
		ui.Column(c.Key("acfun-dm-col")).Grow(1).Center().Children(func() {
			ui.Text(c, tl("弹幕加载中…")).FontSize(12.5).TextColor(pal.faint)
		})
	case len(dm.items) == 0:
		ui.Column(c.Key("acfun-dm-col")).Grow(1).Center().Children(func() {
			ui.Text(c, tl("暂无弹幕")).FontSize(12.5).TextColor(pal.faint)
		})
	default:
		items := dm.ordered()
		dm.list.KeepOffset = true
		ui.List(c.Key("acfun-dm-list"), &dm.list, len(items), func(i int) {
			if i >= len(items) {
				return
			}
			dmItem := items[i]
			at := biliClock(dmItem.Position)
			b := ui.ButtonBase(c.Key(fmt.Sprintf("acfun-dm:%d:%d", dmItem.ID, i))).
				FillWidth().Height(28).PaddingX(10).Gap(8).Row().AlignItems(ui.Center).
				FocusRing(false).Label(tl(at + " " + dmItem.Body))
			if b.Hovered() {
				b.Background(pal.hover)
			}
			b.Children(func() {
				ui.Text(c, tl(at)).FontSize(11).TextColor(pal.accent).Width(42).SingleLine().Shrink(0)
				ui.Text(c, tl(dmItem.Body)).FontSize(12).TextColor(danmakuColor(dmItem.Color)).
					SingleLine().Grow(1).MinWidth(0)
			})
			if b.Clicked() {
				a.acfunJumpToDanmaku(d, dmItem.Position)
			}
		}).Grow(1).Padding(4, 4, 12, 4)
	}
}

// ordered returns the bullets sorted by timecode, so the rail reads like the
// video's timeline even when the API returns another order. The result is
// cached until the list changes: this runs inside the frame, every frame.
func (dm *acfunDanmaku) ordered() []acfun.Danmaku {
	if dm.order == nil {
		out := append([]acfun.Danmaku(nil), dm.items...)
		sort.SliceStable(out, func(i, j int) bool { return out[i].Position < out[j].Position })
		dm.order = out
	}
	return dm.order
}

// acfunCommentsPane is the 视频评论 tab of the rail.
func (a *app) acfunCommentsPane(c *ui.Context, d *acfunApp) {
	dp := d.player
	if dp == nil {
		return
	}
	a.acfunEnsureEmotions(d)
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
	ui.Column(c.Key("acfun-comment-compose-box")).FillWidth().Children(func() {
		a.acfunReplyBanner(c, d, &dp.comments, func() {
			dp.commentDraft = ""
		})
		ui.Row(c.Key("acfun-comment-compose")).FillWidth().Height(46).Padding(8, 10, 8, 10).Gap(8).
			AlignItems(ui.Center).Border(1, pal.hairline).Children(func() {
			in := ui.TextInputBase(c.Key("acfun-comment-input"), &dp.commentDraft).Grow(1).MinWidth(0).Height(30).
				Placeholder(tl(acfunCommentPlaceholder(&dp.comments))).PlaceholderColor(pal.faint).TextColor(pal.strong).
				FontSize(12.5).Label(tl("评论内容"))
			if in.Submitted() {
				a.acfunSubmitComment(d)
			}
			ready := strings.TrimSpace(dp.commentDraft) != ""
			b := ui.ButtonBase(c.Key("acfun-comment-send")).Height(30).PaddingX(12).Radius(8).Center().
				FocusRing(false).Label(tl("发送评论"))
			b.Background(onOff(ready, pal.accent, pal.well)).Children(func() {
				ui.Text(c, tl("发送")).FontSize(12).FontWeight(boldWeight(600)).TextColor(onOff(ready, white, pal.faint))
			})
			if b.Clicked() {
				a.acfunSubmitComment(d)
			}
		})
	})
}

// acfunCommentPlaceholder is the composer's hint, which names the comment
// being answered while a reply is pending.
func acfunCommentPlaceholder(list *acfunComments) string {
	if list != nil && list.replyTo != 0 && list.replyToUser != "" {
		return "回复 @" + list.replyToUser
	}
	return "发一条评论吧"
}

// acfunReplyBanner shows who the next comment answers, with a way out.
func (a *app) acfunReplyBanner(c *ui.Context, d *acfunApp, list *acfunComments, clearDraft func()) {
	if list == nil || list.replyTo == 0 {
		return
	}
	ui.Row(c.Key("acfun-comment-reply-banner")).FillWidth().Height(30).PaddingX(12).Gap(8).
		AlignItems(ui.Center).Background(pal.accent.Alpha(0.08)).Children(func() {
		ui.Text(c, tl("回复 @"+list.replyToUser)).FontSize(11.5).TextColor(pal.accent).SingleLine().Grow(1).Shrink(1).MinWidth(0)
		if ui.Button(c.Key("acfun-comment-reply-cancel"), tl("取消回复")).Clicked() {
			a.acfunCancelReply(list)
			if clearDraft != nil {
				clearDraft()
			}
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
			a.acfunCommentRow(c, d, &cm.items[i], cm)
		}).Grow(1)
	}
}

func (a *app) acfunCommentRow(c *ui.Context, d *acfunApp, cm *acfun.Comment, list *acfunComments) {
	sourceID, sourceType := "", ""
	if list != nil {
		sourceID, sourceType = list.sourceID, list.sourceType
	}
	ui.Column(c.Key(fmt.Sprintf("acfun-comment:%d", cm.ID))).FillWidth().Padding(10, 12, 10, 12).Gap(5).Children(func() {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			who := ui.ButtonBase(c.Key(fmt.Sprintf("acfun-comment-user:%d", cm.ID))).Height(22).Padding(0).Gap(8).
				FocusRing(false).Cursor(ui.CursorPointer).Label(rawStr(cm.User))
			who.Children(func() {
				av := ui.Box(c).Width(22).Height(22).Radius(11).Clip().Background(pal.well)
				av.Children(func() {
					if d.img != nil {
						if bmp := d.img.getSized(cm.Avatar, 44); bmp != nil {
							ui.Image(c, bmp).Absolute().Top(0).Left(0).Right(0).Bottom(0).Fit(ui.Cover)
						}
					}
				})
				ui.Text(c, rawStr(cm.User)).FontSize(12).FontWeight(boldWeight(600)).TextColor(pal.muted).SingleLine().Shrink(1)
				if cm.IsUp {
					ui.Text(c, "UP").FontSize(9.5).FontWeight(boldWeight(700)).TextColor(pal.accent).
						Padding(2, 4).Radius(4).Background(pal.accent.Alpha(0.12))
				}
			})
			if who.Clicked() && cm.UserID != "" {
				a.acfunOpenUser(d, acfunAuthor{ID: cm.UserID, Name: cm.User})
			}
			ui.Box(c).Grow(1)
			if cm.IPLocation != "" {
				ui.Text(c, tl(cm.IPLocation)).FontSize(11).TextColor(pal.faint).SingleLine()
				ui.Text(c, " · ").FontSize(11).TextColor(pal.faint).SingleLine()
			}
			ui.Text(c, tl(cm.Date)).FontSize(11).TextColor(pal.faint).SingleLine()
		})
		a.acfunRichText(c, d, cm.Text, 12.5, 4)
		a.acfunCommentActions(c, d, cm, list, fmt.Sprintf("acfun-comment-act:%d", cm.ID))
		if cm.ReplyCount > 0 {
			if d.commentReplies == nil {
				d.commentReplies = map[int64]*acfunCommentReplies{}
			}
			st := d.commentReplies[cm.ID]
			if st == nil {
				st = &acfunCommentReplies{}
				d.commentReplies[cm.ID] = st
			}
			if !st.open {
				if ui.Button(c.Key(fmt.Sprintf("acfun-comment-open-replies:%d", cm.ID)),
					tl(fmt.Sprintf("查看 %d 条回复", cm.ReplyCount))).Clicked() {
					st.open = true
					if !st.loaded && !st.loading {
						a.acfunLoadCommentReplies(d, sourceID, sourceType, cm.ID, 1)
					}
				}
			} else {
				ui.Column(c.Key(fmt.Sprintf("acfun-comment-replies:%d", cm.ID))).FillWidth().Gap(4).
					Padding(0, 0, 2, 22).Children(func() {
					for i := range st.items {
						a.acfunCommentReplyRow(c, d, &st.items[i], cm.ID, list)
					}
					if st.loading {
						ui.Text(c, tl("载入回复中…")).FontSize(11.5).TextColor(pal.faint).SingleLine()
					} else if st.err != "" {
						ui.Text(c, tl(st.err)).FontSize(11.5).TextColor(pal.accent).MaxLines(2)
					} else if st.hasMore {
						if ui.Button(c.Key(fmt.Sprintf("acfun-comment-more-replies:%d", cm.ID)),
							tl("查看更多回复")).Clicked() {
							a.acfunLoadCommentReplies(d, sourceID, sourceType, cm.ID, st.page+1)
						}
					}
					if ui.Button(c.Key(fmt.Sprintf("acfun-comment-fold-replies:%d", cm.ID)),
						tl("收起回复")).Clicked() {
						st.open = false
					}
				})
			}
		}
	})
}

// acfunCommentReplyRow is one reply under a root comment; a reply to another
// reply is indented one step further, as on AcFun's page.
func (a *app) acfunCommentReplyRow(c *ui.Context, d *acfunApp, cm *acfun.Comment, rootID int64, list *acfunComments) {
	indent := float32(0)
	if cm.ReplyToID != 0 && cm.ReplyToID != rootID {
		indent = 18
	}
	ui.Row(c.Key(fmt.Sprintf("acfun-reply:%d", cm.ID))).FillWidth().Gap(6).AlignItems(ui.Start).
		Padding(0, 0, 0, indent).Children(func() {
		av := ui.Box(c).Width(18).Height(18).Radius(9).Clip().Background(pal.well)
		av.Children(func() {
			if d.img != nil {
				if bmp := d.img.getSized(cm.Avatar, 36); bmp != nil {
					ui.Image(c, bmp).Absolute().Top(0).Left(0).Right(0).Bottom(0).Fit(ui.Cover)
				}
			}
		})
		ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				who := ui.ButtonBase(c.Key(fmt.Sprintf("acfun-reply-user:%d", cm.ID))).Height(18).Padding(0).
					FocusRing(false).Label(rawStr(cm.User))
				who.Children(func() {
					ui.Text(c, rawStr(cm.User)).FontSize(11.5).FontWeight(boldWeight(600)).TextColor(pal.muted).SingleLine()
				})
				if who.Clicked() && cm.UserID != "" {
					a.acfunOpenUser(d, acfunAuthor{ID: cm.UserID, Name: cm.User})
				}
				if cm.ReplyTo != "" {
					reply := tl("回复") + " @" + tl(cm.ReplyTo)
					ui.Text(c, tl(reply)).FontSize(11).TextColor(pal.faint).SingleLine().Shrink(1)
				}
				if cm.IsUp {
					ui.Text(c, "UP").FontSize(9).FontWeight(boldWeight(700)).TextColor(pal.accent).
						Padding(2, 4).Radius(4).Background(pal.accent.Alpha(0.12))
				}
				ui.Box(c).Grow(1)
				if cm.IPLocation != "" {
					ui.Text(c, tl(cm.IPLocation)).FontSize(10.5).TextColor(pal.faint).SingleLine()
					ui.Text(c, " · ").FontSize(10.5).TextColor(pal.faint).SingleLine()
				}
				ui.Text(c, tl(cm.Date)).FontSize(10.5).TextColor(pal.faint).SingleLine()
			})
			a.acfunRichText(c, d, cm.Text, 12, 3)
			a.acfunCommentActions(c, d, cm, list, fmt.Sprintf("acfun-reply-act:%d", cm.ID))
		})
	})
}

// acfunCommentActions is a comment's 赞 / 回复 / 举报 line.
func (a *app) acfunCommentActions(c *ui.Context, d *acfunApp, cm *acfun.Comment, list *acfunComments, keyPrefix string) {
	if cm == nil || list == nil {
		return
	}
	ui.Row(c.Key(keyPrefix)).Gap(14).AlignItems(ui.Center).Children(func() {
		link := func(key, label string, on bool) bool {
			b := ui.ButtonBase(c.Key(key)).Height(20).Padding(0).FocusRing(false).
				Cursor(ui.CursorPointer).Label(tl(label))
			b.Children(func() {
				col := onOff(on, pal.accent, pal.faint)
				if b.Hovered() {
					col = pal.accent
				}
				ui.Text(c, tl(label)).FontSize(11).TextColor(col).SingleLine()
			})
			return b.Clicked()
		}
		likeLabel := "赞"
		if cm.Likes > 0 {
			likeLabel = fmt.Sprintf("赞 %d", cm.Likes)
		}
		if link(keyPrefix+"-like", likeLabel, cm.Liked) {
			a.acfunToggleCommentLike(d, cm, list.sourceID, list.sourceType)
		}
		if link(keyPrefix+"-reply", "回复", false) {
			a.acfunReplyToComment(d, *cm, list)
		}
		if link(keyPrefix+"-report", "举报", false) {
			a.acfunOpenWebPage(d, "举报评论", acfunCommentReportURL(*cm, acfunCommentsPageURL(d, list)))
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

// acfunHudPillToggle is the HUD text pill that reports whether it was clicked.
func acfunHudPillToggle(c *ui.Context, key, label string, active bool) bool {
	btn := ui.ButtonBase(c.Key(key)).Height(26).PaddingX(9).Radius(6).Center().FocusRing(false).Label(tl(label))
	bg := ui.RGBA(255, 255, 255, 0.12)
	if active {
		bg = pal.accent.Alpha(0.85)
	} else if btn.Hovered() {
		bg = ui.RGBA(255, 255, 255, 0.22)
	}
	btn.Background(bg).Children(func() {
		ui.Text(c, tl(label)).FontSize(12).FontWeight(boldWeight(600)).TextColor(white).SingleLine()
	})
	return btn.Clicked()
}

// acfunDockCatalog is the built-in MyAcFun mode's sidebar, on the shared dock
// catalog so it can be ordered and hidden like the other modes (#1540).
func acfunDockCatalog() *dockCatalog {
	return newDockCatalog([]dockSpec{
		dockSpecHist,
		{id: "home", icon: iconCompass, label: "首页", isPage: true},
		{id: "hot", icon: iconDrama, label: "热门", isPage: true},
		{id: "feed", icon: iconFriends, label: "动态", isPage: true},
		{id: "live", icon: iconLive, label: "直播", isPage: true},
		{id: "theater", icon: iconGrid, label: "剧场", isPage: true},
		{id: "monkey", icon: iconSpark, label: "猴子推荐", isPage: true},
		{id: "mine", icon: iconUser, label: "我的", isPage: true},
		{id: "search", icon: iconSearch, label: "搜索", isPage: true},
	})
}

func (a *app) acfunDockState(d *acfunApp) func(dockSpec) dockState {
	allTab := acfunTabPeriod(d) == acfun.RankAll
	title := !d.searching && !d.historyOpen && !d.feedOpen && d.section == 0
	return func(sp dockSpec) dockState {
		switch sp.id {
		case "home":
			return dockState{on: title && allTab, click: func() {
				a.acfunSetSection(d, 0)
				a.acfunSetTab(d, acfunTabIndex(acfun.RankAll))
			}}
		case "hot":
			return dockState{on: title && !allTab, click: func() { a.acfunOpenHot(d) }}
		case "feed":
			return dockState{on: !d.searching && d.feedOpen, click: func() { a.acfunOpenFeed(d) }}
		case "live":
			return dockState{on: title && d.section == 1, click: func() { a.acfunSetSection(d, 1) }}
		case "theater":
			return dockState{on: title && d.section == 3, click: func() { a.acfunSetSection(d, 3) }}
		case "monkey":
			return dockState{on: title && d.section == 2, click: func() { a.acfunSetSection(d, 2) }}
		case "mine":
			return dockState{on: !d.searching && d.historyOpen, click: func() { a.acfunOpenMine(d, 0) }}
		case "search":
			return dockState{on: d.searching, click: func() {
				a.acfunStopPlayer(d)
				d.user = nil
				d.focusSearch = true
			}}
		}
		return dockState{}
	}
}
