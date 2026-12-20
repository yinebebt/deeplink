package deeplink

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Handler returns an [http.Handler] with the following routes:
//
//	POST   /shorten              create a short link (?dry_run=true: process only)
//	PATCH  /{shortID}            update mutable fields on an existing link
//	DELETE /{shortID}            soft-delete a link (grace = [DeleteGracePeriod])
//	GET    /{shortID}            preview page (or 302 if no template)
//	GET    /links                full link list across all types (dashboard)
//	GET    /links/{type}         list links by type
//	GET    /links/{type}/{shortID} single link with click count
//	GET    /tags                 tags on live links with counts (?type=)
//	GET    /types                registered processor type names
//	GET    /pages                public pages (types that build one, such as
//	                             collections) with their page data
//	GET    /health               health check
//
// /links and /links/{type} search instead when given q, tag, type, limit or
// cursor; the next page's cursor is then in the X-Next-Cursor header.
//
// When store URL fields are set in [Config], these are also registered:
//
//	GET  /redirect          platform-aware app store redirect
//	GET  /preview/{shortID}      preview without auto-redirect
//	GET  /.well-known/           static files from TemplateDir
func (s *Service) Handler() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("POST /shorten", s.handleGenerate)
	mux.HandleFunc("GET /links", s.handleLinkListAll)
	mux.HandleFunc("GET /links/{type}", s.handleLinkList)
	mux.HandleFunc("GET /links/{type}/{shortID}", s.handleLinkDetail)
	mux.HandleFunc("GET /tags", s.handleTags)
	mux.HandleFunc("GET /types", s.handleTypes)
	mux.HandleFunc("GET /pages", s.handlePages)
	mux.HandleFunc("GET /health", handleHealth)

	mux.HandleFunc("GET /stats/{shortID}", s.handleStats)

	if s.config.hasMobileRoutes() {
		mux.HandleFunc("GET /.well-known/", s.handleWellKnown)
		mux.HandleFunc("GET /redirect", s.handleRedirect)
		mux.HandleFunc("GET /preview/{shortID}", s.handleStaticPreview)
	}

	mux.HandleFunc("PATCH /{shortID}", s.handleUpdate)
	mux.HandleFunc("DELETE /{shortID}", s.handleDelete)
	mux.HandleFunc("GET /{shortID}", s.handlePreview)

	return s.withCORS(mux.ServeHTTP)
}

func (s *Service) handleGenerate(w http.ResponseWriter, r *http.Request) {
	start := time.Now()

	r.Body = http.MaxBytesReader(w, r.Body, 1<<20) // 1 MiB
	var payload Link
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		s.respondError(w, NewError(err, http.StatusBadRequest, "invalid JSON payload"))
		return
	}

	if dry, _ := strconv.ParseBool(r.URL.Query().Get("dry_run")); dry {
		existing, err := s.Prepare(r.Context(), &payload)
		if err != nil {
			s.respondError(w, err)
			return
		}
		respondJSON(w, http.StatusOK, dryRunResponse{Link: &payload, ShortURL: existing, Existing: existing != ""})
		return
	}

	shortURL, err := s.Create(r.Context(), &payload)
	if errors.Is(err, ErrExists) {
		respondJSON(w, http.StatusOK, createResponse{ShortURL: shortURL, Existing: true})
		return
	}
	if err != nil {
		s.respondError(w, err)
		return
	}

	respondJSON(w, http.StatusCreated, createResponse{ShortURL: shortURL})
	s.config.Logger.Info("link generated", "shortID", strings.TrimPrefix(shortURL, s.config.BaseURL), "type", payload.Type, "duration", time.Since(start).String())
}

type createResponse struct {
	ShortURL string `json:"short_url"`
	Existing bool   `json:"existing,omitempty"`
}

// dryRunResponse is POST /shorten?dry_run=true: the link as Create would
// store it, and the existing short URL when a Unique type already has it.
type dryRunResponse struct {
	Link     *Link  `json:"link"`
	ShortURL string `json:"short_url,omitempty"`
	Existing bool   `json:"existing"`
}

