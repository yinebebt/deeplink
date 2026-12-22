import { useCallback, useEffect, useState } from "react";
import { LinkForm } from "./LinkForm";
import { LinkRow } from "./LinkRow";
import { LinkDetail } from "./LinkDetail";
import { PublicLinks } from "./PublicLinks";
import { Modal } from "./Modal";
import { ShareDialog } from "./ShareDialog";
import { TagBar } from "./TagBar";
import { createLink, deleteLink, listLinks, listTags, listTypes, updateLink } from "../api";
import { RESOURCES_VIEW_TYPES, countTags, findPage, inPageOrder, useCollections } from "../collections";
import { useApiKey } from "../useApiKey";
import { buildPatch } from "../patch";
import type { LinkDraft, LinkResponse } from "../types";

type Modal =
  | { kind: "none" }
  | { kind: "create" }
  | { kind: "view"; link: LinkResponse }
  | { kind: "share"; link: LinkResponse }
  | { kind: "edit"; link: LinkResponse }
  | { kind: "delete"; link: LinkResponse };

export default function Dashboard() {
  const [links, setLinks] = useState<LinkResponse[]>([]);
  const [types, setTypes] = useState<string[]>([]);
  const [tagSuggestions, setTagSuggestions] = useState<string[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [modalError, setModalError] = useState<string | null>(null);
  const [modal, setModal] = useState<Modal>({ kind: "none" });
  const [busy, setBusy] = useState(false);
  const [activeTags, setActiveTags] = useState<string[]>([]);
  const { collections, publicTags, reload: reloadCollections } = useCollections();

  const reload = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const data = await listLinks();
      setLinks(data.filter((l) => !RESOURCES_VIEW_TYPES.has(l.type ?? "")));
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setLoading(false);
    }
  }, []);

  const apiKey = useApiKey();

  useEffect(() => {
    if (!apiKey) {
      setLinks([]);
      setLoading(false);
      return;
    }
    void reload();
    listTypes().then((t) => setTypes(t.filter((x) => !RESOURCES_VIEW_TYPES.has(x))), () => {});
    listTags().then((t) => setTagSuggestions(t.map((x) => x.tag)), () => {});
  }, [reload, apiKey]);

  const totalClicks = links.reduce((sum, l) => sum + l.clicks, 0);
  const publicPage = findPage(collections, activeTags);
  const shown = inPageOrder(
    links.filter((l) => activeTags.every((t) => l.tags?.includes(t))),
    publicPage,
  );
  const toggleTag = (tag: string) =>
    setActiveTags((cur) => (cur.includes(tag) ? cur.filter((t) => t !== tag) : [...cur, tag]));

  const openModal = (m: Modal) => {
    setModalError(null);
    setModal(m);
  };

  const closeModal = () => {
    setModalError(null);
    setModal({ kind: "none" });
  };

  const handleCreate = async (draft: LinkDraft) => {
    setBusy(true);
    setModalError(null);
    try {
      await createLink(draft);
      closeModal();
      await reload();
    } catch (e) {
      setModalError((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  const handleEdit = async (draft: LinkDraft) => {
    if (modal.kind !== "edit") return;
    setBusy(true);
    setModalError(null);
    try {
      const patch = buildPatch(modal.link, draft);
      const id = modal.link.short_id;
      if (!id) throw new Error("missing short id");
      await updateLink(id, patch);
      closeModal();
      await reload();
    } catch (e) {
      setModalError((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  const handleDelete = async () => {
    if (modal.kind !== "delete") return;
    setBusy(true);
    setModalError(null);
    try {
      const id = modal.link.short_id;
      if (!id) throw new Error("missing short id");
      await deleteLink(id);
      closeModal();
      await reload();
    } catch (e) {
      setModalError((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  if (!apiKey) {
    return (
      <main>
        <PublicLinks />
      </main>
    );
  }

  return (
    <main>
      <p className="subtitle">
        {loading ? "loading…" : `${links.length} ${links.length === 1 ? "link" : "links"} · ${totalClicks} ${totalClicks === 1 ? "click" : "clicks"}`}
      </p>

      {error && <div className="error-banner">{error}</div>}

      <div className="toolbar">
        <button className="btn btn-primary" onClick={() => openModal({ kind: "create" })}>
          + New link
        </button>
        <button
          className="btn btn-icon"
          onClick={() => void reload()}
          disabled={loading}
          aria-label="Refresh"
          title="Refresh"
        >
          <svg
            viewBox="0 0 24 24"
            width="16"
            height="16"
            fill="none"
            stroke="currentColor"
            strokeWidth="2"
            strokeLinecap="round"
            strokeLinejoin="round"
            className={loading ? "spin" : ""}
          >
            <polyline points="23 4 23 10 17 10" />
            <polyline points="1 20 1 14 7 14" />
            <path d="M3.51 9a9 9 0 0 1 14.85-3.36L23 10M1 14l4.64 4.36A9 9 0 0 0 20.49 15" />
          </svg>
        </button>
      </div>

      <TagBar
        counts={countTags(links)}
        active={activeTags}
        collections={collections}
        page={publicPage}
        status={
          activeTags.length > 0
            ? `${shown.length} matching ${shown.length === 1 ? "link" : "links"}`
            : ""
        }
        onToggle={toggleTag}
        onSelect={setActiveTags}
        onCollectionsChange={() => void reloadCollections()}
      />

      <div className="link-table">
        {shown.length === 0 && !loading ? (
          <div className="empty-state">
            {activeTags.length > 0 ? "No links here carry these tags." : "No links yet. Create one with the button above."}
          </div>
        ) : (
          shown.map((link) => (
            <LinkRow
              key={link.short_id}
              link={link}
              onView={(l) => openModal({ kind: "view", link: l })}
              onEdit={(l) => openModal({ kind: "edit", link: l })}
              onShare={(l) => openModal({ kind: "share", link: l })}
              onDelete={(l) => openModal({ kind: "delete", link: l })}
              activeTags={activeTags}
              onTag={toggleTag}
            />
          ))
        )}
      </div>

      {modal.kind === "create" && (
        <Modal title="Create link" onClose={closeModal}>
          <LinkForm
            mode="create"
            busy={busy}
            error={modalError}
            types={types}
            tagSuggestions={tagSuggestions}
            onSubmit={handleCreate}
            onCancel={closeModal}
          />
        </Modal>
      )}

      {modal.kind === "view" && (
        <Modal title="Link details" onClose={closeModal} wide>
          <LinkDetail
            link={modal.link}
            onClose={closeModal}
            onEdit={() => openModal({ kind: "edit", link: modal.link })}
            onDelete={() => openModal({ kind: "delete", link: modal.link })}
          />
        </Modal>
      )}

      {modal.kind === "share" && (
        <ShareDialog
          link={modal.link}
          collections={collections}
          tags={tagSuggestions}
          onClose={closeModal}
          onShared={() => {
            listTags().then((t) => setTagSuggestions(t.map((x) => x.tag)), () => {});
            void reloadCollections();
            void reload();
          }}
        />
      )}

      {modal.kind === "edit" && (
        <Modal title="Edit link" onClose={closeModal}>
          <LinkForm
            mode="edit"
            busy={busy}
            error={modalError}
            types={types}
            initial={modal.link}
            tagSuggestions={tagSuggestions}
            publicTags={publicTags}
            onSubmit={handleEdit}
            onCancel={closeModal}
          />
        </Modal>
      )}

      {modal.kind === "delete" && (
        <Modal title="Delete link?" onClose={closeModal}>
          {modalError && <div className="form-error">{modalError}</div>}
          <p>
            Delete <code>{modal.link.short_id}</code>? This soft-deletes the link;
            it stays recoverable in the backing store for the grace window.
          </p>
          <div className="modal-actions">
            <button
              type="button"
              className="btn"
              onClick={closeModal}
              disabled={busy}
            >
              Cancel
            </button>
            <button
              type="button"
              className="btn btn-danger"
              onClick={() => void handleDelete()}
              disabled={busy}
            >
              {busy ? "Deleting…" : "Delete"}
            </button>
          </div>
        </Modal>
      )}
    </main>
  );
}
