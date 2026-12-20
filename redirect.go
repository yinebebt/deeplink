package deeplink

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
)

// RedirectProcessor handles generic URL redirects.
// It reads the destination from payload.URL or Meta("url").
type RedirectProcessor struct{}

func (RedirectProcessor) Type() string {
	return "redirect"
}

func (RedirectProcessor) Process(_ context.Context, payload *Link) error {
	target := payload.URL
	if target == "" {
		target = payload.Meta("url")
	}

	if _, err := ValidateHTTPURL(target); err != nil {
		return err
	}

	payload.URL = target
	if payload.Title == "" {
		payload.Title = "Open link"
	}
	if payload.Description == "" {
		payload.Description = target
	}

	return nil
}

// ValidateHTTPURL parses raw as an absolute http(s) URL, or returns a 400
// [Error]. Other schemes are refused: preview pages assign the destination
// to window.location.href, so javascript: or data: would be stored XSS.
func ValidateHTTPURL(raw string) (*url.URL, error) {
	if raw == "" {
		return nil, NewError(fmt.Errorf("missing URL"), http.StatusBadRequest, "url is required")
	}
	u, err := url.ParseRequestURI(raw)
	if err != nil {
		return nil, NewError(err, http.StatusBadRequest, "url must be a valid absolute URL")
	}
	// Universal/App Links are https; custom schemes need a dedicated processor.
	if u.Scheme != "http" && u.Scheme != "https" {
		return nil, NewError(fmt.Errorf("disallowed url scheme %q", u.Scheme), http.StatusBadRequest, "url must use http or https")
	}
	if u.Host == "" {
		return nil, NewError(fmt.Errorf("missing host"), http.StatusBadRequest, "url must be a valid absolute URL")
	}
	return u, nil
}
