package app

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"douyin/internal/acfun"
)

const (
	acfunLoginURL            = "https://www.acfun.cn/login/"
	acfunRequestTimeout      = 15 * time.Second
	acfunWebLoginPoll        = 500 * time.Millisecond
	acfunWebLoginMaxDuration = 5 * time.Minute
)

// acfunCookiesPath is where the AcFun session cookies are kept between
// launches, "" without a configuration directory (as in a test). It follows
// appUserConfigDir like settings.json, so a portable build keeps its session
// beside the binary instead of on the host.
func acfunCookiesPath() string {
	dir, err := appUserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "Douyin", "acfun-cookies.json")
}

func acfunWebViewPageOptions() mygo.PageOptions {
	opts := mygo.PageOptions{}
	if runtime.GOOS == "darwin" {
		opts.UserAgentSuffix = safariUA
	}
	return opts
}

// acfunLoadCookies restores a saved session once, then checks it in the
// background for the account name.
func (a *app) acfunLoadCookies(d *acfunApp) {
	if d == nil || d.cookiesLoaded {
		return
	}
	d.cookiesLoaded = true
	auth, ok := d.svc.(acfun.AuthService)
	if !ok {
		return
	}
	path := acfunCookiesPath()
	if path == "" {
		return
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var cookies map[string]string
	if json.Unmarshal(b, &cookies) != nil || len(cookies) == 0 {
		// A truncated file (older builds wrote it in place) would otherwise be
		// retried every launch with no hint at all. Keep it aside for support
		// and say so once.
		bad := path + ".bad"
		if err := os.Rename(path, bad); err == nil {
			log.Printf("acfun: session file was unreadable, moved to %s", bad)
			a.toast = "AcFun 登录状态已损坏，请重新登录"
		}
		return
	}
	auth.SetCookies(cookies)
	d.signedIn = auth.LoggedIn()
	if d.signedIn {
		a.acfunFetchProfile(d)
	}
}

func (a *app) acfunFetchProfile(d *acfunApp) {
	if d == nil {
		return
	}
	auth, ok := d.svc.(acfun.AuthService)
	if !ok || !auth.LoggedIn() {
		return
	}
	// The check can take up to 15s; if the session changed meanwhile (logout,
	// a fresh login, expiry), its answer belongs to the old session and must
	// not clear or overwrite the new one.
	gen := d.authSeq.Load()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), acfunRequestTimeout)
		acc, err := auth.Profile(ctx)
		cancel()
		if err != nil {
			// AcFun answers HTTP 200 with result != 0 for an expired session, and
			// 401 once the cookie is gone. A 403 is *not* an expiry — rate limits
			// and bot checks come back that way too, and dropping the saved
			// session there turns a temporary block into "scan the QR code again".
			switch {
			case errors.Is(err, acfun.ErrNotSignedIn), errors.Is(err, acfun.ErrUnauthorized):
				a.post(func() {
					if a.ac == d && d.authSeq.Load() == gen {
						a.acfunExpireSession(d)
					}
				})
			case errors.Is(err, acfun.ErrForbidden):
				log.Printf("acfun: profile check got HTTP 403, keeping the saved session")
			default:
				log.Printf("acfun: profile check failed: %v", err)
			}
			return
		}
		a.post(func() {
			if a.ac != d || !d.signedIn || d.authSeq.Load() != gen {
				return
			}
			d.account = acc
		})
	}()
}

// acfunExpireSession drops a session the profile endpoint no longer accepts.
func (a *app) acfunExpireSession(d *acfunApp) {
	if d == nil {
		return
	}
	d.authSeq.Add(1)
	if auth, ok := d.svc.(acfun.AuthService); ok {
		auth.SetCookies(nil)
	}
	// The shared WebView store keeps its own copy: without this the next 举报 /
	// 私信 page still opens as the old account.
	if a.win != nil {
		acfunPurgeWebCookies()
	}
	if err := a.acfunClearCookies(); err != nil {
		log.Printf("acfun: could not remove the saved session: %v", err)
	}
	d.signedIn = false
	d.account = acfun.Account{}
	a.acfunDropAccountData(d)
	a.toast = "AcFun 登录已过期，请重新登录"
}

func (a *app) acfunSaveCookies(cookies map[string]string) error {
	path := acfunCookiesPath()
	if path == "" {
		return errors.New("没有可写的配置目录")
	}
	b, err := json.MarshalIndent(cookies, "", "  ")
	if err != nil {
		return err
	}
	// Atomic write, and 0o600 applied to the new inode: os.WriteFile only
	// honours perm when it creates the file, so an existing 0644 cookie file
	// stayed world-readable for the rest of its life.
	return writeFileAtomicSynced(path, b, 0o600)
}

