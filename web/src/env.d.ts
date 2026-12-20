/// <reference types="vite/client" />

interface ImportMetaEnv {
  readonly VITE_API_URL?: string;
  // Short IDs of public collections shown, read-only, to visitors without an
  // API key: one listing short links, one listing resources.
  readonly VITE_DEMO_LINKS?: string;
  readonly VITE_DEMO_RESOURCES?: string;
}

interface ImportMeta {
  readonly env: ImportMetaEnv;
}
