// Package xifan talks to the 西饭短剧 public catalog (xifan-api-cn.youlishipin.com).
package xifan

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"douyin/internal/shortdrama"
)

// BaseURL is the public API host the app calls directly.
const BaseURL = "https://xifan-api-cn.youlishipin.com"

// Client is a 西饭 catalog client. The zero value is not usable; call New.
type Client struct {
	HTTP *http.Client

	mu      sync.Mutex
	genres  []genreEntry
	genreAt time.Time
}

type genreEntry struct {
	shortdrama.Genre
	categoryID int64
	version    int
}

// New returns a client with a bounded timeout.
func New() *Client {
	return &Client{HTTP: &http.Client{Timeout: 15 * time.Second}}
}

func (c *Client) client() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return http.DefaultClient
}

// get fetches one API path and returns its result object.
func (c *Client) get(ctx context.Context, path string, params url.Values) (json.RawMessage, error) {
	q := url.Values{}
	for k, v := range params {
		q[k] = v
	}
	q.Set("version", "2001001")
	q.Set("androidVersionCode", "28")
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, BaseURL+path+"?"+q.Encode(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0")
	req.Header.Set("Accept", "application/json")
	resp, err := c.client().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("xifan: HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, err
	}
	var env struct {
		Ret    int             `json:"ret"`
		Result json.RawMessage `json:"result"`
	}
	if err := json.Unmarshal(body, &env); err != nil {
		return nil, err
	}
	if env.Ret != 0 || len(env.Result) == 0 || string(env.Result) == "null" {
		return nil, errors.New("xifan: invalid result")
	}
	return env.Result, nil
}

type categoryVo struct {
	CategoryID    int64        `json:"categoryId"`
	OppoCategory  string       `json:"oppoCategory"`
	Version       int          `json:"version"`
	SubCategories []categoryVo `json:"subCategories"`
}

type duanjuVo struct {
	DuanjuID      string   `json:"duanjuId"`
	Title         string   `json:"title"`
	CoverImageURL string   `json:"coverImageUrl"`
	Total         int      `json:"total"`
	Source        string   `json:"source"`
	Categories    []string `json:"categories"`
}

type portalResp struct {
	Elements []struct {
		Contents []struct {
			DuanjuVo       *duanjuVo   `json:"duanjuVo"`
			CategoryItemVo *categoryVo `json:"categoryItemVo"`
		} `json:"contents"`
	} `json:"elements"`
	HasMore bool `json:"hasMore"`
}

func genreSlug(id int64, label string) string {
	return strconv.FormatInt(id, 10) + "-" + hex.EncodeToString([]byte(label))
}

var tagRe = regexp.MustCompile(`<[^>]*>`)

// plainText drops the markup some titles and tags carry, as <tag>…</tag>.
func plainText(s string) string {
	return strings.TrimSpace(tagRe.ReplaceAllString(s, ""))
}

// Genres lists the categories, cached for a few minutes.
func (c *Client) Genres(ctx context.Context) ([]shortdrama.Genre, error) {
	entries, err := c.genresCached(ctx, false)
	if err != nil {
		return nil, err
	}
	out := make([]shortdrama.Genre, len(entries))
	for i, e := range entries {
		out[i] = e.Genre
	}
	return out, nil
}

func (c *Client) genresCached(ctx context.Context, refresh bool) ([]genreEntry, error) {
	c.mu.Lock()
	if !refresh && len(c.genres) > 0 && time.Since(c.genreAt) < 5*time.Minute {
		out := append([]genreEntry(nil), c.genres...)
		c.mu.Unlock()
		return out, nil
	}
	c.mu.Unlock()

	raw, err := c.get(ctx, "/xifan/drama/portalPage", url.Values{"reqType": {"duanjuCategory"}})
	if err != nil {
		return nil, err
	}
	var r portalResp
	if err := json.Unmarshal(raw, &r); err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var entries []genreEntry
	for _, e := range r.Elements {
		for _, item := range e.Contents {
			cv := item.CategoryItemVo
			if cv == nil {
				continue
			}
			list := cv.SubCategories
			if len(list) == 0 {
				list = []categoryVo{*cv}
			}
			for _, sub := range list {
				label := plainText(sub.OppoCategory)
				if sub.CategoryID <= 0 || label == "" {
					continue
				}
				slug := genreSlug(sub.CategoryID, label)
				if seen[slug] {
					continue
				}
				seen[slug] = true
				version := sub.Version
				if version <= 0 {
					version = 1
				}
				entries = append(entries, genreEntry{
					Genre:      shortdrama.Genre{Slug: slug, Label: label},
					categoryID: sub.CategoryID,
					version:    version,
				})
			}
		}
	}
	if len(entries) == 0 {
		return nil, errors.New("xifan: no genres")
	}
	c.mu.Lock()
	c.genres, c.genreAt = entries, time.Now()
	c.mu.Unlock()
	return entries, nil
}

// Browse lists one page of a genre; an empty genre starts with 都市.
func (c *Client) Browse(ctx context.Context, genre string, page int) (shortdrama.Page, error) {
	if page < 1 {
		page = 1
	}
	entries, err := c.genresCached(ctx, false)
	if err != nil {
		return shortdrama.Page{}, err
	}
	var pick *genreEntry
	if genre != "" {
		for i := range entries {
			if entries[i].Slug == genre {
				pick = &entries[i]
				break
			}
		}
		if pick == nil {
			if entries, err = c.genresCached(ctx, true); err != nil {
				return shortdrama.Page{}, err
			}
			for i := range entries {
				if entries[i].Slug == genre {
					pick = &entries[i]
					break
				}
			}
		}
		if pick == nil {
			return shortdrama.Page{}, errors.New("xifan: unknown genre")
		}
	} else {
		for i := range entries {
			if entries[i].Label == "都市" {
				pick = &entries[i]
				break
			}
		}
		if pick == nil {
			pick = &entries[0]
		}
	}

	raw, err := c.get(ctx, "/xifan/drama/portalPage", url.Values{
		"reqType":         {"aggregationPage"},
		"offset":          {strconv.Itoa((page - 1) * 30)},
		"categoryId":      {strconv.FormatInt(pick.categoryID, 10)},
		"categoryNames":   {pick.Label},
		"categoryVersion": {strconv.Itoa(pick.version)},
	})
	if err != nil {
		return shortdrama.Page{}, err
	}
	var r portalResp
	if err := json.Unmarshal(raw, &r); err != nil {
		return shortdrama.Page{}, err
	}
	items := normalize(r)
	return shortdrama.Page{
		Items:   items,
		Genres:  publicGenres(entries),
		HasMore: r.HasMore && len(items) > 0,
	}, nil
}

func publicGenres(entries []genreEntry) []shortdrama.Genre {
	out := make([]shortdrama.Genre, len(entries))
	for i, e := range entries {
		out[i] = e.Genre
	}
	return out
}

func normalize(r portalResp) []shortdrama.Series {
	seen := map[string]bool{}
	var items []shortdrama.Series
	for _, e := range r.Elements {
		for _, item := range e.Contents {
			v := item.DuanjuVo
			if v == nil {
				continue
			}
			source := strings.TrimSpace(v.Source)
			id := strings.TrimSpace(v.DuanjuID)
			title := plainText(v.Title)
			if source == "" || id == "" || title == "" {
				continue
			}
			sid := "xifan:" + source + ":" + id
			if seen[sid] {
				continue
			}
			seen[sid] = true
			items = append(items, shortdrama.Series{
				ID:    sid,
				Title: title,
				Cover: cleanCover(v.CoverImageURL),
				Count: v.Total,
				Tags:  trimTags(v.Categories),
			})
		}
	}
	return items
}

func trimTags(in []string) []string {
	out := make([]string, 0, 4)
	for _, t := range in {
		if t = plainText(t); t != "" {
			out = append(out, t)
			if len(out) == 4 {
				break
			}
		}
	}
	return out
}

// cleanCover drops the image-process query that asks for WebP, which the
// desktop decoders do not all read; the plain URL serves a JPEG.
func cleanCover(u string) string {
	if i := strings.IndexByte(u, '?'); i >= 0 {
		return u[:i]
	}
	return u
}

// Search finds series by keyword.
func (c *Client) Search(ctx context.Context, keyword string, page int) (shortdrama.Page, error) {
	keyword = strings.TrimSpace(keyword)
	if keyword == "" {
		return shortdrama.Page{}, errors.New("xifan: empty keyword")
	}
	if page < 1 {
		page = 1
	}
	raw, err := c.get(ctx, "/xifan/search/getSearchList", url.Values{
		"keyword":   {keyword},
		"pageIndex": {strconv.Itoa(page)},
	})
	if err != nil {
		return shortdrama.Page{}, err
	}
	var r portalResp
	if err := json.Unmarshal(raw, &r); err != nil {
		return shortdrama.Page{}, err
	}
	items := normalize(r)
	return shortdrama.Page{Items: items, HasMore: r.HasMore && len(items) > 0}, nil
}

type detailResp struct {
	Source        string   `json:"source"`
	DuanjuID      string   `json:"duanjuId"`
	Title         string   `json:"title"`
	CoverImageURL string   `json:"coverImageUrl"`
	Categories    []string `json:"categories"`
	EpisodeList   []struct {
		EpisodeID string  `json:"episodeId"`
		Index     int     `json:"index"`
		Title     string  `json:"title"`
		Unlock    bool    `json:"unlock"`
		PlayURL   string  `json:"playUrl"`
		PlayURL2  string  `json:"playUrlV2"`
		Duration  float64 `json:"videoDuration"`
	} `json:"episodeList"`
}

// parseSeriesID splits xifan:{source}:{duanjuId}.
func parseSeriesID(id string) (source, duanju string, err error) {
	parts := strings.Split(strings.TrimSpace(id), ":")
	if len(parts) != 3 || parts[0] != "xifan" || parts[1] == "" || parts[2] == "" {
		return "", "", errors.New("xifan: invalid series id")
	}
	return parts[1], parts[2], nil
}

func (c *Client) fetchDetail(ctx context.Context, seriesID string) (detailResp, error) {
	source, duanju, err := parseSeriesID(seriesID)
	if err != nil {
		return detailResp{}, err
	}
	raw, err := c.get(ctx, "/xifan/drama/getDuanjuInfo", url.Values{
		"source":   {source},
		"duanjuId": {duanju},
	})
	if err != nil {
		return detailResp{}, err
	}
	var r detailResp
	if err := json.Unmarshal(raw, &r); err != nil {
		return detailResp{}, err
	}
	if r.Source != source || r.DuanjuID != duanju || len(r.EpisodeList) == 0 {
		return detailResp{}, errors.New("xifan: detail does not match request")
	}
	return r, nil
}

// Detail returns a series and its episodes, in episode order.
func (c *Client) Detail(ctx context.Context, seriesID string) (shortdrama.Detail, error) {
	r, err := c.fetchDetail(ctx, seriesID)
	if err != nil {
		return shortdrama.Detail{}, err
	}
	d := shortdrama.Detail{ID: seriesID, Title: plainText(r.Title), Cover: cleanCover(r.CoverImageURL)}
	if d.Title == "" {
		d.Title = "未命名短剧"
	}
	for i, ep := range r.EpisodeList {
		idx := ep.Index
		if idx <= 0 {
			idx = i + 1
		}
		title := plainText(ep.Title)
		if title == "" {
			title = fmt.Sprintf("第 %d 集", idx)
		}
		id := strings.TrimSpace(ep.EpisodeID)
		if id == "" {
			continue
		}
		d.Episodes = append(d.Episodes, shortdrama.Episode{
			ID:     seriesID + ":" + id,
			Title:  title,
			Index:  idx,
			Locked: !ep.Unlock || strings.TrimSpace(ep.PlayURL) == "" && strings.TrimSpace(ep.PlayURL2) == "",
		})
	}
	sort.SliceStable(d.Episodes, func(i, j int) bool { return d.Episodes[i].Index < d.Episodes[j].Index })
	if len(d.Episodes) == 0 {
		return shortdrama.Detail{}, errors.New("xifan: no episodes")
	}
	return d, nil
}

// Play returns the address of one unlocked episode.
func (c *Client) Play(ctx context.Context, episodeID string) (shortdrama.Play, error) {
	parts := strings.Split(strings.TrimSpace(episodeID), ":")
	if len(parts) != 4 || parts[0] != "xifan" || parts[3] == "" {
		return shortdrama.Play{}, errors.New("xifan: invalid episode id")
	}
	seriesID := strings.Join(parts[:3], ":")
	r, err := c.fetchDetail(ctx, seriesID)
	if err != nil {
		return shortdrama.Play{}, err
	}
	want := parts[3]
	for _, ep := range r.EpisodeList {
		if ep.EpisodeID != want {
			continue
		}
		if !ep.Unlock {
			return shortdrama.Play{
				Locked: true,
				Reason: fmt.Sprintf("第 %d 集当前锁定，请在官方 App 确认可看范围", ep.Index),
			}, nil
		}
		link := strings.TrimSpace(ep.PlayURL)
		if link == "" {
			link = strings.TrimSpace(ep.PlayURL2)
		}
		if link == "" {
			return shortdrama.Play{}, errors.New("xifan: no play address")
		}
		return shortdrama.Play{URL: link}, nil
	}
	return shortdrama.Play{}, errors.New("xifan: episode not found")
}