func (a *app) acfunClearCookies() error {
	path := acfunCookiesPath()
	if path == "" {
		return nil
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// acfunPurgeWebCookies drops AcFun's cookies from the shared WebView store so
// a logout is not undone by the next login page read.
func acfunPurgeWebCookies() {
	list, err := mygo.Cookies.List(mygo.CookieFilter{})
	if err != nil {
		return
	}
	for _, ck := range list {
		host := strings.TrimPrefix(ck.Domain, ".")
		if host == "acfun.cn" || strings.HasSuffix(host, ".acfun.cn") {
			_ = mygo.Cookies.Delete(ck)
		}
	}
}

// acfunOpenLogin shows the in-app AcFun login page.
func (a *app) acfunOpenLogin(d *acfunApp) {
	if d == nil {
		return
	}
	if _, ok := d.svc.(acfun.AuthService); !ok {
		a.toast = "AcFun 登录暂不可用"
		return
	}
	d.accountOpen = false
	a.acfunCloseLogin(d)
	if a.win != nil {
		acfunPurgeWebCookies()
	}
	d.loginOpen = true
	d.webLoginStatus = "请在下方页面完成登录，成功后自动保存"
	d.webLoginErr = ""
	if _, ok := d.svc.(acfun.QRLoginService); ok {
		a.acfunStartQR(d)
		return
	}
	// Without the QR surface (a test stand-in, or an old client) fall back
	// to the in-app login page.
	a.acfunStartWebLogin(d)
}

// acfunOpenWebLogin switches the login dialog from the native QR panel to
// AcFun's own login page, the way the Douyin mode's login panel offers its
// web page (loginPanel): for an account that needs a password or captcha.
func (a *app) acfunOpenWebLogin(d *acfunApp) {
	if d == nil {
		return
	}
	d.qrGen++
	if d.qrCancel != nil {
		d.qrCancel()
		d.qrCancel = nil
	}
	d.qr = acfunQR{}
	d.loginOpen = true
	d.webLoginStatus = "请在下方页面完成登录，成功后自动保存"
	d.webLoginErr = ""
	if d.webLogin != nil {
		d.webLogin.Page().Reload()
		return
	}
	a.acfunStartWebLogin(d)
}

// acfunStartQR runs the native QR sign-in, modelled on the Douyin mode's
// login panel (web.go loginPanel/pollLogin): it asks AcFun for a code, draws
// it in the dialog, and waits in the background for the phone to scan and
// confirm. Every reply only lands while qrGen and the dialog are still the
// ones that started it.
func (a *app) acfunStartQR(d *acfunApp) {
	if d == nil {
		return
	}
	qrSvc, ok := d.svc.(acfun.QRLoginService)
	auth, aok := d.svc.(acfun.AuthService)
	if !ok || !aok {
		d.qr = acfunQR{active: true, failed: true, status: "当前版本不支持扫码登录，请使用网页登录"}
		return
	}
	// Drop a leftover in-app login page (the user switched back from 网页登录).
	if d.webLogin != nil {
		d.webLogin.Destroy()
		d.webLogin = nil
	}
	if d.webLoginCancel != nil {
		d.webLoginCancel()
		d.webLoginCancel = nil
	}
	d.webLoginGen++
	d.webLoginStatus = ""
	d.webLoginErr = ""
	d.webLoginSaving = false

	d.loginOpen = true
	if d.qrCancel != nil {
		d.qrCancel()
		d.qrCancel = nil
	}
	d.qrGen++
	gen := d.qrGen
	d.qr = acfunQR{active: true, loading: true, status: "正在获取二维码…"}
	ctx, cancel := context.WithCancel(context.Background())
	d.qrCancel = cancel
	authGen := d.authSeq.Add(1)
	var previous map[string]string
	if r, ok := d.svc.(interface{ Cookies() map[string]string }); ok {
		previous = r.Cookies()
	}
	// failed shows msg in the panel and drops the code: a code whose wait
	// broke, or whose session AcFun did not accept, must not look scannable.
	failed := func(msg string) {
		a.post(func() {
			if a.ac != d || d.qrGen != gen || !d.loginOpen {
				return
			}
			d.qr.loading = false
			d.qr.image = nil
			d.qr.scanned = false
			d.qr.expired = false
			d.qr.failed = true
			d.qr.status = msg
		})
	}
	expired := func() {
		a.post(func() {
			if a.ac != d || d.qrGen != gen || !d.loginOpen {
				return
			}
			d.qr.loading = false
			d.qr.expired = true
			d.qr.status = "二维码已过期，请刷新"
		})
	}
	go func() {
		code, err := qrSvc.QRStart(ctx)
		if err != nil {
			if ctx.Err() == nil {
				failed("获取二维码失败：" + err.Error())
			}
			return
		}
		bmp, err := ui.DecodeBitmap(code.Image)
		if err != nil {
			failed("获取二维码失败：" + err.Error())
			return
		}
		a.post(func() {
			if a.ac != d || d.qrGen != gen || !d.loginOpen {
				return
			}
			d.qr = acfunQR{active: true, image: bmp, status: "打开 AcFun App，扫一扫登录"}
		})
		sig, err := qrSvc.QRWait(ctx, code.Token, code.Signature)
		if err != nil {
			switch {
			case errors.Is(err, acfun.ErrQRExpired):
				expired()
			case errors.Is(err, acfun.ErrQRCanceled):
				failed("已在手机上取消登录，请刷新二维码")
			default:
				if ctx.Err() == nil {
					failed("等待扫码失败：" + err.Error())
				}
			}
			return
		}
		a.post(func() {
			if a.ac != d || d.qrGen != gen || !d.loginOpen {
				return
			}
			d.qr.scanned = true
			d.qr.status = "已扫码，请在手机上确认登录"
		})
		cookies, err := qrSvc.QRAccept(ctx, code.Token, sig)
		if err != nil {
			switch {
			case errors.Is(err, acfun.ErrQRExpired):
				expired()
			case errors.Is(err, acfun.ErrQRCanceled):
				failed("已在手机上取消登录，请刷新二维码")
			default:
				if ctx.Err() == nil {
					failed("等待确认失败：" + err.Error())
				}
			}
			return
		}
		if ctx.Err() != nil {
			if d.authSeq.Load() == authGen {
				auth.SetCookies(previous)
			}
			return
		}
		auth.SetCookies(cookies)
		sctx, scancel := context.WithTimeout(ctx, acfunRequestTimeout)
		acc, perr := auth.Profile(sctx)
		scancel()
		if ctx.Err() != nil {
			if d.authSeq.Load() == authGen {
				auth.SetCookies(previous)
			}
			return
		}
		if perr != nil || strings.TrimSpace(acc.UserID) == "" {
			// Like the web login: AcFun did not accept the session the
			// confirmation handed out, so keep nothing unverified.
			if d.authSeq.Load() == authGen {
				auth.SetCookies(previous)
			}
			msg := "登录校验失败："
			switch {
			case perr == nil:
				msg += "账号信息为空"
			case errors.Is(perr, acfun.ErrNotSignedIn):
				msg += "AcFun 未接受这次登录，请重新扫码"
			default:
				msg += perr.Error()
			}
			failed(msg)
			return
		}
		a.post(func() {
			if a.ac != d || d.qrGen != gen || !d.loginOpen {
				// The dialog was closed while the profile was in flight: do
				// not keep a session the UI never acknowledged.
				if d.authSeq.Load() == authGen {
					auth.SetCookies(previous)
				}
				return
			}
			a.acfunOnLogin(d, cookies, acc)
		})
	}()
}

// acfunRestartWebLogin reopens the login page and its poll loop: the dialog's
// 刷新 button uses it once polling has given up (timeout, rejected session), so
// the retry actually re-watches the page instead of just reloading it.
func (a *app) acfunRestartWebLogin(d *acfunApp) {
	if d == nil {
		return
	}
	a.acfunCloseLogin(d)
	d.loginOpen = true
	d.webLoginStatus = "请在下方页面完成登录，成功后自动保存"
	d.webLoginErr = ""
	a.acfunStartWebLogin(d)
}

func (a *app) acfunStartWebLogin(d *acfunApp) {
	if a.win == nil {
		d.webLoginErr = "无法打开应用内登录页：窗口不可用"
		return
	}
	v, err := newWebView(a.win, mygo.WebViewOptions{
		URL:  acfunLoginURL,
		Page: acfunWebViewPageOptions(),
	})
	if err != nil {
		d.webLoginErr = "无法打开应用内登录页：" + err.Error()
		return
	}
	v.Page().SetAudioMuted(true)
	_ = v.SetBackgroundColor(onOff(pal.dark, "#1b1c23", "#ffffff"))

	ctx, cancel := context.WithCancel(context.Background())
	d.webLogin = v
	d.webLoginCancel = cancel
	d.webLoginGen++
	gen := d.webLoginGen
	// Session epoch: restores and results below only apply while no newer
	// login/logout/expiry happened.
	authGen := d.authSeq.Add(1)
	auth := d.svc.(acfun.AuthService)
	// previous is the session the client held before this dialog: a failed (or
	// abandoned) validation restores it rather than leaving an unverified
	// cookie set in memory.
	var previous map[string]string
	if r, ok := d.svc.(interface{ Cookies() map[string]string }); ok {
		previous = r.Cookies()
	}

	go func() {
		deadline := time.Now().Add(acfunWebLoginMaxDuration)
		tk := time.NewTicker(acfunWebLoginPoll)
		defer tk.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tk.C:
			}
			if v.IsDestroyed() {
				return
			}
			if time.Now().After(deadline) {
				// Say so: the poll loop used to just stop, leaving the dialog
				// asking the user to finish a login nobody was watching anymore.
				a.post(func() {
					if a.ac != d || d.webLoginGen != gen || !d.loginOpen {
						return
					}
					d.webLoginSaving = false
					d.webLoginStatus = ""
					d.webLoginErr = "登录超时，请点刷新重试"
				})
				return
			}
			list, err := mygo.Cookies.List(mygo.CookieFilter{})
			if err != nil {
				continue
			}
			cookies := map[string]string{}
			for _, ck := range list {
				host := strings.TrimPrefix(ck.Domain, ".")
				if host == "acfun.cn" || strings.HasSuffix(host, ".acfun.cn") {
					cookies[ck.Name] = ck.Value
				}
			}
			if strings.TrimSpace(cookies["acPasstoken"]) == "" {
				continue
			}

			a.post(func() {
				if a.ac != d || d.webLoginGen != gen || !d.loginOpen {
					return
				}
				d.webLoginSaving = true
				d.webLoginErr = ""
				d.webLoginStatus = "已检测到登录，正在校验账号…"
			})

			auth.SetCookies(cookies)
			sctx, scancel := context.WithTimeout(ctx, acfunRequestTimeout)
			acc, perr := auth.Profile(sctx)
			scancel()
			if ctx.Err() != nil {
				if d.authSeq.Load() == authGen {
					auth.SetCookies(previous)
				}
				return
			}
			if perr != nil || strings.TrimSpace(acc.UserID) == "" {
				// The pass token showed up, but AcFun did not accept it: a
				// challenge, a half-finished login, or the network failed. Save
				// nothing — an unverified token in acfun-cookies.json shows as
				// "signed in" today and as "logged out" on the next launch.
				if d.authSeq.Load() == authGen {
					auth.SetCookies(previous)
				}
				msg := "登录校验失败："
				switch {
				case perr == nil:
					msg += "账号信息为空"
				case errors.Is(perr, acfun.ErrNotSignedIn):
					msg += "AcFun 未接受这次登录，请重新扫码"
				default:
					msg += perr.Error()
				}
				a.post(func() {
					if a.ac != d || d.webLoginGen != gen || !d.loginOpen {
						return
					}
					d.webLoginSaving = false
					d.webLoginStatus = ""
					d.webLoginErr = msg
				})
				return
			}
			a.post(func() {
				if a.ac != d || d.webLoginGen != gen || !d.loginOpen {
					// The dialog was closed while the profile was in flight: do
					// not keep a session the UI never acknowledged (unless a
					// newer login already replaced it).
					if d.authSeq.Load() == authGen {
						auth.SetCookies(previous)
					}
					return
				}
				a.acfunOnLogin(d, cookies, acc)
			})
			return
		}
	}()
}

