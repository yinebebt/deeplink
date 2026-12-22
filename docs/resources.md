# Resources and collections: design notes

Why the resource library is built the way it is. Usage is in the
[README](../README.md#resources-and-collections).

## Goal

Keep links worth coming back to in deeplink: save one in a step, find it by
word or tag, and share a set publicly when wanted. One user, one API key.

Not in scope: accounts, page snapshots, a reader view, notes on links, an LLM
in the server (the agent picks tags through MCP), browser extensions.

## Decisions

- **Tags are a field on every link** (`Link.Tags`), not metadata: search, MCP,
  the dashboard and collections all use them.
- **`resource` lives in a subpackage.** Reading pages needs
  `golang.org/x/net/html`; the core keeps its dependencies small.
- **Search is an optional store interface (`Searcher`).** Adding methods to
  `Store` would break other implementations. SQLite uses FTS5; other stores
  are scanned in Go, up to `ListCap` links.
- **The schema only grows.** The search index is rebuilt from `links` at every
  start, so upgrades need no migration and an older binary can't leave it
  stale for long.
- **One page reader, no per-site parsers.** Titles, descriptions and images
  come from Open Graph tags, then `<title>` and meta description. The
  User-Agent carries the usual link-preview tokens (`facebookexternalhit`,
  `Twitterbot`, as iMessage does), so sites that show those tags only to
  preview fetchers, such as X and Reddit, work too.
- **A URL is saved once.** Saving it again returns the existing link
  (`existing: true`).
- **A collection is a link type.** It reuses the short link, preview card,
  click stats, expiry, PATCH, MCP and the dashboard. A separate collections
  table would have needed its own API, tools, screens and store support.
  `PageBuilder` is the one core addition, for pages that list other links.
  A collection lists links of every type, so short links (an about-me page)
  and saved resources can be shared the same way. `GET /pages` gathers every
  collection for the dashboard's visitor view; it publishes nothing a
  collection page doesn't.
- **A page's order lives on the collection.** `metadata.order` holds short
  IDs, so each page has its own order and no store changes were needed.
  Links not in it, such as ones saved since, come first, newest first; IDs
  of links that left the page are ignored and dropped on the next save.
- **`GET /links` still returns an array.** The next-page cursor goes in
  `X-Next-Cursor`, so existing clients keep working.

## Security

- Pages are fetched only from public addresses, checked on the address
  actually dialed (no loopback, private, link-local or Tailscale ranges).
- Only `http` and `https` destinations are accepted: preview pages assign the
  destination to `window.location.href`.
- Collection pages publish titles, descriptions and short links, never a
  link's other tags, clicks or metadata.

## Later, if needed

- RSS for a collection (`?format=rss`).
- Readable collection addresses (`/c/go-reading`); needs custom short IDs.
- A `tags` attribute in the Terraform provider.
