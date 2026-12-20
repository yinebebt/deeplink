package deeplink

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"
)

// ListCap bounds a [Service.List] across all types.
const ListCap = 500

// Create runs the processor for link.Type, stores the link, and returns its
// short URL. For a [Unique] type whose URL is already saved, it returns the
// existing short URL and [ErrExists] without saving.
func (s *Service) Create(ctx context.Context, link *Link) (string, error) {
	existing, err := s.Prepare(ctx, link)
	if err != nil {
		return "", err
	}
	if existing != "" {
		return existing, ErrExists
	}

	shortURL, err := s.shortenURL(ctx, link)
	if err != nil {
		if _, ok := errors.AsType[*Error](err); ok {
			return "", err
		}
		return "", NewError(err, http.StatusInternalServerError, "failed to shorten URL")
	}
	return shortURL, nil
}

// Prepare runs the processor and normalizes tags without saving. For a
// [Unique] type it also returns the short URL already saved for the URL.
func (s *Service) Prepare(ctx context.Context, link *Link) (existing string, err error) {
	processor := s.registry.Get(link.Type)
	if processor == nil {
		return "", ErrInvalidType
	}
	if err := processor.Process(ctx, link); err != nil {
		return "", err
	}
	if link.Tags, err = NormalizeTags(link.Tags); err != nil {
		return "", err
	}

	if u, ok := processor.(Unique); ok && u.UniqueByURL() {
		found, _, err := s.Search(ctx, Query{Type: link.Type, URL: link.URL, Limit: 1})
		if err != nil {
			return "", err
		}
		if len(found) > 0 {
			return found[0].ShortLink, nil
		}
	}
	return "", nil
}

// Get returns a link with its short URL and click count. A soft-deleted link
// is [ErrNotFound].
func (s *Service) Get(ctx context.Context, shortID string) (LinkResponse, error) {
	shortID = strings.TrimPrefix(shortID, s.config.BaseURL)

	link, err := s.config.Store.Get(ctx, shortID)
	if err != nil || link.DeletedAt != "" {
		return LinkResponse{}, ErrNotFound
	}

	clicks, _ := s.config.Store.Clicks(ctx, shortID)
	return LinkResponse{
		Link:      link,
		ShortLink: s.config.BaseURL + shortID,
		Clicks:    clicks,
	}, nil
}

// List returns links of linkType, or of every type when linkType is empty.
// limit <= 0 means no limit for one type and [ListCap] across all types.
func (s *Service) List(ctx context.Context, linkType string, limit int) ([]LinkResponse, error) {
	if linkType != "" {
		return s.listLinksByType(ctx, linkType, limit)
	}

	if limit <= 0 || limit > ListCap {
		limit = ListCap
	}
	out := make([]LinkResponse, 0)
	for _, t := range s.registry.Types() {
		remaining := limit - len(out)
		if remaining <= 0 {
			break
		}
		batch, err := s.listLinksByType(ctx, t, remaining)
		if err != nil {
			return nil, err
		}
		out = append(out, batch...)
	}
	return out, nil
}

// reprocess re-runs the processor after a patch, and refuses to move a
// [Unique] link onto a URL another link already has.
func (s *Service) reprocess(ctx context.Context, link *Link, shortID, prevURL string) error {
	processor := s.registry.Get(link.Type)
	if processor == nil {
		return ErrInvalidType
	}
	if err := processor.Process(ctx, link); err != nil {
		return err
	}
	u, ok := processor.(Unique)
	if !ok || !u.UniqueByURL() || link.URL == prevURL {
		return nil
	}
	found, _, err := s.Search(ctx, Query{Type: link.Type, URL: link.URL, Limit: 2})
	if err != nil {
		return err
	}
	for _, f := range found {
		if f.ShortID != shortID {
			return ErrExists
		}
	}
	return nil
}

// Update applies patch to a live link. Changing the URL or metadata runs
// the processor again.
func (s *Service) Update(ctx context.Context, shortID string, patch LinkPatch) (LinkResponse, error) {
	shortID = strings.TrimPrefix(shortID, s.config.BaseURL)

	link, err := s.config.Store.Get(ctx, shortID)
	if err != nil || link.DeletedAt != "" {
		return LinkResponse{}, ErrNotFound
	}

	prevURL := link.URL
	patch.applyTo(link)
	if patch.reprocess() {
		if err := s.reprocess(ctx, link, shortID, prevURL); err != nil {
			return LinkResponse{}, err
		}
	}
	if link.Tags, err = NormalizeTags(link.Tags); err != nil {
		return LinkResponse{}, err
	}
	link.UpdatedAt = time.Now().UTC().Format(time.RFC3339)

	if err := s.config.Store.Save(ctx, shortID, link); err != nil {
		return LinkResponse{}, NewError(err, http.StatusInternalServerError, "failed to update link")
	}

	clicks, _ := s.config.Store.Clicks(ctx, shortID)
	return LinkResponse{
		Link:      link,
		ShortLink: s.config.BaseURL + shortID,
		Clicks:    clicks,
	}, nil
}

// Stats returns click analytics for a link. A soft-deleted link is
// [ErrNotFound].
func (s *Service) Stats(ctx context.Context, shortID string) (Stats, error) {
	shortID = strings.TrimPrefix(shortID, s.config.BaseURL)

	link, err := s.config.Store.Get(ctx, shortID)
	if err != nil || link.DeletedAt != "" {
		return Stats{}, ErrNotFound
	}
	return s.config.Store.Stats(ctx, shortID)
}

// Delete soft-deletes a link; it is purged after [DeleteGracePeriod].
func (s *Service) Delete(ctx context.Context, shortID string) error {
	shortID = strings.TrimPrefix(shortID, s.config.BaseURL)
	return s.config.Store.Delete(ctx, shortID)
}