func (a *app) acfunCloseLogin(d *acfunApp) {
	if d == nil {
		return
	}
	d.qrGen++
	if d.qrCancel != nil {
		d.qrCancel()
		d.qrCancel = nil
	}
	d.qr = acfunQR{}
	d.webLoginGen++
	if d.webLoginCancel != nil {
		d.webLoginCancel()
		d.webLoginCancel = nil
	}
	if d.webLogin != nil {
		d.webLogin.Destroy()
		d.webLogin = nil
	}
	d.loginOpen = false
	d.webLoginSaving = false
	d.webLoginStatus = ""
	d.webLoginErr = ""
}

// acfunOnLogin applies a collected session: save it, close the window and show
// the account in the top-right pill.
func (a *app) acfunOnLogin(d *acfunApp, cookies map[string]string, acc acfun.Account) {
	if d == nil {
		return
	}
	auth, ok := d.svc.(acfun.AuthService)
	if !ok {
		return
	}
	d.authSeq.Add(1)
	auth.SetCookies(cookies)
	// A session change invalidates everything that was recorded for the account
	// that was signed in before it.
	a.acfunDropAccountData(d)
	if err := a.acfunSaveCookies(cookies); err != nil {
		a.toast = "已登录 AcFun，但保存 Cookie 失败：" + err.Error()
	} else {
		a.toast = "已登录 AcFun：" + acfunFirstNonEmpty(acc.Name, "账号")
	}
	d.signedIn = true
	d.authChecked = true
	d.account = acc
	a.acfunCloseLogin(d)
}

