"use client";

import {
  Bookmark,
  BookmarkCheck,
  Copy,
  Edit3,
  FolderInput,
  Globe,
  History,
  Languages,
  ListTree,
  Sparkles,
  SquareArrowOutUpRight,
  Star,
  TextCursor,
  Trash2,
} from "lucide-react";
import { useState } from "react";

import { AI_PRESETS, AI_SUBMENUS } from "@/components/AICommandPanel";
import { showNotice } from "@/components/NoticeToast";
import { generateNoteTitle } from "@/lib/ai";
import { RUN_AI_ON_NOTE_EVENT, SELECT_ALL_NOTE_EVENT, type RunAIOnNoteDetail } from "@/lib/editor-events";
import { replaceOrAddTitleHeading } from "@/lib/note-utils";
import { useNotes } from "@/lib/notes-context";
import { useCanEdit } from "@/components/useCanEdit";
import { MobileActionSheet, type SheetAction } from "./MobileActionSheet";

type Props = {
  noteId: string;
  onClose: () => void;
  onDelete: (id: string) => void;
  onMoveTo: (id: string) => void;
  onRename: (id: string) => void;
  onHistory: (id: string) => void;
  onToc: () => void;
  /** Opens the public-share dialog; undefined hides the entry (unpaired app). */
  onShare?: (id: string) => void;
  /** The note may be shared at all (not a journal note or thread). */
  canShareNote?: boolean;
};

// The ⋮ menu for the open note, as an Obsidian-style bottom sheet. Mirrors
// the desktop note-row context menu, dispatching to the same NotesProvider
// actions.
export default function MobileOverflowMenu({
  noteId,
  onClose,
  onDelete,
  onMoveTo,
  onRename,
  onHistory,
  onToc,
  onShare,
  canShareNote = false,
}: Props) {
  const {
    bookmarks,
    shortcuts,
    toggleBookmark,
    toggleShortcut,
    copyNote,
    openTab,
    save,
    settings,
    notesById,
  } = useNotes();

  const isBookmarked = bookmarks.has(noteId);
  const isShortcut = shortcuts.has(noteId);

  const handleGenerateTitle = async () => {
    onClose();
    const body = notesById[noteId]?.body ?? "";
    if (!body.trim() || !settings.aiBaseUrl.trim()) return;
    try {
      const title = await generateNoteTitle(
        {
          baseUrl: settings.aiBaseUrl,
          apiKey: settings.aiApiKey,
          model: settings.aiModel,
        },
        body,
      );
      if (!title) return;
      await save(noteId, { title, body: replaceOrAddTitleHeading(body, title) });
    } catch (e) {
      console.error("[nexote-ai]", e instanceof Error ? e.message : String(e));
    }
  };

  const hasAI = Boolean(settings.aiBaseUrl.trim());
  const canEdit = useCanEdit().canEditNote(noteId);
  // "Translate" swaps the sheet for its language list.
  const [translating, setTranslating] = useState(false);

  // AI on the whole note (everything below the title) through the editor,
  // ending in the usual accept/reject review. Raw markdown has no editor to
  // run it: say so instead of doing nothing. (The sheet closes itself.)
  const runOnNote = (instruction: string, label: string) => {
    const taken = !window.dispatchEvent(
      new CustomEvent<RunAIOnNoteDetail>(RUN_AI_ON_NOTE_EVENT, { detail: { instruction, label }, cancelable: true }),
    );
    if (!taken) showNotice("AI actions work in the rendered view. Switch back from raw markdown and try again.");
  };

  const note = notesById[noteId];
  const preset = (id: string) => AI_PRESETS.find((p) => p.id === id);
  const improve = preset("improve");
  const grammar = preset("grammar");
  const translateTo = AI_SUBMENUS.find((s) => s.id === "translate")?.items ?? [];

  if (translating) {
    return (
      <MobileActionSheet
        title="Translate note"
        subtitle={note?.title || "Untitled"}
        sections={[
          translateTo.map((lang) => ({
            label: lang.label,
            icon: <Languages size={19} />,
            onClick: () => runOnNote(lang.prompt, `Translate to ${lang.label}`),
          })),
        ]}
        onClose={onClose}
      />
    );
  }

  const aiSection: SheetAction[] =
    hasAI && canEdit
      ? [
          ...(improve
            ? [{ label: "Improve writing", icon: <improve.icon size={19} />, onClick: () => runOnNote(improve.prompt, improve.label) }]
            : []),
          ...(grammar
            ? [{ label: "Fix grammar & spelling", icon: <grammar.icon size={19} />, onClick: () => runOnNote(grammar.prompt, grammar.label) }]
            : []),
          // Stays open on the language list instead of closing the sheet.
          { label: "Translate…", icon: <Languages size={19} />, keepOpen: true, onClick: () => setTranslating(true) },
          { label: "Generate AI title", icon: <Sparkles size={19} />, onClick: () => void handleGenerateTitle() },
        ]
      : [];

  const sections: SheetAction[][] = [
    [
      {
        label: isBookmarked ? "Remove from bookmarks" : "Add to bookmarks",
        icon: isBookmarked ? <BookmarkCheck size={19} /> : <Bookmark size={19} />,
        onClick: () => toggleBookmark(noteId),
      },
      {
        label: isShortcut ? "Remove shortcut" : "Add shortcut",
        icon: <Star size={19} />,
        onClick: () => toggleShortcut(noteId),
      },
    ],
    aiSection,
    [
      // Selects the body (not the title) in the editor, ready to copy.
      { label: "Select all", icon: <TextCursor size={19} />, onClick: () => window.dispatchEvent(new Event(SELECT_ALL_NOTE_EVENT)) },
      { label: "Open in new tab", icon: <SquareArrowOutUpRight size={19} />, onClick: () => void openTab(noteId) },
      { label: "Table of contents", icon: <ListTree size={19} />, onClick: onToc },
      { label: "Note history", icon: <History size={19} />, onClick: () => onHistory(noteId) },
    ],
    canEdit
        ? [
          { label: "Rename", icon: <Edit3 size={19} />, onClick: () => onRename(noteId) },
          { label: "Move to…", icon: <FolderInput size={19} />, onClick: () => onMoveTo(noteId) },
          { label: "Make a copy", icon: <Copy size={19} />, onClick: () => void copyNote(noteId) },
          ...(onShare && canShareNote
            ? [{ label: "Share publicly…", icon: <Globe size={19} />, onClick: () => onShare(noteId) }]
            : []),
        ]
      : [],
    canEdit ? [{ label: "Delete", icon: <Trash2 size={19} />, danger: true, onClick: () => onDelete(noteId) }] : [],
  ];

  return (
    <MobileActionSheet
      title={note?.title || "Untitled"}
      subtitle={note ? note.path || "No folder" : undefined}
      sections={sections}
      onClose={onClose}
    />
  );
}