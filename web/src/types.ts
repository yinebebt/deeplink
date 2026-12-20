export interface Link {
  type?: string;
  short_id?: string;
  url?: string;
  title?: string;
  description?: string;
  image_url?: string;
  image_width?: number;
  image_height?: number;
  image_alt?: string;
  og_type?: string;
  locale?: string;
  tags?: string[];
  expires_at?: string;
  created_at?: string;
  updated_at?: string;
  deleted_at?: string;
  metadata?: Record<string, unknown>;
}

export interface LinkResponse extends Link {
  short_link: string;
  clicks: number;
}

export type LinkDraft = Omit<Link, "short_id" | "created_at" | "updated_at" | "deleted_at">;

export interface Stats {
  short_id: string;
  clicks: number;
  by_platform?: Record<string, number>;
  by_referrer?: Record<string, number>;
  by_day?: Record<string, number>;
}

export interface TagCount {
  tag: string;
  count: number;
}

export interface CreateResult {
  short_url: string;
  existing?: boolean;
}

export interface SearchParams {
  type?: string;
  q?: string;
  tags?: string[];
  limit?: number;
  cursor?: string;
}

export interface SearchPage {
  links: LinkResponse[];
  next: string | null;
}

// GET /pages: what each public collection publishes.
export interface PublicItem {
  title: string;
  short_url: string;
  domain: string;
  description?: string;
  saved_at: string;
}

export interface PublicCollection {
  title: string;
  description?: string;
  short_url: string;
  site_name?: string;
  tags: string[];
  items: PublicItem[];
}