func (a *app) acfunLogout(d *acfunApp) {
	if d == nil || d.logoutBusy {
		return
	}
	d.logoutBusy = true
	d.authSeq.Add(1)
	if auth, ok := d.svc.(acfun.AuthService); ok {
		auth.SetCookies(nil)
	}
	if a.win != nil {
		acfunPurgeWebCookies()
	}
	err := a.acfunClearCookies()
	d.logoutBusy = false
	d.signedIn = false
	d.account = acfun.Account{}
	d.accountOpen = false
	// The lists below live in settings, not in AcFun's account: leaving them
	// means the next launch (or the next account) sees who the previous user
	// liked, followed and watched.
	a.acfunDropAccountData(d)
	if err != nil {
		a.toast = "退出 AcFun 失败：" + err.Error()
		return
	}
	a.toast = "已退出 AcFun 账号"
}

// acfunDropAccountData clears the MyAcFun lists that belong to one AcFun
// account (稍后再看 / 追剧 / 我的点赞 / 观看历史) and persists the result. They
// are stored once in settings.json with no uid, so they must not survive a
// logout or an account switch.
func (a *app) acfunDropAccountData(d *acfunApp) {
	a.acfunLater = nil
	a.acfunShows = nil
	a.acfunLikeVideos = nil
	a.acfunLikeArticles = nil
	a.acfunHistory = nil
	a.acfunLikeScanAt = 0
	if d != nil {
		if d.scanCancel != nil {
			d.scanCancel()
			d.scanCancel = nil
		}
		d.history = acfunHistory{}
		d.shows = acfunShowList{}
		d.favorites = acfunFavorites{}
		d.notices = acfunNotices{}
		d.follow = acfunFeed{}
		d.followLive = acfunFollowLive{}
		d.likedSync = acfunLikeSync{}
		d.laterList = ui.ListState{}
		d.likedList = ui.ListState{}
		d.likedTab = 0
	}
	a.saveSettings()
}

