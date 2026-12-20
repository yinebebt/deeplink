package deeplink

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// countPage lists how many links share the page link's first tag.
type countPage struct{}

func (countPage) Type() string                             { return "count" }
func (countPage) Process(_ context.Context, l *Link) error { l.URL = ""; return nil }
func (countPage) BuildPage(ctx context.Context, svc *Service, l *Link) (any, error) {
	found, _, err := svc.Search(ctx, Query{Type: "redirect", Tags: l.Tags})
	return map[string]any{"title": l.Title, "count": len(found)}, err
}

func newPageService(t *testing.T, withTemplate bool) *Service {
	t.Helper()
	dir := t.TempDir()
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("link.html", `link:{{.Title}}`)
	if withTemplate {
		write("count.html", `{{.title}} has {{.count}}`)
	}
	svc, err := New(Config{BaseURL: testBaseURL, Store: NewMemoryStore(), TemplateDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	svc.Register(RedirectProcessor{})
	svc.Register(countPage{})
	t.Cleanup(func() { _ = svc.Close() })
	return svc
}

func TestPageBuilder_RendersOwnTemplate(t *testing.T) {
	t.Parallel()
	svc := newPageService(t, true)
	createLinkForTest(t, svc, `{"type":"redirect","url":"https://e.com/1","tags":["go"]}`)
	createLinkForTest(t, svc, `{"type":"redirect","url":"https://e.com/2","tags":["go"]}`)
	redirectID := createLinkForTest(t, svc, `{"type":"redirect","url":"https://e.com/3","title":"Plain"}`)
	pageID := createLinkForTest(t, svc, `{"type":"count","title":"Go list","tags":["go"]}`)

	rec := do(t, svc, http.MethodGet, "/"+pageID, "")
	if rec.Code != http.StatusOK || rec.Body.String() != "Go list has 2" {
		t.Fatalf("page = %d %q", rec.Code, rec.Body.String())
	}

	rec = do(t, svc, http.MethodGet, "/"+pageID+"?format=json", "")
	var data map[string]any
	if err := json.NewDecoder(rec.Body).Decode(&data); err != nil || data["count"] != float64(2) {
		t.Fatalf("json = %d %v %v", rec.Code, data, err)
	}

	// Other types still use link.html.
	rec = do(t, svc, http.MethodGet, "/"+redirectID, "")
	if !strings.HasPrefix(rec.Body.String(), "link:Plain") {
		t.Fatalf("redirect page = %q", rec.Body.String())
	}
}

func TestPageBuilder_MissingTemplateIs404(t *testing.T) {
	t.Parallel()
	svc := newPageService(t, false)
	pageID := createLinkForTest(t, svc, `{"type":"count","title":"x"}`)

	rec := do(t, svc, http.MethodGet, "/"+pageID, "")
	if rec.Code != http.StatusNotFound || rec.Header().Get("Location") != "" {
		t.Fatalf("status = %d location = %q, want 404 without redirect", rec.Code, rec.Header().Get("Location"))
	}
}
