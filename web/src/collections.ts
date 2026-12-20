import { useCallback, useEffect, useState } from "react";
import { searchLinks } from "./api";
import { useApiKey } from "./useApiKey";
import type { LinkResponse } from "./types";

export const RESOURCE = "resource";
export const COLLECTION = "collection";

// Types that live in the Resources view, not in Links.
export const RESOURCES_VIEW_TYPES = new Set([RESOURCE, COLLECTION]);

export function collectionTags(c: LinkResponse): string[] {
  const tags = c.metadata?.tags;
  return Array.isArray(tags) ? tags.filter((t): t is string => typeof t === "string") : [];
}

// False for collections of another type, such as the demo short links.
export function listsResources(c: LinkResponse): boolean {
  const t = c.metadata?.type;
  return t === undefined || t === "" || t === RESOURCE;
}

// Collections, and the tags that put a resource on a public page.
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

  const publicTags = [...new Set(collections.filter(listsResources).flatMap(collectionTags))];
  return { collections, publicTags, reload };
}
