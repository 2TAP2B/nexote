"use client";

import { CalendarDays, FileText, Link2 } from "lucide-react";
import { useEffect, useRef, useState } from "react";

import { api, type Backlink } from "@/lib/api";
import { NOTE_CHANGE_EVENT, TREE_CHANGE_EVENT } from "@/lib/threads";
import { useNotes } from "./NotesProvider";

// "Linked mentions" under a note (desktop editor and the touch shell): every
// note whose text links here with [[Title]], across the user's vaults and
// journal, with the line the link sits in. Refetched when the title changes
// and, a moment later, when notes change elsewhere (someone adds a link).

const REFRESH_DELAY_MS = 1200;

export function NoteBacklinks({ noteId, title, touch }: { noteId: string; title: string; touch?: boolean }) {
  const { allVaults, openNoteInVault, openJournalNote } = useNotes();
  const [links, setLinks] = useState<Backlink[] | null>(null);
  const titleKey = title.trim();
  const generation = useRef(0);

  useEffect(() => {
    if (!titleKey) {
      setLinks([]);
      return;
    }
    let timer: number | undefined;
    const load = () => {
      const mine = ++generation.current;
      api
        .backlinks(titleKey)
        .then((res) => {
          if (mine !== generation.current) return;
          setLinks((res.backlinks ?? []).filter((l) => l.noteId !== noteId));
        })
        .catch(() => {
          if (mine === generation.current) setLinks((cur) => cur ?? []);
        });
    };
    // A title being typed settles first.
    timer = window.setTimeout(load, links === null ? 0 : 500);
    const later = () => {
      window.clearTimeout(timer);
      timer = window.setTimeout(load, REFRESH_DELAY_MS);
    };
    window.addEventListener(NOTE_CHANGE_EVENT, later);
    window.addEventListener(TREE_CHANGE_EVENT, later);
    return () => {
      window.clearTimeout(timer);
      window.removeEventListener(NOTE_CHANGE_EVENT, later);
      window.removeEventListener(TREE_CHANGE_EVENT, later);
    };
    // `links` only picks the first delay; it must not restart the effect.
  }, [noteId, titleKey]);

  if (links === null) return null;
  const vaultName = (id: string) => (id === "journal" ? "Journal" : allVaults.find((v) => v.id === id)?.name ?? "");

  return (
    <section
      aria-label="Backlinks"
      className={"nexote-backlinks mx-auto w-full " + (touch ? "px-4 pb-32" : "px-16 pb-16")}
      style={{ maxWidth: touch ? undefined : "var(--editor-max-width, 960px)" }}
    >
      <div className="mb-2 flex items-center gap-2 border-t border-border pt-4 text-xs font-semibold uppercase tracking-wider text-muted-foreground">
        <Link2 size={14} />
        Linked mentions
        {links.length > 0 && <span className="font-normal">{links.length}</span>}
      </div>
      {links.length === 0 ? (
        <p className="text-sm text-muted-foreground">
          No notes link here yet. Link this note from another with [[{titleKey || "Title"}]].
        </p>
      ) : (
        <ul className="flex flex-col gap-1">
          {links.map((l) => {
            const where = l.vaultId === "journal" ? "Journal" : [vaultName(l.vaultId), l.path].filter(Boolean).join(" / ");
            const Icon = l.vaultId === "journal" ? CalendarDays : FileText;
            return (
              <li key={`${l.vaultId}/${l.noteId}`}>
                <button
                  type="button"
                  onClick={() => void (l.vaultId === "journal" ? openJournalNote(l.noteId) : openNoteInVault(l.vaultId, l.noteId))}
                  className={
                    "flex w-full items-start gap-3 rounded-lg px-3 text-left transition-colors hover:bg-muted " +
                    (touch ? "py-3" : "py-2")
                  }
                >
                  <Icon size={16} className="mt-0.5 shrink-0 text-primary" />
                  <span className="min-w-0 flex-1">
                    <span className="flex items-baseline gap-2">
                      <span className="truncate text-sm font-medium text-foreground">
                        {l.title || "Untitled"}
                      </span>
                      {where && (
                        <span className="truncate text-xs text-muted-foreground">
                          {where}
                        </span>
                      )}
                    </span>
                    {l.context && (
                      <span className="mt-0.5 line-clamp-2 block text-xs leading-relaxed text-muted-foreground">
                        {l.context}
                      </span>
                    )}
                  </span>
                </button>
              </li>
            );
          })}
        </ul>
      )}
    </section>
  );
}