// acfunAccountCapsule is the top-right 登录 pill, or the signed-in account's.
func (a *app) acfunAccountCapsule(c *ui.Context, nameW float32) {
	d := a.ac
	if d == nil {
		return
	}
	if _, ok := d.svc.(acfun.AuthService); !ok {
		return
	}
	if d.signedIn {
		name := acfunFirstNonEmpty(d.account.Name, "AcFun 账号")
		btn := ui.ButtonBase(c.Key("acfun-account")).Height(32).Padding(0, 11, 0, 5).Gap(7).Radius(16).
			AlignItems(ui.Center).FocusRing(false).Label(tl(name))
		on := d.accountOpen
		btn.Background(onOff(on || btn.Hovered(), pal.pillHoverBg, pal.pillBg)).
			Border(1, onOff(on, pal.accent.Alpha(0.5), pal.pillBorder)).Children(func() {
			a.acfunAvatar(c, d, name, 22)
			ui.Text(c, tl(name)).FontSize(12.5).FontWeight(boldWeight(onOff(on, 600, 500))).TextColor(pal.text).SingleLine().MaxWidth(nameW)
		})
		if btn.Clicked() {
			d.accountOpen = !d.accountOpen
		}
		return
	}
	btn := ui.ButtonBase(c.Key("acfun-login")).Height(32).PaddingX(12).Gap(6).Radius(16).
		AlignItems(ui.Center).FocusRing(false).Label(tl("登录"))
	btn.Background(onOff(btn.Hovered(), pal.pillHoverBg, pal.pillBg)).Border(1, pal.pillBorder).Children(func() {
		ui.Icon(c, iconUser).Size(14, 14).TextColor(pal.text)
		ui.Text(c, tl("登录")).FontSize(12.5).FontWeight(500).TextColor(pal.text)
	})
	if btn.Clicked() {
		a.acfunOpenLogin(d)
	}
}

