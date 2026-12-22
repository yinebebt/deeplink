// Package mcpserver exposes a [deeplink.Service] as Model Context Protocol
// tools. The handler does not authenticate; put it behind an API key.
package mcpserver

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"runtime/debug"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/yinebebt/deeplink"
)

const defaultListLimit = 50

type (
	tools struct {
		svc    *deeplink.Service
		logger *slog.Logger
	}

	createLinkInput struct {
		URL         string         `json:"url,omitempty" jsonschema:"destination URL (http or https); required by the redirect type"`
		Type        string         `json:"type,omitempty" jsonschema:"link type from list_types; defaults to redirect. Use resource for links kept for reference"`
		Title       string         `json:"title,omitempty" jsonschema:"title for the preview card; resource links fill it from the page when empty"`
		Description string         `json:"description,omitempty" jsonschema:"description for the preview card; resource links fill it from the page when empty"`
		ImageURL    string         `json:"image_url,omitempty" jsonschema:"preview image URL: PNG, JPG, or WebP, ideally 1200x630"`
		Tags        []string       `json:"tags,omitempty" jsonschema:"labels for search, lowercase; prefer tags already returned by list_tags"`
		ExpiresAt   string         `json:"expires_at,omitempty" jsonschema:"RFC 3339 time in the future after which the link stops resolving"`
		Metadata    map[string]any `json:"metadata,omitempty" jsonschema:"fields specific to the link type"`
	}
	createLinkOutput struct {
		ShortURL string `json:"short_url"`
		Existing bool   `json:"existing,omitempty" jsonschema:"true when this URL was already saved as a resource; nothing new was created"`
	}

	searchLinksInput struct {
		Q      string   `json:"q,omitempty" jsonschema:"words to match in title, description, URL and tags; #word filters by tag"`
		Tags   []string `json:"tags,omitempty" jsonschema:"only links carrying all of these tags"`
		Type   string   `json:"type,omitempty" jsonschema:"only links of this type, e.g. resource"`
		Limit  int      `json:"limit,omitempty" jsonschema:"maximum number of links to return; default 50"`
		Cursor uint64   `json:"cursor,omitempty" jsonschema:"next_cursor from a previous call, for the next page"`
	}
	searchLinksOutput struct {
		Links      []deeplink.LinkResponse `json:"links"`
		NextCursor uint64                  `json:"next_cursor,omitempty"`
	}

	updateLinkInput struct {
		ShortID     string    `json:"short_id" jsonschema:"short ID, or the full short URL"`
		URL         *string   `json:"url,omitempty" jsonschema:"new destination URL"`
		Title       *string   `json:"title,omitempty" jsonschema:"new title"`
		Description *string   `json:"description,omitempty" jsonschema:"new description"`
		ImageURL    *string   `json:"image_url,omitempty" jsonschema:"new preview image URL"`
		Tags        *[]string `json:"tags,omitempty" jsonschema:"replaces all tags; an empty list removes them"`
	}

	listTagsInput struct {
		Type string `json:"type,omitempty" jsonschema:"only tags on links of this type; all types when empty"`
	}
	listTagsOutput struct {
		Tags []deeplink.TagCount `json:"tags"`
	}

	linkRef struct {
		ShortID string `json:"short_id" jsonschema:"short ID, or the full short URL"`
	}

	listLinksInput struct {
		Type  string `json:"type,omitempty" jsonschema:"only links of this type; all types when empty"`
		Limit int    `json:"limit,omitempty" jsonschema:"maximum number of links to return; default 50"`
	}
	listLinksOutput struct {
		Links []deeplink.LinkResponse `json:"links"`
	}

	deleteLinkOutput struct {
		ShortID    string `json:"short_id"`
		PurgeAfter string `json:"purge_after" jsonschema:"how long the record is kept before it is purged"`
	}

	listTypesOutput struct {
		Types []string `json:"types"`
	}
)

