package app

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"douyin/internal/shortdrama"
)

// dramaView renders one short-drama mode: the brand or back button and search
// field on top, then the catalog, a series' episodes, or the player.
func (a *app) dramaView(c *ui.Context, d *dramaApp) {
	if d == nil {
		return
	}
	if d.img != nil {
		defer d.img.sweep()
	}
	a.dramaEnsureLoaded(d)

	_, winH := c.Size()
	ui.Box(c.Key("drama-root")).Fill().Children(func() {
		a.mainVideo.background(c, pal.bg)
		a.modeDock(c, "drama-dock", winH, []modeDockItem{
			{key: "browse", icon: iconSpark, label: "推荐", active: d.player == nil && d.detailID == "" && !d.searching},
			{key: "search", icon: iconSearch, label: "搜索", active: d.searching},
		}, func(key string) {
			switch key {
			case "browse":
				a.dramaClosePlayer(d)
				d.searching = false
				d.detailID, d.detail, d.detailErr = "", nil, ""
				d.detailGen++
			case "search":
				a.dramaClosePlayer(d)
				d.detailID, d.detail, d.detailErr = "", nil, ""
				d.detailGen++
				d.focusSearch = true
			}
		})
		a.topRight(c)
		ui.Row(c.Key("drama-main-row")).Fill().AlignItems(ui.Stretch).Children(func() {
			ui.Column(c.Key("drama-main")).Grow(1).Children(func() {
				a.dramaTopBar(c, d)
				ui.Column(c.Key("drama-body")).Grow(1).PaddingStart(contentLeft).Children(func() {
					switch {
					case d.player != nil:
						a.dramaPlayerView(c, d)
					case d.detailID != "":
						a.dramaDetailView(c, d)
					default:
						a.dramaListView(c, d)
					}
				})
			})
		})
	})
}

func (a *app) dramaTopBar(c *ui.Context, d *dramaApp) {
	ui.Row(c.Key("drama-topbar")).Height(topBarHeight).Padding(0, 8, 0, brandBarLeft()).Gap(4).AlignItems(ui.Center).DragWindow().Children(func() {
		a.topLeft(c, "drama-top-left", func() {
			if a.dramaCanBack(d) {
				if iconButton(c.Key("drama-back"), iconBack, 18, pal.muted, "返回").Clicked() {
					a.dramaBack(d)
				}
				ui.Text(c, a.dramaTitle(d)).FontSize(15).FontWeight(600).TextColor(pal.text).SingleLine().Shrink(1).MinWidth(0).MaxWidth(220)
				return
			}
			a.brandSwitcher(c)
		})

		left, fieldW := a.searchField(c)
		field := ui.Row(c.Key("drama-search-field")).Absolute().Top(10).Left(left).Width(fieldW).Height(36).Radius(12).PaddingStart(14).
			AlignItems(ui.Center).Background(pal.searchTint).Shadow(0, 6, 18, -8, pal.searchShadow)
		if c.Focused(d.searchBox) {
			field.Border(1, pal.focusBorder)
		} else {
			field.Border(1, pal.searchBorder)
		}
		field.Children(func() {
			in := ui.TextInputBase(c.Key("drama-search"), &a.query).Bind(&d.searchBox).Grow(1).
				Placeholder(d.placeholder).FontSize(13.5).Label("搜索")
			if d.focusSearch {
				in.Focus()
				d.focusSearch = false
			}
			if in.Submitted() {
				a.dramaSearch(d, a.query)
			}
			if a.query != "" {
				if iconButton(c.Key("drama-search-clear"), iconClose, 12, pal.muted, "清空搜索").Clicked() {
					a.query = ""
				}
			}
			ui.Box(c).Width(1).Height(16).Background(pal.hairline)
			if searchButton(c, "drama-go", fieldW).Clicked() {
				a.dramaSearch(d, a.query)
			}
		})
	})
}

func (a *app) dramaListView(c *ui.Context, d *dramaApp) {
	ui.Column(c.Key("drama-list")).Fill().Children(func() {
		if !d.searching {
			a.dramaGenresRow(c, d)
		}
		l := &d.home
		more := func() { a.dramaLoadHome(d, l.page+1) }
		first := func() { a.dramaLoadHome(d, 1) }
		if d.searching {
			l = &d.search
			more = func() { a.dramaLoadSearch(d, l.page+1) }
			first = func() { a.dramaLoadSearch(d, 1) }
		}
		a.dramaGrid(c, d, l, more, first)
	})
}

