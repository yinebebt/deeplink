package resource

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/yinebebt/deeplink"
)

// CollectionType is the link type name of collections.
const CollectionType = "collection"

// MaxCollectionItems caps the links listed on one collection page.
const MaxCollectionItems = 200

// Collection is a public page listing every live link that has all of its
// tags, newest first.
//
// Metadata: "tags" (required) and "type" (the type listed, default
// "resource").
type Collection struct{}

var (
	_ deeplink.Processor   = Collection{}
	_ deeplink.PageBuilder = Collection{}
)

func (Collection) Type() string { return CollectionType }

// Process validates the filter. A collection has no destination URL.
func (Collection) Process(_ context.Context, link *deeplink.Link) error {
	tags, err := deeplink.NormalizeTags(metaStrings(link.Metadata["tags"]))
	if err != nil {
		return err
	}
	if len(tags) == 0 {
		return deeplink.NewError(fmt.Errorf("collection without tags"), http.StatusBadRequest,
			"metadata.tags needs at least one tag")
	}
	link.SetMeta("tags", tags)
	if link.Meta("type") == "" {
		link.SetMeta("type", Type)
	}
	link.URL = ""
	if link.Title == "" {
		link.Title = "#" + strings.Join(tags, " #")
	}
	return nil
}

// CollectionPage is the page data and the ?format=json body; only these
// fields are published.
type CollectionPage struct {
	Title       string           `json:"title"`
	Description string           `json:"description,omitempty"`
	ImageURL    string           `json:"image_url,omitempty"`
	ShortURL    string           `json:"short_url"`
	Tags        []string         `json:"tags"`
	Items       []CollectionItem `json:"items"`

	// For the template only.
	SiteName    string `json:"-"`
	Locale      string `json:"-"`
	Lang        string `json:"-"`
	TwitterSite string `json:"-"`
}

// CollectionItem is one listed link. Its own tags are left out: tags beyond
// the collection's may be private.
type CollectionItem struct {
	Title       string `json:"title"`
	ShortURL    string `json:"short_url"`
	Domain      string `json:"domain"`
	Description string `json:"description,omitempty"`
	SavedAt     string `json:"saved_at"`
}

// BuildPage lists the collection's live members.
func (Collection) BuildPage(ctx context.Context, svc *deeplink.Service, link *deeplink.Link) (any, error) {
	tags := metaStrings(link.Metadata["tags"])
	listType := link.Meta("type")
	if listType == "" {
		listType = Type
	}

	found, _, err := svc.Search(ctx, deeplink.Query{Type: listType, Tags: tags, Limit: MaxCollectionItems})
	if err != nil {
		return nil, err
	}

	cfg := svc.Config()
	locale := link.Locale
	if locale == "" {
		locale = cfg.Locale
	}
	page := CollectionPage{
		Title:       link.Title,
		Description: link.Description,
		ImageURL:    link.ImageURL,
		ShortURL:    cfg.BaseURL + link.ShortID,
		Tags:        tags,
		Items:       make([]CollectionItem, 0, len(found)),
		SiteName:    cfg.SiteName,
		Locale:      locale,
		Lang:        lang(locale),
		TwitterSite: cfg.TwitterSite,
	}
	for _, l := range found {
		page.Items = append(page.Items, CollectionItem{
			Title:       l.Title,
			ShortURL:    l.ShortLink,
			Domain:      domain(l.URL),
			Description: l.Description,
			SavedAt:     l.CreatedAt,
		})
	}
	return page, nil
}

// metaStrings reads a string list from metadata, which holds []string when
// set in Go and []any after a JSON round trip.
func metaStrings(v any) []string {
	switch vs := v.(type) {
	case []string:
		return vs
	case []any:
		out := make([]string, 0, len(vs))
		for _, x := range vs {
			if s, ok := x.(string); ok {
				out = append(out, s)
			}
		}
		return out
	case string:
		return strings.Split(vs, ",")
	}
	return nil
}

func domain(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return strings.TrimPrefix(u.Hostname(), "www.")
}

// lang is the language subtag of an OG locale ("en_US" -> "en").
func lang(locale string) string {
	if i := strings.IndexAny(locale, "_-"); i > 0 {
		locale = locale[:i]
	}
	if locale == "" {
		return "en"
	}
	return strings.ToLower(locale)
}
