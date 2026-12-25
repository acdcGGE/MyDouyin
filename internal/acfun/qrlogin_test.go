package acfun

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// qrTestPNG is a 1x1 transparent PNG, enough to stand in for AcFun's code.
var qrTestPNG = []byte{
	0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a,
	0x00, 0x00, 0x00, 0x0d, 0x49, 0x48, 0x44, 0x52,
	0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
	0x08, 0x06, 0x00, 0x00, 0x00, 0x1f, 0x15, 0xc4,
	0x89, 0x00, 0x00, 0x00, 0x0a, 0x49, 0x44, 0x41,
	0x54, 0x78, 0x9c, 0x63, 0x00, 0x01, 0x00, 0x00,
	0x05, 0x00, 0x01, 0x0d, 0x0a, 0x2d, 0xb4, 0x00,
	0x00, 0x00, 0x00, 0x49, 0x45, 0x4e, 0x44, 0xae,
	0x42, 0x60, 0x82,
}

func withQRServer(t *testing.T, h http.HandlerFunc) {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	old := qrScanBase
	qrScanBase = srv.URL + "/rest/pc-direct/qr"
	t.Cleanup(func() { qrScanBase = old })
}

func TestQRLoginFlow(t *testing.T) {
	var sawStart, sawScan, sawAccept bool
	withQRServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("_") == "" {
			t.Errorf("%s missing _ timestamp", r.URL.Path)
		}
		switch {
		case r.URL.Path == "/rest/pc-direct/qr/start":
			sawStart = true
			if got := r.URL.Query().Get("type"); got != "WEB_LOGIN" {
				t.Errorf("start type = %q, want WEB_LOGIN", got)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"result":           0,
				"next":             "scanResult",
				"expireTime":       120000,
				"qrLoginToken":     "tok-1",
				"qrLoginSignature": "sig-1",
				"imageData":        base64.StdEncoding.EncodeToString(qrTestPNG),
			})
		case r.URL.Path == "/rest/pc-direct/qr/scanResult":
			sawScan = true
			if r.URL.Query().Get("qrLoginToken") != "tok-1" || r.URL.Query().Get("qrLoginSignature") != "sig-1" {
				t.Errorf("scanResult query = %s", r.URL.RawQuery)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"result":           0,
				"status":           "SCANNED",
				"qrLoginSignature": "sig-2",
			})
		case r.URL.Path == "/rest/pc-direct/qr/acceptResult":
			sawAccept = true
			if r.URL.Query().Get("qrLoginToken") != "tok-1" || r.URL.Query().Get("qrLoginSignature") != "sig-2" {
				t.Errorf("acceptResult query = %s", r.URL.RawQuery)
			}
			w.Header().Add("Set-Cookie", "acPasstoken=tok-abc; Path=/; Domain=.acfun.cn; HttpOnly")
			w.Header().Add("Set-Cookie", "auth_key=uid-7; Path=/; Domain=.acfun.cn")
			_ = json.NewEncoder(w).Encode(map[string]any{"result": 0, "status": "ACCEPTED"})
		default:
			http.NotFound(w, r)
		}
	})

	c := New()
	ctx := context.Background()
	code, err := c.QRStart(ctx)
	if err != nil {
		t.Fatalf("QRStart: %v", err)
	}
	if code.Token != "tok-1" || code.Signature != "sig-1" || string(code.Image) != string(qrTestPNG) || code.Expires != 120000*1e6 {
		t.Fatalf("QRStart = %+v", code)
	}
	sig, err := c.QRWait(ctx, code.Token, code.Signature)
	if err != nil {
		t.Fatalf("QRWait: %v", err)
	}
	if sig != "sig-2" {
		t.Fatalf("QRWait signature = %q, want sig-2", sig)
	}
	cookies, err := c.QRAccept(ctx, code.Token, sig)
	if err != nil {
		t.Fatalf("QRAccept: %v", err)
	}
	if cookies["acPasstoken"] != "tok-abc" || cookies["auth_key"] != "uid-7" {
		t.Fatalf("QRAccept cookies = %v", cookies)
	}
	if !sawStart || !sawScan || !sawAccept {
		t.Fatalf("endpoints hit: start=%v scan=%v accept=%v", sawStart, sawScan, sawAccept)
	}
}

func TestQRLoginErrors(t *testing.T) {
	cases := []struct {
		name string
		body map[string]any
		call func(c *Client) error
		want error
		sub  string
	}{
		{
			name: "scan expired",
			body: map[string]any{"result": 100400002, "error_msg": "token expired"},
			call: func(c *Client) error { _, err := c.QRWait(context.Background(), "tok", "sig"); return err },
			want: ErrQRExpired,
		},
		{
			name: "accept cancelled",
			body: map[string]any{"result": 100400004, "error_msg": "token canceled"},
			call: func(c *Client) error { _, err := c.QRAccept(context.Background(), "tok", "sig"); return err },
			want: ErrQRCanceled,
		},
		{
			name: "sign error",
			body: map[string]any{"result": 21, "error_msg": "sign error"},
			call: func(c *Client) error { _, err := c.QRWait(context.Background(), "tok", "sig"); return err },
			sub:  "sign error",
		},
		{
			name: "accept without cookies",
			body: map[string]any{"result": 0, "status": "ACCEPTED"},
			call: func(c *Client) error { _, err := c.QRAccept(context.Background(), "tok", "sig"); return err },
			sub:  "no session cookies",
		},
		{
			name: "start incomplete",
			body: map[string]any{"result": 0, "qrLoginToken": "tok"},
			call: func(c *Client) error { _, err := c.QRStart(context.Background()); return err },
			sub:  "incomplete",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			withQRServer(t, func(w http.ResponseWriter, r *http.Request) {
				_ = json.NewEncoder(w).Encode(tc.body)
			})
			err := tc.call(New())
			if err == nil {
				t.Fatal("expected an error")
			}
			if tc.want != nil && !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
			if tc.sub != "" && !strings.Contains(err.Error(), tc.sub) {
				t.Fatalf("err = %v, want substring %q", err, tc.sub)
			}
		})
	}
}