func (a *app) dramaGenresRow(c *ui.Context, d *dramaApp) {
	ui.ScrollHorizontal(c.Key("drama-genres")).Height(40+barGutter).Padding(0, 24, barGutter, 24).Gap(22).AlignItems(ui.Center).Children(func() {
		if dramaTab(c, "drama-genre:all", "全部", d.genre == "") {
			a.dramaSetGenre(d, "")
		}
		for _, g := range d.genres {
			if dramaTab(c, "drama-genre:"+g.Slug, g.Label, d.genre == g.Slug) {
				a.dramaSetGenre(d, g.Slug)
			}
		}
	})
}

// dramaTab is Douyin's category tab: the name, marked by a short accent bar.
func dramaTab(c *ui.Context, key, label string, active bool) bool {
	b := ui.ButtonBase(c.Key(key)).Column().Gap(5).AlignItems(ui.Center).FocusRing(false).Label(label)
	b.Children(func() {
		color := pal.muted
		switch {
		case active:
			color = pal.strong
		case b.Hovered():
			color = pal.text
		}
		weight := 500
		if active {
			weight = 700
		}
		ui.Text(c, label).FontSize(15).FontWeight(weight).TextColor(color).SingleLine()
		bar := ui.Box(c).Width(16).Height(3).Radius(2)
		if active {
			bar.Background(pal.accent)
		}
	})
	return b.Clicked()
}

func (a *app) dramaGrid(c *ui.Context, d *dramaApp, l *dramaList, more, retry func()) {
	w, _ := c.Size()
	inner := max(320, w-contentLeft-24-barGutter-16)
	cols := max(3, int((inner+16)/(180+16)))
	nRows := 0
	if len(l.items) > 0 {
		nRows = (len(l.items) + cols - 1) / cols
	}
	totalRows := nRows + 1
	l.list.KeepOffset = true
	l.list.Key = func(row int) any {
		if row == nRows {
			return "foot"
		}
		return row
	}
	gridKey := "browse"
	if d.searching {
		gridKey = "search:" + d.searchQuery
	}
	ui.List(c.Key(fmt.Sprintf("drama-grid:%d:%s", d.mode, gridKey)), &l.list, totalRows, func(row int) {
		if row >= nRows-2 && l.hasMore && !l.loading && l.err == "" && nRows > 0 {
			more()
		}
		if row == nRows {
			ui.Column(c.Key("drama-grid-foot")).Padding(24, 0, 32, 0).AlignItems(ui.Center).Gap(8).Children(func() {
				text := ""
				switch {
				case l.err != "":
					text = l.err
				case l.loading:
					text = "载入中…"
				case l.loaded && len(l.items) == 0:
					text = "没有找到相关短剧"
				case l.loaded && !l.hasMore:
					text = "没有更多了"
				}
				if text != "" {
					ui.Text(c, text).FontSize(12.5).TextColor(onOff(l.err != "", pal.accent, pal.faint)).MaxLines(2)
				}
				if l.err != "" {
					if ui.Button(c.Key("drama-grid-retry"), "重试").Clicked() {
						retry()
					}
				}
			})
			return
		}
		start := row * cols
		ui.Row(c).Padding(0, barGutter, 26, 24).Gap(16).AlignItems(ui.Start).Children(func() {
			for j := range cols {
				idx := start + j
				if idx < len(l.items) {
					a.dramaCard(c.Key(fmt.Sprintf("%d:%s", idx, l.items[idx].ID)), d, l.items[idx]).Grow(1).Basis(0).MinWidth(0)
				} else {
					ui.Box(c).Grow(1).Basis(0).MinWidth(0)
				}
			}
		})
	}).Grow(1).Padding(4, 0, 0, 0)
}

func (a *app) dramaCard(c *ui.Context, d *dramaApp, s shortdrama.Series) ui.Element {
	b := ui.ButtonBase(c).Column().AlignItems(ui.Stretch).Justify(ui.Start).Gap(8).FocusRing(false).Label(s.Title)
	b.Children(func() {
		cover := ui.Box(c).AspectRatio(3.0 / 4.0).Radius(10).Clip().Background(pal.well)
		cover.Children(func() {
			if d.img != nil {
				if bmp := d.img.getSized(s.Cover, coverEdge); bmp != nil {
					ui.Image(c, bmp).Absolute().Top(0).Left(0).Right(0).Bottom(0).Fit(ui.Cover).Transition(coverFade)
				}
			}
			if b.Hovered() {
				ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Background(ui.RGBA(255, 255, 255, 0.06))
			}
			if s.Count > 0 {
				ui.Row(c).Absolute().Left(0).Right(0).Bottom(0).Padding(22, 8, 7, 8).
					Gradient(ui.RGBA(0, 0, 0, 0), ui.RGBA(0, 0, 0, 0.72), 180).Children(func() {
					ui.Text(c, fmt.Sprintf("全 %d 集", s.Count)).FontSize(11).FontWeight(600).TextColor(white).SingleLine()
				})
			}
		})
		title := ui.Text(c, s.Title).FontSize(14).TextColor(pal.text).MaxLines(2)
		if b.Hovered() {
			title.TextColor(pal.strong)
		}
		if sub := strings.Join(s.Tags[:min(2, len(s.Tags))], " · "); sub != "" {
			ui.Text(c, sub).FontSize(12).TextColor(pal.faint).SingleLine()
		}
	})
	if b.Clicked() {
		a.dramaOpenDetail(d, s.ID)
	}
	return b
}

