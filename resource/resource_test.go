package resource

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yinebebt/deeplink"
)

const ogPage = `<!doctype html><html><head>
<title>Fallback title</title>
<meta property="og:title" content="  Go   generics &amp; you ">
<meta property="og:description" content="Type parameters, explained.">
<meta property="og:image" content="/img/card.png">
</head><body><meta property="og:title" content="ignored after body"></body></html>`

func pageServer(t *testing.T, h http.HandlerFunc) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return srv
}

func htmlHandler(body string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = fmt.Fprint(w, body)
	}
}

func TestProcess_FillsFromOpenGraph(t *testing.T) {
	t.Parallel()
	srv := pageServer(t, htmlHandler(ogPage))
	p := New(WithClient(srv.Client()))

	link := &deeplink.Link{URL: srv.URL + "/post?utm_source=x&id=1"}
	if err := p.Process(context.Background(), link); err != nil {
		t.Fatal(err)
	}
	if link.URL != srv.URL+"/post?id=1" {
		t.Errorf("URL = %q", link.URL)
	}
	if link.Title != "Go generics & you" {
		t.Errorf("Title = %q", link.Title)
	}
	if link.Description != "Type parameters, explained." {
		t.Errorf("Description = %q", link.Description)
	}
	if link.ImageURL != srv.URL+"/img/card.png" {
		t.Errorf("ImageURL = %q", link.ImageURL)
	}
}

func TestProcess_KeepsCallerFields(t *testing.T) {
	t.Parallel()
	srv := pageServer(t, htmlHandler(ogPage))
	p := New(WithClient(srv.Client()))

	link := &deeplink.Link{URL: srv.URL, Title: "Mine"}
	if err := p.Process(context.Background(), link); err != nil {
		t.Fatal(err)
	}
	if link.Title != "Mine" || link.Description == "" {
		t.Errorf("Title = %q, Description = %q", link.Title, link.Description)
	}
}

func TestProcess_FallsBackToTitleTag(t *testing.T) {
	t.Parallel()
	srv := pageServer(t, htmlHandler(`<html><head><title>
	  Plain   page </title><meta name="description" content="About it"></head></html>`))
	link := &deeplink.Link{URL: srv.URL}
	if err := New(WithClient(srv.Client())).Process(context.Background(), link); err != nil {
		t.Fatal(err)
	}
	if link.Title != "Plain page" || link.Description != "About it" {
		t.Errorf("Title = %q, Description = %q", link.Title, link.Description)
	}
}

// Sites like X send their Open Graph tags only to link-preview fetchers.
func TestReadPage_SendsPreviewUserAgent(t *testing.T) {
	t.Parallel()
	var ua string
	srv := pageServer(t, func(w http.ResponseWriter, r *http.Request) {
		ua = r.UserAgent()
		htmlHandler(ogPage)(w, r)
	})
	if _, err := New(WithClient(srv.Client())).ReadPage(context.Background(), srv.URL); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"deeplink/", "facebookexternalhit/", "Twitterbot/"} {
		if !strings.Contains(ua, want) {
			t.Errorf("User-Agent %q lacks %q", ua, want)
		}
	}
}

func TestProcess_FetchFailureStillSaves(t *testing.T) {
	t.Parallel()
	huge := "<html><head>" + strings.Repeat("<!-- padding -->", maxBody/16+1) + `<title>Too far</title></head></html>`
	cases := map[string]http.HandlerFunc{
		"404": http.NotFound,
		"not html": func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/pdf")
			_, _ = w.Write([]byte("%PDF"))
		},
		"over 1 MiB": htmlHandler(huge),
		"slow": func(w http.ResponseWriter, r *http.Request) {
			select {
			case <-time.After(2 * time.Second):
			case <-r.Context().Done():
			}
		},
	}
	for name, h := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			srv := pageServer(t, h)
			client := srv.Client()
			client.Timeout = 200 * time.Millisecond
			link := &deeplink.Link{URL: srv.URL + "/x"}
			if err := New(WithClient(client)).Process(context.Background(), link); err != nil {
				t.Fatalf("Process error = %v", err)
			}
			if link.Title != "127.0.0.1" {
				t.Errorf("Title = %q, want host fallback", link.Title)
			}
		})
	}
}

func TestProcess_RejectsBadURL(t *testing.T) {
	t.Parallel()
	for _, raw := range []string{"", "javascript:alert(1)", "ftp://e.com/x", "/relative", "https:///nohost"} {
		err := New().Process(context.Background(), &deeplink.Link{URL: raw})
		var appErr *deeplink.Error
		if !errors.As(err, &appErr) || appErr.Code != http.StatusBadRequest {
			t.Errorf("Process(%q) error = %v, want 400", raw, err)
		}
	}
}

func TestGuard_BlocksPrivateAddresses(t *testing.T) {
	t.Parallel()
	var hits atomic.Int32
	srv := pageServer(t, func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		htmlHandler(ogPage)(w, nil)
	})
	addr := srv.Listener.Addr().String()
	port := addr[strings.LastIndex(addr, ":"):]

	p := New() // the guarded client
	for _, target := range []string{srv.URL, "http://localhost" + port} {
		if _, err := p.ReadPage(context.Background(), target); !errors.Is(err, ErrBlockedAddress) {
			t.Errorf("ReadPage(%s) error = %v, want ErrBlockedAddress", target, err)
		}
		link := &deeplink.Link{URL: target}
		if err := p.Process(context.Background(), link); err != nil {
			t.Errorf("Process(%s) error = %v; a blocked fetch must not fail the save", target, err)
		}
	}
	if n := hits.Load(); n != 0 {
		t.Fatalf("server got %d requests, want 0", n)
	}
}

