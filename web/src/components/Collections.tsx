import { useState } from "react";
import { deleteLink } from "../api";
import { collectionTags } from "../collections";
import type { LinkResponse } from "../types";
import { Modal } from "./Modal";
import { useMenu } from "../useMenu";

export function CopyButton({ text }: { text: string }) {
  const [copied, setCopied] = useState(false);
  return (
    <button
      type="button"
      className="btn btn-ghost"
      onClick={async () => {
        try {
          await navigator.clipboard.writeText(text);
          setCopied(true);
          setTimeout(() => setCopied(false), 1500);
        } catch {
          // clipboard may be blocked
        }
      }}
    >
      {copied ? "Copied ✓" : "Copy link"}
    </button>
  );
}

// Public tags as a compact row of chips, each with its own menu.
export function PublicTags({ collections, onChange }: { collections: LinkResponse[]; onChange: () => void }) {
  const [removing, setRemoving] = useState<LinkResponse | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  if (collections.length === 0) return null;

  const remove = async () => {
    if (!removing?.short_id) return;
    setBusy(true);
    setError(null);
    try {
      await deleteLink(removing.short_id);
      setRemoving(null);
      onChange();
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="public-tags">
      <span className="public-tags-label">Public</span>
      {collections.map((c) => (
        <PublicTagChip key={c.short_id} collection={c} onMakePrivate={() => setRemoving(c)} />
      ))}
      {removing && (
        <Modal title="Make private?" onClose={() => setRemoving(null)}>
          {error && <div className="form-error">{error}</div>}
          <p>
            The public page for <strong>{removing.title}</strong> stops working at once. Your links and their tags stay.
          </p>
          <div className="modal-actions">
            <button type="button" className="btn" onClick={() => setRemoving(null)} disabled={busy}>
              Cancel
            </button>
            <button type="button" className="btn btn-danger" onClick={() => void remove()} disabled={busy}>
              {busy ? "Making private…" : "Make private"}
            </button>
          </div>
        </Modal>
      )}
    </div>
  );
}

function PublicTagChip({ collection: c, onMakePrivate }: { collection: LinkResponse; onMakePrivate: () => void }) {
  const { open, setOpen, ref } = useMenu();
  const [copied, setCopied] = useState(false);
  const run = (fn: () => void) => () => {
    setOpen(false);
    fn();
  };
  const copy = async () => {
    try {
      await navigator.clipboard.writeText(c.short_link);
      setCopied(true);
      setTimeout(() => {
        setCopied(false);
        setOpen(false);
      }, 900);
    } catch {
      // clipboard may be blocked
    }
  };

  return (
    <div className="dot-menu" ref={ref}>
      <button
        type="button"
        className="tag-chip"
        title={`${c.title} · ${c.clicks} views`}
        aria-expanded={open}
        onClick={() => setOpen((v) => !v)}
      >
        {collectionTags(c).map((t) => `#${t}`).join(" + ")} <span className="tag-count">⋯</span>
      </button>
      {open && (
        <div className="dot-popover left" role="menu">
          <button type="button" role="menuitem" onClick={() => void copy()}>
            {copied ? "Copied ✓" : "Copy link"}
          </button>
          <button type="button" role="menuitem" onClick={run(() => window.open(c.short_link, "_blank", "noopener"))}>
            Open page
          </button>
          <div className="menu-sep" />
          <button type="button" role="menuitem" className="danger" onClick={run(onMakePrivate)}>
            Make private
          </button>
        </div>
      )}
    </div>
  );
}