func (a *app) acfunAvatar(c *ui.Context, d *acfunApp, name string, size float32) {
	if d.img != nil && strings.TrimSpace(d.account.Avatar) != "" {
		if bmp := d.img.getSized(d.account.Avatar, int(size)*2); bmp != nil {
			ui.Image(c, bmp).Size(size, size).Radius(size / 2).Fit(ui.Cover)
			return
		}
	}
	initial := "A"
	if r := []rune(name); len(r) > 0 {
		initial = string(r[0])
	}
	ui.Box(c).Size(size, size).Radius(size / 2).Background(pal.accent.Alpha(0.16)).Center().Children(func() {
		ui.Text(c, tl(initial)).FontSize(size * 0.48).FontWeight(boldWeight(700)).TextColor(pal.accent).SingleLine()
	})
}

func (a *app) acfunLoginDialog(c *ui.Context) {
	d := a.ac
	if a.mode != modeAcfun || d == nil || !d.loginOpen {
		return
	}
	open := d.loginOpen
	ui.DialogBase(c.Key("acfun-login-dialog"), &open, func(back, panel ui.Element) {
		back.Background(ui.RGBA(0, 0, 0, 0.56))
		if d.qr.active {
			panel.Width(340).Height(430).Radius(16).Clip().Background(pal.popover).
				Border(1, pal.popoverBd).Shadow(0, 20, 48, -12, pal.cardShadow).Label(tl("登录 AcFun"))
			a.acfunQrLoginBody(c, d, &open)
			return
		}
		w, h := c.Size()
		panel.Width(min(880, w-48)).Height(min(640, h-48)).Radius(16).Clip().
			Background(pal.popover).Border(1, pal.popoverBd).
			Shadow(0, 20, 48, -12, pal.cardShadow).Label(tl("登录 AcFun"))
		dlgTheme := *c.Theme()
		dlgTheme.Background = pal.popover
		ui.Themed(c, &dlgTheme).Fill().Background(ui.Transparent).Children(func() {
			ui.Row(c.Key("acfun-weblogin-bar")).FillWidth().Height(52).PaddingX(16).Gap(10).AlignItems(ui.Center).Children(func() {
				if acfunLogo != nil {
					ui.Image(c, acfunLogo).Size(22, 22).Radius(6).Fit(ui.Cover)
				}
				ui.Text(c, tl("登录 AcFun")).FontSize(14).FontWeight(boldWeight(700)).TextColor(pal.strong).SingleLine()
				status := d.webLoginStatus
				statusColor := pal.muted
				if d.webLoginErr != "" {
					status = d.webLoginErr
					statusColor = pal.accent
				} else if status == "" {
					status = "请在下方页面完成登录，成功后自动保存"
				}
				ui.Text(c, tl(status)).FontSize(12.5).TextColor(statusColor).SingleLine().Grow(1).Shrink(1).MinWidth(0)
				if d.webLogin != nil && ui.Button(c.Key("acfun-weblogin-reload"), tl("刷新")).Disabled(d.webLoginSaving).Clicked() {
					if d.webLoginErr != "" {
						a.acfunRestartWebLogin(d)
					} else {
						d.webLogin.Page().Reload()
					}
				}
				if iconButton(c.Key("acfun-weblogin-close"), iconClose, 16, pal.muted, "关闭").Clicked() {
					open = false
				}
			})
			ui.Box(c).FillWidth().Height(1).Background(pal.hairline)
			if d.webLogin != nil {
				ui.WebView(c.Key("acfun-web-login-view"), d.webLogin).Grow(1)
			} else {
				ui.Column(c).Grow(1).Center().Padding(24).Gap(10).Children(func() {
					msg := acfunFirstNonEmpty(d.webLoginErr, "正在准备应用内登录页…")
					ui.Text(c, tl(msg)).FontSize(13).TextColor(pal.muted).TextAlign(ui.Center).MaxLines(3)
					if d.webLoginErr != "" {
						if ui.Button(c.Key("acfun-weblogin-retry"), tl("重试")).Clicked() {
							a.acfunStartWebLogin(d)
						}
					}
				})
			}
		})
	})
	if !open {
		a.acfunCloseLogin(d)
	}
}

