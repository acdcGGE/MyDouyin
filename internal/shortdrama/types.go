// Package shortdrama defines the catalog surface shared by the short-drama
// sources (西饭 and 河马), so the desktop shell can show either with one UI.
package shortdrama

import "context"

// Genre is one browsable category of a source.
type Genre struct {
	Slug  string
	Label string
}

// Series is one drama in a list.
type Series struct {
	ID    string
	Title string
	Cover string
	Count int
	Tags  []string
}

// Episode is one part of a series.
type Episode struct {
	ID     string
	Title  string
	Index  int
	Locked bool
}

// Detail is a series with its episodes.
type Detail struct {
	ID       string
	Title    string
	Cover    string
	Episodes []Episode
}

// Page is one page of a catalog list.
type Page struct {
	Items   []Series
	Genres  []Genre
	HasMore bool
}

// Play is where an episode plays, or that it is locked.
type Play struct {
	URL    string
	Locked bool
	Reason string
}

// Service is the catalog and playback surface both sources implement.
type Service interface {
	Genres(ctx context.Context) ([]Genre, error)
	Browse(ctx context.Context, genre string, page int) (Page, error)
	Search(ctx context.Context, keyword string, page int) (Page, error)
	Detail(ctx context.Context, seriesID string) (Detail, error)
	Play(ctx context.Context, episodeID string) (Play, error)
}
