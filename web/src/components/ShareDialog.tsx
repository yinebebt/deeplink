import { useState } from "react";
import { createLink, updateLink } from "../api";
import { COLLECTION, collectionTags, listsResources } from "../collections";
import type { LinkResponse } from "../types";
import { CopyButton } from "./Collections";
import { Modal } from "./Modal";
import { normalizeTag } from "./TagInput";

interface Props {
  link: LinkResponse;
  collections: LinkResponse[];
  tags: string[];
  onClose: () => void;
  onShared: () => void;
}

type Choice = { kind: "collection"; c: LinkResponse } | { kind: "tag"; tag: string } | { kind: "new" };

// Sharing adds a collection's tag to the link, creating the collection if
// the tag has none yet.
export function ShareDialog({ link, collections: all, tags, onClose, onShared }: Props) {
  const collections = all.filter(listsResources);
  const shared = new Set(collections.filter((c) => collectionTags(c).length === 1).map((c) => collectionTags(c)[0]));
  const freeTags = tags.filter((t) => !shared.has(t));
  const hasOptions = collections.length > 0 || freeTags.length > 0;

  const [choice, setChoice] = useState<Choice | null>(hasOptions ? null : { kind: "new" });
  const [name, setName] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [done, setDone] = useState<{ url: string; title: string } | null>(null);

  const member = (c: LinkResponse) => collectionTags(c).every((t) => link.tags?.includes(t));

  const share = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!choice) return;
    setBusy(true);
    setError(null);
    try {
      let addTags: string[];
      let url: string;
      let title: string;
      if (choice.kind === "collection") {
        addTags = collectionTags(choice.c);
        url = choice.c.short_link;
        title = choice.c.title ?? "";
      } else {
        const tag = choice.kind === "tag" ? choice.tag : normalizeTag(name);
        if (!tag) throw new Error("Give the collection a name.");
        title = choice.kind === "tag" ? `#${tag}` : name.trim();
        const res = await createLink({ type: COLLECTION, title, metadata: { tags: [tag] } });
        addTags = [tag];
        url = res.short_url;
      }
      const tags = [...new Set([...(link.tags ?? []), ...addTags])];
      if (tags.length !== (link.tags?.length ?? 0)) await updateLink(link.short_id!, { tags });
      setDone({ url, title });
      onShared();
    } catch (err) {
      setError((err as Error).message);
    } finally {
      setBusy(false);
    }
  };

  return (
    <Modal title="Share" onClose={onClose}>
      <div className="share-block">
        <div className="share-label">This link only</div>
        <div className="share-url">
          <code>{link.short_link}</code>
          <CopyButton text={link.short_link} />
        </div>
      </div>

      <div className="share-block">
        <div className="share-label">In a public collection</div>
        {done ? (
          <>
            <p className="share-note">Added to “{done.title}”. Anyone with this link sees it:</p>
            <div className="share-url">
              <code>{done.url}</code>
              <CopyButton text={done.url} />
            </div>
            <div className="modal-actions">
              <a className="btn" href={done.url} target="_blank" rel="noreferrer">
                Open
              </a>
              <button type="button" className="btn btn-primary" onClick={onClose}>
                Done
              </button>
            </div>
          </>
        ) : (
          <form onSubmit={share}>
            {error && <div className="form-error">{error}</div>}
            <div className="share-options">
              {collections.map((c) => (
                <label key={c.short_id} className={`share-option ${member(c) ? "is-member" : ""}`}>
                  <input
                    type="radio"
                    name="share"
                    disabled={member(c)}
                    checked={choice?.kind === "collection" && choice.c.short_id === c.short_id}
                    onChange={() => setChoice({ kind: "collection", c })}
                  />
                  <span>{c.title}</span>
                  <span className="share-hint">{member(c) ? "already in" : collectionTags(c).map((t) => `#${t}`).join(" ")}</span>
                </label>
              ))}
              {freeTags.map((t) => (
                <label key={t} className="share-option">
                  <input
                    type="radio"
                    name="share"
                    checked={choice?.kind === "tag" && choice.tag === t}
                    onChange={() => setChoice({ kind: "tag", tag: t })}
                  />
                  <span>#{t}</span>
                  <span className="share-hint">new public page</span>
                </label>
              ))}
              <label className="share-option">
                <input type="radio" name="share" checked={choice?.kind === "new"} onChange={() => setChoice({ kind: "new" })} />
                <input
                  type="text"
                  className="share-new"
                  value={name}
                  placeholder={hasOptions ? "New collection…" : "Name a collection, e.g. Go reading"}
                  onFocus={() => setChoice({ kind: "new" })}
                  onChange={(e) => setName(e.target.value)}
                  autoFocus={!hasOptions}
                />
              </label>
            </div>
            <div className="modal-actions">
              <button type="button" className="btn" onClick={onClose} disabled={busy}>
                Cancel
              </button>
              <button
                type="submit"
                className="btn btn-primary"
                disabled={busy || !choice || (choice.kind === "new" && !normalizeTag(name))}
              >
                {busy ? "Sharing…" : "Share"}
              </button>
            </div>
          </form>
        )}
      </div>
    </Modal>
  );
}