func (s *Service) handlePreview(w http.ResponseWriter, r *http.Request) {
	start := time.Now()

	shortID := r.PathValue("shortID")
	if s.skipPath(shortID) {
		s.config.Logger.Debug("preview skipped (path filter)", "shortID", shortID)
		http.NotFound(w, r)
		return
	}

	payload, err := s.expandURL(r.Context(), shortID)
	if err != nil {
		s.config.Logger.Warn("preview not found", "shortID", shortID, "error", err)
		http.NotFound(w, r)
		return
	}
	if payload.DeletedAt != "" {
		s.config.Logger.Info("preview hidden (soft-deleted)", "shortID", shortID, "deletedAt", payload.DeletedAt)
		http.NotFound(w, r)
		return
	}

	if builder, ok := s.registry.Get(payload.Type).(PageBuilder); ok {
		s.servePage(w, r, builder, payload)
		return
	}

	s.clicks.track(newClickEvent(r, shortID))

	tmpl := s.templates["link"]
	if tmpl == nil {
		http.Redirect(w, r, payload.URL, http.StatusFound)
		return
	}

	previewData := s.buildPreviewData(payload)
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, previewData); err != nil {
		s.config.Logger.Error("template execution failed", "error", err, "shortID", shortID)
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}

	writePreviewHTML(w, buf.Bytes())
	s.config.Logger.Info("preview rendered", "shortID", shortID, "type", payload.Type, "duration", time.Since(start).String())
}

// handleStaticPreview renders a preview page without auto-redirect.
// Useful as an intermediate page for iOS Universal Links or any
// flow where the user should tap to continue.
func (s *Service) handleStaticPreview(w http.ResponseWriter, r *http.Request) {
	start := time.Now()

	shortID := r.PathValue("shortID")

	payload, err := s.expandURL(r.Context(), shortID)
	if err != nil {
		s.config.Logger.Warn("static preview not found", "shortID", shortID, "error", err)
		http.NotFound(w, r)
		return
	}
	if payload.DeletedAt != "" {
		s.config.Logger.Info("static preview hidden (soft-deleted)", "shortID", shortID, "deletedAt", payload.DeletedAt)
		http.NotFound(w, r)
		return
	}

	if _, ok := s.registry.Get(payload.Type).(PageBuilder); ok {
		http.NotFound(w, r) // page types have no app-store interstitial
		return
	}

	s.clicks.track(newClickEvent(r, shortID))

	previewData := s.buildPreviewData(payload)
	tmpl := s.templates["preview"]
	if tmpl == nil {
		http.Redirect(w, r, payload.URL, http.StatusFound)
		return
	}

	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, previewData); err != nil {
		s.config.Logger.Error("template execution failed", "error", err, "shortID", shortID)
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}

	writePreviewHTML(w, buf.Bytes())
	s.config.Logger.Info("preview rendered (no redirect)", "shortID", shortID, "type", payload.Type, "duration", time.Since(start).String())
}

// servePage renders a [PageBuilder] type with its <type>.html template, or
// as JSON for ?format=json (not counted as a click).
func (s *Service) servePage(w http.ResponseWriter, r *http.Request, builder PageBuilder, link *Link) {
	tmpl := s.templates[link.Type]
	asJSON := r.URL.Query().Get("format") == "json"
	if tmpl == nil && !asJSON {
		s.config.Logger.Warn("page template missing", "type", link.Type, "shortID", link.ShortID)
		http.NotFound(w, r)
		return
	}

	data, err := builder.BuildPage(r.Context(), s, link)
	if err != nil {
		s.config.Logger.Error("build page failed", "error", err, "shortID", link.ShortID)
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}

	if asJSON {
		w.Header().Set("Cache-Control", previewCacheControl)
		respondJSON(w, http.StatusOK, data)
		return
	}

	s.clicks.track(newClickEvent(r, link.ShortID))
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, data); err != nil {
		s.config.Logger.Error("template execution failed", "error", err, "shortID", link.ShortID)
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	writePreviewHTML(w, buf.Bytes())
}

func (s *Service) handleRedirect(w http.ResponseWriter, r *http.Request) {
	ua := r.UserAgent()
	pathAndQuery := strings.TrimPrefix(r.URL.Query().Get("path_and_query"), "/")
	encoded := url.QueryEscape(pathAndQuery)

	var target string
	switch {
	case strings.Contains(ua, "Android") && s.config.AndroidStoreURL != "":
		target = s.config.AndroidStoreURL + "&referrer=" + encoded
	case (strings.Contains(ua, "iPhone") || strings.Contains(ua, "iPad")) && s.config.IOSStoreURL != "":
		target = s.config.IOSStoreURL + "?referrer=" + encoded
	default:
		target = s.config.WebFallbackURL
	}

	if target == "" {
		s.config.Logger.Warn("redirect target missing", "ua", ua)
		http.NotFound(w, r)
		return
	}

	http.Redirect(w, r, target, http.StatusFound)
}

// handleStats serves aggregated click analytics for a link.
func (s *Service) handleStats(w http.ResponseWriter, r *http.Request) {
	shortID := r.PathValue("shortID")

	stats, err := s.Stats(r.Context(), shortID)
	if errors.Is(err, ErrNotFound) {
		s.config.Logger.Warn("stats link not found", "shortID", shortID)
		http.Error(w, "link not found", http.StatusNotFound)
		return
	}
	if err != nil {
		s.config.Logger.Error("failed to fetch stats", "error", err, "shortID", shortID)
		http.Error(w, "stats error", http.StatusInternalServerError)
		return
	}

	respondJSON(w, http.StatusOK, stats)
}

