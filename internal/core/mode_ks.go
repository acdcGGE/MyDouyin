package core

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"douyin/internal/ks"
	"douyin/internal/media"
)

// ModeKs is the TV-side adapter for Kuaishou (快手), backed by JustOneAPI.
// Token lives in <profileDir>/kuaishou-token.json.
const ModeKs Mode = "ks"

func init() { constructors[ModeKs] = newKsMode }

type ksMode struct {
	base
	e *env
}

func newKsMode(e *env) (adapter, error) {
	return &ksMode{e: e}, nil
}

// tokenFile is where ImportAuth writes the JustOneAPI token.
func (k *ksMode) tokenFile() string {
	if k.e == nil || k.e.profileDir == "" {
		return ""
	}
	return filepath.Join(k.e.profileDir, "kuaishou-token.json")
}

// loadToken reads JustOneAPI token from disk. Empty string means not set.
func (k *ksMode) loadToken() string {
	p := k.tokenFile()
	if p == "" {
		return ""
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return ""
	}
	var body struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(b, &body); err != nil {
		// tolerate a plain-text token file too
		return strings.TrimSpace(string(b))
	}
	return strings.TrimSpace(body.Token)
}

// saveToken writes the JustOneAPI token to disk. Empty clears it.
func (k *ksMode) saveToken(tok string) error {
	p := k.tokenFile()
	if p == "" {
		return nil
	}
	if tok == "" {
		_ = os.Remove(p)
		return nil
	}
	return writeFileAtomic(p, []byte(fmt.Sprintf(`{"token": %q}`, tok)))
}

func (k *ksMode) client() (*ks.Client, error) {
	tok := k.loadToken()
	if tok == "" {
		return nil, ErrNeedLogin("My快手 需要 JustOneAPI token：请在电脑端「设置 → 导入鉴权」中配置")
	}
	return ks.New(ks.Config{Token: tok}), nil
}

func (k *ksMode) Info(_ context.Context) ModeInfo {
	tok := k.loadToken()
	return ModeInfo{
		Ready:     tok != "",
		SignedIn:  tok != "",
		NeedsLogin: true,
	}
}

// ksChannels are the default grid + any hot topics (loaded lazily).
var ksChannels = []ChannelTab{
	{ID: "ks-trending", Title: "热榜话题", Kind: "grid"},
}

func (k *ksMode) Channels(ctx context.Context) ([]ChannelTab, error) {
	out := []ChannelTab{{ID: "ks-trending", Title: "热榜话题", Kind: "grid"}}
	c, err := k.client()
	if err != nil {
		return out, nil // no token → still show default
	}
	words, err := c.HotList(ctx)
	if err != nil {
		return out, nil
	}
	for _, w := range words {
		out = append(out, ChannelTab{ID: "ks-topic:" + w.Word, Title: w.Word, Kind: "grid"})
	}
	return out, nil
}

func (k *ksMode) Feed(ctx context.Context, q FeedQuery) (FeedPage, error) {
	c, err := k.client()
	if err != nil {
		return FeedPage{}, err
	}
	page := 1
	if q.Cursor != "" {
		fmt.Sscanf(q.Cursor, "page:%d", &page)
	}
	keyword := "搞笑"
	if strings.HasPrefix(q.Channel, "ks-topic:") {
		keyword = strings.TrimPrefix(q.Channel, "ks-topic:")
	}
	items, err := c.SearchVideos(ctx, keyword, page)
	if err != nil {
		return FeedPage{}, ErrUpstream(err)
	}
	var cards []MediaCard
	for _, it := range items {
		cov := it.CoverURL
		if cov == "" && len(it.MainURLs) > 0 {
			cov = it.MainURLs[0].URL
		}
		cards = append(cards, MediaCard{
			Source:    ModeKs,
			ID:        it.PhotoId,
			Title:     it.Caption,
			Author:    it.UserName,
			Cover:     cov,
			Aspect:    Aspect3x4,
			DurationSec: int(it.DurationMs / 1000),
		})
	}
	return FeedPage{Items: cards, NextCursor: fmt.Sprintf("page:%d", page+1)}, nil
}

func (k *ksMode) Detail(ctx context.Context, q DetailQuery) (Detail, error) {
	c, err := k.client()
	if err != nil {
		return Detail{}, err
	}
	d, err := c.VideoDetail(ctx, q.ID)
	if err != nil {
		return Detail{}, ErrUpstream(err)
	}
	cov := ""
	if len(d.CoverThumb) > 0 {
		cov = d.CoverThumb[0].URL
	} else if len(d.MainMVURLs) > 0 {
		cov = d.MainMVURLs[0].URL
	}
	sec := int(d.DurationMs / 1000)
	return Detail{
		Card: MediaCard{
			Source:      ModeKs,
			ID:          d.PhotoId,
			Title:       d.Caption,
			Author:      d.UserName,
			AuthorID:    strconv.FormatInt(d.UserId, 10),
			Cover:       cov,
			Aspect:      Aspect3x4,
			DurationSec: sec,
		},
		Description: d.Caption,
	}, nil
}