func TestPublicAddr(t *testing.T) {
	t.Parallel()
	cases := map[string]bool{
		"8.8.8.8":           true,
		"2606:4700::1111":   true,
		"127.0.0.1":         false,
		"10.0.0.1":          false,
		"172.16.5.4":        false,
		"192.168.1.1":       false,
		"100.100.100.100":   false, // Tailscale
		"169.254.169.254":   false, // cloud metadata
		"0.0.0.0":           false,
		"::1":               false,
		"fe80::1":           false,
		"fd7a:115c:a1e0::1": false, // Tailscale IPv6 (ULA)
		"::ffff:127.0.0.1":  false,
		"224.0.0.1":         false,
	}
	for addr, want := range cases {
		if got := publicAddr(netip.MustParseAddr(addr)); got != want {
			t.Errorf("publicAddr(%s) = %v, want %v", addr, got, want)
		}
	}
}

func TestNormalize(t *testing.T) {
	t.Parallel()
	cases := map[string]string{
		"https://Example.COM/a?utm_source=x&id=1#s": "https://example.com/a?id=1#s",
		"https://e.com/a?fbclid=1":                  "https://e.com/a",
		"https://e.com/a?b=2&a=1":                   "https://e.com/a?b=2&a=1", // untouched order
		"https://e.com/#/route":                     "https://e.com/#/route",
	}
	for in, want := range cases {
		u, _ := url.Parse(in)
		if got := Normalize(u); got != want {
			t.Errorf("Normalize(%s) = %s, want %s", in, got, want)
		}
	}
}

func TestService_DedupByURL(t *testing.T) {
	t.Parallel()
	srv := pageServer(t, htmlHandler(ogPage))
	svc, err := deeplink.New(deeplink.Config{BaseURL: "https://l.test", Store: deeplink.NewMemoryStore()})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = svc.Close() })
	svc.Register(New(WithClient(srv.Client())))
	svc.Register(deeplink.RedirectProcessor{})
	ctx := context.Background()

	first, err := svc.Create(ctx, &deeplink.Link{Type: Type, URL: srv.URL + "/a?id=1"})
	if err != nil {
		t.Fatal(err)
	}
	again, err := svc.Create(ctx, &deeplink.Link{Type: Type, URL: srv.URL + "/a?id=1&utm_medium=social"})
	if !errors.Is(err, deeplink.ErrExists) || again != first {
		t.Fatalf("second Create = %q, %v; want %q, ErrExists", again, err, first)
	}

	// Redirect links may still repeat a URL.
	for range 2 {
		if _, err := svc.Create(ctx, &deeplink.Link{Type: "redirect", URL: srv.URL + "/a?id=1"}); err != nil {
			t.Fatalf("redirect Create error = %v", err)
		}
	}

	// Moving another resource onto a saved URL is refused too.
	other, err := svc.Create(ctx, &deeplink.Link{Type: Type, URL: srv.URL + "/b"})
	if err != nil {
		t.Fatal(err)
	}
	moved := srv.URL + "/a?id=1"
	if _, err := svc.Update(ctx, other, deeplink.LinkPatch{URL: &moved}); !errors.Is(err, deeplink.ErrExists) {
		t.Fatalf("Update onto a saved URL error = %v, want ErrExists", err)
	}
	same := srv.URL + "/b?utm_source=x"
	if _, err := svc.Update(ctx, other, deeplink.LinkPatch{URL: &same}); err != nil {
		t.Fatalf("Update to its own URL error = %v", err)
	}
}

func TestHTTP_ShortenExistingAndDryRun(t *testing.T) {
	t.Parallel()
	srv := pageServer(t, htmlHandler(ogPage))
	svc, err := deeplink.New(deeplink.Config{BaseURL: "https://l.test", Store: deeplink.NewMemoryStore()})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = svc.Close() })
	svc.Register(New(WithClient(srv.Client())))
	h := svc.Handler()

	post := func(path, body string) (int, map[string]any) {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, path, strings.NewReader(body)))
		var out map[string]any
		_ = json.NewDecoder(rec.Body).Decode(&out)
		return rec.Code, out
	}
	body := fmt.Sprintf(`{"type":"resource","url":%q,"tags":["Go"]}`, srv.URL+"/p")

	code, dry := post("/shorten?dry_run=true", body)
	link, _ := dry["link"].(map[string]any)
	if code != http.StatusOK || dry["existing"] != false || link["title"] != "Go generics & you" {
		t.Fatalf("dry run = %d %v", code, dry)
	}

	code, created := post("/shorten", body)
	if code != http.StatusCreated || created["existing"] != nil {
		t.Fatalf("create = %d %v", code, created)
	}

	code, again := post("/shorten", body)
	if code != http.StatusOK || again["existing"] != true || again["short_url"] != created["short_url"] {
		t.Fatalf("second create = %d %v, want 200 existing %v", code, again, created["short_url"])
	}

	code, dry = post("/shorten?dry_run=true", body)
	if code != http.StatusOK || dry["existing"] != true || dry["short_url"] != created["short_url"] {
		t.Fatalf("dry run after save = %d %v", code, dry)
	}
}
