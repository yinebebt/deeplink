import { useEffect, useMemo, useState } from "react";
import { listPublicCollections } from "../api";
import type { PublicCollection, PublicItem } from "../types";
import { CopyButton } from "./Collections";

// What visitors without a key see: the links in public collections, filtered
// by collection.
export function PublicLinks() {
  const [collections, setCollections] = useState<PublicCollection[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [selected, setSelected] = useState<string | null>(null);

  useEffect(() => {
    listPublicCollections().then(setCollections, (e: Error) => setError(e.message));
  }, []);

  const current = collections?.find((c) => c.short_url === selected) ?? null;
  const items = useMemo(() => {
    if (current) return current.items;
    const seen = new Map<string, PublicItem>();
    for (const c of collections ?? []) for (const i of c.items) seen.set(i.short_url, i);
    return [...seen.values()].sort((a, b) => b.saved_at.localeCompare(a.saved_at));
  }, [collections, current]);

  if (error) return <div className="error-banner">{error}</div>;
  if (!collections) return <p className="empty-state">Loading…</p>;
  if (collections.length === 0) return <p className="empty-state">Nothing shared yet.</p>;

  return (
    <section className="public-links">
      {collections[0].site_name && (
        <p className="public-owner">
          Shared by <strong>{collections[0].site_name}</strong>
        </p>
      )}
      <div className="tag-cloud">
        <button type="button" className={`tag-chip ${current ? "" : "active"}`} onClick={() => setSelected(null)}>
          All
        </button>
        {collections.map((c) => (
          <button
            key={c.short_url}
            type="button"
            title={c.title}
            className={`tag-chip ${c === current ? "active" : ""}`}
            onClick={() => setSelected(c === current ? null : c.short_url)}
          >
            {c.tags.map((t) => `#${t}`).join(" + ")} <span className="tag-count">{c.items.length}</span>
          </button>
        ))}
      </div>

      {current && (
        <div className="public-head">
          <div>
            <strong>{current.title}</strong>
            {current.description && <p className="resource-desc">{current.description}</p>}
          </div>
          <CopyButton text={current.short_url} />
        </div>
      )}

      <div className="resource-list">
        {items.map((i) => (
          <article key={i.short_url} className="resource-row">
            <div className="resource-main">
              <a className="resource-title" href={i.short_url} target="_blank" rel="noreferrer">
                {i.title}
              </a>
              <div className="resource-meta">
                <span>{i.domain}</span>
              </div>
              {i.description && <p className="resource-desc">{i.description}</p>}
            </div>
          </article>
        ))}
      </div>
    </section>
  );
}
