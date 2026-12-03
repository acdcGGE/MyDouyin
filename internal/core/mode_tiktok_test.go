package core

import (
	"encoding/json"
	"net/http"
	"testing"
)

// TikTok signs every call in a page; with no companion and no WebView the
// For You feed asks for one instead of reaching TikTok unsigned.
func TestTikTokFeedWithoutSignerAsksForCompanion(t *testing.T) {
	c, err := Start(t.TempDir(), t.TempDir(), Config{})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Stop()
	req, _ := http.NewRequest(http.MethodGet, c.Info().APIBaseURL+"/api/v1/modes/tiktok/feed?channel=foryou", nil)
	req.Header.Set("Authorization", "Bearer "+c.Info().Token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var env errorEnvelope
	_ = json.NewDecoder(resp.Body).Decode(&env)
	if resp.StatusCode != http.StatusServiceUnavailable || env.Error.Action != ActionCompanion {
		t.Fatalf("got %d %+v", resp.StatusCode, env)
	}
}
