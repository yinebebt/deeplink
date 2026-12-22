package resource

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/yinebebt/deeplink"
)

func newCollectionService(t *testing.T) (*deeplink.Service, deeplink.Store) {
	t.Helper()
	store := deeplink.NewMemoryStore()
	svc, err := deeplink.New(deeplink.Config{
		BaseURL:            "https://l.test",
		Store:              store,
		TemplateDir:        "../templates/default",
		ClickFlushInterval: 10 * time.Millisecond,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = svc.Close() })
	// No page fetches: resources here carry their own titles.
	svc.Register(New(WithClient(&http.Client{Timeout: time.Millisecond})))
	svc.Register(Collection{})
	svc.Register(deeplink.RedirectProcessor{})
	return svc, store
}

func get(svc *deeplink.Service, path string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	svc.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec
}

func mustCreate(t *testing.T, svc *deeplink.Service, l *deeplink.Link) string {
	t.Helper()
	u, err := svc.Create(context.Background(), l)
	if err != nil {
		t.Fatalf("Create(%s): %v", l.Title, err)
	}
	return strings.TrimPrefix(u, "https://l.test/")
}

func TestCollection_RequiresTags(t *testing.T) {
	t.Parallel()
	svc, _ := newCollectionService(t)
	for _, meta := range []map[string]any{nil, {"tags": []any{}}, {"tags": []any{" ", "#"}}} {
		_, err := svc.Create(context.Background(), &deeplink.Link{Type: CollectionType, Title: "x", Metadata: meta})
		if err == nil {
			t.Errorf("Create(metadata=%v) succeeded, want 400", meta)
		}
	}
}

func TestCollection_Page(t *testing.T) {
	t.Parallel()
	svc, store := newCollectionService(t)
	ctx := context.Background()

	// Created in order, so "both" is newer than "goOnly".
	goOnly := mustCreate(t, svc, &deeplink.Link{Type: Type, URL: "https://go.dev/a", Title: "Go only", Description: "first", Tags: []string{"go"}})
	time.Sleep(1100 * time.Millisecond) // created_at has second resolution
	both := mustCreate(t, svc, &deeplink.Link{Type: Type, URL: "https://go.dev/b", Title: "Go and web", Tags: []string{"go", "web"}})
	mustCreate(t, svc, &deeplink.Link{Type: Type, URL: "https://css.dev/", Title: "Web only", Tags: []string{"web"}})

	goList := mustCreate(t, svc, &deeplink.Link{Type: CollectionType, Title: "Go reading", Description: "What I keep coming back to",
		ImageURL: "https://img.test/card.png", Metadata: map[string]any{"tags": []string{"#Go"}}})
	goWeb := mustCreate(t, svc, &deeplink.Link{Type: CollectionType, Metadata: map[string]any{"tags": []any{"go", "web"}}})

	page := pageJSON(t, svc, goList)
	if got := itemIDs(page); strings.Join(got, ",") != both+","+goOnly {
		t.Fatalf("go collection items = %v, want [%s %s] newest first", got, both, goOnly)
	}
	if page.Title != "Go reading" || page.ShortURL != "https://l.test/"+goList {
		t.Errorf("page = %+v", page)
	}
	if got := itemIDs(pageJSON(t, svc, goWeb)); strings.Join(got, ",") != both {
		t.Fatalf("go+web items = %v, want [%s]", got, both)
	}

	// Live membership: new links join, deleted ones leave.
	later := mustCreate(t, svc, &deeplink.Link{Type: Type, URL: "https://go.dev/c", Title: "Later", Tags: []string{"go"}})
	if err := svc.Delete(ctx, goOnly); err != nil {
		t.Fatal(err)
	}
	got := itemIDs(pageJSON(t, svc, goList))
	slices.Sort(got)
	want := []string{later, both}
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("after changes items = %v, want %v", got, want)
	}

	// HTML page: own card, items through short links, nothing private.
	rec := get(svc, "/"+goList)
	body := rec.Body.String()
	if rec.Code != http.StatusOK {
		t.Fatalf("page status = %d", rec.Code)
	}
	for _, want := range []string{
		`<meta property="og:title" content="Go reading">`,
		`<meta property="og:image" content="https://img.test/card.png">`,
		`href="https://l.test/` + both + `"`,
		"What I keep coming back to",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("page missing %q", want)
		}
	}
	for _, leak := range []string{"clicks", "metadata", "https://go.dev/b"} {
		if strings.Contains(body, leak) {
			t.Errorf("page leaks %q", leak)
		}
	}
	raw := get(svc, "/"+goList+"?format=json").Body.String()
	for _, leak := range []string{"clicks", "metadata", "https://go.dev/b"} {
		if strings.Contains(raw, leak) {
			t.Errorf("json leaks %q", leak)
		}
	}

	// Opening the page counts a click on the collection; JSON does not.
	time.Sleep(50 * time.Millisecond)
	if n, _ := store.Clicks(ctx, goList); n != 1 {
		t.Errorf("collection clicks = %d, want 1 (HTML view only)", n)
	}

	// Deleted or expired collections are gone.
	if err := svc.Delete(ctx, goWeb); err != nil {
		t.Fatal(err)
	}
	if rec := get(svc, "/"+goWeb); rec.Code != http.StatusNotFound {
		t.Errorf("deleted collection status = %d, want 404", rec.Code)
	}
}

