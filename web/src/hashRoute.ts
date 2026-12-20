// Routes live in the hash ("#/app/resources?q=go&tag=web") so the static host
// needs no rewrites.

export type View = "home" | "app" | "resources" | "signin";

export function currentView(): View {
  const path = window.location.hash.replace(/^#/, "").split("?")[0];
  // /app/library: the view's old name.
  if (path.startsWith("/app/resources") || path.startsWith("/app/library")) return "resources";
  if (path.startsWith("/app")) return "app";
  if (path.startsWith("/signin")) return "signin";
  return "home";
}

export function hashParams(): URLSearchParams {
  const hash = window.location.hash;
  const i = hash.indexOf("?");
  return new URLSearchParams(i >= 0 ? hash.slice(i + 1) : "");
}

export function hashFor(path: string, params: URLSearchParams): string {
  const qs = params.toString();
  return `#${path}${qs ? `?${qs}` : ""}`;
}
