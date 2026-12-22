import { useCallback, useEffect, useRef, useState } from "react";
import { createLink, deleteLink, searchLinks, updateLink } from "../api";
import { hashFor, hashParams } from "../hashRoute";
import { buildPatch } from "../patch";
import type { LinkDraft, LinkResponse, TagCount } from "../types";
import { COLLECTION, PAGE_ITEMS, RESOURCE, filterTags, findPage, inPageOrder, linkTagCounts, useCollections } from "../collections";
import { useApiKey } from "../useApiKey";
import { PublicLinks } from "./PublicLinks";
import { LinkForm } from "./LinkForm";
import { Modal } from "./Modal";
import { ResourceRow } from "./ResourceRow";
import { ShareDialog } from "./ShareDialog";
import { TagBar } from "./TagBar";

const TYPE = RESOURCE;
const PATH = "/app/resources";
const PAGE_SIZE = 50;

type Dialog =
  | { kind: "none" }
  | { kind: "share"; link: LinkResponse }
  | { kind: "edit"; link: LinkResponse }
  | { kind: "delete"; link: LinkResponse };

function readFilters() {
  const p = hashParams();
  return { q: p.get("q") ?? "", tags: filterTags(p.getAll("tag")) };
}

function filterHash(q: string, tags: string[]): string {
  const p = new URLSearchParams();
  if (q) p.set("q", q);
  for (const t of tags) p.append("tag", t);
  return hashFor(PATH, p);
}