// listLinksByType collects every non-deleted link for linkType, prefixes
// the short ID with BaseURL, and stops once the result reaches limit
// (pass 0 for no limit).
func (s *Service) listLinksByType(ctx context.Context, linkType string, limit int) ([]LinkResponse, error) {
	out := make([]LinkResponse, 0)
	var cursor uint64
	for {
		batch, next, err := s.config.Store.List(ctx, linkType, cursor, 100)
		if err != nil {
			return nil, err
		}
		for i := range batch {
			batch[i].ShortLink = s.config.BaseURL + batch[i].ShortLink
			out = append(out, batch[i])
			if limit > 0 && len(out) >= limit {
				return out, nil
			}
		}
		if next == 0 {
			return out, nil
		}
		cursor = next
	}
}

func (s *Service) handleLinkList(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	linkType := r.PathValue("type")
	if isSearch(r) {
		s.handleSearch(w, r, linkType)
		return
	}

	out, err := s.listLinksByType(r.Context(), linkType, 0)
	if err != nil {
		s.config.Logger.Error("failed to list links", "error", err, "type", linkType)
		http.Error(w, "list error", http.StatusInternalServerError)
		return
	}

	respondJSON(w, http.StatusOK, out)
	s.config.Logger.Info("links listed", "type", linkType, "count", len(out), "duration", time.Since(start).String())
}

func (s *Service) handleLinkDetail(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	linkType := r.PathValue("type")
	shortID := r.PathValue("shortID")

	link, err := s.Get(r.Context(), shortID)
	if err != nil {
		s.config.Logger.Warn("link not found", "shortID", shortID)
		http.Error(w, "link not found", http.StatusNotFound)
		return
	}

	if !strings.EqualFold(link.Type, linkType) {
		s.config.Logger.Warn("link type mismatch", "shortID", shortID, "have", link.Type, "want", linkType)
		http.Error(w, "link type mismatch", http.StatusBadRequest)
		return
	}

	respondJSON(w, http.StatusOK, link)
	s.config.Logger.Info("link detail fetched", "shortID", shortID, "duration", time.Since(start).String())
}

// handleLinkListAll returns every non-deleted link across all registered
// types, up to [ListCap] (full list, not a paginated API).
func (s *Service) handleLinkListAll(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	if isSearch(r) {
		s.handleSearch(w, r, r.URL.Query().Get("type"))
		return
	}

	out, err := s.List(r.Context(), "", 0)
	if err != nil {
		s.config.Logger.Error("failed to list links", "error", err)
		http.Error(w, "list error", http.StatusInternalServerError)
		return
	}

	respondJSON(w, http.StatusOK, out)
	s.config.Logger.Info("links listed (all)", "count", len(out), "duration", time.Since(start).String())
}

