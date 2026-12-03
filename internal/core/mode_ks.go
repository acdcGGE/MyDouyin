package core

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"douyin/internal/ks"
	"douyin/internal/media"
)

const (
	ModeKs = "ks"
)

func init() {
	constructors[ModeKs] = newKsMode
}

// ksMode is MyKuaishou: Kuaishou (快手) short videos, via JustOneAPI.
// Needs a JustOneAPI token configured via ImportAuth.
type ksMode struct {
	base
	e   *env
	svc *ks.Client
}

func newKsMode(e *env) (adapter, error) {
	return &ksMode{e: e}, nil
}

func (k *ksMode) Info(_ context.Context) ModeInfo {
	tok := k.e.tokenFor(ModeKs)
	return ModeInfo{
		Ready:     tok != "",
		SignedIn:  tok != "",
		NeedsLogin: true,
	}
}

func (k *ksMode) Channels(ctx context.Context) ([]ChannelTab, error) {
	tok := k.e.tokenFor(ModeKs)
	if tok == "" {
		return []ChannelTab{{ID: "ks-trending", Title: "热榜话题", Kind: "shelves"}}, nil
	}
	c := ks.New(ks.Config{Token: tok})
	words, err := c.HotList(ctx)
	if err != nil {
		return []ChannelTab{{ID: "ks-trending", Title: "热榜话题", Kind: "shelves"}}, nil
	}
	out := []ChannelTab{{ID: "ks-trending", Title: "热榜话题", Kind: "shelves"}}
	for _, w := range words {
		id := "ks-topic:" + w.Word
		out = append(out, ChannelTab{ID: id, Title: w.Word, Kind: "grid"})
	}
	return out, nil
}

func (k *ksMode) Feed(ctx context.Context, q FeedQuery) (FeedPage, error) {
	tok := k.e.tokenFor(ModeKs)
	if tok == "" {
		return FeedPage{}, errNeedAuth("My快手 需要 JustOneAPI token")
	}
	c := ks.New(ks.Config{Token: tok})
	page := 1
	if q.Cursor != "" {
		if p, err := fmt.Sscanf(q.Cursor, "page:%d", &page); err != nil || p != 1 {
			// leave default
		}
	}
	keyword := "搞笑" // default feed keyword
	if strings.HasPrefix(q.Channel, "ks-topic:") {
		keyword = strings.TrimPrefix(q.Channel, "ks-topic:")
	}
	items, err := c.SearchVideos(ctx, keyword, page)
	if err != nil {
		return FeedPage{}, err
	}
	var out []FeedItem
	for _, it := range items {
		cov := it.CoverURL
		if cov == "" && len(it.MainURLs) > 0 {
			cov = it.MainURLs[0].URL
		}
		out = append(out, FeedItem{
			ID:      it.PhotoId,
			Title:   it.Caption,
			Author:  it.UserName,
			Cover:   cov,
			SiteKey: ModeKs,
			Extra: map[string]any{
				"duration":  it.DurationMs,
				"likes":     it.LikeCount,
				"play_count": it.PlayCount,
				"caption":   it.Caption,
			},
		})
	}
	next := fmt.Sprintf("page:%d", page+1)
	return FeedPage{Items: out, NextCursor: next}, nil
}

func (k *ksMode) Detail(ctx context.Context, q DetailQuery) (Detail, error) {
	tok := k.e.tokenFor(ModeKs)
	if tok == "" {
		return Detail{}, errNeedAuth("My快手 需要 JustOneAPI token")
	}
	c := ks.New(ks.Config{Token: tok})
	d, err := c.VideoDetail(ctx, q.ID)
	if err != nil {
		return Detail{}, err
	}
	cov := ""
	if len(d.CoverThumb) > 0 {
		cov = d.CoverThumb[0].URL
	} else if len(d.MainMVURLs) > 0 {
		cov = d.MainMVURLs[0].URL
	}
	playURL := d.BestPlayURL()
	duration := time.Duration(d.DurationMs) * time.Millisecond
	return Detail{
		ID:        d.PhotoId,
		Title:     d.Caption,
		Author:    d.UserName,
		AuthorAvatar: d.HeadURL,
		Cover:     cov,
		Duration:  duration,
		SiteKey:   ModeKs,
		Extra: map[string]any{
			"play_url":      playURL,
			"likes":         d.LikeCount,
			"comments":      d.CommentCount,
			"shares":        d.ShareCount,
			"play_count":    d.PlayCount,
			"video_id":      d.PhotoId,
		},
	}, nil
}

