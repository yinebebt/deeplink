package sqlitestore

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"

	"github.com/yinebebt/deeplink"
)

// Search implements [deeplink.Searcher] with FTS5. Text ranks by bm25;
// without it, results are newest first.
func (s *Store) Search(ctx context.Context, q deeplink.Query) ([]deeplink.LinkResponse, uint64, error) {
	limit := q.Limit
	if limit <= 0 {
		limit = deeplink.DefaultSearchLimit
	}

	var (
		from  = "links l"
		where = []string{"l.deleted_at IS NULL", "(l.expires_at IS NULL OR l.expires_at > ?)"}
		args  = []any{nowUTC()}
		order = "l.created_at DESC, l.short_id DESC"
	)
	if match := matchExpr(q.Text); match != "" {
		from = "links_fts JOIN links l ON l.short_id = links_fts.short_id"
		where = append(where, "links_fts MATCH ?")
		args = append(args, match)
		order = "bm25(links_fts), " + order
	}
	if q.Type != "" {
		where = append(where, "l.type = ?")
		args = append(args, q.Type)
	}
	if q.URL != "" {
		where = append(where, "json_extract(l.payload, '$.url') = ?")
		args = append(args, q.URL)
	}
	if len(q.Tags) > 0 {
		where = append(where, fmt.Sprintf(
			"l.short_id IN (SELECT short_id FROM link_tags WHERE tag IN (%s) GROUP BY short_id HAVING COUNT(*) = ?)",
			placeholders(len(q.Tags))))
		for _, t := range q.Tags {
			args = append(args, t)
		}
		args = append(args, len(q.Tags))
	}
	args = append(args, limit, int64(min(q.Cursor, math.MaxInt64))) // SQLite reads a negative OFFSET as 0

	query := fmt.Sprintf(`SELECT l.payload, l.clicks FROM %s WHERE %s ORDER BY %s LIMIT ? OFFSET ?`,
		from, strings.Join(where, " AND "), order)

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("search links: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]deeplink.LinkResponse, 0, limit)
	for rows.Next() {
		var data string
		var clicks int64
		if err := rows.Scan(&data, &clicks); err != nil {
			return nil, 0, fmt.Errorf("scan link: %w", err)
		}
		var l deeplink.Link
		if err := json.Unmarshal([]byte(data), &l); err != nil {
			continue
		}
		out = append(out, deeplink.LinkResponse{Link: &l, ShortLink: l.ShortID, Clicks: clicks})
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterate links: %w", err)
	}

	var next uint64
	if len(out) == limit {
		next = q.Cursor + uint64(limit)
	}
	return out, next, nil
}

// Tags implements [deeplink.Searcher]: tags on live links, most used first.
func (s *Store) Tags(ctx context.Context, linkType string) ([]deeplink.TagCount, error) {
	query := `
SELECT t.tag, COUNT(*) FROM link_tags t JOIN links l ON l.short_id = t.short_id
WHERE l.deleted_at IS NULL AND (l.expires_at IS NULL OR l.expires_at > ?)`
	args := []any{nowUTC()}
	if linkType != "" {
		query += " AND l.type = ?"
		args = append(args, linkType)
	}
	query += " GROUP BY t.tag ORDER BY COUNT(*) DESC, t.tag"

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list tags: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := []deeplink.TagCount{}
	for rows.Next() {
		var tc deeplink.TagCount
		if err := rows.Scan(&tc.Tag, &tc.Count); err != nil {
			return nil, fmt.Errorf("scan tag: %w", err)
		}
		out = append(out, tc)
	}
	return out, rows.Err()
}

// matchExpr builds an FTS5 query where every term must match and the last
// also matches as a prefix (search as you type). Terms are letters and
// digits only, so quoting them cannot produce query syntax.
func matchExpr(text string) string {
	terms := deeplink.SearchTerms(text)
	if len(terms) == 0 {
		return ""
	}
	quoted := make([]string, len(terms))
	for i, t := range terms {
		quoted[i] = `"` + t + `"`
	}
	quoted[len(quoted)-1] += "*"
	return strings.Join(quoted, " ")
}

func placeholders(n int) string {
	return strings.TrimSuffix(strings.Repeat("?,", n), ",")
}
