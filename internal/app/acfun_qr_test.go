package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	qrcode "github.com/skip2/go-qrcode"

	"douyin/internal/acfun"
)

// fakeAcfunQRService adds the QR sign-in surface to fakeAcfunService. QRWait
// and QRAccept block on channels the test closes to move the flow along.
type fakeAcfunQRService struct {
	*fakeAcfunService
	qrImage  []byte
	scanCh   chan struct{}
	acceptCh chan struct{}
	waitErr  error
	acceptEr error
	cookies  map[string]string
	profile  acfun.Account
	started  chan struct{}
	once     sync.Once
}

func newFakeAcfunQRService(t *testing.T) *fakeAcfunQRService {
	t.Helper()
	png, err := qrcode.Encode("https://scan.acfun.cn/l/test", qrcode.Medium, 128)
	if err != nil {
		t.Fatalf("qrcode.Encode: %v", err)
	}
	f := &fakeAcfunQRService{
		fakeAcfunService: &fakeAcfunService{},
		scanCh:           make(chan struct{}),
		acceptCh:         make(chan struct{}),
		cookies:          map[string]string{"acPasstoken": "tok-abc"},
		profile:          acfun.Account{UserID: "42", Name: "扫码A站用户"},
		started:          make(chan struct{}, 1),
	}
	f.qrImage = png
	return f
}

func (f *fakeAcfunQRService) QRStart(context.Context) (acfun.QRCode, error) {
	select {
	case f.started <- struct{}{}:
	default:
	}
	return acfun.QRCode{Token: "tok", Signature: "sig", Image: f.qrImage}, nil
}

func (f *fakeAcfunQRService) QRWait(ctx context.Context, token, signature string) (string, error) {
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case <-f.scanCh:
	}
	if f.waitErr != nil {
		return "", f.waitErr
	}
	return "sig2", nil
}

func (f *fakeAcfunQRService) QRAccept(ctx context.Context, token, signature string) (map[string]string, error) {
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-f.acceptCh:
	}
	if f.acceptEr != nil {
		return nil, f.acceptEr
	}
	return f.cookies, nil
}

func (f *fakeAcfunQRService) Profile(context.Context) (acfun.Account, error) {
	return f.profile, nil
}

// Cookies lets the QR flow save and restore the session around a rejected
// login, like *acfun.Client does.
func (f *fakeAcfunService) Cookies() map[string]string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.cookies
}

func newAcfunQRTest(t *testing.T, svc acfun.Service) (*app, *acfunApp) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	a := withRoots(&app{
		pages:        []*page{stub("推荐", 1)},
		posted:       make(chan func(), 64),
		settingsFile: filepath.Join(t.TempDir(), "settings.json"),
		volume:       1,
		speeds:       [modeCount]float64{modeAcfun: 1},
		mode:         modeAcfun,
	})
	d := &acfunApp{svc: svc}
	a.ac = d
	return a, d
}

// TestAcfunQRLoginFlow drives the native QR sign-in the way the Douyin mode's
// login panel works: a code appears, the phone scans it, the phone confirms,
// and the collected session is saved and applied.
func TestAcfunQRLoginFlow(t *testing.T) {
	svc := newFakeAcfunQRService(t)
	a, d := newAcfunQRTest(t, svc)
	a.acfunOpenLogin(d)
	tt := newTester(a)
	t.Cleanup(func() { a.acfunClose(d) })

	if !d.loginOpen || !d.qr.active {
		t.Fatalf("QR panel did not open: loginOpen=%v active=%v", d.loginOpen, d.qr.active)
	}
	<-svc.started
	if !drainDrama(a, tt, func() bool { return d.qr.image != nil }) {
		t.Fatalf("QR image did not arrive: %+v", d.qr)
	}
	if d.qr.status != "打开 AcFun App，扫一扫登录" {
		t.Fatalf("status after code = %q", d.qr.status)
	}
	if !tt.HasText("登录 AcFun") || !tt.HasText("网页登录") || !tt.HasText("以后再说") {
		t.Fatalf("QR panel missing texts: %q", tt.Texts())
	}

	close(svc.scanCh)
	if !drainDrama(a, tt, func() bool { return d.qr.scanned }) {
		t.Fatalf("scanned state not shown: %+v", d.qr)
	}
	if d.qr.status != "已扫码，请在手机上确认登录" {
		t.Fatalf("status after scan = %q", d.qr.status)
	}
	if !tt.HasText("已扫码，请在手机上确认登录") {
		t.Fatalf("scanned text missing: %q", tt.Texts())
	}

	close(svc.acceptCh)
	if !drainDrama(a, tt, func() bool { return d.signedIn && !d.loginOpen }) {
		t.Fatalf("login not applied: signedIn=%v open=%v qr=%+v toast=%q", d.signedIn, d.loginOpen, d.qr, a.toast)
	}
	if d.qr.active || d.qr.image != nil {
		t.Fatalf("QR state left behind: %+v", d.qr)
	}
	if d.account.Name != "扫码A站用户" || d.account.UserID != "42" {
		t.Fatalf("account = %+v", d.account)
	}
	if len(svc.cookies) == 0 {
		t.Fatal("cookies not handed to the auth service")
	}
	b, err := os.ReadFile(acfunCookiesPath())
	if err != nil || !strings.Contains(string(b), "tok-abc") {
		t.Fatalf("cookies not saved: %q, %v", b, err)
	}
}