// acfunQrLoginBody is the native QR sign-in panel, modelled on the Douyin
// mode's loginPanel: the code, the line under it, and the way out.
func (a *app) acfunQrLoginBody(c *ui.Context, d *acfunApp, open *bool) {
	qr := &d.qr
	ui.Column(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Background(pal.popover).
		Padding(22, 24, 20, 24).Gap(14).AlignItems(ui.Center).Children(func() {
		ui.Text(c, tl("登录 AcFun")).FontSize(17).FontWeight(boldWeight(700)).TextColor(pal.strong)
		ui.Box(c).Size(220, 220).Radius(12).Background(white).Border(1, pal.hairline).Center().Children(func() {
			switch {
			case qr.image != nil:
				ui.Image(c, qr.image).Size(196, 196).Fit(ui.Contain).
					Opacity(onOff(qr.scanned || qr.expired, float32(0.25), 1))
				if qr.expired {
					ui.Column(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).
						Background(ui.RGBA(0, 0, 0, 0.6)).Center().Gap(8).Padding(12).Children(func() {
						if ui.Button(c.Key("acfun-qr-overlay-refresh"), tl("刷新二维码")).Clicked() {
							a.acfunStartQR(d)
						}
					})
				}
			case qr.failed:
				ui.Column(c).Gap(8).AlignItems(ui.Center).Padding(12).Children(func() {
					ui.Text(c, tl("二维码加载失败")).FontSize(12.5).TextColor(ui.Hex("#555a66"))
					if ui.Button(c.Key("acfun-qr-retry"), tl("重试")).Clicked() {
						a.acfunStartQR(d)
					}
				})
			default:
				ui.Spinner(c).TextColor(ui.Hex("#6b7280"))
			}
		})
		status := qr.status
		if status == "" {
			status = "正在获取二维码…"
		}
		ui.Text(c, tl(status)).FontSize(13.5).TextColor(onOff(qr.failed, pal.accent, pal.text)).
			TextAlign(ui.Center).MaxLines(2)
		ui.Text(c, tl("打开 AcFun App，进入「我的」扫码登录")).FontSize(11.5).TextColor(pal.faint).TextAlign(ui.Center)
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			if qr.image != nil && !qr.expired && !qr.scanned {
				if ui.Button(c.Key("acfun-qr-refresh"), tl("刷新二维码")).Disabled(qr.loading).Clicked() {
					a.acfunStartQR(d)
				}
			}
			if ui.Button(c.Key("acfun-qr-weblogin"), tl("网页登录")).Clicked() {
				a.acfunOpenWebLogin(d)
			}
			if ui.Button(c.Key("acfun-qr-later"), tl("以后再说")).Clicked() {
				*open = false
			}
		})
	})
}

// acfunWebPageDialog is the in-app page behind 举报 and 私信: AcFun only
// exposes both as signed-in web forms, so they open here with the session's
// cookies rather than in the user's own browser.
func (a *app) acfunWebPageDialog(c *ui.Context) {
	d := a.ac
	if a.mode != modeAcfun || d == nil || !d.webOpen {
		return
	}
	open := d.webOpen
	ui.DialogBase(c.Key("acfun-web-dialog"), &open, func(back, panel ui.Element) {
		back.Background(ui.RGBA(0, 0, 0, 0.56))
		w, h := c.Size()
		panel.Width(min(880, w-48)).Height(min(640, h-48)).Radius(16).Clip().
			Background(pal.popover).Border(1, pal.popoverBd).
			Shadow(0, 20, 48, -12, pal.cardShadow).Label(tl(d.webTitle))
		dlgTheme := *c.Theme()
		dlgTheme.Background = pal.popover
		ui.Themed(c, &dlgTheme).Fill().Background(ui.Transparent).Children(func() {
			ui.Row(c.Key("acfun-web-bar")).FillWidth().Height(52).PaddingX(16).Gap(10).AlignItems(ui.Center).Children(func() {
				if acfunLogo != nil {
					ui.Image(c, acfunLogo).Size(22, 22).Radius(6).Fit(ui.Cover)
				}
				ui.Text(c, tl(d.webTitle)).FontSize(14).FontWeight(boldWeight(700)).TextColor(pal.strong).SingleLine().Grow(1).Shrink(1).MinWidth(0)
				if d.webPage != nil && ui.Button(c.Key("acfun-web-reload"), tl("刷新")).Clicked() {
					d.webPage.Page().Reload()
				}
				if iconButton(c.Key("acfun-web-close"), iconClose, 16, pal.muted, "关闭").Clicked() {
					open = false
				}
			})
			ui.Box(c).FillWidth().Height(1).Background(pal.hairline)
			if d.webPage != nil {
				ui.WebView(c.Key("acfun-web-page"), d.webPage).Grow(1)
			}
		})
	})
	if !open {
		a.acfunCloseWebPage(d)
	}
}

