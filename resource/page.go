package resource

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"

	"golang.org/x/net/html"
)

// Limits on fetched pages.
const (
	maxBody      = 1 << 20 // 1 MiB of HTML is read at most
	maxRedirects = 3
	maxTitle     = 200
	maxDesc      = 500
)

// Page is what [Processor.ReadPage] reads from a page's head.
type Page struct {
	Title       string `json:"title,omitempty"`
	Description string `json:"description,omitempty"`
	ImageURL    string `json:"image_url,omitempty"`
}

// ErrBlockedAddress is returned when a page resolves to an address the
// guarded client refuses.
var ErrBlockedAddress = errors.New("resource: address not allowed")

// userAgent names deeplink, then adds the tokens link-preview fetchers
// conventionally carry (iMessage sends the same two). Some sites, such as X
// and Reddit, serve their Open Graph tags only to clients that have them.
const userAgent = "Mozilla/5.0 (compatible; deeplink/1.0; +https://github.com/yinebebt/deeplink) facebookexternalhit/1.1 Twitterbot/1.0"

// ReadPage fetches rawURL and reads its title, description and image from
// Open Graph tags, falling back to <title> and meta description.
func (p *Processor) ReadPage(ctx context.Context, rawURL string) (Page, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return Page{}, err
	}
	req.Header.Set("Accept", "text/html,application/xhtml+xml")
	req.Header.Set("User-Agent", userAgent)

	resp, err := p.client.Do(req)
	if err != nil {
		return Page{}, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return Page{}, fmt.Errorf("resource: %s returned %d", rawURL, resp.StatusCode)
	}
	mediaType, _, _ := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if mediaType != "text/html" && mediaType != "application/xhtml+xml" {
		return Page{}, fmt.Errorf("resource: %s is %q, not HTML", rawURL, mediaType)
	}

	page := parseHead(io.LimitReader(resp.Body, maxBody), resp.Request.URL)
	return page, nil
}

// parseHead reads meta tags until the body starts. Relative image URLs are
// resolved against base, the URL after redirects.
func parseHead(r io.Reader, base *url.URL) Page {
	var (
		meta  = map[string]string{}
		title string
		z     = html.NewTokenizer(r)
	)
loop:
	for {
		switch z.Next() {
		case html.ErrorToken:
			break loop
		case html.StartTagToken, html.SelfClosingTagToken:
			name, hasAttr := z.TagName()
			switch string(name) {
			case "body":
				break loop
			case "title":
				if title == "" && z.Next() == html.TextToken {
					title = string(z.Text())
				}
			case "meta":
				if !hasAttr {
					continue
				}
				var key, content string
				for more := true; more; {
					var k, v []byte
					k, v, more = z.TagAttr()
					switch string(k) {
					case "property", "name":
						key = strings.ToLower(string(v))
					case "content":
						content = string(v)
					}
				}
				if _, seen := meta[key]; key != "" && !seen {
					meta[key] = content
				}
			}
		}
	}

	page := Page{
		Title:       clean(first(meta["og:title"], meta["twitter:title"], title), maxTitle),
		Description: clean(first(meta["og:description"], meta["twitter:description"], meta["description"]), maxDesc),
	}
	if img := first(meta["og:image"], meta["og:image:url"], meta["twitter:image"]); img != "" {
		if u, err := base.Parse(strings.TrimSpace(img)); err == nil && (u.Scheme == "http" || u.Scheme == "https") {
			page.ImageURL = u.String()
		}
	}
	return page
}

func first(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

// clean collapses whitespace and cuts s to at most n runes.
func clean(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	r := []rune(s)
	return strings.TrimSpace(string(r[:n-1])) + "…"
}

// guardedClient refuses private addresses. The check runs on the address
// actually dialed, so DNS rebinding can't get around it; proxies are off
// because they would dial for us and skip it.
func guardedClient(timeout time.Duration) *http.Client {
	dialer := &net.Dialer{Timeout: timeout, Control: dialGuard}
	return &http.Client{
		Timeout: timeout,
		Transport: &http.Transport{
			Proxy:                 nil,
			DialContext:           dialer.DialContext,
			TLSHandshakeTimeout:   timeout,
			ResponseHeaderTimeout: timeout,
			MaxIdleConns:          10,
			IdleConnTimeout:       30 * time.Second,
		},
		CheckRedirect: func(_ *http.Request, via []*http.Request) error {
			if len(via) >= maxRedirects {
				return fmt.Errorf("resource: more than %d redirects", maxRedirects)
			}
			return nil
		},
	}
}

func dialGuard(_, address string, _ syscall.RawConn) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return err
	}
	ip, err := netip.ParseAddr(host)
	if err != nil {
		return err
	}
	if !publicAddr(ip) {
		return fmt.Errorf("%w: %s", ErrBlockedAddress, ip)
	}
	return nil
}

// cgnat is 100.64.0.0/10, used by Tailscale for tailnet addresses.
var cgnat = netip.MustParsePrefix("100.64.0.0/10")

func publicAddr(ip netip.Addr) bool {
	ip = ip.Unmap()
	return ip.IsValid() &&
		!ip.IsLoopback() &&
		!ip.IsPrivate() &&
		!ip.IsLinkLocalUnicast() &&
		!ip.IsLinkLocalMulticast() &&
		!ip.IsInterfaceLocalMulticast() &&
		!ip.IsMulticast() &&
		!ip.IsUnspecified() &&
		!cgnat.Contains(ip)
}