// TestAcfunQRLoginExpired checks that an expired code keeps the image for the
// refresh overlay and says so instead of closing the dialog.
func TestAcfunQRLoginExpired(t *testing.T) {
	svc := newFakeAcfunQRService(t)
	svc.waitErr = acfun.ErrQRExpired
	a, d := newAcfunQRTest(t, svc)
	a.acfunOpenLogin(d)
	tt := newTester(a)
	t.Cleanup(func() { a.acfunClose(d) })

	<-svc.started
	if !drainDrama(a, tt, func() bool { return d.qr.image != nil }) {
		t.Fatalf("QR image did not arrive: %+v", d.qr)
	}
	close(svc.scanCh)
	if !drainDrama(a, tt, func() bool { return d.qr.expired }) {
		t.Fatalf("expired state not shown: %+v", d.qr)
	}
	if d.qr.status != "二维码已过期，请刷新" || d.qr.image == nil {
		t.Fatalf("expired state = %+v", d.qr)
	}
	if !tt.HasText("刷新二维码") {
		t.Fatalf("refresh button missing: %q", tt.Texts())
	}

	// Refreshing starts a second code, replacing the expired one.
	svc.scanCh = make(chan struct{})
	a.acfunStartQR(d)
	if !drainDrama(a, tt, func() bool {
		return d.qr.image != nil && !d.qr.expired && d.qr.status == "打开 AcFun App，扫一扫登录"
	}) {
		t.Fatalf("refreshed code not shown: %+v", d.qr)
	}
}

// TestAcfunQRLoginRejected keeps an unverified session out: when the profile
// check rejects the confirmed cookies, the previous cookies come back and the
// panel shows the error.
func TestAcfunQRLoginRejected(t *testing.T) {
	svc := newFakeAcfunQRService(t)
	svc.profile = acfun.Account{} // no UserID: AcFun did not accept the session
	svc.fakeAcfunService.SetCookies(map[string]string{"acPasstoken": "old"})
	a, d := newAcfunQRTest(t, svc)
	a.acfunOpenLogin(d)
	tt := newTester(a)
	t.Cleanup(func() { a.acfunClose(d) })

	<-svc.started
	if !drainDrama(a, tt, func() bool { return d.qr.image != nil }) {
		t.Fatalf("QR image did not arrive: %+v", d.qr)
	}
	close(svc.scanCh)
	if !drainDrama(a, tt, func() bool { return d.qr.scanned }) {
		t.Fatalf("scanned state not shown")
	}
	close(svc.acceptCh)
	if !drainDrama(a, tt, func() bool { return d.qr.failed }) {
		t.Fatalf("failure not shown: %+v", d.qr)
	}
	if !strings.HasPrefix(d.qr.status, "登录校验失败：") || d.qr.image != nil {
		t.Fatalf("failed state = %+v", d.qr)
	}
	if d.signedIn || !d.loginOpen {
		t.Fatalf("signedIn=%v loginOpen=%v", d.signedIn, d.loginOpen)
	}
	if got := svc.fakeAcfunService.cookies; got["acPasstoken"] != "old" {
		t.Fatalf("previous cookies not restored: %v", got)
	}
	if !tt.HasText(d.qr.status) {
		t.Fatalf("error text missing: %q", tt.Texts())
	}
}

// TestAcfunQRSwitchToWebLogin checks the 网页登录 escape hatch: the QR poll
// stops and the in-app login page takes over.
func TestAcfunQRSwitchToWebLogin(t *testing.T) {
	svc := newFakeAcfunQRService(t)
	a, d := newAcfunQRTest(t, svc)
	a.acfunOpenLogin(d)
	tt := newTester(a)
	t.Cleanup(func() { a.acfunClose(d) })

	<-svc.started
	if !drainDrama(a, tt, func() bool { return d.qr.image != nil }) {
		t.Fatalf("QR image did not arrive: %+v", d.qr)
	}
	// While the scan poll is blocked, switch to the web login.
	a.acfunOpenWebLogin(d)
	if !drainDrama(a, tt, func() bool { return !d.qr.active }) {
		t.Fatalf("web login did not take over: %+v", d.qr)
	}
	if d.qr.status != "" || d.qr.image != nil {
		t.Fatalf("QR state not cleared: %+v", d.qr)
	}
	if d.loginOpen != true || d.webLoginErr == "" {
		t.Fatalf("expected the headless WebView to report an error: open=%v err=%q", d.loginOpen, d.webLoginErr)
	}
}