func (k *ksMode) Search(ctx context.Context, q, cursor string) (SearchSection, error) {
	tok := k.e.tokenFor(ModeKs)
	if tok == "" {
		return SearchSection{}, errNeedAuth("My快手 需要 JustOneAPI token")
	}
	c := ks.New(ks.Config{Token: tok})
	page := 1
	if cursor != "" {
		fmt.Sscanf(cursor, "page:%d", &page)
	}
	items, err := c.SearchVideos(ctx, q, page)
	if err != nil {
		return SearchSection{}, err
	}
	var results []SearchResult
	for _, it := range items {
		cov := it.CoverURL
		if cov == "" && len(it.MainURLs) > 0 {
			cov = it.MainURLs[0].URL
		}
		results = append(results, SearchResult{
			ID:      it.PhotoId,
			Title:   it.Caption,
			Author:  it.UserName,
			Cover:   cov,
			SiteKey: ModeKs,
		})
	}
	return SearchSection{Items: results, NextCursor: fmt.Sprintf("page:%d", page+1)}, nil
}

func (k *ksMode) Comments(ctx context.Context, id, cursor string) (CommentPage, error) {
	tok := k.e.tokenFor(ModeKs)
	if tok == "" {
		return CommentPage{}, errNeedAuth("My快手 需要 JustOneAPI token")
	}
	c := ks.New(ks.Config{Token: tok})
	p, err := c.VideoComments(ctx, id, cursor)
	if err != nil {
		return CommentPage{}, err
	}
	var out []CommentItem
	for _, c := range p.Comments {
		out = append(out, CommentItem{
			ID:       c.CommentId,
			Author:   c.UserName,
			Avatar:   c.UserHead,
			Content:  c.Content,
			Likes:    c.LikeCount,
			Created:  time.Unix(c.CreateTime, 0),
			Replies:  int32(c.ReplyCount),
		})
	}
	return CommentPage{Items: out, NextCursor: p.Cursor, HasMore: p.HasMore}, nil
}

// Play registers the video stream on scope. Kuaishou videos are plain MP4
// direct links — no proxy, no decryption, no signed URLs needed.
func (k *ksMode) Play(ctx context.Context, scope *PlayScope, req PlayRequest) (PlaySession, error) {
	playURL, _ := req.Extra["play_url"].(string)
	if playURL == "" {
		// fall back: load detail
		tok := k.e.tokenFor(ModeKs)
		if tok == "" {
			return PlaySession{}, errNeedAuth("My快手 需要 JustOneAPI token")
		}
		c := ks.New(ks.Config{Token: tok})
		d, err := c.VideoDetail(ctx, req.ID)
		if err != nil {
			return PlaySession{}, err
		}
		playURL = d.BestPlayURL()
	}
	if playURL == "" {
		return PlaySession{}, errors.New("快手视频没有可用播放地址")
	}
	scope.RegisterSingle(media.SingleSource{
		URL:    playURL,
		Client: &http.Client{},
	})
	return PlaySession{}, nil
}

func (k *ksMode) Hot(ctx context.Context) ([]string, error) {
	tok := k.e.tokenFor(ModeKs)
	if tok == "" {
		return nil, nil
	}
	c := ks.New(ks.Config{Token: tok})
	words, err := c.HotList(ctx)
	if err != nil {
		return nil, nil
	}
	out := make([]string, 0, len(words))
	for _, w := range words {
		out = append(out, w.Word)
	}
	return out, nil
}

func (k *ksMode) ImportAuth(_ context.Context, raw []byte) (AuthState, error) {
	var body struct {
		Token string `json:"token"`
	}
	if err := jsonUnmarshal(raw, &body); err != nil || body.Token == "" {
		return AuthState{}, errors.New("需要 JustOneAPI token（JSON: {\"token\": \"...\"}）")
	}
	k.e.saveToken(ModeKs, body.Token)
	return AuthState{SignedIn: true, NeedsLogin: false}, nil
}

func (k *ksMode) Logout(_ context.Context) error {
	k.e.saveToken(ModeKs, "")
	return nil
}

func (k *ksMode) Auth(_ context.Context) AuthState {
	tok := k.e.tokenFor(ModeKs)
	return AuthState{SignedIn: tok != "", NeedsLogin: true}
}
