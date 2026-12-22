// A row's tags, kept quiet: tags the list is filtered by are left out (the
// filter already says so), the rest are plain text that adds to the filter.
export function RowTags({ tags, filtered, onTag }: { tags?: string[]; filtered: string[]; onTag: (tag: string) => void }) {
  const rest = (tags ?? []).filter((t) => !filtered.includes(t));
  if (rest.length === 0) return null;
  return (
    <div className="row-tags">
      {rest.map((t) => (
        <button key={t} type="button" className="row-tag" onClick={() => onTag(t)} title={`Filter by #${t}`}>
          #{t}
        </button>
      ))}
    </div>
  );
}
