import { useId, useState, type KeyboardEvent } from "react";

interface Props {
  value: string[];
  onChange: (tags: string[]) => void;
  suggestions?: string[];
  // Tags a public collection uses; adding one shows a warning.
  publicTags?: string[];
  autoFocus?: boolean;
  // Enter on an empty input: lets a form submit with the keyboard alone.
  onSubmit?: () => void;
}

// Same rules as the server's tag normalization (tags.go).
export function normalizeTag(raw: string): string {
  return raw.trim().replace(/^#/, "").toLowerCase().split(/\s+/).filter(Boolean).join("-");
}

export function TagInput({ value, onChange, suggestions = [], publicTags = [], autoFocus, onSubmit }: Props) {
  const [text, setText] = useState("");
  const listId = useId();

  const add = (raw: string) => {
    const tag = normalizeTag(raw);
    if (tag && !value.includes(tag)) onChange([...value, tag]);
    setText("");
  };

  const onKeyDown = (e: KeyboardEvent<HTMLInputElement>) => {
    if (e.key === "Enter" || e.key === ",") {
      e.preventDefault();
      if (text.trim()) add(text);
      else if (e.key === "Enter") onSubmit?.();
    } else if (e.key === "Backspace" && !text && value.length) {
      onChange(value.slice(0, -1));
    }
  };

  const shared = value.filter((t) => publicTags.includes(t));

  return (
    <>
      <div className="tag-input">
        {value.map((t) => (
          <span key={t} className={`tag-chip ${publicTags.includes(t) ? "public" : ""}`}>
            #{t}
            <button type="button" aria-label={`Remove ${t}`} onClick={() => onChange(value.filter((x) => x !== t))}>
              ×
            </button>
          </span>
        ))}
        <input
          value={text}
          list={listId}
          autoFocus={autoFocus}
          placeholder={value.length ? "" : "add tags…"}
          onChange={(e) => {
            const v = e.target.value;
            // Picking a datalist option replaces the text in one change.
            if (suggestions.includes(v)) add(v);
            else setText(v);
          }}
          onKeyDown={onKeyDown}
          onBlur={() => text.trim() && add(text)}
        />
        <datalist id={listId}>
          {suggestions.filter((s) => !value.includes(s)).map((s) => (
            <option key={s} value={s} />
          ))}
        </datalist>
      </div>
      {shared.length > 0 && (
        <div className="tag-warning">
          {shared.map((t) => `#${t}`).join(", ")} {shared.length > 1 ? "are" : "is"} used by a public collection:
          this link may show on its page.
        </div>
      )}
    </>
  );
}