export default function Resources() {
  const initial = readFilters();
  const [qInput, setQInput] = useState(initial.q);
  const [filters, setFilters] = useState(initial);
  const [links, setLinks] = useState<LinkResponse[]>([]);
  const [next, setNext] = useState<string | null>(null);
  const [tagCounts, setTagCounts] = useState<TagCount[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [saveURL, setSaveURL] = useState("");
  const [saving, setSaving] = useState(false);
  const [highlight, setHighlight] = useState<string | null>(null);
  const [dialog, setDialog] = useState<Dialog>({ kind: "none" });
  const [dialogError, setDialogError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const searchSeq = useRef(0);
  const { collections, publicTags, reload: reloadCollections } = useCollections();
  const searchTags = filterTags(filters.tags, filters.q);
  const publicPage = findPage(collections, searchTags);
  const isPage = Boolean(publicPage);
  const apiKey = useApiKey();

  // Back/forward and tag clicks change the hash; typing replaces it.
  useEffect(() => {
    const onHash = () => {
      const f = readFilters();
      setFilters(f);
      setQInput(f.q);
    };
    window.addEventListener("hashchange", onHash);
    return () => window.removeEventListener("hashchange", onHash);
  }, []);

  const refreshTags = useCallback(() => {
    if (apiKey) linkTagCounts().then(setTagCounts, () => {});
  }, [apiKey]);

  const runSearch = useCallback(async (cursor?: string) => {
    if (!apiKey) {
      setLinks([]);
      setLoading(false);
      return;
    }
    const seq = ++searchSeq.current;
    setLoading(true);
    setError(null);
    try {
      // A tag filter matches every link type, as a public page does.
      const byTag = filterTags(filters.tags, filters.q).length > 0;
      // A filter that is a public page loads all its links, to show its order.
      const limit = isPage ? PAGE_ITEMS : PAGE_SIZE;
      const page = await searchLinks({ type: byTag ? undefined : TYPE, q: filters.q, tags: filters.tags, limit, cursor });
      if (seq !== searchSeq.current) return; // a newer search started
      const found = byTag ? page.links.filter((l) => l.type !== COLLECTION) : page.links;
      setLinks((prev) => (cursor ? [...prev, ...found] : found));
      setNext(page.next);
    } catch (e) {
      if (seq === searchSeq.current) setError((e as Error).message);
    } finally {
      if (seq === searchSeq.current) setLoading(false);
    }
  }, [filters, isPage, apiKey]);

  useEffect(() => {
    const t = setTimeout(() => void runSearch(), 250);
    return () => clearTimeout(t);
  }, [runSearch]);

  useEffect(refreshTags, [refreshTags]);

  useEffect(() => {
    if (!highlight) return;
    document.getElementById(`r-${highlight}`)?.scrollIntoView({ block: "center", behavior: "smooth" });
    const t = setTimeout(() => setHighlight(null), 2500);
    return () => clearTimeout(t);
  }, [highlight, links]);

  const onType = (q: string) => {
    setQInput(q);
    const f = { q: q.trim(), tags: filters.tags };
    history.replaceState(null, "", filterHash(f.q, f.tags));
    setFilters(f);
  };

  const toggleTag = (tag: string) => {
    const tags = filters.tags.includes(tag) ? filters.tags.filter((t) => t !== tag) : [...filters.tags, tag];
    window.location.hash = filterHash(filters.q, tags);
  };

  const quickSave = async (e: React.FormEvent) => {
    e.preventDefault();
    const url = saveURL.trim();
    if (!url) return;
    setSaving(true);
    setError(null);
    try {
      const res = await createLink({ type: TYPE, url });
      setSaveURL("");
      setHighlight(res.short_url.split("/").pop() ?? null);
      refreshTags();
      if (filters.q || filters.tags.length) window.location.hash = filterHash("", []);
      else await runSearch();
    } catch (err) {
      setError((err as Error).message);
    } finally {
      setSaving(false);
    }
  };

  const closeDialog = () => {
    setDialog({ kind: "none" });
    setDialogError(null);
  };

  const act = async (fn: () => Promise<unknown>) => {
    setBusy(true);
    setDialogError(null);
    try {
      await fn();
      closeDialog();
      refreshTags();
      await runSearch();
    } catch (e) {
      setDialogError((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  const handleEdit = async (draft: LinkDraft) => {
    if (dialog.kind !== "edit") return;
    await act(() => updateLink(dialog.link.short_id!, buildPatch(dialog.link, draft)));
  };

  const handleDelete = async () => {
    if (dialog.kind !== "delete") return;
    await act(() => deleteLink(dialog.link.short_id!));
  };

  const filtering = Boolean(filters.q || filters.tags.length);
  const suggestions = tagCounts.map((t) => t.tag);

  if (!apiKey) {
    return (
      <main className="resources">
        <PublicLinks />
      </main>
    );
  }

  return (
    <main className="resources">
      <div className="toolbar">
        <form className="quick-save" onSubmit={quickSave}>
          <input
            type="url"
            value={saveURL}
            onChange={(e) => setSaveURL(e.target.value)}
            placeholder="Paste a link to save it…"
            aria-label="URL to save"
            disabled={saving}
          />
          <button className="btn btn-primary" type="submit" disabled={saving || !saveURL.trim()}>
            {saving ? "Saving…" : "Save"}
          </button>
        </form>
      </div>

      <input
        className="resources-search"
        type="search"
        value={qInput}
        onChange={(e) => onType(e.target.value)}
        placeholder="Search title, description, URL… (#tag filters)"
        aria-label="Search saved links"
      />

      <TagBar
        counts={tagCounts}
        active={filters.tags}
        collections={collections}
        page={publicPage}
        status={loading ? "searching…" : `${links.length}${next ? "+" : ""} ${filtering ? "matching" : "saved"} ${links.length === 1 && !next ? "link" : "links"}`}
        onToggle={toggleTag}
        onSelect={(tags) => (window.location.hash = filterHash("", tags))}
        onCollectionsChange={() => void reloadCollections()}
      />

      {error && <div className="error-banner">{error}</div>}

      <div className="resource-list">
        {links.length === 0 && !loading ? (
          <div className="empty-state">
            {filtering ? "Nothing matches. Try fewer words or tags." : "Nothing saved yet. Paste a link above."}
          </div>
        ) : (
          inPageOrder(links, publicPage).map((link) => (
            <ResourceRow
              key={link.short_id}
              link={link}
              highlight={link.short_id === highlight}
              activeTags={searchTags}
              onTag={toggleTag}
              onEdit={(l) => setDialog({ kind: "edit", link: l })}
              onShare={(l) => setDialog({ kind: "share", link: l })}
              onDelete={(l) => setDialog({ kind: "delete", link: l })}
            />
          ))
        )}
      </div>

      {next && (
        <button type="button" className="btn load-more" onClick={() => void runSearch(next)} disabled={loading}>
          Load more
        </button>
      )}



      {dialog.kind === "share" && (
        <ShareDialog
          link={dialog.link}
          collections={collections}
          tags={suggestions}
          onClose={closeDialog}
          onShared={() => {
            refreshTags();
            void reloadCollections();
            void runSearch();
          }}
        />
      )}

      {dialog.kind === "edit" && (
        <Modal title="Edit saved link" onClose={closeDialog}>
          <LinkForm
            mode="edit"
            busy={busy}
            error={dialogError}
            initial={dialog.link}
            tagSuggestions={suggestions}
            publicTags={publicTags}
            onSubmit={handleEdit}
            onCancel={closeDialog}
          />
        </Modal>
      )}

      {dialog.kind === "delete" && (
        <Modal title="Delete saved link?" onClose={closeDialog}>
          {dialogError && <div className="form-error">{dialogError}</div>}
          <p>
            Delete <strong>{dialog.link.title}</strong>? Its short link stops working at once.
          </p>
          <div className="modal-actions">
            <button type="button" className="btn" onClick={closeDialog} disabled={busy}>
              Cancel
            </button>
            <button type="button" className="btn btn-danger" onClick={() => void handleDelete()} disabled={busy}>
              {busy ? "Deleting…" : "Delete"}
            </button>
          </div>
        </Modal>
      )}
    </main>
  );
}
