import { useState } from "react";
import { deleteLink } from "../api";
import type { LinkResponse } from "../types";
import { ArrangeDialog } from "./ArrangeDialog";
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

// Actions for the public page whose tags are the current filter.
export function PublicPageActions({ collection: c, onChange }: { collection: LinkResponse; onChange: () => void }) {
  const [arranging, setArranging] = useState(false);
  const [removing, setRemoving] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const remove = async () => {
    if (!c.short_id) return;
    setBusy(true);
    setError(null);
    try {
      await deleteLink(c.short_id);
      setRemoving(false);
      onChange();
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="page-actions">
      <span className="page-label" title={c.title}>
        Public page · {c.clicks} {c.clicks === 1 ? "view" : "views"}
      </span>
      <CopyButton text={c.short_link} />
      <a className="btn btn-ghost" href={c.short_link} target="_blank" rel="noreferrer">
        Open
      </a>
      <button type="button" className="btn btn-ghost" onClick={() => setArranging(true)}>
        Arrange order
      </button>
      <button type="button" className="btn btn-ghost danger" onClick={() => setRemoving(true)}>
        Make private
      </button>

      {arranging && <ArrangeDialog collection={c} onClose={() => setArranging(false)} onSaved={onChange} />}
      {removing && (
        <Modal title="Make private?" onClose={() => setRemoving(false)}>
          {error && <div className="form-error">{error}</div>}
          <p>
            The public page for <strong>{c.title}</strong> stops working at once. Your links and their tags stay.
          </p>
          <div className="modal-actions">
            <button type="button" className="btn" onClick={() => setRemoving(false)} disabled={busy}>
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