func (a *app) dramaDetailView(c *ui.Context, d *dramaApp) {
	ui.Scroll(c.Key("drama-detail:"+d.detailID)).Grow(1).Padding(8, 24+barGutter, 28, 24).Gap(20).Children(func() {
		switch {
		case d.detailErr != "":
			ui.Column(c).Padding(24).Gap(10).Center().Children(func() {
				ui.Text(c, d.detailErr).FontSize(13).TextColor(pal.accent).MaxLines(3).TextAlign(ui.Center)
				if ui.Button(c.Key("drama-detail-retry"), "重试").Clicked() {
					a.dramaOpenDetail(d, d.detailID)
				}
			})
			return
		case d.detail == nil:
			ui.Text(c, "载入中…").FontSize(13).TextColor(pal.faint)
			return
		}

		det := d.detail
		ui.Row(c.Key("drama-detail-header")).FillWidth().Padding(20).Gap(22).Radius(16).AlignItems(ui.Start).
			Background(pal.raised).Border(1, pal.cardBorder).Children(func() {
			ui.Box(c).Size(172, 230).Radius(12).Clip().Background(pal.well).Children(func() {
				if d.img != nil {
					if bmp := d.img.getSized(det.Cover, coverEdge); bmp != nil {
						ui.Image(c, bmp).Absolute().Top(0).Left(0).Right(0).Bottom(0).Fit(ui.Cover).Transition(coverFade)
					}
				}
			})
			ui.Column(c).Gap(10).Grow(1).Shrink(1).MinWidth(0).Children(func() {
				ui.Text(c, det.Title).FontSize(22).FontWeight(700).TextColor(pal.strong).MaxLines(2)
				ui.Row(c).Wrap().Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Row(c).Height(24).PaddingX(9).Radius(12).AlignItems(ui.Center).Background(pal.hover).Children(func() {
						ui.Text(c, fmt.Sprintf("共 %d 集", len(det.Episodes))).FontSize(12).TextColor(pal.muted).SingleLine()
					})
					free := 0
					for _, ep := range det.Episodes {
						if !ep.Locked {
							free++
						}
					}
					if free > 0 {
						ui.Row(c).Height(24).PaddingX(9).Radius(12).AlignItems(ui.Center).Background(pal.accent.Alpha(0.14)).Children(func() {
							ui.Text(c, fmt.Sprintf("免费 %d 集", free)).FontSize(12).FontWeight(600).TextColor(pal.accent).SingleLine()
						})
					}
				})
				ui.Text(c, "点击免费分集即可播放；锁定分集请到官方平台观看。").FontSize(12).TextColor(pal.faint).MaxLines(2)
			})
		})

		ui.Column(c.Key("drama-eps-section")).Gap(12).Children(func() {
			ui.Text(c, "选集").FontSize(15).FontWeight(700).TextColor(pal.strong)
			ui.Row(c.Key("drama-eps")).Wrap().Gap(8).Children(func() {
				for i, ep := range det.Episodes {
					a.dramaEpisodeChip(c, d, i, ep)
				}
			})
		})
	})
}

func (a *app) dramaEpisodeChip(c *ui.Context, d *dramaApp, idx int, ep shortdrama.Episode) {
	b := ui.ButtonBase(c.Key(fmt.Sprintf("drama-ep:%d", idx))).Height(34).PaddingX(12).Radius(10).
		AlignItems(ui.Center).FocusRing(false).Label(ep.Title)
	bg, tc := pal.pillBg, pal.text
	switch {
	case ep.Locked:
		bg, tc = ui.Transparent, pal.faint
		b.Border(1, pal.hairline)
	case b.Hovered():
		bg, tc = pal.pillHoverBg, pal.strong
		b.Border(1, pal.cardHoverBd)
	default:
		b.Border(1, pal.pillBorder)
	}
	b.Background(bg).Children(func() {
		ui.Text(c, ep.Title).FontSize(12.5).FontWeight(600).TextColor(tc).SingleLine()
		if ep.Locked {
			ui.Text(c, "锁").FontSize(10.5).TextColor(pal.faint)
		}
	})
	if b.Clicked() {
		a.dramaPlay(d, idx)
	}
}

