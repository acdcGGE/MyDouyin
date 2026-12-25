package acfun

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// AcFun's QR sign-in, the same flow acfun.cn/login runs in its page: start
// asks for a code, scanResult long-polls until the phone scans it (and hands
// back a fresh signature), then acceptResult waits for the confirmation and
// sets the session cookies. All three live on scan.acfun.cn rather than
// www.acfun.cn.
const (
	qrStartPath  = "/start"
	qrScanPath   = "/scanResult"
	qrAcceptPath = "/acceptResult"
)

// qrScanBase is the parent of the QR endpoints; a variable so tests can point
// it at a local server.
var qrScanBase = "https://scan.acfun.cn/rest/pc-direct/qr"

// qrPollTimeout bounds one long poll: AcFun's codes last 120s and the scan
// answer may come back only once the code expires.
const qrPollTimeout = 150 * time.Second

// ErrQRExpired is returned once a login code can no longer be used (the
// phone took too long to scan or confirm it).
var ErrQRExpired = errors.New("acfun: login code expired")

// ErrQRCanceled is returned when the confirmation was cancelled on the phone.
var ErrQRCanceled = errors.New("acfun: login cancelled on the phone")

// QRCode is one login code from QRStart.
type QRCode struct {
	Token     string
	Signature string
	Image     []byte        // the PNG AcFun drew for the code
	Expires   time.Duration // how long the code stays valid
}

// QRLoginService is AcFun's QR sign-in surface, implemented by *Client: the
// app draws the code natively and shows how far the phone has got, the way the
// Douyin mode's login panel does.
type QRLoginService interface {
	// QRStart asks for a new login code.
	QRStart(ctx context.Context) (QRCode, error)
	// QRWait blocks until the phone scans the code and returns the refreshed
	// signature acceptResult expects. An expired or cancelled code is
	// ErrQRExpired / ErrQRCanceled.
	QRWait(ctx context.Context, token, signature string) (string, error)
	// QRAccept blocks until the phone confirms the sign-in and returns the
	// session cookies AcFun set in the reply.
	QRAccept(ctx context.Context, token, signature string) (map[string]string, error)
}

var _ QRLoginService = (*Client)(nil)

// qrClient is the HTTP client for the long polls: unlike c.HTTP (20s) it has
// no overall timeout, so the context decides when a poll ends.
func (c *Client) qrClient() *http.Client {
	base := c.client()
	return &http.Client{Transport: base.Transport, CheckRedirect: base.CheckRedirect, Jar: base.Jar}
}

