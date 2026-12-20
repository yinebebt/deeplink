// Package resource provides two link types: "resource", a link kept for
// reference whose title, description and image are read from the page, and
// "collection", a public page of resources by tag. It is a separate package
// because it imports golang.org/x/net/html.
package resource

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/yinebebt/deeplink"
)

// Type is the link type name.
const Type = "resource"

// Processor handles the resource type. Create it with [New].
type Processor struct {
	client *http.Client
}

var (
	_ deeplink.Processor = (*Processor)(nil)
	_ deeplink.Unique    = (*Processor)(nil)
)

// Option configures a [Processor].
type Option func(*Processor)

// WithClient replaces the guarded HTTP client; the caller then owns the
// guard against private addresses.
func WithClient(c *http.Client) Option {
	return func(p *Processor) { p.client = c }
}

// New returns a Processor that fetches pages with a client refusing
// loopback, private, link-local and CGNAT (Tailscale) addresses.
func New(opts ...Option) *Processor {
	p := &Processor{client: guardedClient(5 * time.Second)}
	for _, o := range opts {
		o(p)
	}
	return p
}

func (*Processor) Type() string { return Type }

// UniqueByURL makes saving a known URL return the existing link.
func (*Processor) UniqueByURL() bool { return true }

// Process normalizes the URL and fills an empty title, description and
// image from the page. A failed fetch doesn't fail the save: the title falls
// back to the host name.
func (p *Processor) Process(ctx context.Context, link *deeplink.Link) error {
	u, err := deeplink.ValidateHTTPURL(link.URL)
	if err != nil {
		return err
	}
	link.URL = Normalize(u)

	if link.Title == "" || link.Description == "" || link.ImageURL == "" {
		p.fillFromPage(ctx, link)
	}
	if link.Title == "" {
		link.Title = strings.TrimPrefix(u.Hostname(), "www.")
	}
	return nil
}

// fillFromPage fills empty fields from the page. Fetch errors are ignored.
func (p *Processor) fillFromPage(ctx context.Context, link *deeplink.Link) {
	page, err := p.ReadPage(ctx, link.URL)
	if err != nil {
		return
	}
	if link.Title == "" {
		link.Title = page.Title
	}
	if link.Description == "" {
		link.Description = page.Description
	}
	if link.ImageURL == "" {
		link.ImageURL = page.ImageURL
	}
}

// trackingParams are query parameters dropped by [Normalize].
var trackingParams = map[string]bool{"fbclid": true, "gclid": true, "mc_cid": true, "mc_eid": true}

// Normalize lowercases the host and drops tracking parameters (utm_*,
// fbclid, gclid, mc_cid, mc_eid); other queries are left as they are.
func Normalize(u *url.URL) string {
	n := *u
	n.Host = strings.ToLower(n.Host)

	if n.RawQuery != "" {
		q := n.Query()
		dropped := false
		for k := range q {
			if strings.HasPrefix(strings.ToLower(k), "utm_") || trackingParams[strings.ToLower(k)] {
				q.Del(k)
				dropped = true
			}
		}
		if dropped {
			n.RawQuery = q.Encode()
		}
	}
	return n.String()
}
