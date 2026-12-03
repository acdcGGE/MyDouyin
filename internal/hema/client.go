// Package hema talks to the 河马剧场 public catalog (www.kuaikaw.cn).
package hema

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"douyin/internal/shortdrama"
)

// Origin is the site every request goes to.
const Origin = "https://www.kuaikaw.cn"

// Client is a 河马 catalog client; call New.
type Client struct {
	HTTP *http.Client

	mu      sync.Mutex
	genres  []shortdrama.Genre
	genreAt time.Time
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

func (c *Client) headers(req *http.Request, json bool) {
	req.Header.Set("User-Agent", "Mozilla/5.0")
	req.Header.Set("pname", "www.kuaikaw.cn")
	req.Header.Set("Origin", Origin)
	req.Header.Set("Referer", Origin+"/")
	if json {
		req.Header.Set("Accept", "application/json")
		req.Header.Set("Content-Type", "application/json")
	} else {
		req.Header.Set("Accept", "text/html")
	}
}

func (c *Client) get(ctx context.Context, path string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, Origin+path, nil)
	if err != nil {
		return "", err
	}
	c.headers(req, false)
	resp, err := c.client().Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("hema: HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return "", err
	}
	return string(body), nil
}

func (c *Client) post(ctx context.Context, path string, payload any) (json.RawMessage, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, Origin+path, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	c.headers(req, true)
	resp, err := c.client().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("hema: HTTP %d", resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, err
	}
	return raw, nil
}

// flexString reads a field served as a string or a number.
type flexString string

func (s *flexString) UnmarshalJSON(b []byte) error {
	b = bytes.TrimSpace(b)
	if len(b) == 0 || string(b) == "null" {
		*s = ""
		return nil
	}
	if b[0] == '"' {
		var v string
		if err := json.Unmarshal(b, &v); err != nil {
			return err
		}
		*s = flexString(v)
		return nil
	}
	var n json.Number
	if err := json.Unmarshal(b, &n); err != nil {
		return err
	}
	*s = flexString(n.String())
	return nil
}

func (s flexString) String() string { return string(s) }

func (s flexString) Int() int {
	n, _ := strconv.Atoi(string(s))
	return n
}

type book struct {
	BookID          flexString  `json:"bookId"`
	BookName        string      `json:"bookName"`
	CoverWap        string      `json:"coverWap"`
	TotalChapterNum flexString  `json:"totalChapterNum"`
	BookTypeThree   []typeThree `json:"bookTypeThree"`
}

type typeThree struct {
	ID   flexString `json:"id"`
	Name string     `json:"name"`
}

type browsePage struct {
	Page          flexString `json:"page"`
	TypeThreeID   flexString `json:"typeThreeId"`
	TypeThreeList []struct {
		Name         string       `json:"name"`
		TypeThreeIDs []flexString `json:"typeThreeIds"`
	} `json:"typeThreeList"`
	BookList []book `json:"bookList"`
}

var nextDataRe = regexp.MustCompile(`(?is)<script\b[^>]*\bid=["']__NEXT_DATA__["'][^>]*>(.*?)</script>`)

var tagRe = regexp.MustCompile(`<[^>]*>`)

// plainText drops the markup search results and titles carry, as <em>…</em>.
func plainText(s string) string {
	return strings.TrimSpace(tagRe.ReplaceAllString(s, ""))
}

// pageProps returns the __NEXT_DATA__ JSON object's pageProps.
func pageProps(html string) (json.RawMessage, error) {
	m := nextDataRe.FindStringSubmatch(html)
	if len(m) < 2 {
		return nil, errors.New("hema: no page data")
	}
	var data struct {
		Props struct {
			PageProps json.RawMessage `json:"pageProps"`
		} `json:"props"`
	}
	if err := json.Unmarshal([]byte(m[1]), &data); err != nil {
		return nil, err
	}
	if len(data.Props.PageProps) == 0 || string(data.Props.PageProps) == "null" {
		return nil, errors.New("hema: empty page data")
	}
	return data.Props.PageProps, nil
}

// Genres lists the browsable categories, cached for a few minutes.
func (c *Client) Genres(ctx context.Context) ([]shortdrama.Genre, error) {
	return c.genresCached(ctx, false)
}

