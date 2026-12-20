import type {
  CreateResult,
  LinkDraft,
  LinkResponse,
  PublicCollection,
  SearchPage,
  SearchParams,
  Stats,
  TagCount,
} from "./types";

const API_KEY_STORAGE = "deeplink.apiKey";
export const API_KEY_EVENT = "deeplink:apikey";

function normalizeURL(raw: string): string {
  const v = raw.trim().replace(/\/$/, "");
  if (!v) return "";
  if (/^https?:\/\//i.test(v)) return v;
  console.warn(`VITE_API_URL "${v}" missing scheme; assuming http://`);
  return `http://${v}`;
}

const API_BASE_URL = import.meta.env.DEV
  ? ""
  : normalizeURL(import.meta.env.VITE_API_URL ?? "");

export function getApiKey(): string {
  return localStorage.getItem(API_KEY_STORAGE) ?? "";
}

export function setApiKey(key: string): void {
  if (key) {
    localStorage.setItem(API_KEY_STORAGE, key);
  } else {
    localStorage.removeItem(API_KEY_STORAGE);
  }
  window.dispatchEvent(new Event(API_KEY_EVENT));
}

function authHeaders(): Record<string, string> {
  const key = getApiKey();
  if (!key) return {};
  return { "X-API-Key": key };
}

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  return (await requestWithHeaders<T>(path, init)).body;
}

async function requestWithHeaders<T>(
  path: string,
  init?: RequestInit,
): Promise<{ body: T; headers: Headers }> {
  const response = await fetch(`${API_BASE_URL}${path}`, {
    ...init,
    headers: {
      "Content-Type": "application/json",
      ...authHeaders(),
      ...init?.headers,
    },
  });
  if (response.status === 401) {
    throw new Error("The API key is missing or was not accepted.");
  }
  if (!response.ok) {
    const text = await response.text();
    throw new Error(text || `${response.status} ${response.statusText}`);
  }
  if (response.status === 204) {
    return { body: undefined as T, headers: response.headers };
  }
  return { body: (await response.json()) as T, headers: response.headers };
}

// Public; needs no key.
export function listPublicCollections(): Promise<PublicCollection[]> {
  return request<PublicCollection[]>("/pages");
}

export function listLinks(): Promise<LinkResponse[]> {
  return request<LinkResponse[]>("/links");
}

export function listTypes(): Promise<string[]> {
  return request<string[]>("/types");
}

export function getStats(shortID: string): Promise<Stats> {
  return request<Stats>(`/stats/${shortID}`);
}

export function createLink(draft: LinkDraft): Promise<CreateResult> {
  return request<CreateResult>("/shorten", {
    method: "POST",
    body: JSON.stringify(draft),
  });
}

export async function searchLinks(p: SearchParams): Promise<SearchPage> {
  const qs = new URLSearchParams();
  if (p.q) qs.set("q", p.q);
  for (const t of p.tags ?? []) qs.append("tag", t);
  qs.set("limit", String(p.limit ?? 50));
  if (p.cursor) qs.set("cursor", p.cursor);
  const path = p.type ? `/links/${encodeURIComponent(p.type)}` : "/links";
  const { body, headers } = await requestWithHeaders<LinkResponse[]>(`${path}?${qs}`);
  return { links: body, next: headers.get("X-Next-Cursor") };
}

export function listTags(type?: string): Promise<TagCount[]> {
  return request<TagCount[]>(type ? `/tags?type=${encodeURIComponent(type)}` : "/tags");
}

export function updateLink(shortID: string, patch: Partial<LinkDraft>): Promise<LinkResponse> {
  return request<LinkResponse>(`/${shortID}`, {
    method: "PATCH",
    body: JSON.stringify(patch),
  });
}

export function deleteLink(shortID: string): Promise<void> {
  return request<void>(`/${shortID}`, { method: "DELETE" });
}