func (k *ksMode) Search(ctx context.Context, q, cursor string) (SearchSection, error) {
	c, err := k.client()
	if err != nil {
		return SearchSection{}, err
	}
	page := 1
	if cursor != "" {
		fmt.Sscanf(cursor, "page:%d", &page)
	}
	items, err := c.SearchVideos(ctx, q, page)
	if err != nil {
		return SearchSection{}, ErrUpstream(err)
	}
	var cards []MediaCard
	for _, it := range items {
		cov := it.CoverURL
		if cov == "" && len(it.MainURLs) > 0 {
			cov = it.MainURLs[0].URL
		}
		cards = append(cards, MediaCard{
			Source: ModeKs, ID: it.PhotoId, Title: it.Caption,
			Author: it.UserName, Cover: cov, Aspect: Aspect3x4,
		})
	}
	return SearchSection{Items: cards, NextCursor: fmt.Sprintf("page:%d", page+1)}, nil
}

func (k *ksMode) Comments(ctx context.Context, id, cursor string) (CommentPage, error) {
	c, err := k.client()
	if err != nil {
		return CommentPage{}, err
	}
	p, err := c.VideoComments(ctx, id, cursor)
	if err != nil {
		return CommentPage{}, ErrUpstream(err)
	}
	var out []Comment
	for _, cm := range p.Comments {
		replies := int64(cm.ReplyCount)
		out = append(out, Comment{
			ID:        cm.CommentId,
			Author:    cm.UserName,
			Avatar:    cm.UserHead,
			Text:      cm.Content,
			TimeText:  time.Unix(cm.CreateTime, 0).Format("2006-01-02 15:04"),
			LikeCount: cm.LikeCount,
			ReplyCount: replies,
		})
	}
	return CommentPage{Items: out, NextCursor: p.Cursor, HasMore: p.HasMore}, nil
}

func (k *ksMode) Hot(ctx context.Context) ([]string, error) {
	c, err := k.client()
	if err != nil {
		return nil, nil
	}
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

// Play resolves the KS video and registers its MP4 direct link on scope.
// Kuaishou gives plain MP4 URLs — no proxy, no decryption, no signed headers.
func (k *ksMode) Play(ctx context.Context, scope *PlayScope, req PlayRequest) (PlaySession, error) {
	c, err := k.client()
	if err != nil {
		return PlaySession{}, err
	}
	d, err := c.VideoDetail(ctx, req.ID)
	if err != nil {
		return PlaySession{}, ErrUpstream(err)
	}
	url := d.BestPlayURL()
	if url == "" {
		return PlaySession{}, &Error{
			Status: http.StatusUnprocessableEntity,
			Code:   "no_stream", Message: "快手视频没有可用的播放地址",
			Action: ActionNone,
		}
	}
	streamURL, err := scope.Stream(ctx, url, media.StreamOptions{}, true)
	if err != nil {
		return PlaySession{}, ErrUpstream(err)
	}
	return PlaySession{
		Source:     ModeKs,
		ID:         d.PhotoId,
		Title:      d.Caption,
		Author:     d.UserName,
		StreamURL:  streamURL,
		StreamType: "progressive",
		DurationSec: int(d.DurationMs / 1000),
		IsVertical: true,
		AspectRatio: 3.0 / 4.0,
		Actions: PlayActions{CanLike: false, CanCollect: false, CanFollow: false},
	}, nil
}

func (k *ksMode) ImportAuth(_ context.Context, raw []byte) (AuthState, error) {
	var body struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(raw, &body); err != nil || body.Token == "" {
		return AuthState{}, errBadRequest("需要 JustOneAPI token，JSON 形如 {\"token\": \"...\"}")
	}
	if err := k.saveToken(body.Token); err != nil {
		return AuthState{}, errBadRequest("token 保存失败：" + err.Error())
	}
	return AuthState{SignedIn: true, CanImport: true}, nil
}

func (k *ksMode) Logout(_ context.Context) error {
	return k.saveToken("")
}

func (k *ksMode) Auth(_ context.Context) AuthState {
	tok := k.loadToken()
	return AuthState{
		SignedIn:  tok != "",
		CanImport: true,
	}
}
