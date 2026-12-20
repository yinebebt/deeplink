import { useEffect, useRef, useState } from "react";
import type { LinkResponse } from "../types";

interface Props {
  link: LinkResponse;
  highlight?: boolean;
  activeTags: string[];
  publicTags: string[];
  onTag: (tag: string) => void;
  onShare: (link: LinkResponse) => void;
  onEdit: (link: LinkResponse) => void;
  onDelete: (link: LinkResponse) => void;
}

function host(raw?: string): string {
  try {
    return new URL(raw ?? "").host.replace(/^www\./, "");
  } catch {
    return raw ?? "";
  }
}

function savedOn(raw?: string): string {
  if (!raw) return "";
  const d = new Date(raw);
  return Number.isNaN(d.getTime()) ? "" : d.toLocaleDateString(undefined, { day: "numeric", month: "short", year: "numeric" });
}

export function ResourceRow({ link, highlight, activeTags, publicTags, onTag, onShare, onEdit, onDelete }: Props) {
  const [open, setOpen] = useState(false);
  const [copied, setCopied] = useState(false);
  const menuRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!open) return;
    const close = (e: MouseEvent) => {
      if (menuRef.current && !menuRef.current.contains(e.target as Node)) setOpen(false);
    };
    const esc = (e: KeyboardEvent) => e.key === "Escape" && setOpen(false);
    document.addEventListener("mousedown", close);
    document.addEventListener("keydown", esc);
    return () => {
      document.removeEventListener("mousedown", close);
      document.removeEventListener("keydown", esc);
    };
  }, [open]);

  const copy = async () => {
    try {
      await navigator.clipboard.writeText(link.short_link);
      setCopied(true);
      setTimeout(() => {
        setCopied(false);
        setOpen(false);
      }, 900);
    } catch {
      setOpen(false); // clipboard may be blocked
    }
  };

  const run = (fn: () => void) => () => {
    setOpen(false);
    fn();
  };

  return (
    <article className={`resource-row ${highlight ? "highlight" : ""}`} id={`r-${link.short_id}`}>
      <div className="resource-main">
        <a className="resource-title" href={link.url} target="_blank" rel="noreferrer noopener">
          {link.title || link.url}
        </a>
        <div className="resource-meta">
          <span className="target-host">{host(link.url)}</span>
          <span className="meta-sep">·</span>
          <span>{savedOn(link.created_at)}</span>
          <span className="meta-sep">·</span>
          <span title={`${link.clicks} clicks on the short link`}>{link.clicks} clicks</span>
        </div>
        {link.description && <p className="resource-desc">{link.description}</p>}
        {(link.tags?.length ?? 0) > 0 && (
          <div className="resource-tags">
            {link.tags!.map((t) => (
              <button
                key={t}
                type="button"
                className={`tag-chip ${activeTags.includes(t) ? "active" : ""} ${publicTags.includes(t) ? "public" : ""}`}
                onClick={() => onTag(t)}
                title={publicTags.includes(t) ? "Shared in a public collection" : `Filter by #${t}`}
              >
                #{t}
              </button>
            ))}
          </div>
        )}
      </div>
      <div className="dot-menu" ref={menuRef}>
        <button type="button" className="dot-btn" aria-label="Actions" aria-expanded={open} onClick={() => setOpen((v) => !v)}>
          ⋯
        </button>
        {open && (
          <div className="dot-popover" role="menu">
            <button type="button" role="menuitem" onClick={run(() => onShare(link))}>
              Share…
            </button>
            <button type="button" role="menuitem" onClick={() => void copy()}>
              {copied ? "Copied ✓" : "Copy short link"}
            </button>
            <button type="button" role="menuitem" onClick={run(() => window.open(link.url, "_blank", "noopener"))}>
              Open page
            </button>
            <button type="button" role="menuitem" onClick={run(() => onEdit(link))}>
              Edit
            </button>
            <div className="menu-sep" />
            <button type="button" role="menuitem" className="danger" onClick={run(() => onDelete(link))}>
              Delete
            </button>
          </div>
        )}
      </div>
    </article>
  );
}