func (a *app) acfunAccountDialog(c *ui.Context) {
	d := a.ac
	if a.mode != modeAcfun || d == nil || !d.accountOpen {
		return
	}
	open := d.accountOpen
	ui.DialogBase(c.Key("acfun-account-dialog"), &open, func(back, panel ui.Element) {
		back.Background(ui.RGBA(0, 0, 0, 0.5))
		panel.Width(360).Padding(22, 24).Gap(14).Radius(18).
			AlignItems(ui.Center).Background(pal.popover).Border(1, pal.popoverBd).
			Shadow(0, 20, 48, -12, pal.cardShadow).Label(tl("AcFun 账号"))
		dlgTheme := *c.Theme()
		dlgTheme.Background = pal.popover
		ui.Themed(c, &dlgTheme).FillWidth().AlignItems(ui.Center).Gap(14).Background(ui.Transparent).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Grow(1).Children(func() {
					if acfunLogo != nil {
						ui.Image(c, acfunLogo).Size(22, 22).Radius(6).Fit(ui.Cover)
					}
					ui.Text(c, tl("AcFun 账号")).FontSize(15.5).FontWeight(boldWeight(700)).TextColor(pal.strong)
				})
				if iconButton(c.Key("acfun-account-close"), iconClose, 16, pal.muted, "关闭").Clicked() {
					open = false
				}
			})
			name := acfunFirstNonEmpty(d.account.Name, "AcFun 账号")
			acct := ui.ButtonBase(c.Key("acfun-account-home")).FillWidth().Padding(8, 10, 8, 10).
				Radius(12).Row().AlignItems(ui.Center).Gap(12).FocusRing(false).Label(tl(name))
			if acct.Hovered() {
				acct.Background(pal.hover)
			}
			acct.Children(func() {
				a.acfunAvatar(c, d, name, 44)
				ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
					ui.Text(c, tl(name)).FontSize(14).FontWeight(boldWeight(600)).TextColor(pal.strong).SingleLine()
					if id := d.account.UserID; id != "" {
						ui.Text(c, tl("ID "+id)).FontSize(11.5).TextColor(pal.faint).SingleLine()
					}
				})
				ui.Text(c, tl("进入主页")).FontSize(12).TextColor(pal.accent).SingleLine()
			})
			if acct.Clicked() {
				open = false
				d.accountOpen = false
				a.acfunOpenUser(d, acfunAuthor{ID: d.account.UserID, Name: name, Avatar: d.account.Avatar})
			}
			ui.Text(c, tl(onOff(d.account.CheckedIn, "今日已签到", "已登录 AcFun"))).FontSize(12).TextColor(pal.muted).SingleLine()
			ui.Row(c).Gap(10).Children(func() {
				signLabel := onOff(d.account.CheckedIn, "今日已签到", "每日签到")
				if ui.Button(c.Key("acfun-checkin"), tl(signLabel)).Disabled(d.account.CheckedIn || d.checkInBusy).Clicked() {
					a.acfunSignIn(d)
				}
				if ui.Button(c.Key("acfun-history-open"), tl("观看历史")).Clicked() {
					open = false
					a.acfunOpenHistory(d)
				}
			})
			ui.Row(c).Gap(10).Children(func() {
				if ui.Button(c.Key("acfun-logout"), tl("退出登录")).Disabled(d.logoutBusy).Clicked() {
					a.acfunLogout(d)
				}
				if ui.Button(c.Key("acfun-account-done"), tl("完成")).Clicked() {
					open = false
				}
			})
		})
	})
	if !open {
		d.accountOpen = false
	}
}

// acfunModalOpen reports whether one of AcFun's dialogs is up.
func (a *app) acfunModalOpen() bool {
	return a.mode == modeAcfun && a.ac != nil && (a.ac.loginOpen || a.ac.accountOpen || a.ac.webOpen)
}

func acfunFirstNonEmpty(values ...string) string {
	for _, v := range values {
		if v = strings.TrimSpace(v); v != "" {
			return v
		}
	}
	return ""
}
