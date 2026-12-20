package deeplink

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

func TestNormalizeTags(t *testing.T) {
	t.Parallel()

	got, err := NormalizeTags([]string{" Go ", "#go", "Machine  Learning", "", "  ", "web"})
	if err != nil {
		t.Fatalf("NormalizeTags() error = %v", err)
	}
	if want := []string{"go", "machine-learning", "web"}; !slices.Equal(got, want) {
		t.Fatalf("NormalizeTags() = %v, want %v", got, want)
	}

	if got, err := NormalizeTags([]string{" ", "#"}); err != nil || got != nil {
		t.Fatalf("NormalizeTags(blank) = %v, %v; want nil, nil", got, err)
	}

	if _, err := NormalizeTags([]string{strings.Repeat("é", MaxTagLen+1)}); err == nil {
		t.Fatal("NormalizeTags(long tag) error = nil, want 400")
	}
	if _, err := NormalizeTags([]string{strings.Repeat("é", MaxTagLen)}); err != nil {
		t.Fatalf("NormalizeTags(max-length tag) error = %v", err)
	}

	many := make([]string, MaxTags+1)
	for i := range many {
		many[i] = fmt.Sprintf("t%d", i)
	}
	if _, err := NormalizeTags(many); err == nil {
		t.Fatal("NormalizeTags(21 tags) error = nil, want 400")
	}
	// Duplicates collapse before the count is checked.
	if _, err := NormalizeTags(append(many[:MaxTags], "T0")); err != nil {
		t.Fatalf("NormalizeTags(20 unique + dup) error = %v", err)
	}
}

func TestShorten_NormalizesTags(t *testing.T) {
	t.Parallel()
	store := NewMemoryStore()
	svc := newPreviewService(t, Config{Store: store})

	id := createLinkForTest(t, svc, `{"type":"redirect","url":"https://e.com","tags":[" Go ","#go","Machine Learning"]}`)
	link, err := store.Get(context.Background(), id)
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	if want := []string{"go", "machine-learning"}; !slices.Equal(link.Tags, want) {
		t.Fatalf("Tags = %v, want %v", link.Tags, want)
	}

	rec := do(t, svc, http.MethodPost, "/shorten", fmt.Sprintf(`{"type":"redirect","url":"https://e.com","tags":[%q]}`, strings.Repeat("x", MaxTagLen+1)))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("long tag status = %d, want 400", rec.Code)
	}
}

func TestUpdate_Tags(t *testing.T) {
	t.Parallel()
	svc := newPreviewService(t, Config{})
	id := createLinkForTest(t, svc, `{"type":"redirect","url":"https://e.com","tags":["a","b"]}`)

	got := patchLink(t, svc, id, `{"title":"New"}`)
	if !slices.Equal(got.Tags, []string{"a", "b"}) {
		t.Fatalf("patch without tags changed them: %v", got.Tags)
	}

	got = patchLink(t, svc, id, `{"tags":["#C"," a "]}`)
	if !slices.Equal(got.Tags, []string{"a", "c"}) {
		t.Fatalf("Tags = %v, want [a c]", got.Tags)
	}

	got = patchLink(t, svc, id, `{"tags":[]}`)
	if len(got.Tags) != 0 {
		t.Fatalf("Tags = %v, want cleared", got.Tags)
	}
}

func TestUpdate_RevalidatesURL(t *testing.T) {
	t.Parallel()
	svc := newPreviewService(t, Config{})
	id := createLinkForTest(t, svc, `{"type":"redirect","url":"https://e.com"}`)

	for _, bad := range []string{"javascript:alert(1)", "not a url", ""} {
		rec := do(t, svc, http.MethodPatch, "/"+id, fmt.Sprintf(`{"url":%q}`, bad))
		if rec.Code != http.StatusBadRequest {
			t.Errorf("PATCH url=%q status = %d, want 400", bad, rec.Code)
		}
	}

	got := patchLink(t, svc, id, `{"url":"https://e.com/next"}`)
	if got.URL != "https://e.com/next" {
		t.Fatalf("URL = %q", got.URL)
	}
}

func do(t *testing.T, svc *Service, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	rec := httptest.NewRecorder()
	svc.Handler().ServeHTTP(rec, req)
	return rec
}

func patchLink(t *testing.T, svc *Service, id, body string) LinkResponse {
	t.Helper()
	rec := do(t, svc, http.MethodPatch, "/"+id, body)
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH %s status = %d; body = %s", body, rec.Code, rec.Body.String())
	}
	var got LinkResponse
	if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	return got
}

func TestHTTP_SearchAndTags(t *testing.T) {
	t.Parallel()
	svc := newPreviewService(t, Config{})
	for i := range 3 {
		createLinkForTest(t, svc, fmt.Sprintf(`{"type":"redirect","url":"https://e.com/%d","title":"Go note %d","tags":["go"]}`, i, i))
	}
	createLinkForTest(t, svc, `{"type":"redirect","url":"https://e.com/css","title":"CSS","tags":["web"]}`)

	// No params: the unfiltered list, as before.
	rec := do(t, svc, http.MethodGet, "/links", "")
	if rec.Code != http.StatusOK || rec.Header().Get("X-Next-Cursor") != "" {
		t.Fatalf("/links status = %d, cursor = %q", rec.Code, rec.Header().Get("X-Next-Cursor"))
	}
	var all []LinkResponse
	_ = json.NewDecoder(rec.Body).Decode(&all)
	if len(all) != 4 {
		t.Fatalf("/links returned %d links, want 4", len(all))
	}

	// Search pages through X-Next-Cursor.
	seen := map[string]bool{}
	path := "/links?q=note&tag=go&limit=2"
	for range 5 {
		rec = do(t, svc, http.MethodGet, path, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("%s status = %d; %s", path, rec.Code, rec.Body.String())
		}
		var page []LinkResponse
		_ = json.NewDecoder(rec.Body).Decode(&page)
		for _, l := range page {
			if seen[l.ShortID] {
				t.Fatalf("duplicate %s across pages", l.ShortID)
			}
			seen[l.ShortID] = true
		}
		next := rec.Header().Get("X-Next-Cursor")
		if next == "" {
			break
		}
		path = "/links?q=note&tag=go&limit=2&cursor=" + next
	}
	if len(seen) != 3 {
		t.Fatalf("search found %d links, want 3", len(seen))
	}

	rec = do(t, svc, http.MethodGet, "/links/redirect?tag=web", "")
	var web []LinkResponse
	_ = json.NewDecoder(rec.Body).Decode(&web)
	if len(web) != 1 || web[0].Title != "CSS" {
		t.Fatalf("/links/redirect?tag=web = %+v", web)
	}

	for _, bad := range []string{"/links?limit=x", "/links?cursor=-1", "/links?tag=" + strings.Repeat("x", MaxTagLen+1)} {
		if rec := do(t, svc, http.MethodGet, bad, ""); rec.Code != http.StatusBadRequest {
			t.Errorf("%s status = %d, want 400", bad, rec.Code)
		}
	}

	rec = do(t, svc, http.MethodGet, "/tags", "")
	var tags []TagCount
	_ = json.NewDecoder(rec.Body).Decode(&tags)
	if want := []TagCount{{"go", 3}, {"web", 1}}; !slices.Equal(tags, want) {
		t.Fatalf("/tags = %v, want %v", tags, want)
	}
}
