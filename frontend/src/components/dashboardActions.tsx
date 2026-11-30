"use client";

import { CalendarDays, FilePlus, LayoutGrid, ListTodo, MessageSquareText, MessagesSquare, Search } from "lucide-react";

import { useCanEdit } from "@/components/useCanEdit";
import type { QuickActionId } from "@/lib/dashboard";
import { QUICK_ACTIONS } from "@/lib/dashboard";
import { useNotes } from "@/lib/notes-context";
import { newCollection } from "./collections/actions";
import { OPEN_QUICK_NOTES_EVENT } from "./threads/threadEvents";

// The quick actions both dashboards offer (Settings › Dashboard picks them):
// one icon and one handler per action, so desktop and phone stay alike.

const ICONS: Record<QuickActionId, typeof FilePlus> = {
  note: FilePlus,
  journal: CalendarDays,
  search: Search,
  quick: MessageSquareText,
  tasks: ListTodo,
  threads: MessagesSquare,
  collection: LayoutGrid,
};

export function QuickActionIcon({ id, size }: { id: QuickActionId; size: number }) {
  const Icon = ICONS[id];
  return <Icon size={size} />;
}

const selectView = (view: string) => window.dispatchEvent(new CustomEvent("nexote:select-view", { detail: view }));

/** The actions this user can run (viewers can't add notes or collections)
 *  with their handlers; the host supplies search (its own palette) and may
 *  replace new note (the phone also moves to the note pane). */
export function useQuickActions(
  ids: QuickActionId[],
  host: { onSearch: () => void; onNewNote?: () => void },
): { id: QuickActionId; run: () => void }[] {
  const { create, openDaily } = useNotes();
  const { canEditSpace } = useCanEdit();
  const runs: Record<QuickActionId, () => void> = {
    note: host.onNewNote ?? (() => void create()),
    journal: () => void openDaily(),
    search: host.onSearch,
    quick: () => window.dispatchEvent(new CustomEvent(OPEN_QUICK_NOTES_EVENT)),
    tasks: () => selectView("tasks"),
    threads: () => selectView("threads"),
    collection: newCollection,
  };
  return ids.filter((id) => canEditSpace || !QUICK_ACTIONS[id].editsSpace).map((id) => ({ id, run: runs[id] }));
}
