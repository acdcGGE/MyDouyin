package app

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// modeDockItem is one entry of a mode's floating dock.
type modeDockItem struct {
	key    string
	icon   *ui.SVG
	label  string
	active bool
}

// modeDock mirrors MyDouyin / MyHongguo / MyBili's floating glass left dock
// for the short-drama and AcFun modes: history at the top, then the mode's own
// roots, labels appearing as the pointer comes over it.
func (a *app) modeDock(c *ui.Context, prefix string, winH float32, items []modeDockItem, pick func(string)) {
	const dockItemH = float32(42)
	estH := float32(16) + float32(len(items))*(dockItemH+5) + dockItemH + 5 + 9 // 历史 and its divider
	dock := ui.Column(c.Key(prefix)).Absolute().Left(dockLeft).Top(max(66, (winH-estH)/2)).
		Padding(8, 7).Gap(5).Radius(22).Clip().AlignItems(ui.Stretch).
		Background(pal.dockTint).Border(1, pal.dockBorder).
		InsetShadow(0, 1, 0, 0, pal.dockInset).Shadow(0, 16, 38, -8, pal.dockShadow).ZIndex(35)
	progress := dock.AnimateTo("expand", onOff(dock.Hovered(), float32(1), 0), ui.Snappy)
	progress = min(max(progress, 0), 1)
	labelAlpha := min(max((progress-0.2)/0.8, 0), 1)
	dock.Width(dockCollapsedW + (dockExpandedW-dockCollapsedW)*progress)

	dock.Children(func() {
		if dockRow(c, prefix+":hist", iconHistory, "历史", a.hubUI.open, pal.accent, dockLook{labelAlpha: labelAlpha}, "") {
			a.openHubHistory()
		}
		ui.Box(c.Key(prefix+"-div-hist")).Height(1).Margin(2, 10).Background(pal.hairline)
		for _, it := range items {
			b := ui.ButtonBase(c.Key(prefix + ":" + it.key)).Row().Height(dockItemH).PaddingX(11).
				Gap(10).Radius(14).AlignItems(ui.Center).Justify(ui.Start).FocusRing(false).Label(tl(it.label))
			bg, color := ui.Transparent, pal.muted
			switch {
			case it.active:
				bg, color = pal.dockActiveBg, pal.accent
			case b.Hovered():
				bg, color = pal.dockHoverBg, pal.text
			}
			b.Background(b.AnimateColor("bg", bg, ui.Animation{Duration: 140 * time.Millisecond, Oklab: true}))
			iconScale := float32(1)
			switch {
			case b.Pressed():
				iconScale = 0.9
			case b.Hovered():
				iconScale = 1.1
			}
			b.Children(func() {
				ui.Icon(c, it.icon).Size(22, 22).TextColor(color).AnimatePose(ui.Pose{Scale: iconScale}, ui.Snappy)
				if labelAlpha > 0.01 {
					ui.Text(c, tl(it.label)).FontSize(13.5).FontWeight(onOff(it.active, 600, 500)).
						TextColor(color).SingleLine().Opacity(labelAlpha).
						AnimatePose(ui.Pose{X: (1 - labelAlpha) * -6}, ui.Snappy)
				}
			})
			if b.Clicked() && pick != nil {
				pick(it.key)
			}
		}
	})
}
