"use client";

import { PencilLine } from "lucide-react";
import { useEffect, useState } from "react";

// "Anna is editing": people who typed in the open note in the last moments,
// from the server's "presence" events (NotesProvider re-fires them as
// PRESENCE_EVENT). Each editor sends one every few seconds while typing.

export const PRESENCE_EVENT = "nexote:presence";

// A bit longer than the senders' interval (PRESENCE_EVERY_MS, 8 s), so one
// late heartbeat doesn't make the name flicker.
const SHOW_MS = 20_000;

type Seen = { userId: string; name: string; at: number };

function presenceOf(detail: unknown): { vaultId: string; id: string; userId: string; userName: string } | null {
  if (typeof detail !== "object" || detail === null) return null;
  const d: Record<string, unknown> = { ...detail };
  if (typeof d.vaultId !== "string" || typeof d.id !== "string" || typeof d.userId !== "string") return null;
  return { vaultId: d.vaultId, id: d.id, userId: d.userId, userName: typeof d.userName === "string" ? d.userName : "" };
}

/** Names of the other people editing note `noteId` right now. */
export function useEditingNow(noteId: string | null | undefined): string[] {
  const [seen, setSeen] = useState<Seen[]>([]);
  const [now, setNow] = useState(() => Date.now());

  useEffect(() => {
    setSeen([]);
    if (!noteId) return;
    const onPresence = (e: Event) => {
      const p = presenceOf(e instanceof CustomEvent ? e.detail : null);
      if (!p || p.id !== noteId) return;
      const entry = { userId: p.userId, name: p.userName || "Someone", at: Date.now() };
      setSeen((prev) => [...prev.filter((s) => s.userId !== p.userId), entry]);
      setNow(Date.now());
    };
    window.addEventListener(PRESENCE_EVENT, onPresence);
    return () => window.removeEventListener(PRESENCE_EVENT, onPresence);
  }, [noteId]);

  // Expire names without new heartbeats.
  useEffect(() => {
    if (seen.length === 0) return;
    const t = window.setInterval(() => setNow(Date.now()), 5000);
    return () => window.clearInterval(t);
  }, [seen.length]);

  return seen.filter((s) => now - s.at < SHOW_MS).map((s) => s.name);
}

/** The chip floating at the top of the note while someone else edits it. */
export function EditingNowBar({ noteId }: { noteId: string | null | undefined }) {
  const names = useEditingNow(noteId);
  if (names.length === 0) return null;
  const who = names.length === 1 ? names[0] : names.length === 2 ? `${names[0]} and ${names[1]}` : `${names[0]} and ${names.length - 1} others`;
  return (
    <div className="pointer-events-none sticky top-2 z-10 flex h-0 justify-center overflow-visible">
      <span
        role="status"
        title="Their changes appear here when they pause; edits to different lines combine."
        className="pointer-events-auto inline-flex h-6 max-w-[90%] items-center gap-1.5 truncate rounded-full px-2.5 text-[11px] font-medium shadow-sm backdrop-blur"
        style={{ background: "color-mix(in oklab, var(--primary) 14%, var(--background))", color: "var(--primary)" }}
      >
        <PencilLine size={12} className="shrink-0 animate-pulse" />
        <span className="truncate">
          {who} {names.length === 1 ? "is" : "are"} editing
        </span>
      </span>
    </div>
  );
}