func (c *Client) genresCached(ctx context.Context, refresh bool) ([]shortdrama.Genre, error) {
	c.mu.Lock()
	if !refresh && len(c.genres) > 0 && time.Since(c.genreAt) < 5*time.Minute {
		out := append([]shortdrama.Genre(nil), c.genres...)
		c.mu.Unlock()
		return out, nil
	}
	c.mu.Unlock()

	html, err := c.get(ctx, "/browse")
	if err != nil {
		return nil, err
	}
	raw, err := pageProps(html)
	if err != nil {
		return nil, err
	}
	var p browsePage
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var out []shortdrama.Genre
	for _, t := range p.TypeThreeList {
		label := plainText(t.Name)
		if label == "" || len(t.TypeThreeIDs) == 0 {
			continue
		}
		parts := make([]string, len(t.TypeThreeIDs))
		valid := true
		for i, id := range t.TypeThreeIDs {
			if id.String() == "" {
				valid = false
				break
			}
			parts[i] = id.String()
		}
		if !valid {
			continue
		}
		slug := strings.Join(parts, "-")
		if slug == "0" || seen[slug] {
			continue
		}
		seen[slug] = true
		out = append(out, shortdrama.Genre{Slug: slug, Label: label})
	}
	if len(out) == 0 {
		return nil, errors.New("hema: no genres")
	}
	c.mu.Lock()
	c.genres, c.genreAt = out, time.Now()
	c.mu.Unlock()
	return out, nil
}

func normalizeBooks(books []book) []shortdrama.Series {
	seen := map[string]bool{}
	var out []shortdrama.Series
	for _, b := range books {
		id := strings.TrimSpace(b.BookID.String())
		title := plainText(b.BookName)
		if id == "" || title == "" {
			continue
		}
		if seen[id] {
			continue
		}
		seen[id] = true
		tags := make([]string, 0, 4)
		for _, t := range b.BookTypeThree {
			if name := plainText(t.Name); name != "" {
				tags = append(tags, name)
				if len(tags) == 4 {
					break
				}
			}
		}
		out = append(out, shortdrama.Series{
			ID:    "hema:" + id,
			Title: title,
			Cover: strings.TrimSpace(b.CoverWap),
			Count: b.TotalChapterNum.Int(),
			Tags:  tags,
		})
	}
	return out
}

// Browse lists one page of a genre slug ("1170" or "589-1175"), or of 全部
// when genre is empty.
func (c *Client) Browse(ctx context.Context, genre string, page int) (shortdrama.Page, error) {
	if page < 1 {
		page = 1
	}
	slug := strings.TrimSpace(genre)
	if slug == "" {
		slug = "0"
	}
	path := "/browse/" + slug
	if page > 1 {
		path += "/" + strconv.Itoa(page)
	}
	html, err := c.get(ctx, path)
	if err != nil {
		return shortdrama.Page{}, err
	}
	raw, err := pageProps(html)
	if err != nil {
		return shortdrama.Page{}, err
	}
	var p browsePage
	if err := json.Unmarshal(raw, &p); err != nil {
		return shortdrama.Page{}, err
	}
	if p.Page.Int() > 0 && p.Page.Int() != page {
		return shortdrama.Page{}, errors.New("hema: page does not match request")
	}
	items := normalizeBooks(p.BookList)
	hasMore := false
	if len(items) > 0 {
		next := regexp.MustCompile(`<a\b[^>]*\shref=["']/browse/` + regexp.QuoteMeta(slug) + `/` + strconv.Itoa(page+1) + `["']`)
		hasMore = next.MatchString(html)
	}
	return shortdrama.Page{Items: items, HasMore: hasMore}, nil
}

