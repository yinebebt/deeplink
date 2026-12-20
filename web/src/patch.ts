import type { LinkDraft, LinkResponse } from "./types";

const PATCH_KEYS = [
  "url",
  "title",
  "description",
  "image_url",
  "image_width",
  "image_height",
  "image_alt",
  "og_type",
  "locale",
] as const satisfies readonly (keyof LinkDraft)[];

// Only changed fields — empty strings in a full draft would clear untouched values.
export function buildPatch(link: LinkResponse, draft: LinkDraft): Partial<LinkDraft> {
  const patch: Partial<LinkDraft> = {};
  for (const key of PATCH_KEYS) {
    if (draft[key] !== link[key]) {
      Object.assign(patch, { [key]: draft[key] });
    }
  }
  const before = (link.tags ?? []).join(",");
  const after = (draft.tags ?? []).join(",");
  if (before !== after) patch.tags = draft.tags ?? [];
  return patch;
}
