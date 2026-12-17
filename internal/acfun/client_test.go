package acfun

import (
	"encoding/json"
	"testing"
)

// AcFun's article SSR state carries channel as one object or as an array of
// them; both shapes must give the channel name, and a lone object uses
// parentName.
func TestArticleChannelName(t *testing.T) {
	cases := []struct {
		raw  string
		want string
	}{
		{`{"name":"动画","parentName":"动画"}`, "动画"},
		{`{"parentName":"游戏"}`, "游戏"},
		{`[{"name":"音乐"},{"name":"舞蹈"}]`, "音乐"},
		{`[{"parentName":"游戏"}]`, "游戏"},
		{`[]`, ""},
		{``, ""},
	}
	for _, c := range cases {
		if got := articleChannelName(json.RawMessage(c.raw)); got != c.want {
			t.Errorf("articleChannelName(%s) = %q, want %q", c.raw, got, c.want)
		}
	}
}

func TestAuthorIDFromHref(t *testing.T) {
	cases := map[string]string{
		"/u/12345":                         "12345",
		"https://www.acfun.cn/u/67890?x=1": "67890",
		"54321":                            "54321",
		"  /u/7/  ":                        "7",
		"":                                 "",
	}
	for in, want := range cases {
		if got := authorIDFromHref(in); got != want {
			t.Errorf("authorIDFromHref(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestParseClockRejectsOverflow(t *testing.T) {
	if d := parseClock("999999999999999999:00"); d != 0 {
		t.Fatalf("parseClock overflow = %v, want 0", d)
	}
	if d := parseClock("12:34"); d != 12*60*1e9+34*1e9 {
		t.Fatalf("parseClock(12:34) = %v", d)
	}
	if d := parseClock("1:02:03"); d != 3723*1e9 {
		t.Fatalf("parseClock(1:02:03) = %v", d)
	}
}

func TestValidMediaURL(t *testing.T) {
	for _, ok := range []string{"https://cdn.example.com/a.m3u8?x=1"} {
		if _, valid := validMediaURL(ok); !valid {
			t.Errorf("validMediaURL(%q) rejected", ok)
		}
	}
	for _, bad := range []string{"", "http://cdn.example.com/a.m3u8", "file:///etc/passwd", "https:///nohost", "javascript:alert(1)"} {
		if _, valid := validMediaURL(bad); valid {
			t.Errorf("validMediaURL(%q) accepted", bad)
		}
	}
}