// Search finds series by keyword.
func (c *Client) Search(ctx context.Context, keyword string, page int) (shortdrama.Page, error) {
	keyword = strings.TrimSpace(keyword)
	if keyword == "" {
		return shortdrama.Page{}, errors.New("hema: empty keyword")
	}
	if page < 1 {
		page = 1
	}
	raw, err := c.post(ctx, "/seo/video/6007", map[string]any{
		"sourceType": 1,
		"keyword":    keyword,
		"index":      page,
	})
	if err != nil {
		return shortdrama.Page{}, err
	}
	var env struct {
		RetCode int `json:"retCode"`
		Data    struct {
			IsMore    int    `json:"isMore"`
			TotalSize int    `json:"totalSize"`
			BookList  []book `json:"bookList"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return shortdrama.Page{}, err
	}
	if env.RetCode != 0 {
		return shortdrama.Page{}, errors.New("hema: search failed")
	}
	items := normalizeBooks(env.Data.BookList)
	return shortdrama.Page{Items: items, HasMore: env.Data.IsMore == 1 && len(items) > 0}, nil
}

type chapter struct {
	ChapterID      flexString `json:"chapterId"`
	ChapterName    string     `json:"chapterName"`
	IsCharge       flexString `json:"isCharge"`
	ChapterIndex   int        `json:"chapterIndex"`
	ChapterVideoVo struct {
		Mp4     string `json:"mp4"`
		Mp4720p string `json:"mp4720p"`
	} `json:"chapterVideoVo"`
}

type detailPage struct {
	BookInfoVo  book      `json:"bookInfoVo"`
	ChapterList []chapter `json:"chapterList"`
}

func (c *Client) fetchDetail(ctx context.Context, seriesID string) (detailPage, error) {
	id := strings.TrimPrefix(strings.TrimSpace(seriesID), "hema:")
	if id == "" || id == seriesID {
		return detailPage{}, errors.New("hema: invalid series id")
	}
	html, err := c.get(ctx, "/drama/"+id)
	if err != nil {
		return detailPage{}, err
	}
	raw, err := pageProps(html)
	if err != nil {
		return detailPage{}, err
	}
	var p detailPage
	if err := json.Unmarshal(raw, &p); err != nil {
		return detailPage{}, err
	}
	if p.BookInfoVo.BookID.String() != id || len(p.ChapterList) == 0 {
		return detailPage{}, errors.New("hema: detail does not match request")
	}
	return p, nil
}

// Detail returns a series and its episodes, in episode order.
func (c *Client) Detail(ctx context.Context, seriesID string) (shortdrama.Detail, error) {
	p, err := c.fetchDetail(ctx, seriesID)
	if err != nil {
		return shortdrama.Detail{}, err
	}
	title := plainText(p.BookInfoVo.BookName)
	if title == "" {
		title = "未命名短剧"
	}
	d := shortdrama.Detail{ID: "hema:" + p.BookInfoVo.BookID.String(), Title: title, Cover: p.BookInfoVo.CoverWap}
	for i, ch := range p.ChapterList {
		id := ch.ChapterID.String()
		if id == "" {
			continue
		}
		idx := ch.ChapterIndex
		if idx <= 0 {
			idx = i + 1
		}
		name := plainText(ch.ChapterName)
		if name == "" {
			name = fmt.Sprintf("第 %d 集", idx)
		}
		d.Episodes = append(d.Episodes, shortdrama.Episode{
			ID:    d.ID + ":" + id,
			Title: name,
			Index: idx,
			Locked: ch.IsCharge.String() != "0" ||
				strings.TrimSpace(ch.ChapterVideoVo.Mp4720p) == "" && strings.TrimSpace(ch.ChapterVideoVo.Mp4) == "",
		})
	}
	sort.SliceStable(d.Episodes, func(i, j int) bool { return d.Episodes[i].Index < d.Episodes[j].Index })
	if len(d.Episodes) == 0 {
		return shortdrama.Detail{}, errors.New("hema: no episodes")
	}
	return d, nil
}

// Play returns the address of one free episode.
func (c *Client) Play(ctx context.Context, episodeID string) (shortdrama.Play, error) {
	parts := strings.Split(strings.TrimSpace(episodeID), ":")
	if len(parts) != 3 || parts[0] != "hema" || parts[1] == "" || parts[2] == "" {
		return shortdrama.Play{}, errors.New("hema: invalid episode id")
	}
	seriesID := "hema:" + parts[1]
	p, err := c.fetchDetail(ctx, seriesID)
	if err != nil {
		return shortdrama.Play{}, err
	}
	for _, ch := range p.ChapterList {
		if ch.ChapterID.String() != parts[2] {
			continue
		}
		if ch.IsCharge.String() != "0" {
			return shortdrama.Play{
				Locked: true,
				Reason: fmt.Sprintf("第 %d 集当前锁定，请在河马官方平台确认可看范围", ch.ChapterIndex),
			}, nil
		}
		url := strings.TrimSpace(ch.ChapterVideoVo.Mp4720p)
		if url == "" {
			url = strings.TrimSpace(ch.ChapterVideoVo.Mp4)
		}
		if url == "" {
			return shortdrama.Play{}, errors.New("hema: no play address")
		}
		return shortdrama.Play{URL: url}, nil
	}
	return shortdrama.Play{}, errors.New("hema: episode not found")
}
