package sqlitestore

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/yinebebt/deeplink"
)

// v050Schema is the schema released in v0.5.0, before the search tables.
const v050Schema = `
CREATE TABLE links (
	short_id   TEXT PRIMARY KEY,
	type       TEXT NOT NULL,
	payload    TEXT NOT NULL,
	created_at TEXT NOT NULL,
	expires_at TEXT,
	deleted_at TEXT,
	clicks     INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX idx_links_type ON links(type, created_at, short_id);
CREATE TABLE click_events (
	id       INTEGER PRIMARY KEY AUTOINCREMENT,
	short_id TEXT NOT NULL,
	platform TEXT,
	referrer TEXT,
	day      TEXT
);
CREATE INDEX idx_events_short ON click_events(short_id);
`

func TestSQLite_UpgradeFromV050(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	dsn := filepath.Join(t.TempDir(), "old.db")

	old, err := sql.Open("sqlite", dsn)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := old.Exec(v050Schema); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Format(time.RFC3339)
	for _, row := range []struct {
		id, payload string
		clicks      int
	}{
		{"a", `{"type":"redirect","short_id":"a","url":"https://go.dev","title":"Go home"}`, 7},
		{"b", `{"type":"redirect","short_id":"b","url":"https://e.com","title":"Tagged","tags":["go"]}`, 0},
	} {
		if _, err := old.Exec(`INSERT INTO links (short_id, type, payload, created_at, clicks) VALUES (?, 'redirect', ?, ?, ?)`,
			row.id, row.payload, now, row.clicks); err != nil {
			t.Fatal(err)
		}
	}
	_ = old.Close()

	s, err := New(dsn)
	if err != nil {
		t.Fatalf("open upgraded db: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })

	got, _, err := s.Search(ctx, deeplink.Query{Text: "home"})
	if err != nil || len(got) != 1 || got[0].ShortID != "a" {
		t.Fatalf("Search(home) = %+v, %v", got, err)
	}
	if got[0].Clicks != 7 {
		t.Errorf("clicks = %d, want 7", got[0].Clicks)
	}
	tags, err := s.Tags(ctx, "")
	if err != nil || len(tags) != 1 || tags[0] != (deeplink.TagCount{Tag: "go", Count: 1}) {
		t.Fatalf("Tags() = %v, %v", tags, err)
	}

	// Opening again rebuilds without duplicating rows.
	_ = s.Close()
	s2, err := New(dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s2.Close() })
	if n := count(t, s2.db, "links_fts"); n != 2 {
		t.Errorf("links_fts rows after reopen = %d, want 2", n)
	}
}

func TestSQLite_PurgeDropsIndexRows(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s := newTestStore(t)

	soon := time.Now().Add(1500 * time.Millisecond).UTC().Format(time.RFC3339)
	link := &deeplink.Link{Type: "redirect", URL: "https://e.com", Title: "Short lived", Tags: []string{"tmp"}, ExpiresAt: soon}
	if err := s.Save(ctx, "x", link); err != nil {
		t.Fatal(err)
	}
	if count(t, s.db, "link_tags") != 1 || count(t, s.db, "links_fts") != 1 {
		t.Fatal("index rows not written on Save")
	}

	time.Sleep(2 * time.Second)
	if _, err := s.Get(ctx, "x"); err != deeplink.ErrNotFound {
		t.Fatalf("Get(expired) = %v, want ErrNotFound", err)
	}
	if n := count(t, s.db, "link_tags"); n != 0 {
		t.Errorf("link_tags rows = %d, want 0", n)
	}
	if n := count(t, s.db, "links_fts"); n != 0 {
		t.Errorf("links_fts rows = %d, want 0", n)
	}
}

func count(t *testing.T, db *sql.DB, table string) int {
	t.Helper()
	var n int
	if err := db.QueryRow("SELECT COUNT(*) FROM " + table).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// BenchmarkSearch measures a text + tag search over 5,000 links.
func BenchmarkSearch(b *testing.B) {
	ctx := context.Background()
	s, err := New(filepath.Join(b.TempDir(), "bench.db"))
	if err != nil {
		b.Fatal(err)
	}
	defer func() { _ = s.Close() }()

	words := []string{"golang", "generics", "servers", "postgres", "design", "testing", "kubernetes", "react"}
	for i := range 5000 {
		w := words[i%len(words)]
		l := &deeplink.Link{
			Type:        "resource",
			URL:         fmt.Sprintf("https://example.com/%s/%d", w, i),
			Title:       fmt.Sprintf("Notes on %s number %d", w, i),
			Description: "A longer description about " + w + " and " + words[(i+3)%len(words)],
			Tags:        []string{w, words[(i+1)%len(words)]},
		}
		if err := s.Save(ctx, fmt.Sprintf("id%05d", i), l); err != nil {
			b.Fatal(err)
		}
	}

	q := deeplink.Query{Type: "resource", Text: "generic", Tags: []string{"generics"}, Limit: 50}
	b.ResetTimer()
	for b.Loop() {
		if _, _, err := s.Search(ctx, q); err != nil {
			b.Fatal(err)
		}
	}
}
