// Package ks wraps JustOneAPI's public Kuaishou (快手) endpoints.
//
// All endpoints need a JustOneAPI token configured in user settings.
// https://docs.justoneapi.com/zh/api/kuaishou/
package ks

import (
	"context"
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

const baseURL = "https://api.justoneapi.com"

var ErrNoToken = errors.New("快手 API 需要 JustOneAPI token")
var ErrBadToken = errors.New("快手 API token 无效")
var ErrRateLimit = errors.New("快手 API 超出速率限制")

// Config is the ks client's required configuration.
type Config struct {
	Token string
}

// Client is a thin wrapper around JustOneAPI's Kuaishou endpoints.
type Client struct {
	cfg Config
	http *http.Client
}

// New creates a ks client.
func New(cfg Config) *Client {
	return &Client{
		cfg: cfg,
		http: &http.Client{Timeout: 120 * time.Second},
	}
}

type apiEnvelope struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
}

func (c *Client) call(ctx context.Context, path string, q url.Values, out any) error {
	if strings.TrimSpace(c.cfg.Token) == "" {
		return ErrNoToken
	}
	if q == nil {
		q = url.Values{}
	}
	q.Set("token", c.cfg.Token)
	full := baseURL + path + "?" + q.Encode()
	req, err := http.NewRequestWithContext(ctx, "GET", full, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "MyDouyin-KS/0.1")
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	var env apiEnvelope
	if err := json.Unmarshal(body, &env); err != nil {
		return fmt.Errorf("ks api unmarshal: %w", err)
	}
	switch env.Code {
	case 0:
		// ok
	case 100:
		return ErrBadToken
	case 302:
		return ErrRateLimit
	case 303:
		return fmt.Errorf("快手 API 超出每日配额")
	default:
		return fmt.Errorf("快手 API error code=%d msg=%s", env.Code, env.Message)
	}
	if out != nil && len(env.Data) > 0 {
		return json.Unmarshal(env.Data, out)
	}
	return nil
}

// --- HotList ---

type HotWord struct {
	Rank     int    `json:"rank"`
	Word     string `json:"word"`
	HotValue string `json:"hot_value"`
}

func (c *Client) HotList(ctx context.Context) ([]HotWord, error) {
	var words []HotWord
	if err := c.call(ctx, "/api/kuaishou/hot-list/v1", nil, &words); err != nil {
		return nil, err
	}
	return words, nil
}

// --- Search Video (V2 page-based) ---

type VideoSearchItem struct {
	PhotoId   string `json:"photoId"`
	Caption   string `json:"caption"`
	UserName  string `json:"user_name"`
	UserId    int64  `json:"user_id"`
	MainURLs  []struct { URL string `json:"url"` } `json:"main_mv_urls"`
	CoverURL  string `json:"cover_url"`
	ShortURL  string `json:"short_video_url"`
	LikeCount int64  `json:"like_count"`
	PlayCount int64  `json:"play_count"`
	DurationMs int64 `json:"duration"`
}

func (c *Client) SearchVideos(ctx context.Context, keyword string, page int) ([]VideoSearchItem, error) {
	q := url.Values{}
	q.Set("keyword", keyword)
	q.Set("page", strconv.Itoa(page))
	var items []VideoSearchItem
	if err := c.call(ctx, "/api/kuaishou/search-video/v2", q, &items); err != nil {
		return nil, err
	}
	return items, nil
}

// --- Video Detail (V2) ---

type StreamRep struct {
	URL        string `json:"url"`
	MaxBitrate int64  `json:"maxBitrate"`
	Width      int    `json:"width"`
	Height     int    `json:"height"`
	Mute       bool   `json:"mute"`
	Quality    int    `json:"quality"`
	QualityLabel string `json:"qualityLabel"`
	BackupURL  []string `json:"backupUrl"`
}

type VideoDetail struct {
	PhotoId   string `json:"photoId"`
	Caption   string `json:"caption"`
	UserName  string `json:"user_name"`
	UserId    int64  `json:"user_id"`
	HeadURL   string `json:"headurl"`
	LikeCount int64  `json:"like_count"`
	CommentCount int64 `json:"comment_count"`
	PlayCount int64  `json:"play_count"`
	ShareCount int64 `json:"share_count"`
	DurationMs int64 `json:"duration"`
	CoverThumb []struct { URL string `json:"url"` } `json:"cover_thumbnail_urls"`
	MainMVURLs []struct { URL string `json:"url"` } `json:"main_mv_urls"`
	Manifest   struct {
		Adaptation []struct {
			Representation []StreamRep `json:"representation"`
		} `json:"adaptationSet"`
	} `json:"streamManifest"`
}

func (c *Client) VideoDetail(ctx context.Context, videoID string) (*VideoDetail, error) {
	q := url.Values{}
	q.Set("videoId", videoID)
	var d VideoDetail
	if err := c.call(ctx, "/api/kuaishou/get-video-detail/v2", q, &d); err != nil {
		return nil, err
	}
	return &d, nil
}

// BestPlayURL picks the first playable URL from detail, preferring main_mv_urls
// (direct MP4) over streamManifest representations.
func (d *VideoDetail) BestPlayURL() string {
	if len(d.MainMVURLs) > 0 && d.MainMVURLs[0].URL != "" {
		return d.MainMVURLs[0].URL
	}
	for _, ad := range d.Manifest.Adaptation {
		for _, rep := range ad.Representation {
			if !rep.Mute && rep.URL != "" {
				return rep.URL
			}
		}
	}
	return ""
}

// --- Comments ---

type CommentItem struct {
	CommentId  string `json:"comment_id"`
	UserId     int64  `json:"user_id"`
	UserName   string `json:"user_name"`
	UserHead   string `json:"head_url"`
	Content    string `json:"content"`
	CreateTime int64  `json:"create_time"`
	LikeCount  int64  `json:"like_count"`
	ReplyCount int    `json:"reply_count"`
	Cursor     string `json:"cursor"`
}

type CommentPage struct {
	Comments []CommentItem `json:"comments"`
	Cursor   string        `json:"cursor"`
	HasMore  bool          `json:"has_more"`
}

func (c *Client) VideoComments(ctx context.Context, videoID, cursor string) (*CommentPage, error) {
	q := url.Values{}
	q.Set("videoId", videoID)
	if cursor != "" {
		q.Set("cursor", cursor)
	}
	var out CommentPage
	if err := c.call(ctx, "/api/kuaishou/video-comments/v1", q, &out); err != nil {
		return nil, err
	}
	return &out, nil
}