func (c *Client) qrDo(ctx context.Context, path string, q url.Values) ([]byte, []*http.Cookie, error) {
	if q == nil {
		q = url.Values{}
	}
	q.Set("_", strconv.FormatInt(time.Now().UnixMilli(), 10))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, qrScanBase+path+"?"+q.Encode(), nil)
	if err != nil {
		return nil, nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0 Safari/537.36")
	req.Header.Set("Referer", BaseURL+"/")
	req.Header.Set("Accept", "application/json, text/plain, */*")
	// The device id is all the scan endpoints want: sending the signed-in
	// session here would be a stale cookie riding on the new login.
	if did := c.Cookies()["_did"]; did != "" {
		req.Header.Set("Cookie", "_did="+did)
	}
	resp, err := c.qrClient().Do(req)
	if err != nil {
		return nil, nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, nil, statusError(resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, nil, err
	}
	return body, resp.Cookies(), nil
}

// qrResultError classifies a non-zero result from the scan endpoints. AcFun
// uses 100400002 for an expired token and 100400004 for one cancelled on the
// phone; other codes keep their message.
func qrResultError(result int, msg string) error {
	low := strings.ToLower(msg)
	switch {
	case result == 100400002 || strings.Contains(low, "expired"):
		return ErrQRExpired
	case result == 100400004 || strings.Contains(low, "cancel"):
		return ErrQRCanceled
	}
	return resultError("qr login", result, msg)
}

// QRStart asks scan.acfun.cn for a new login code.
func (c *Client) QRStart(ctx context.Context) (QRCode, error) {
	// The start call is a quick request; only the two polls below may hang.
	startCtx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	raw, _, err := c.qrDo(startCtx, qrStartPath, url.Values{"type": {"WEB_LOGIN"}})
	if err != nil {
		return QRCode{}, err
	}
	var env struct {
		Result           int    `json:"result"`
		ErrorMsg         string `json:"error_msg"`
		Msg              string `json:"msg"`
		QRLoginToken     string `json:"qrLoginToken"`
		QRLoginSignature string `json:"qrLoginSignature"`
		ImageData        string `json:"imageData"`
		ExpireTime       int64  `json:"expireTime"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return QRCode{}, fmt.Errorf("acfun: qr start: %w", err)
	}
	if env.Result != 0 {
		return QRCode{}, qrResultError(env.Result, firstNonEmpty(env.ErrorMsg, env.Msg))
	}
	if env.QRLoginToken == "" || env.QRLoginSignature == "" || env.ImageData == "" {
		return QRCode{}, errors.New("acfun: qr start: incomplete response")
	}
	img, err := base64.StdEncoding.DecodeString(env.ImageData)
	if err != nil || len(img) == 0 {
		return QRCode{}, errors.New("acfun: qr start: bad image data")
	}
	return QRCode{
		Token:     env.QRLoginToken,
		Signature: env.QRLoginSignature,
		Image:     img,
		Expires:   time.Duration(env.ExpireTime) * time.Millisecond,
	}, nil
}

// QRWait long-polls until the phone scans the code. AcFun holds the request
// until the scan happens or the code expires, and answers result 0 with
// status SCANNED and the signature the confirmation needs next.
func (c *Client) QRWait(ctx context.Context, token, signature string) (string, error) {
	pollCtx, cancel := context.WithTimeout(ctx, qrPollTimeout)
	defer cancel()
	raw, _, err := c.qrDo(pollCtx, qrScanPath, url.Values{
		"qrLoginToken":     {token},
		"qrLoginSignature": {signature},
	})
	if err != nil {
		return "", err
	}
	var env struct {
		Result           int    `json:"result"`
		ErrorMsg         string `json:"error_msg"`
		Msg              string `json:"msg"`
		QRLoginSignature string `json:"qrLoginSignature"`
		Status           string `json:"status"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return "", fmt.Errorf("acfun: qr scan: %w", err)
	}
	if env.Result != 0 {
		return "", qrResultError(env.Result, firstNonEmpty(env.ErrorMsg, env.Msg))
	}
	if env.Status != "SCANNED" {
		return "", fmt.Errorf("acfun: qr scan: unexpected status %q", env.Status)
	}
	if strings.TrimSpace(env.QRLoginSignature) == "" {
		return "", errors.New("acfun: qr scan: missing signature")
	}
	return env.QRLoginSignature, nil
}

// QRAccept long-polls until the phone confirms the sign-in, then returns the
// session cookies from the reply's Set-Cookie headers.
func (c *Client) QRAccept(ctx context.Context, token, signature string) (map[string]string, error) {
	pollCtx, cancel := context.WithTimeout(ctx, qrPollTimeout)
	defer cancel()
	raw, respCookies, err := c.qrDo(pollCtx, qrAcceptPath, url.Values{
		"qrLoginToken":     {token},
		"qrLoginSignature": {signature},
	})
	if err != nil {
		return nil, err
	}
	var env struct {
		Result   int    `json:"result"`
		ErrorMsg string `json:"error_msg"`
		Msg      string `json:"msg"`
		Status   string `json:"status"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, fmt.Errorf("acfun: qr accept: %w", err)
	}
	if env.Result != 0 {
		return nil, qrResultError(env.Result, firstNonEmpty(env.ErrorMsg, env.Msg))
	}
	if env.Status != "ACCEPTED" {
		return nil, fmt.Errorf("acfun: qr accept: unexpected status %q", env.Status)
	}
	cookies := make(map[string]string, len(respCookies))
	for _, ck := range respCookies {
		if ck.Name != "" && ck.Value != "" {
			cookies[ck.Name] = ck.Value
		}
	}
	if len(cookies) == 0 {
		return nil, errors.New("acfun: qr accept: no session cookies in the reply")
	}
	return cookies, nil
}
