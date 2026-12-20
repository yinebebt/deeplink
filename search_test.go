package deeplink_test

import (
	"context"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/yinebebt/deeplink"
	"github.com/yinebebt/deeplink/sqlitestore"
)

// searchStores runs fn against every store that ships with the module
// (Redis needs a server, and goes through the same scan as memory).
func searchStores(t *testing.T, fn func(t *testing.T, store deeplink.Store, svc *deeplink.Service)) {
	t.Helper()
	stores := map[string]func(t *testing.T) deeplink.Store{
		"memory": func(*testing.T) deeplink.Store { return deeplink.NewMemoryStore() },
		"sqlite": func(t *testing.T) deeplink.Store {
			s, err := sqlitestore.New(filepath.Join(t.TempDir(), "s.db"))
			if err != nil {
				t.Fatalf("sqlitestore.New: %v", err)
			}
			t.Cleanup(func() { _ = s.Close() })
			return s
		},
	}
	for name, mk := range stores {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			store := mk(t)
			svc, err := deeplink.New(deeplink.Config{BaseURL: "https://l.test", Store: store})
			if err != nil {
				t.Fatalf("New: %v", err)
			}
			svc.Register(deeplink.RedirectProcessor{})
			svc.Register(otherProcessor{})
			t.Cleanup(func() { _ = svc.Close() })
			fn(t, store, svc)
		})
	}
}

type otherProcessor struct{}

func (otherProcessor) Type() string                                  { return "other" }
func (otherProcessor) Process(context.Context, *deeplink.Link) error { return nil }

// seed saves links directly so tests control CreatedAt (newest last here).
func seed(t *testing.T, store deeplink.Store, links ...*deeplink.Link) {
	t.Helper()
	base := time.Now().Add(-time.Hour).UTC()
	for i, l := range links {
		if l.Type == "" {
			l.Type = "redirect"
		}
		l.CreatedAt = base.Add(time.Duration(i) * time.Minute).Format(time.RFC3339)
		if err := store.Save(context.Background(), l.ShortID, l); err != nil {
			t.Fatalf("Save(%s): %v", l.ShortID, err)
		}
	}
}

func ids(links []deeplink.LinkResponse) []string {
	out := make([]string, len(links))
	for i, l := range links {
		out[i] = l.ShortID
	}
	return out
}

func sorted(s []string) []string { s = slices.Clone(s); slices.Sort(s); return s }

func TestSearch(t *testing.T) {
	t.Parallel()
	searchStores(t, func(t *testing.T, store deeplink.Store, svc *deeplink.Service) {
		ctx := context.Background()
		past := time.Now().Add(-time.Minute).UTC().Format(time.RFC3339)
		seed(t, store,
			&deeplink.Link{ShortID: "gen", URL: "https://go.dev/blog/intro-generics", Title: "Go generics guide", Tags: []string{"go"}},
			&deeplink.Link{ShortID: "web", URL: "https://example.com/http", Title: "HTTP servers", Description: "Writing web servers in Go", Tags: []string{"go", "web"}},
			&deeplink.Link{ShortID: "css", URL: "https://example.com/css", Title: "CSS grid", Tags: []string{"web"}},
			&deeplink.Link{ShortID: "ml", URL: "https://example.com/ml", Title: "Intro", Tags: []string{"machine-learning"}},
			&deeplink.Link{ShortID: "oth", Type: "other", URL: "https://example.com/o", Title: "Other generics", Tags: []string{"go"}},
			&deeplink.Link{ShortID: "old", URL: "https://example.com/old", Title: "Expired generics", Tags: []string{"go"}, ExpiresAt: past},
			&deeplink.Link{ShortID: "del", URL: "https://example.com/del", Title: "Deleted generics", Tags: []string{"go"}},
		)
		if err := store.Delete(ctx, "del"); err != nil {
			t.Fatalf("Delete: %v", err)
		}

		cases := []struct {
			name string
			q    deeplink.Query
			want []string
		}{
			{"prefix on title", deeplink.Query{Text: "generic"}, []string{"gen", "oth"}},
			{"description", deeplink.Query{Text: "writing"}, []string{"web"}},
			{"url", deeplink.Query{Text: "go.dev"}, []string{"gen"}},
			{"tag as text", deeplink.Query{Text: "machine"}, []string{"ml"}},
			{"all terms", deeplink.Query{Text: "web servers"}, []string{"web"}},
			{"tags AND", deeplink.Query{Tags: []string{"go", "web"}}, []string{"web"}},
			{"hash tag in text", deeplink.Query{Text: "#web grid"}, []string{"css"}},
			{"type", deeplink.Query{Type: "other"}, []string{"oth"}},
			{"type and text", deeplink.Query{Type: "redirect", Text: "generics"}, []string{"gen"}},
			{"exact url", deeplink.Query{URL: "https://example.com/css"}, []string{"css"}},
			{"no match", deeplink.Query{Text: "rust"}, []string{}},
		}
		for _, tc := range cases {
			got, _, err := svc.Search(ctx, tc.q)
			if err != nil {
				t.Fatalf("%s: Search error = %v", tc.name, err)
			}
			if !slices.Equal(sorted(ids(got)), sorted(tc.want)) {
				t.Errorf("%s: got %v, want %v", tc.name, ids(got), tc.want)
			}
		}

		// Without text: newest first, short links prefixed.
		got, _, err := svc.Search(ctx, deeplink.Query{Tags: []string{"web"}})
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(ids(got), []string{"css", "web"}) {
			t.Errorf("order = %v, want [css web]", ids(got))
		}
		if got[0].ShortLink != "https://l.test/css" {
			t.Errorf("ShortLink = %q", got[0].ShortLink)
		}
	})
}

