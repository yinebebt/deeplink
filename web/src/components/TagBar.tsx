import { collectionTags, sameTags } from "../collections";
import type { LinkResponse, TagCount } from "../types";
import { PublicPageActions } from "./Collections";

interface Props {
  counts: TagCount[];
  active: string[];
  collections: LinkResponse[];
  // The public page the filter matches, if any.
  page?: LinkResponse;
  status: string;
  onToggle: (tag: string) => void;
  onSelect: (tags: string[]) => void;
  onCollectionsChange: () => void;
}

// The tag filter shared by the Links and Resources views: one row of tags,
// the result count, and the public page's actions when the filter is one.
export function TagBar({ counts, active, collections, page, status, onToggle, onSelect, onCollectionsChange }: Props) {
  const publicTags = new Set(collections.flatMap(collectionTags));
  const shown = [...counts];
  for (const tag of active) {
    if (!shown.some((t) => t.tag === tag)) shown.push({ tag, count: 0 });
  }
  // A page on several tags gets its own chip, which selects all of them.
  const combos = collections.map(collectionTags).filter((tags) => tags.length > 1);

  return (
    <>
      {shown.length + combos.length > 0 && (
        <div className="tag-cloud">
          {shown.map(({ tag, count }) => (
            <button
              key={tag}
              type="button"
              className={`tag-chip ${active.includes(tag) ? "active" : ""} ${publicTags.has(tag) ? "public" : ""}`}
              onClick={() => onToggle(tag)}
              title={active.includes(tag) ? `Remove #${tag} from the filter` : `Filter by #${tag}`}
            >
              #{tag} <span className="tag-count">{count}</span>
            </button>
          ))}
          {combos.map((tags) => (
            <button
              key={tags.join("+")}
              type="button"
              className={`tag-chip public ${sameTags(tags, active) ? "active" : ""}`}
              onClick={() => onSelect(sameTags(tags, active) ? [] : tags)}
              title="Public page on these tags"
            >
              {tags.map((t) => `#${t}`).join(" + ")}
            </button>
          ))}
        </div>
      )}
      {status && <p className="subtitle tag-status">{status}</p>}
      {page && <PublicPageActions key={page.short_id} collection={page} onChange={onCollectionsChange} />}
    </>
  );
}
