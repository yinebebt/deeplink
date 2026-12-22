import { useEffect, useState } from "react";
import { searchLinks, updateLink } from "../api";
import { COLLECTION, PAGE_ITEMS, collectionTags, inPageOrder } from "../collections";
import type { LinkResponse } from "../types";
import { Modal } from "./Modal";

function host(raw?: string): string {
  try {
    return new URL(raw ?? "").hostname.replace(/^www\./, "");
  } catch {
    return "";
  }
}

function move<T>(list: T[], from: number, to: number): T[] {
  const out = [...list];
  const [it] = out.splice(from, 1);
  out.splice(to, 0, it);
  return out;
}

// Arranges the links on a public collection page; the order is saved on the
// collection as metadata.order.
export function ArrangeDialog({
  collection,
  onClose,
  onSaved,
}: {
  collection: LinkResponse;
  onClose: () => void;
  onSaved: () => void;
}) {
  const [items, setItems] = useState<LinkResponse[] | null>(null);
  const [dragging, setDragging] = useState<number | null>(null);
  const [changed, setChanged] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    // The page's members, in the order the page shows them.
    searchLinks({ tags: collectionTags(collection), limit: PAGE_ITEMS }).then(
      (page) => setItems(inPageOrder(page.links.filter((l) => l.type !== COLLECTION), collection)),
      (e: Error) => setError(e.message),
    );
  }, [collection]);

  const reorder = (from: number, to: number) => {
    if (!items || from === to || to < 0 || to >= items.length) return;
    setItems(move(items, from, to));
    setChanged(true);
  };

  const save = async () => {
    if (!items) return;
    setBusy(true);
    setError(null);
    try {
      await updateLink(collection.short_id!, {
        metadata: { ...collection.metadata, order: items.map((l) => l.short_id!) },
      });
      onSaved();
      onClose();
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  return (
    <Modal title={`Arrange ${collection.title}`} onClose={onClose}>
      {error && <div className="form-error">{error}</div>}
      {items === null && !error && <p className="subtitle">Loading…</p>}
      {items?.length === 0 && <p className="subtitle">No links carry these tags yet.</p>}
      {items && items.length > 0 && (
        <ol className="arrange-list">
          {items.map((it, i) => (
            <li
              key={it.short_id}
              className={`arrange-row ${dragging === i ? "dragging" : ""}`}
              draggable
              onDragStart={(e) => {
                e.dataTransfer.effectAllowed = "move";
                e.dataTransfer.setData("text/plain", it.short_id ?? ""); // Firefox needs data to start a drag
                setDragging(i);
              }}
              onDragOver={(e) => {
                e.preventDefault();
                if (dragging !== null && dragging !== i) {
                  reorder(dragging, i);
                  setDragging(i);
                }
              }}
              onDragEnd={() => setDragging(null)}
            >
              <span className="arrange-handle" aria-hidden>
                ⠿
              </span>
              <span className="arrange-title">
                {it.title || it.url}
                <span className="arrange-domain">{host(it.url)}</span>
              </span>
              <button type="button" className="btn btn-ghost" onClick={() => reorder(i, i - 1)} disabled={i === 0} aria-label="Move up">
                ↑
              </button>
              <button
                type="button"
                className="btn btn-ghost"
                onClick={() => reorder(i, i + 1)}
                disabled={i === items.length - 1}
                aria-label="Move down"
              >
                ↓
              </button>
            </li>
          ))}
        </ol>
      )}
      <div className="modal-actions">
        <button type="button" className="btn" onClick={onClose} disabled={busy}>
          Cancel
        </button>
        <button type="button" className="btn btn-primary" onClick={() => void save()} disabled={busy || !changed}>
          {busy ? "Saving…" : "Save order"}
        </button>
      </div>
    </Modal>
  );
}