// A collection lists short links and resources alike, never other collections.
func TestCollection_ListsEveryLinkType(t *testing.T) {
	t.Parallel()
	svc, _ := newCollectionService(t)
	ctx := context.Background()

	site := mustCreate(t, svc, &deeplink.Link{Type: "redirect", URL: "https://me.test/", Title: "My site", Tags: []string{"about-me"}})
	talk := mustCreate(t, svc, &deeplink.Link{Type: Type, URL: "https://talks.test/1", Title: "My talk", Tags: []string{"about-me"}})
	about := mustCreate(t, svc, &deeplink.Link{Type: CollectionType, Title: "About me", Metadata: map[string]any{"tags": []string{"about-me"}}})
	tags := []string{"about-me"}
	if _, err := svc.Update(ctx, about, deeplink.LinkPatch{Tags: &tags}); err != nil {
		t.Fatal(err)
	}

	got := itemIDs(pageJSON(t, svc, about))
	slices.Sort(got)
	want := []string{site, talk}
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("items = %v, want %v (no collections)", got, want)
	}
}

// GET /pages lists every collection's public data, and nothing else.
func TestCollection_PagesList(t *testing.T) {
	t.Parallel()
	svc, _ := newCollectionService(t)

	site := mustCreate(t, svc, &deeplink.Link{Type: "redirect", URL: "https://me.test/", Title: "My site", Tags: []string{"about-me", "private-note"}})
	mustCreate(t, svc, &deeplink.Link{Type: Type, URL: "https://go.dev/a", Title: "Unshared", Tags: []string{"go"}})
	about := mustCreate(t, svc, &deeplink.Link{Type: CollectionType, Title: "About me", Metadata: map[string]any{"tags": []string{"about-me"}}})

	rec := get(svc, "/pages")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	var pages []CollectionPage
	if err := json.Unmarshal(rec.Body.Bytes(), &pages); err != nil {
		t.Fatal(err)
	}
	if len(pages) != 1 || pages[0].ShortURL != "https://l.test/"+about || !slices.Equal(pages[0].Tags, []string{"about-me"}) {
		t.Fatalf("pages = %+v, want only the about-me collection", pages)
	}
	if got := itemIDs(pages[0]); !slices.Equal(got, []string{site}) {
		t.Fatalf("items = %v, want [%s]", got, site)
	}
	for _, leak := range []string{"Unshared", "private-note", "clicks"} {
		if strings.Contains(rec.Body.String(), leak) {
			t.Errorf("GET /pages exposes %q", leak)
		}
	}
}

func TestCollection_Order(t *testing.T) {
	t.Parallel()
	svc, _ := newCollectionService(t)
	ctx := context.Background()

	a := mustCreate(t, svc, &deeplink.Link{Type: Type, URL: "https://go.dev/a", Title: "A", Tags: []string{"go"}})
	b := mustCreate(t, svc, &deeplink.Link{Type: Type, URL: "https://go.dev/b", Title: "B", Tags: []string{"go"}})
	c := mustCreate(t, svc, &deeplink.Link{Type: Type, URL: "https://go.dev/c", Title: "C", Tags: []string{"go"}})
	coll := mustCreate(t, svc, &deeplink.Link{Type: CollectionType, Metadata: map[string]any{
		// Repeats, blanks and unknown IDs are dropped or ignored.
		"tags": []string{"go"}, orderKey: []any{c, "gone", a, " ", c},
	}})

	stored, err := svc.Get(ctx, coll)
	if err != nil {
		t.Fatal(err)
	}
	if got := metaStrings(stored.Metadata[orderKey]); strings.Join(got, ",") != c+",gone,"+a {
		t.Errorf("stored order = %v, want [%s gone %s]", got, c, a)
	}

	// b is not arranged, so it comes first; then c, a.
	if got := itemIDs(pageJSON(t, svc, coll)); strings.Join(got, ",") != b+","+c+","+a {
		t.Fatalf("items = %v, want [%s %s %s]", got, b, c, a)
	}

	// Reordering replaces the list; an empty one goes back to newest first.
	meta := map[string]any{"tags": []string{"go"}, orderKey: []string{a, b, c}}
	if _, err := svc.Update(ctx, coll, deeplink.LinkPatch{Metadata: meta}); err != nil {
		t.Fatal(err)
	}
	if got := itemIDs(pageJSON(t, svc, coll)); strings.Join(got, ",") != a+","+b+","+c {
		t.Fatalf("after update items = %v, want [%s %s %s]", got, a, b, c)
	}
	if _, err := svc.Update(ctx, coll, deeplink.LinkPatch{Metadata: map[string]any{"tags": []string{"go"}, orderKey: []string{}}}); err != nil {
		t.Fatal(err)
	}
	stored, _ = svc.Get(ctx, coll)
	if _, ok := stored.Metadata[orderKey]; ok {
		t.Errorf("empty order kept: %v", stored.Metadata[orderKey])
	}
}

func pageJSON(t *testing.T, svc *deeplink.Service, id string) CollectionPage {
	t.Helper()
	rec := get(svc, "/"+id+"?format=json")
	if rec.Code != http.StatusOK {
		t.Fatalf("json status = %d; %s", rec.Code, rec.Body.String())
	}
	var p CollectionPage
	if err := json.NewDecoder(rec.Body).Decode(&p); err != nil {
		t.Fatal(err)
	}
	return p
}

func itemIDs(p CollectionPage) []string {
	out := make([]string, len(p.Items))
	for i, it := range p.Items {
		out[i] = strings.TrimPrefix(it.ShortURL, "https://l.test/")
	}
	return out
}
