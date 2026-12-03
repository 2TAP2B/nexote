"use client";

import { FileText, Search, X } from "lucide-react";
import { useEffect, useMemo, useState } from "react";
import { createPortal } from "react-dom";

import { useAndroidBack } from "@/lib/android-back";
import { isCollectionsVault } from "@/lib/api";
import { useNotes } from "@/lib/notes-context";

/** A note picked in the chooser. */
export type ChosenNote = { vaultId: string; id: string; title: string };

// Enough to find a recent note by scrolling; older ones by searching.
const MAX_ROWS = 60;

/**
 * Bottom sheet for picking an existing note the user may write to, across
 * spaces: newest first, filtered by a search over titles and folders.
 * Threads are left out (they have their own "Add to thread").
 */
export function NoteChooser({
  title,
  description,
  onPick,
  onClose,
}: {
  title: string;
  description?: string;
  onPick: (note: ChosenNote) => void;
  onClose: () => void;
}) {
  const { allVaults, allVaultData, spaces } = useNotes();
  const [query, setQuery] = useState("");
  useAndroidBack(onClose);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") onClose();
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [onClose]);

  const notes = useMemo(() => {
    const spaceName = (id: string) => (spaces.length > 1 ? spaces.find((s) => s.id === id)?.name : undefined);
    const out: (ChosenNote & { where: string; updatedAt: string })[] = [];
    for (const v of allVaults) {
      if (isCollectionsVault(v) || v.role === "viewer") continue;
      const root = [spaceName(v.spaceId), v.name].filter(Boolean).join(" › ");
      for (const n of allVaultData[v.id]?.notes ?? []) {
        if (n.type === "thread") continue;
        out.push({
          vaultId: v.id,
          id: n.id,
          title: n.title || "Untitled",
          where: n.path ? `${root} › ${n.path.split("/").join(" › ")}` : root,
          updatedAt: n.updatedAt,
        });
      }
    }
    return out.sort((a, b) => b.updatedAt.localeCompare(a.updatedAt));
  }, [allVaults, allVaultData, spaces]);

  const q = query.trim().toLowerCase();
  const shown = (q ? notes.filter((n) => `${n.title} ${n.where}`.toLowerCase().includes(q)) : notes).slice(0, MAX_ROWS);

  return createPortal(
    <div className="fixed inset-0 z-[70] flex flex-col justify-end bg-black/40" onClick={onClose}>
      <div
        role="dialog"
        aria-modal="true"
        aria-label={title}
        onClick={(e) => e.stopPropagation()}
        className="mx-auto flex h-[75vh] w-full max-w-xl flex-col rounded-t-2xl border-t border-border bg-background text-foreground shadow-xl"
        style={{ paddingBottom: "env(safe-area-inset-bottom, 0px)" }}
      >
        <div className="flex items-start gap-3 px-4 pb-2 pt-4">
          <div className="min-w-0 flex-1">
            <h2 className="text-[17px] font-semibold">{title}</h2>
            {description && <p className="mt-0.5 text-[13px] leading-snug text-muted-foreground">{description}</p>}
          </div>
          <button
            type="button"
            aria-label="Cancel"
            onClick={onClose}
            className="flex h-9 w-9 shrink-0 items-center justify-center rounded-full bg-muted text-foreground"
          >
            <X size={18} />
          </button>
        </div>
        <label className="mx-4 mb-2 flex items-center gap-2 rounded-xl bg-muted px-3">
          <Search size={16} className="shrink-0 text-muted-foreground" />
          <input
            type="search"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder="Search notes"
            aria-label="Search notes"
            className="h-10 min-w-0 flex-1 bg-transparent text-[15px] outline-none placeholder:text-muted-foreground"
          />
        </label>
        <ul className="min-h-0 flex-1 overflow-y-auto px-2 pb-3">
          {shown.map((n) => (
            <li key={`${n.vaultId}/${n.id}`}>
              <button
                type="button"
                onClick={() => onPick({ vaultId: n.vaultId, id: n.id, title: n.title })}
                className="flex w-full items-center gap-3 rounded-xl px-3 py-3 text-left transition-colors hover:bg-muted/60 active:bg-muted"
              >
                <FileText size={18} className="shrink-0 text-primary" />
                <span className="flex min-w-0 flex-1 flex-col">
                  <span className="truncate text-[15px]">{n.title}</span>
                  <span className="truncate text-[12px] text-muted-foreground">{n.where}</span>
                </span>
              </button>
            </li>
          ))}
          {shown.length === 0 && (
            <li className="px-3 py-6 text-center text-[13px] text-muted-foreground">
              {q ? "No note matches." : "No notes you can write to yet."}
            </li>
          )}
        </ul>
      </div>
    </div>,
    document.body,
  );
}
