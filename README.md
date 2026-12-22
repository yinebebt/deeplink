# deeplink

Short link generation, click analytics, link expiry, and OG preview pages for Go,
plus tags, search and public collections for keeping links, and MCP tools so AI
clients can manage links too.
Pluggable processors; in-memory, Redis, or SQLite storage; one dependency in the core.

[![CI](https://github.com/yinebebt/deeplink/actions/workflows/ci.yml/badge.svg)](https://github.com/yinebebt/deeplink/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/yinebebt/deeplink.svg)](https://pkg.go.dev/github.com/yinebebt/deeplink)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

## Install

```bash
go get github.com/yinebebt/deeplink
```

## Usage

```go
service, err := deeplink.New(deeplink.Config{
    BaseURL:     "https://link.example.com",
    Store:       deeplink.NewMemoryStore(),
    TemplateDir: "templates/default",
})
if err != nil {
    log.Fatal(err)
}
service.Register(deeplink.RedirectProcessor{})

// Mount alongside your own routes.
mux := http.NewServeMux()
mux.Handle("/", service.Handler())
mux.HandleFunc("GET /hello", yourHandler)

log.Fatal(http.ListenAndServe(":8090", mux))
```

Create a short link:

```bash
curl -X POST http://localhost:8090/shorten \
  -H 'Content-Type: application/json' \
  -d '{"type":"redirect","url":"https://example.com/docs","title":"Docs"}'
```

Open the returned `short_url` in a browser.

## Custom processors

Implement [Processor](https://pkg.go.dev/github.com/yinebebt/deeplink#Processor):

```go
type Processor interface {
    Type() string
    Process(ctx context.Context, link *Link) error
}
```

For custom template data, also implement `Previewer`:

```go
type Previewer interface {
    Preview(link *Link) any
}
```

See [example/custom](example/custom/) for a working custom processor with tests.

## Standalone server

SQLite by default (zero infra). Redis is optional for multi-instance setups:

```bash
DEEPLINK_API_KEY=dev-key go run ./cmd/deeplink   # writes send -H "X-API-Key: dev-key"

# Redis:
docker compose up -d
DEEPLINK_STORE=redis DEEPLINK_API_KEY=dev-key go run ./cmd/deeplink
```

## Stores

Any `Store` implementation works; the destination determines persistence.
All built-in stores carry the full feature set — link expiry and click
analytics included:

| Store | Import | Persistent | Analytics storage |
| --- | --- | --- | --- |
| `deeplink.NewMemoryStore()` | core | no | aggregate maps |
| `redisstore.New(client)` | `deeplink/redisstore` | yes | aggregate hashes (HINCRBY) |
| `sqlitestore.New(dsn)` | `deeplink/sqlitestore` | yes | per-visit event rows |

```go
import "github.com/yinebebt/deeplink/sqlitestore"

store, err := sqlitestore.New("deeplink.db")
```

The Redis and SQLite stores live in subpackages, so their drivers
(`go-redis`, `modernc.org/sqlite`) are only pulled in when you import them —
the core stays at a single dependency (`go-nanoid`). Need another backend?
Implement the [`Store`](https://pkg.go.dev/github.com/yinebebt/deeplink#Store)
interface, including the two analytics methods (`RecordEvents` and `Stats`).

## Link expiry

Set `expires_at` (RFC 3339, must be in the future) to make a link
self-destruct. After it passes, the link resolves as `404` and stores purge
it (Redis via a native TTL, others lazily on read):

```bash
curl -X POST http://localhost:8090/shorten \
  -H 'Content-Type: application/json' \
  -d '{"type":"redirect","url":"https://example.com","expires_at":"2026-12-31T23:59:59Z"}'
```

Omit `expires_at` for a link that never expires.

## Tags and search

Links can carry `tags` (lowercase, deduplicated; up to 20, each up to 32
characters). `Service.Search` matches words in the title, description, URL
and tags, and filters by tags, type and exact URL:

```go
links, next, err := service.Search(ctx, deeplink.Query{Type: "resource", Text: "generics", Tags: []string{"go"}})
```

SQLite searches with FTS5. Its index is rebuilt at every start, so existing
databases need no migration. Other stores are scanned, up to 500 links.

## Resources and collections

The `resource` subpackage adds two link types:

- **`resource`**: a link kept for reference. Saving one fills in the title,
  description and image from the page (private addresses are never
  fetched), drops tracking parameters, and returns the existing link when
  the URL is already saved.
- **`collection`**: a public page at its own short link, listing every link
  (short links and resources alike) that has all of its `metadata.tags`,
  newest first. Set `metadata.order` to short IDs (the dashboard's Arrange
  order does) to fix the order; links not in it come first. `?format=json`
  returns the list, and `GET /pages` lists every collection at once. Delete
  it to take the page down.

```go
import "github.com/yinebebt/deeplink/resource"

service.Register(resource.New())
service.Register(resource.Collection{})
```

Collections render `templates/default/collection.html`. Your own processor
can render a `<type>.html` page the same way by implementing
`deeplink.PageBuilder`. In the dashboard, Resources (`#/app/resources`) saves,
searches and shares them.

## Click analytics

Every resolved visit is captured off the redirect path and flushed in the
background — bumping the click counter and recording the event for
breakdowns, which every store supports. Query them at `GET /stats/{shortID}`:

```json
{
  "short_id": "aBcD…",
  "clicks": 1280,
  "by_platform": {"android": 700, "ios": 500, "web": 80},
  "by_referrer": {"t.co": 410, "facebook.com": 260},
  "by_day":      {"2026-06-13": 640, "2026-06-14": 640}
}
```

Platform, device, browser, OS, and referrer are derived from the request.

## MCP server

The `mcpserver` subpackage exposes the same operations as [MCP](https://modelcontextprotocol.io)
tools, built on the official [Go SDK](https://github.com/modelcontextprotocol/go-sdk).

| Tool | Does |
| --- | --- |
| `create_link` | Create a short link with optional preview fields, tags and expiry |
| `search_links` | Find links by words and tags |
| `update_link` | Change a link's URL, title, description, image or tags |
| `list_tags` | Tags in use, with counts |
| `get_link` | Destination, preview fields, and click count |
| `list_links` | Links with click counts, optionally by type (default 50) |
| `link_stats` | Click breakdowns by platform, referrer, and day |
| `delete_link` | Soft-delete a link |
| `list_types` | Link types `create_link` accepts |

Mount it next to the HTTP handler:

```go
import "github.com/yinebebt/deeplink/mcpserver"

mux.Handle("/mcp", mcpserver.Handler(service, nil))
```

It serves stateless streamable HTTP and does not authenticate. `cmd/deeplink`
serves it at `/mcp` behind the [API key](#rotating-the-key). To connect Claude Code:

```bash
claude mcp add --transport http deeplink https://link.example.com/mcp \
  --header "Authorization: Bearer <key>"
```

For per-channel campaign links and click reports from your agent, use the
[campaign links skill](skills/deeplink-campaign-links/SKILL.md): copy the folder into
`~/.claude/skills/`.

## HTTP routes

| Method | Path | Description |
| --- | --- | --- |
| POST | `/shorten` | Create a short link (`?dry_run=true` returns it without saving) |
| PATCH | `/{shortID}` | Update mutable fields on a link |
| DELETE | `/{shortID}` | Soft-delete a link (3h grace) |
| GET | `/{shortID}` | Preview page (or 302 redirect) |
| GET | `/links` | All links across types (dashboard data source) |
| GET | `/links/{type}` | List links by type |
| GET | `/links?q=&tag=&type=&limit=&cursor=` | Search; the next page's cursor is in `X-Next-Cursor` |
| GET | `/tags?type=` | Tags on live links, with counts |
| GET | `/links/{type}/{shortID}` | Link detail with click count |
| GET | `/stats/{shortID}` | Click analytics breakdowns |
| GET | `/pages` | Public collections with their links (no key) |
| GET | `/health` | Health check |

When any store URL is set (`AndroidStoreURL`, `IOSStoreURL`, `WebFallbackURL`), these are also registered:

| Method | Path | Description |
| --- | --- | --- |
| GET | `/preview/{shortID}` | Preview without auto-redirect |
| GET | `/redirect` | App store redirect by platform |
| GET | `/.well-known/` | Static files from template dir |

For iOS Universal Links and Android App Links, place your `apple-app-site-association`
and `assetlinks.json` files in `<TemplateDir>/.well-known/`.

## Configuration

`cmd/deeplink` reads its configuration from environment variables — see
[`.env.example`](.env.example) for the full list with defaults. Mutating
endpoints, `GET /links`, `GET /stats/{id}`, `GET /tags` and `/mcp` always need the API key,
sent as `Authorization: Bearer <key>` or `X-API-Key`; with no key set they
return 401. Preview and redirect GETs and `GET /pages` stay public. Rotate the key if it has
ever been pasted into chat or committed.

### Rotating the key

The key lives in the store, seeded from `DEEPLINK_API_KEY` on first start
(or created by the first `deeplink keys rotate`); after that the store wins. Rotate without a restart, running `deeplink keys`
with the server's environment and working directory (the default SQLite path
is relative):

```bash
deeplink keys rotate -grace 24h   # prints the new key; the old one works for 24h
deeplink keys revoke              # end the grace period now
deeplink keys status
```

Not available with the memory store.

## Templates

The default templates live in `templates/default/`; copy them and point
`TemplateDir` at the copy to customize. `link.html` and `preview.html` render
the [preview metadata](#link-preview-metadata) fields plus `{{.ShortURL}}`,
`{{.Lang}}`, and the store-fallback URLs (`{{.AndroidStoreURL}}`,
`{{.IOSStoreURL}}`, `{{.WebFallbackURL}}`). A `<type>.html` renders the pages
of a `deeplink.PageBuilder` type, such as `collection.html`.

The default `link.html` tries the destination first (so an installed app
opens via its Universal/App Link) and, after a short timeout, falls back to
the right app store by platform — with no store URLs it just forwards to the
destination.

## Link preview metadata

Preview pages emit Open Graph, Twitter Card, and fediverse tags. Empty fields
are omitted, so scrapers never see `content=""`.

### Per-link fields (`Link`)

| Field | Effect |
| --- | --- |
| `Title` | `<title>`, `og:title`, `twitter:title` |
| `Description` | `description`, `og:description`, `twitter:description` |
| `ImageURL` | `og:image`, `twitter:image`. PNG/JPG/WebP only (SVG fails most scrapers); 1200x630 recommended |
| `ImageWidth` / `ImageHeight` | `og:image:width` / `og:image:height` |
| `ImageAlt` | `og:image:alt`, `twitter:image:alt` |
| `OGType` | `og:type` (defaults to `website`). Setting `article` also emits `article:published_time` and `article:modified_time` |
| `Locale` | `og:locale`. Falls back to `Config.Locale` |
| `UpdatedAt` | `og:updated_time`. Set automatically on create |

### Service-wide fields (`Config`)

| Field | Effect |
| --- | --- |
| `SiteName` | `og:site_name` |
| `Locale` | Default `og:locale` when `Link.Locale` is empty |
| `TwitterSite` | `twitter:site` (e.g. `@example`) |
| `FediverseCreator` | `fediverse:creator` (e.g. `@user@instance.tld`) |

Pages also emit `robots: noindex,follow` so short links don't compete with
the destination URL in search.

## Dashboard / site UI

`web/` holds the landing page and dashboard (React + TypeScript, Vite). The Go
package does not depend on it. Visitors see the links in your public
collections, under `DEEPLINK_SITE_NAME`; you sign in at `#/signin` with the API
key to manage everything. Build it with the API's public URL and serve
`web/dist` from the same host:

```bash
cd web && npm ci
VITE_API_URL=https://link.example.com npm run build
```

## Development

```bash
go test ./...          # run tests
go run ./cmd/deeplink  # standalone server (SQLite by default)
cd web && npm run dev  # dashboard on :5173, proxied to the server on :8090
```

## License

[MIT](LICENSE)
