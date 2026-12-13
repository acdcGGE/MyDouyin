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
		{`{"parentName":"游戏"}` , "游戏"},
		{`[{"name":"音乐"},{"name":"舞蹈"}]`, "音乐"},
		{`[]`, ""},
		{``, ""},
	}
	for _, c := range cases {
		if got := articleChannelName(json.RawMessage(c.raw)); got != c.want {
			t.Errorf("articleChannelName(%s) = %q, want %q", c.raw, got, c.want)
		}
	}
}