// New returns an MCP server with tools backed by svc.
func New(svc *deeplink.Service) *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{Name: "deeplink", Version: version()}, nil)
	t := &tools{svc: svc, logger: svc.Config().Logger}

	readOnly := &mcp.ToolAnnotations{ReadOnlyHint: true}
	notDestructive := false

	mcp.AddTool(server, &mcp.Tool{
		Name: "create_link",
		Description: "Create a short link with an optional preview card, tags and expiry. Returns the short URL. " +
			"To save a link for reference, use type resource: the title, description and image are read from the page, " +
			"and a URL already saved returns the existing link with existing=true. " +
			"Before tagging, call list_tags and reuse existing tags; 1 to 4 tags is usually right. " +
			"To share a public page of links, use type collection with metadata.tags (links must carry all of them) " +
			"and a title; it lists every matching link, short links and resources alike, newest first, " +
			"and updates as links are tagged. " +
			"metadata.order (short IDs) fixes the order at creation; links not in it come first, newest first, " +
			"and the owner can rearrange the page in the dashboard.",
		Annotations: &mcp.ToolAnnotations{DestructiveHint: &notDestructive},
	}, t.createLink)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "search_links",
		Description: "Find saved links by words in their title, description, URL or tags, and by tags. Newest first unless words rank them.",
		Annotations: readOnly,
	}, t.searchLinks)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "update_link",
		Description: "Change a link's URL, title, description, image or tags. Only the fields given change; tags replaces the whole list.",
		Annotations: &mcp.ToolAnnotations{DestructiveHint: &notDestructive, IdempotentHint: true},
	}, t.updateLink)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "list_tags",
		Description: "List the tags in use with how many links carry each, most used first.",
		Annotations: readOnly,
	}, t.listTags)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "get_link",
		Description: "Get a link's destination, preview fields, and click count.",
		Annotations: readOnly,
	}, t.getLink)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "list_links",
		Description: "List links with their click counts, optionally filtered by type.",
		Annotations: readOnly,
	}, t.listLinks)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "link_stats",
		Description: "Get click analytics for a link: total, and breakdowns by platform, referrer, and day.",
		Annotations: readOnly,
	}, t.linkStats)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "delete_link",
		Description: "Delete a link. It stops resolving at once and is purged after a grace period.",
		Annotations: &mcp.ToolAnnotations{IdempotentHint: true},
	}, t.deleteLink)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "list_types",
		Description: "List the link types this server accepts in create_link.",
		Annotations: readOnly,
	}, t.listTypes)

	return server
}

// Handler serves the tools over streamable HTTP. A nil opts means stateless
// with JSON responses.
func Handler(svc *deeplink.Service, opts *mcp.StreamableHTTPOptions) http.Handler {
	if opts == nil {
		opts = &mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true}
	}
	server := New(svc)
	return mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return server }, opts)
}

func (t *tools) createLink(ctx context.Context, _ *mcp.CallToolRequest, in createLinkInput) (*mcp.CallToolResult, createLinkOutput, error) {
	link := &deeplink.Link{
		Type:        in.Type,
		URL:         in.URL,
		Title:       in.Title,
		Description: in.Description,
		ImageURL:    in.ImageURL,
		Tags:        in.Tags,
		ExpiresAt:   in.ExpiresAt,
		Metadata:    in.Metadata,
	}
	if link.Type == "" {
		link.Type = deeplink.RedirectProcessor{}.Type()
	}

	shortURL, err := t.svc.Create(ctx, link)
	if errors.Is(err, deeplink.ErrExists) {
		return nil, createLinkOutput{ShortURL: shortURL, Existing: true}, nil
	}
	if err != nil {
		return nil, createLinkOutput{}, t.toolError("create_link", err)
	}
	return nil, createLinkOutput{ShortURL: shortURL}, nil
}

