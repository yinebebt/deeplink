import { useCallback, useEffect, useState } from "react";
import { listTags, searchLinks } from "./api";
import { useApiKey } from "./useApiKey";
import { normalizeTag } from "./components/TagInput";
import type { LinkResponse, TagCount } from "./types";

export const RESOURCE = "resource";
export const COLLECTION = "collection";

// The most links a public page lists (MaxCollectionItems on the server).
export const PAGE_ITEMS = 200;

// Types that live in the Resources view, not in Links.
export const RESOURCES_VIEW_TYPES = new Set([RESOURCE, COLLECTION]);

export function collectionTags(c: LinkResponse): string[] {
  const tags = c.metadata?.tags;
  return Array.isArray(tags) ? tags.filter((t): t is string => typeof t === "string") : [];
}

export function sameTags(a: string[], b: string[]): boolean {
  return a.length === b.length && a.every((t) => b.includes(t));
}

// The tags a search filters by: the chosen ones plus "#tag" words typed in
// the query, normalized as the server does.
export function filterTags(tags: string[], q = ""): string[] {
  const typed = q.split(/\s+/).filter((w) => w.startsWith("#"));
  return [...new Set([...tags, ...typed].map(normalizeTag).filter(Boolean))];
}

// The public page whose tags are exactly the filter, if any.
export function findPage(collections: LinkResponse[], tags: string[]): LinkResponse | undefined {
  return tags.length > 0 ? collections.find((c) => sameTags(collectionTags(c), tags)) : undefined;
}

// Sorts links as the page lists them: links not in its order first, in the
// order given, then the arranged ones. Mirrors the server's arrange.
export function inPageOrder(links: LinkResponse[], page: LinkResponse | undefined): LinkResponse[] {
  const order = page?.metadata?.order;
  if (!Array.isArray(order) || order.length === 0) return links;
  const pos = new Map(order.map((id, i) => [id, i + 1]));
  return [...links].sort((a, b) => (pos.get(a.short_id) ?? 0) - (pos.get(b.short_id) ?? 0));
}

// Tag counts over every link type except collections: what a tag filter
// lists, and what a public page shows.
export async function linkTagCounts(): Promise<TagCount[]> {
  const [all, colls] = await Promise.all([listTags(), listTags(COLLECTION)]);
  const own = new Map(colls.map((t) => [t.tag, t.count]));
  return all
    .map((t) => ({ tag: t.tag, count: t.count - (own.get(t.tag) ?? 0) }))
    .filter((t) => t.count > 0)
    .sort(byCount);
}

const byCount = (a: TagCount, b: TagCount) => b.count - a.count || a.tag.localeCompare(b.tag);

// Counts the tags on links already loaded, most used first.
export function countTags(links: LinkResponse[]): TagCount[] {
  const counts = new Map<string, number>();
  for (const l of links) for (const t of l.tags ?? []) counts.set(t, (counts.get(t) ?? 0) + 1);
  return [...counts].map(([tag, count]) => ({ tag, count })).sort(byCount);
}

// Collections, and the tags that put a link on a public page.
export function useCollections() {
  const [collections, setCollections] = useState<LinkResponse[]>([]);
  const apiKey = useApiKey();

  const reload = useCallback(async () => {
    if (!apiKey) {
      setCollections([]);
      return;
    }
    try {
      setCollections((await searchLinks({ type: COLLECTION, limit: 100 })).links);
    } catch {
      setCollections([]);
    }
  }, [apiKey]);

  useEffect(() => {
    void reload();
  }, [reload]);

  const publicTags = [...new Set(collections.flatMap(collectionTags))];
  return { collections, publicTags, reload };
}
