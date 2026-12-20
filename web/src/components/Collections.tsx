import { useState } from "react";
import { deleteLink } from "../api";
import { collectionTags } from "../collections";
import type { LinkResponse } from "../types";
import { Modal } from "./Modal";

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

export function CollectionList({ collections, onChange }: { collections: LinkResponse[]; onChange: () => void }) {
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
    <section className="collections">
      <h2>Public collections</h2>
      <div className="resource-list">
        {collections.map((c) => (
          <article key={c.short_id} className="resource-row">
            <div className="resource-main">
              <a className="resource-title" href={c.short_link} target="_blank" rel="noreferrer">
                {c.title}
              </a>
              <div className="resource-meta">
                <span>{collectionTags(c).map((t) => `#${t}`).join(" + ")}</span>
                <span className="meta-sep">·</span>
                <span>{c.clicks} views</span>
              </div>
            </div>
            <div className="resource-actions">
              <CopyButton text={c.short_link} />
              <button type="button" className="btn btn-ghost danger" onClick={() => setRemoving(c)}>
                Unpublish
              </button>
            </div>
          </article>
        ))}
      </div>
      {removing && (
        <Modal title="Unpublish collection?" onClose={() => setRemoving(null)}>
          {error && <div className="form-error">{error}</div>}
          <p>
            The page for <strong>{removing.title}</strong> stops working at once. The saved links themselves stay.
          </p>
          <div className="modal-actions">
            <button type="button" className="btn" onClick={() => setRemoving(null)} disabled={busy}>
              Cancel
            </button>
            <button type="button" className="btn btn-danger" onClick={() => void remove()} disabled={busy}>
              {busy ? "Unpublishing…" : "Unpublish"}
            </button>
          </div>
        </Modal>
      )}
    </section>
  );
}

