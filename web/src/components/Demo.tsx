import { useEffect, useState } from "react";
import { getCollection } from "../api";
import type { CollectionItem } from "../types";

export const DEMO_LINKS = import.meta.env.VITE_DEMO_LINKS ?? "";
export const DEMO_RESOURCES = import.meta.env.VITE_DEMO_RESOURCES ?? "";

// Read-only sample for visitors without a key, from a public collection.
export function Demo({ collection, noun }: { collection: string; noun: string }) {
  const [items, setItems] = useState<CollectionItem[] | null>(null);

  useEffect(() => {
    if (!collection) return;
    getCollection(collection).then(
      (c) => setItems(c.items),
      () => setItems([]),
    );
  }, [collection]);

  return (
    <section className="demo">
      <p className="demo-note">
        Demo: a few public sample {noun}, read-only. Enter your API key to see and manage your own.
      </p>
      {collection && items && items.length > 0 && (
        <div className="resource-list">
          {items.map((it) => (
            <article key={it.short_url} className="resource-row">
              <div className="resource-main">
                <a className="resource-title" href={it.short_url} target="_blank" rel="noreferrer noopener">
                  {it.title}
                </a>
                <div className="resource-meta">
                  <span className="target-host">{it.short_url.replace(/^https?:\/\//, "")}</span>
                  <span className="meta-sep">→</span>
                  <span>{it.domain}</span>
                </div>
                {it.description && <p className="resource-desc">{it.description}</p>}
              </div>
            </article>
          ))}
        </div>
      )}
    </section>
  );
}