func (t *tools) searchLinks(ctx context.Context, _ *mcp.CallToolRequest, in searchLinksInput) (*mcp.CallToolResult, searchLinksOutput, error) {
	links, next, err := t.svc.Search(ctx, deeplink.Query{
		Type:   in.Type,
		Text:   in.Q,
		Tags:   in.Tags,
		Limit:  in.Limit,
		Cursor: in.Cursor,
	})
	if err != nil {
		return nil, searchLinksOutput{}, t.toolError("search_links", err)
	}
	return nil, searchLinksOutput{Links: links, NextCursor: next}, nil
}

func (t *tools) updateLink(ctx context.Context, _ *mcp.CallToolRequest, in updateLinkInput) (*mcp.CallToolResult, deeplink.LinkResponse, error) {
	link, err := t.svc.Update(ctx, in.ShortID, deeplink.LinkPatch{
		URL:         in.URL,
		Title:       in.Title,
		Description: in.Description,
		ImageURL:    in.ImageURL,
		Tags:        in.Tags,
	})
	if err != nil {
		return nil, deeplink.LinkResponse{}, t.toolError("update_link", err)
	}
	return nil, link, nil
}

func (t *tools) listTags(ctx context.Context, _ *mcp.CallToolRequest, in listTagsInput) (*mcp.CallToolResult, listTagsOutput, error) {
	tags, err := t.svc.Tags(ctx, in.Type)
	if err != nil {
		return nil, listTagsOutput{}, t.toolError("list_tags", err)
	}
	return nil, listTagsOutput{Tags: tags}, nil
}

func (t *tools) getLink(ctx context.Context, _ *mcp.CallToolRequest, in linkRef) (*mcp.CallToolResult, deeplink.LinkResponse, error) {
	link, err := t.svc.Get(ctx, in.ShortID)
	if err != nil {
		return nil, deeplink.LinkResponse{}, t.toolError("get_link", err)
	}
	return nil, link, nil
}

func (t *tools) listLinks(ctx context.Context, _ *mcp.CallToolRequest, in listLinksInput) (*mcp.CallToolResult, listLinksOutput, error) {
	limit := in.Limit
	if limit <= 0 {
		limit = defaultListLimit
	}
	links, err := t.svc.List(ctx, in.Type, limit)
	if err != nil {
		return nil, listLinksOutput{}, t.toolError("list_links", err)
	}
	return nil, listLinksOutput{Links: links}, nil
}

func (t *tools) linkStats(ctx context.Context, _ *mcp.CallToolRequest, in linkRef) (*mcp.CallToolResult, deeplink.Stats, error) {
	stats, err := t.svc.Stats(ctx, in.ShortID)
	if err != nil {
		return nil, deeplink.Stats{}, t.toolError("link_stats", err)
	}
	return nil, stats, nil
}

func (t *tools) deleteLink(ctx context.Context, _ *mcp.CallToolRequest, in linkRef) (*mcp.CallToolResult, deleteLinkOutput, error) {
	if err := t.svc.Delete(ctx, in.ShortID); err != nil {
		return nil, deleteLinkOutput{}, t.toolError("delete_link", err)
	}
	return nil, deleteLinkOutput{ShortID: in.ShortID, PurgeAfter: deeplink.DeleteGracePeriod.String()}, nil
}

func (t *tools) listTypes(context.Context, *mcp.CallToolRequest, struct{}) (*mcp.CallToolResult, listTypesOutput, error) {
	return nil, listTypesOutput{Types: t.svc.Types()}, nil
}

// toolError passes caller mistakes (4xx) through and hides internal failures.
func (t *tools) toolError(tool string, err error) error {
	if appErr, ok := errors.AsType[*deeplink.Error](err); ok && appErr.Code < http.StatusInternalServerError {
		return errors.New(appErr.Message)
	}
	t.logger.Error("mcp tool failed", "tool", tool, "error", err)
	return errors.New("internal error")
}

// version reports the deeplink module version from the build info.
func version() string {
	const module = "github.com/yinebebt/deeplink"
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return "dev"
	}
	if info.Main.Path == module && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	for _, dep := range info.Deps {
		if dep.Path == module {
			return dep.Version
		}
	}
	return "dev"
}