func (s *Service) handleUpdate(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	shortID := r.PathValue("shortID")
	if s.skipPath(shortID) {
		s.config.Logger.Debug("update skipped (path filter)", "shortID", shortID)
		http.NotFound(w, r)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	var patch LinkPatch
	if err := json.NewDecoder(r.Body).Decode(&patch); err != nil {
		s.respondError(w, NewError(err, http.StatusBadRequest, "invalid JSON payload"))
		return
	}

	link, err := s.Update(r.Context(), shortID, patch)
	if err != nil {
		s.respondError(w, err)
		return
	}

	respondJSON(w, http.StatusOK, link)
	s.config.Logger.Info("link updated", "shortID", shortID, "duration", time.Since(start).String())
}

func (s *Service) handleDelete(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	shortID := r.PathValue("shortID")
	if s.skipPath(shortID) {
		s.config.Logger.Debug("delete skipped (path filter)", "shortID", shortID)
		http.NotFound(w, r)
		return
	}

	if err := s.Delete(r.Context(), shortID); err != nil {
		if errors.Is(err, ErrNotFound) {
			s.respondError(w, ErrNotFound)
			return
		}
		s.config.Logger.Error("failed to delete link", "error", err, "shortID", shortID)
		s.respondError(w, NewError(err, http.StatusInternalServerError, "failed to delete link"))
		return
	}

	w.WriteHeader(http.StatusNoContent)
	s.config.Logger.Info("link deleted", "shortID", shortID, "duration", time.Since(start).String())
}

func (s *Service) handleWellKnown(w http.ResponseWriter, r *http.Request) {
	if s.config.TemplateDir == "" {
		s.config.Logger.Debug(".well-known disabled (no TemplateDir)", "path", r.URL.Path)
		http.NotFound(w, r)
		return
	}

	fileName := r.URL.Path[len("/.well-known/"):]
	base := filepath.Join(s.config.TemplateDir, ".well-known")
	filePath := filepath.Join(base, filepath.Clean("/"+fileName))

	if !strings.HasPrefix(filePath, base) {
		s.config.Logger.Warn(".well-known path traversal blocked", "requested", fileName)
		http.NotFound(w, r)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	http.ServeFile(w, r, filePath)
}

// isSearch reports whether a link list request carries search parameters.
func isSearch(r *http.Request) bool {
	q := r.URL.Query()
	for _, k := range []string{"q", "tag", "type", "limit", "cursor"} {
		if q.Has(k) {
			return true
		}
	}
	return false
}

// handleSearch serves a page of results as a plain array, with the next
// cursor in X-Next-Cursor.
func (s *Service) handleSearch(w http.ResponseWriter, r *http.Request, linkType string) {
	start := time.Now()
	params := r.URL.Query()
	q := Query{Type: linkType, Text: params.Get("q"), Tags: params["tag"]}

	if v := params.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			s.respondError(w, NewError(err, http.StatusBadRequest, "limit must be a non-negative integer"))
			return
		}
		q.Limit = n
	}
	if v := params.Get("cursor"); v != "" {
		n, err := strconv.ParseUint(v, 10, 64)
		if err != nil {
			s.respondError(w, NewError(err, http.StatusBadRequest, "cursor is invalid"))
			return
		}
		q.Cursor = n
	}

	out, next, err := s.Search(r.Context(), q)
	if err != nil {
		s.respondError(w, err)
		return
	}
	if next != 0 {
		w.Header().Set("X-Next-Cursor", strconv.FormatUint(next, 10))
	}
	respondJSON(w, http.StatusOK, out)
	s.config.Logger.Info("links searched", "type", linkType, "count", len(out), "duration", time.Since(start).String())
}

func (s *Service) handleTags(w http.ResponseWriter, r *http.Request) {
	tags, err := s.Tags(r.Context(), r.URL.Query().Get("type"))
	if err != nil {
		s.respondError(w, NewError(err, http.StatusInternalServerError, "failed to list tags"))
		return
	}
	respondJSON(w, http.StatusOK, tags)
}

// handleTypes returns registered processor type names (e.g. for create forms).
func (s *Service) handleTypes(w http.ResponseWriter, _ *http.Request) {
	respondJSON(w, http.StatusOK, s.registry.Types())
}

// maxPages caps the pages GET /pages lists per type.
const maxPages = 100

// handlePages lists the page data of every live link whose type is a
// [PageBuilder]: what those links already publish, in one call.
func (s *Service) handlePages(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	pages := []any{}
	for _, typ := range s.registry.Types() {
		builder, ok := s.registry.Get(typ).(PageBuilder)
		if !ok {
			continue
		}
		links, _, err := s.Search(ctx, Query{Type: typ, Limit: maxPages})
		if err != nil {
			s.respondError(w, err)
			return
		}
		for _, link := range links {
			data, err := builder.BuildPage(ctx, s, link.Link)
			if err != nil {
				s.respondError(w, err)
				return
			}
			pages = append(pages, data)
		}
	}
	// Not cached: a collection made private must leave the list at once.
	w.Header().Set("Cache-Control", "no-cache")
	respondJSON(w, http.StatusOK, pages)
}

func handleHealth(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("OK"))
}

func (s *Service) withCORS(h http.HandlerFunc) http.HandlerFunc {
	allowed := make(map[string]bool, len(s.config.AllowedOrigins))
	for _, o := range s.config.AllowedOrigins {
		allowed[o] = true
	}

	return func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if allowed[origin] {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-API-Key")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PATCH, DELETE, OPTIONS")
			w.Header().Set("Access-Control-Expose-Headers", "X-Next-Cursor")
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusOK)
			return
		}
		h(w, r)
	}
}

func (s *Service) respondError(w http.ResponseWriter, err error) {
	if appErr, ok := errors.AsType[*Error](err); ok {
		// 4xx responses are caller mistakes (bad input, missing record);
		// log at Warn so noisy clients don't drown real Errors.
		if appErr.Code >= 500 {
			s.config.Logger.Error("request error", "error", appErr, "status", appErr.Code)
		} else {
			s.config.Logger.Warn("request error", "error", appErr, "status", appErr.Code)
		}
		http.Error(w, appErr.Message, appErr.Code)
		return
	}
	s.config.Logger.Error("request error", "error", err)
	http.Error(w, "internal server error", http.StatusInternalServerError)
}

func respondJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}