func (a *app) dramaPlayerView(c *ui.Context, d *dramaApp) {
	dp := d.player
	if dp == nil {
		return
	}
	at, dur := dp.position(), dp.duration()
	if !dp.paused && !dp.loading && dp.err == "" && !dp.finished && dur > 0 && at >= dur-300*time.Millisecond {
		dp.finished = true
		a.dramaStep(d, 1)
	}

	ui.Column(c.Key("drama-player")).Fill().Children(func() {
		stage := ui.Box(c.Key("drama-stage")).Grow(1).Clip().Background(ui.RGB(0, 0, 0))
		stage.Children(func() {
			picture := ui.Box(c.Key("drama-picture")).Absolute().Top(0).Left(0).Right(0).Bottom(0).
				HandleInput(func(ev ui.InputEvent) bool {
					switch {
					case ev.Kind == ui.InputPointerDown && ev.Button == 0:
						return true
					case ev.Kind == ui.InputPointerUp && !ev.Canceled && ev.Button == 0:
						a.dramaTogglePlay(d)
						return true
					}
					return false
				})
			picture.Children(func() {
				if dp.pl.vp != nil {
					a.mainVideo.video(c, dp.pl.vp, false, ui.Element{}, 0).Fill().Fit(ui.Contain)
				}
			})
			if dp.loading {
				ui.Column(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Center().PassThrough().Children(func() {
					ui.Text(c, "正在打开…").FontSize(13).TextColor(pal.muted)
				})
			} else if dp.err != "" {
				ui.Column(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Center().Gap(10).PassThrough().Children(func() {
					ui.Text(c, dp.err).FontSize(13).TextColor(white).MaxLines(3).TextAlign(ui.Center)
					if ui.Button(c.Key("drama-player-retry"), "重试").Clicked() {
						a.dramaOpenEpisode(d, dp.idx, 0)
					}
					if ui.Button(c.Key("drama-player-back"), "返回剧集").Clicked() {
						a.dramaClosePlayer(d)
					}
				})
			} else if dp.paused && dp.pl.vp != nil {
				ui.Column(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Center().PassThrough().Children(func() {
					ui.Icon(c, iconPlay).Size(60, 60).TextColor(white).Opacity(0.85)
				})
			}
			if dp.err == "" {
				ep := dp.series.Episodes[dp.idx]
				ui.Column(c).Absolute().Left(24).Right(24).Top(18).PassThrough().Children(func() {
					ui.Text(c, dp.series.Title+" · "+ep.Title).FontSize(14).FontWeight(600).TextColor(white).SingleLine()
				})
			}
			ui.Column(c.Key("drama-controls")).Absolute().Left(0).Right(0).Bottom(0).
				Gradient(ui.RGBA(0, 0, 0, 0), ui.RGBA(0, 0, 0, 0.55), 180).Children(func() {
				ui.Row(c).Padding(8, 12, 0, 12).Children(func() {
					a.dramaPlayerProgress(c, d, at, dur)
				})
				ui.Row(c).Height(44).PaddingX(10).Gap(6).AlignItems(ui.Center).Children(func() {
					if iconButton(c.Key("drama-ctrl-back"), iconBack, 16, white, "返回剧集").Clicked() {
						a.dramaClosePlayer(d)
					}
					playIcon, playLabel := iconPause, "暂停"
					if dp.paused {
						playIcon, playLabel = iconPlay, "播放"
					}
					if iconButton(c.Key("drama-ctrl-play"), playIcon, 16, white, playLabel).Clicked() {
						a.dramaTogglePlay(d)
					}
					if iconButton(c.Key("drama-ctrl-prev"), iconBack, 16, white, "上一集").Clicked() {
						a.dramaStep(d, -1)
					}
					if iconButton(c.Key("drama-ctrl-next"), iconNext, 16, white, "下一集").Clicked() {
						a.dramaStep(d, 1)
					}
					ep := dp.series.Episodes[dp.idx]
					ui.Text(c, ep.Title).FontSize(12).FontWeight(500).TextColor(ui.RGBA(255, 255, 255, 0.85)).SingleLine().MaxWidth(180)
					ui.Box(c).Grow(1)
					ui.Text(c, biliClock(at)+" / "+biliClock(dur)).FontSize(12).FontWeight(500).TextColor(ui.RGBA(255, 255, 255, 0.85)).SingleLine()
				})
			})
		})
	})
	if dp.pl.vp != nil && !dp.paused {
		c.After(250 * time.Millisecond)
	}
}

func (a *app) dramaPlayerProgress(c *ui.Context, d *dramaApp, at, dur time.Duration) {
	dp := d.player
	bar := ui.Box(c.Key("drama-progress")).Grow(1).Height(18).Cursor(ui.CursorPointer).Label("进度")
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
				a.dramaSeek(d, time.Duration(float64(dur)*float64(frac(ev.X))))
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
