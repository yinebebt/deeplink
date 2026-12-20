package deeplink

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"unicode"
)

// DefaultSearchLimit is the page size when a query sets none. Larger limits
// are capped at [ListCap].
const DefaultSearchLimit = 50

// Query filters links for [Service.Search]. All set fields must match.
type Query struct {
	// Type limits results to one link type; empty means every type.
	Type string
	// Text must match title, description, URL or tags term by term; the last
	// term also matches as a prefix. [Service.Search] turns "#tag" terms into
	// Tags.
	Text string
	// Tags must all be present on a link.
	Tags []string
	// URL matches the stored destination exactly.
	URL string
	// Limit is the page size; Cursor the opaque position from the previous
	// page (0 to start).
	Limit  int
	Cursor uint64
}

// TagCount is a tag and the number of live links carrying it.
type TagCount struct {
	Tag   string `json:"tag"`
	Count int    `json:"count"`
}

// Searcher is implemented by stores that search natively; others are
// scanned, up to [ListCap] links. Results are newest first unless ranked by
// Text, and ShortLink holds the bare short ID.
type Searcher interface {
	Search(ctx context.Context, q Query) ([]LinkResponse, uint64, error)
	Tags(ctx context.Context, linkType string) ([]TagCount, error)
}

// SearchTerms splits text into lowercase runs of letters and digits, so no
// query syntax gets through.
func SearchTerms(text string) []string {
	return strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
}

// Search returns a page of live links matching q and the next cursor (0 at
// the end).
func (s *Service) Search(ctx context.Context, q Query) ([]LinkResponse, uint64, error) {
	q, err := s.prepareQuery(q)
	if err != nil {
		return nil, 0, err
	}

	var out []LinkResponse
	var next uint64
	if searcher, ok := s.config.Store.(Searcher); ok {
		out, next, err = searcher.Search(ctx, q)
	} else {
		out, next, err = s.searchScan(ctx, q)
	}
	if err != nil {
		return nil, 0, NewError(err, http.StatusInternalServerError, "search failed")
	}
	for i := range out {
		out[i].ShortLink = s.config.BaseURL + out[i].ShortLink
	}
	return out, next, nil
}

// Tags returns the tags on live links of linkType (all types when empty),
// most used first.
func (s *Service) Tags(ctx context.Context, linkType string) ([]TagCount, error) {
	if searcher, ok := s.config.Store.(Searcher); ok {
		return searcher.Tags(ctx, linkType)
	}

	links, err := s.List(ctx, linkType, ListCap)
	if err != nil {
		return nil, err
	}
	counts := map[string]int{}
	for _, l := range links {
		for _, t := range l.Tags {
			counts[t]++
		}
	}
	out := make([]TagCount, 0, len(counts))
	for tag, n := range counts {
		out = append(out, TagCount{Tag: tag, Count: n})
	}
	sortTagCounts(out)
	return out, nil
}

func (s *Service) prepareQuery(q Query) (Query, error) {
	var text []string
	for _, word := range strings.Fields(q.Text) {
		if strings.HasPrefix(word, "#") {
			q.Tags = append(q.Tags, word)
		} else {
			text = append(text, word)
		}
	}
	q.Text = strings.Join(text, " ")

	tags, err := NormalizeTags(q.Tags)
	if err != nil {
		return q, err
	}
	q.Tags = tags

	if q.Limit <= 0 {
		q.Limit = DefaultSearchLimit
	}
	q.Limit = min(q.Limit, ListCap)
	return q, nil
}

// searchScan searches up to [ListCap] links in memory for stores without
// [Searcher], matching like the SQLite store.
func (s *Service) searchScan(ctx context.Context, q Query) ([]LinkResponse, uint64, error) {
	all, err := s.List(ctx, q.Type, ListCap)
	if err != nil {
		return nil, 0, err
	}
	terms := SearchTerms(q.Text)

	matched := make([]LinkResponse, 0, len(all))
	for _, l := range all {
		// List prefixes ShortLink; Search adds the prefix itself.
		l.ShortLink = l.ShortID
		if q.URL != "" && l.URL != q.URL {
			continue
		}
		if !hasAllTags(l.Tags, q.Tags) {
			continue
		}
		if len(terms) > 0 {
			hay := strings.ToLower(strings.Join([]string{l.Title, l.Description, l.URL, strings.Join(l.Tags, " ")}, " "))
			if !containsAll(hay, terms) {
				continue
			}
		}
		matched = append(matched, l)
	}
	slices.SortStableFunc(matched, func(a, b LinkResponse) int {
		return strings.Compare(b.CreatedAt, a.CreatedAt)
	})

	start := int(min(q.Cursor, uint64(len(matched))))
	end := min(start+q.Limit, len(matched))
	var next uint64
	if end < len(matched) {
		next = uint64(end)
	}
	return matched[start:end], next, nil
}

func hasAllTags(have, want []string) bool {
	for _, t := range want {
		if !slices.Contains(have, t) {
			return false
		}
	}
	return true
}

func containsAll(hay string, terms []string) bool {
	for _, t := range terms {
		if !strings.Contains(hay, t) {
			return false
		}
	}
	return true
}

func sortTagCounts(tags []TagCount) {
	slices.SortFunc(tags, func(a, b TagCount) int {
		if a.Count != b.Count {
			return b.Count - a.Count
		}
		return strings.Compare(a.Tag, b.Tag)
	})
}