func TestSearch_HostileText(t *testing.T) {
	t.Parallel()
	searchStores(t, func(t *testing.T, store deeplink.Store, svc *deeplink.Service) {
		seed(t, store, &deeplink.Link{ShortID: "a", URL: "https://e.com", Title: "AND or NOT"})
		for _, text := range []string{`"`, `AND`, `*`, `NEAR(`, `-`, ``, `🙂`, `a" OR "b`, `title:x`, `^`, `(`, `'; DROP TABLE links; --`} {
			if _, _, err := svc.Search(context.Background(), deeplink.Query{Text: text}); err != nil {
				t.Errorf("Search(%q) error = %v", text, err)
			}
		}
	})
}

func TestSearch_Pagination(t *testing.T) {
	t.Parallel()
	searchStores(t, func(t *testing.T, store deeplink.Store, svc *deeplink.Service) {
		links := make([]*deeplink.Link, 0, 5)
		for _, id := range []string{"a", "b", "c", "d", "e"} {
			links = append(links, &deeplink.Link{ShortID: id, URL: "https://e.com/" + id, Title: "page " + id})
		}
		seed(t, store, links...)

		var seen []string
		var cursor uint64
		for range 10 {
			page, next, err := svc.Search(context.Background(), deeplink.Query{Text: "page", Limit: 2, Cursor: cursor})
			if err != nil {
				t.Fatal(err)
			}
			seen = append(seen, ids(page)...)
			if next == 0 {
				break
			}
			cursor = next
		}
		if !slices.Equal(sorted(seen), []string{"a", "b", "c", "d", "e"}) {
			t.Fatalf("pages = %v, want each of a..e once", seen)
		}

		// A cursor past the end, however large, is an empty page.
		page, next, err := svc.Search(context.Background(), deeplink.Query{Text: "page", Cursor: 1 << 63})
		if err != nil || len(page) != 0 || next != 0 {
			t.Fatalf("Search past the end = %v, %d, %v; want empty", ids(page), next, err)
		}
	})
}

func TestTags(t *testing.T) {
	t.Parallel()
	searchStores(t, func(t *testing.T, store deeplink.Store, svc *deeplink.Service) {
		ctx := context.Background()
		seed(t, store,
			&deeplink.Link{ShortID: "a", URL: "https://e.com/a", Tags: []string{"go", "web"}},
			&deeplink.Link{ShortID: "b", URL: "https://e.com/b", Tags: []string{"go"}},
			&deeplink.Link{ShortID: "c", Type: "other", URL: "https://e.com/c", Tags: []string{"go", "rust"}},
			&deeplink.Link{ShortID: "d", URL: "https://e.com/d", Tags: []string{"gone"}},
		)
		if err := store.Delete(ctx, "d"); err != nil {
			t.Fatal(err)
		}

		got, err := svc.Tags(ctx, "")
		if err != nil {
			t.Fatal(err)
		}
		want := []deeplink.TagCount{{Tag: "go", Count: 3}, {Tag: "rust", Count: 1}, {Tag: "web", Count: 1}}
		if !slices.Equal(got, want) {
			t.Errorf("Tags() = %v, want %v", got, want)
		}

		got, err = svc.Tags(ctx, "redirect")
		if err != nil {
			t.Fatal(err)
		}
		want = []deeplink.TagCount{{Tag: "go", Count: 2}, {Tag: "web", Count: 1}}
		if !slices.Equal(got, want) {
			t.Errorf("Tags(redirect) = %v, want %v", got, want)
		}
	})
}

func TestUpdate_ReindexesTags(t *testing.T) {
	t.Parallel()
	searchStores(t, func(t *testing.T, store deeplink.Store, svc *deeplink.Service) {
		ctx := context.Background()
		seed(t, store, &deeplink.Link{ShortID: "a", URL: "https://e.com/a", Title: "Before", Tags: []string{"old"}})

		newTags := []string{"new"}
		title := "After"
		if _, err := svc.Update(ctx, "a", deeplink.LinkPatch{Tags: &newTags, Title: &title}); err != nil {
			t.Fatal(err)
		}
		if got, _, _ := svc.Search(ctx, deeplink.Query{Tags: []string{"old"}}); len(got) != 0 {
			t.Errorf("old tag still matches: %v", ids(got))
		}
		if got, _, _ := svc.Search(ctx, deeplink.Query{Text: "after", Tags: []string{"new"}}); len(got) != 1 {
			t.Errorf("updated link not found: %v", ids(got))
		}
	})
}
