"use client";

import { ArrowUp, BookOpen, Braces, Ellipsis, Eye, Moon, PanelLeft, Settings, Sun, X } from "lucide-react";
import dynamic from "next/dynamic";
import { useTheme } from "next-themes";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";

import type { MilkdownEditorHandle, AIConfig } from "@/components/MilkdownEditor";
import AICommandPanel from "@/components/AICommandPanel";
import { ActionMenu, anchorBelow, type MenuAnchor } from "@/components/ActionMenu";
import ItemHero from "@/components/collections/ItemHero";
import { NoteBacklinks } from "@/components/NoteBacklinks";
import { EditingNowBar } from "@/components/EditingNow";
import { useItemActions } from "@/components/collections/useItemActions";
import RawMarkdownTextarea from "@/components/RawMarkdownTextarea";
import { SyncDot } from "@/components/SyncDot";
import { useNotes, DASHBOARD_ID } from "@/lib/notes-context";
import { isAndroidApp } from "@/lib/app-info";
import { shownNoteTitle } from "@/lib/note-utils";
import { useCanEdit } from "@/components/useCanEdit";
import { editorFontStack } from "@/lib/editor-fonts";
import type { Note } from "@/lib/api";
import MobileDashboard from "./MobileDashboard";
import MobileEditorToolbar from "./MobileEditorToolbar";
import { useScrollHideChrome } from "./useScrollHideChrome";
import { PULL_THRESHOLD, usePullDown } from "./usePullDown";
import { useVirtualKeyboardInset, useVisualViewport } from "./useVirtualKeyboardInset";
import { useScrolledAway } from "../threads/JumpButton";

const MilkdownEditorWrapper = dynamic<
  React.ComponentPropsWithoutRef<typeof import("@/components/MilkdownEditor").default> & {
    ref?: React.Ref<MilkdownEditorHandle>;
  }
>(() => import("@/components/MilkdownEditor"), { ssr: false });

// The note title is an H2 (##) heading at the start of the body. Read it back
// from the editor's markdown so the title bar stays in sync while typing.
function extractTitleHeading(body: string): string | null {
  const m = body.match(/^##? (.+)$/m);
  return m ? m[1].trim() : null;
}

type Props = {
  activeNote: Note | null;
  isDashboard: boolean;
  onOpenSidebar: () => void;
  onOverflow: () => void;
  onSearch: () => void;
  onNewNote: () => void;
  onOpenSettings: () => void;
  onCloseCollectionItem?: () => void;
  /** Collection items: "Version history" in the item menu. */
  onOpenHistory?: () => void;
};

export default function MobileNoteView({
  activeNote,
  isDashboard,
  onOpenSidebar,
  onOverflow,
  onSearch,
  onNewNote,
  onOpenSettings,
  onCloseCollectionItem,
  onOpenHistory,
}: Props) {
  const { settings, isJournalNote, activeVault, save, setDraft, activeId } =
    useNotes();
  const readOnly = !useCanEdit().canEditNote(activeId);

  const editorRef = useRef<MilkdownEditorHandle>(null);
  const [aiPanelOpen, setAiPanelOpen] = useState(false);

  // Height of the on-screen keyboard (0 when hidden). The editor scroll area
  // shrinks by this amount while typing so the caret never scrolls underneath
  // the keyboard — ProseMirror keeps the cursor in view within the smaller
  // viewport.
  const kbdInset = useVirtualKeyboardInset();
  const vv = useVisualViewport();
  // Scrolling down hides the floating buttons with the rest of the chrome;
  // with the keyboard open the raw toggle stays (it's an editing control).
  const chromeVisible = useScrollHideChrome(activeId ?? undefined) || vv.isKeyboardOpen;

  const aiConfig = useMemo<AIConfig>(
    () => ({
      baseUrl: settings.aiBaseUrl,
      apiKey: settings.aiApiKey,
      model: settings.aiModel,
    }),
    [settings.aiBaseUrl, settings.aiApiKey, settings.aiModel],
  );

  // --- Editor body/title sync + autosave (mirrors the desktop EditorPane) ---
  const [title, setTitle] = useState("");
  const [body, setBody] = useState("");
  const [bodyKey, setBodyKey] = useState(0);
  const [rawMode, setRawMode] = useState(() => settings.defaultRawMode);
  const loadedKeyRef = useRef<string | null>(null);
  const skipNextChange = useRef(false);
  const rawTextareaRef = useRef<HTMLTextAreaElement>(null);
  const editorScrollRef = useRef<HTMLDivElement>(null);
  const { away: scrolledDown } = useScrolledAway(editorScrollRef, "top", 600);
  // Android app: pulling the note down from its top opens the ⋮ menu, like
  // Obsidian. Not while typing (keyboard open), and not in the mobile web
  // shell, where the same drag is the browser's pull-to-refresh.
  const pull = usePullDown(
    editorScrollRef,
    onOverflow,
    // Also re-attaches once a note replaces the dashboard (the scroll box
    // only exists then).
    isAndroidApp && !vv.isKeyboardOpen && !isDashboard && Boolean(activeNote),
  );
  // Guards against the autosave response clobbering in-flight typing — same
  // pattern as the desktop EditorPane. When our own save completes and
  // activeNote changes, we DON'T remount the editor or overwrite local body
  // state; the user may have kept typing while the save was in flight.
  const ownSaveCountRef = useRef(0);
  const prevBodyRef = useRef("");

  useEffect(() => {
    if (!activeNote) {
      setTitle("");
      setBody("");
      loadedKeyRef.current = null;
      setRawMode(false);
      return;
    }

    const sameNote = activeNote.id === loadedKeyRef.current;
    const bodyChanged = activeNote.body !== prevBodyRef.current;
    prevBodyRef.current = activeNote.body;

    // Every note opens in Settings › Editor › Default view; the toolbar button
    // switches only the open note.
    if (!sameNote) setRawMode(settings.defaultRawMode);

    // If this update came from our own save, don't remount the editor or
    // overwrite local body state — the user may have continued typing while
    // the async save was in flight.
    if (ownSaveCountRef.current > 0) {
      ownSaveCountRef.current--;
      setTitle(activeNote.title);
      loadedKeyRef.current = activeNote.id;
      return;
    }

    setTitle(activeNote.title);
    setBody(activeNote.body);
    loadedKeyRef.current = activeNote.id;
    skipNextChange.current = true;

    // Crepe does not always emit a post-mount markdown update (e.g. an empty
    // or unchanged doc), so skipNextChange could stay set forever and swallow
    // the user's first real edit. Release it right after mount: the redundant
    // initial save is avoided while later emissions save normally.
    const releaseSkip = window.setTimeout(() => {
      skipNextChange.current = false;
    }, 300);

    if (sameNote && bodyChanged) {
      setBodyKey((k) => k + 1);
    }
    return () => window.clearTimeout(releaseSkip);
  }, [activeNote]);

  const handleEditorChange = useCallback((markdown: string) => {
    if (skipNextChange.current) {
      skipNextChange.current = false;
      return;
    }
    setBody(markdown);
    const heading = extractTitleHeading(markdown);
    if (heading) setTitle(heading);
  }, []);

  // While the keyboard is open the editor's scroll box ends above the format
  // bar (see the container height below), so ProseMirror's and the
  // textarea's own caret-following keep the line being typed visible. Both
  // only react to edits, not to the box shrinking when the keyboard opens:
  // bring the caret into view once the new height has applied.
  useEffect(() => {
    if (!vv.isKeyboardOpen) return;
    const t = window.setTimeout(() => {
      const cont = document.querySelector<HTMLElement>(".mob-editor-scroll");
      if (!cont) return;
      const active = document.activeElement;
      if (active instanceof HTMLTextAreaElement && cont.contains(active)) {
        // Raw mode wraps nothing (wrap="off"), so the caret's line is the
        // number of newlines before it.
        const style = getComputedStyle(active);
        const lineHeight = parseFloat(style.lineHeight) || 28;
        const line = active.value.slice(0, active.selectionStart).split("\n").length;
        const caretBottom = (parseFloat(style.paddingTop) || 0) + line * lineHeight - active.scrollTop;
        const overflow = caretBottom - (active.clientHeight - 24);
        if (overflow > 0) active.scrollTop += overflow;
        return;
      }
      const sel = window.getSelection();
      if (!sel || sel.rangeCount === 0 || !cont.contains(sel.focusNode)) return;
      let rect = sel.getRangeAt(0).getBoundingClientRect();
      if (rect.height === 0) {
        // A caret in an empty paragraph has an empty rect: use its block.
        const node = sel.focusNode;
        const el = node instanceof Element ? node : node?.parentElement;
        if (el) rect = el.getBoundingClientRect();
      }
      const overflow = rect.bottom - (cont.getBoundingClientRect().bottom - 48);
      if (overflow > 0) cont.scrollTop += overflow;
    }, 160);
    return () => window.clearTimeout(t);
  }, [vv.isKeyboardOpen, kbdInset]);

  useEffect(() => {
    setDraft({ title, body });
  }, [title, body, setDraft]);

  useEffect(() => {
    if (!activeId || loadedKeyRef.current !== activeId) return;
    if (skipNextChange.current || readOnly) return;

    const t = setTimeout(() => {
      ownSaveCountRef.current++;
      prevBodyRef.current = body;
      void save(activeId, { title, body });
    }, 800);
    return () => clearTimeout(t);
  }, [activeId, title, body, save, readOnly]);

  // Switch between the rendered editor and the raw markdown textarea. Leaving
  // raw mode flushes the raw edits to the server first, then remounts the
  // rendered editor so it shows exactly what was typed (the remount reads
  // activeNote.body, which the save updates); skipNextChange swallows the
  // remount's markdown emission, like an initial mount. `focus` puts the caret
  // at the end of the new view: wanted for the toolbar button, not when the
  // switch comes from the settings screen (it would pop up the keyboard).
  const switchView = async (raw: boolean, focus: boolean) => {
    if (raw) {
      setRawMode(true);
      // The TOC mirrors the editor's headings; with the editor unmounted it
      // has no live source, so drop the stale outline.
      window.dispatchEvent(new CustomEvent("nexote:toc-clear"));
      if (!focus) return;
      requestAnimationFrame(() => {
        const el = rawTextareaRef.current;
        if (!el) return;
        el.focus();
        const len = el.value.length;
        el.setSelectionRange(len, len);
      });
      return;
    }
    if (!activeId) return;
    // Read-only notes have nothing to flush; just remount the rendered view.
    if (!readOnly) {
      ownSaveCountRef.current++;
      prevBodyRef.current = body;
      skipNextChange.current = true;
      await save(activeId, { title, body }).catch(() => {});
    }
    setBodyKey((k) => k + 1);
    setRawMode(false);
    window.setTimeout(() => {
      skipNextChange.current = false;
    }, 300);
    if (focus) {
      requestAnimationFrame(() => {
        requestAnimationFrame(() => editorRef.current?.focusEnd());
      });
    }
  };

  // Changing the Default view setting switches the open note right away (so
  // the change is visible). This also covers start-up: settings load from
  // storage after the first render.
  const appliedDefaultRef = useRef(settings.defaultRawMode);
  useEffect(() => {
    if (appliedDefaultRef.current === settings.defaultRawMode) return;
    appliedDefaultRef.current = settings.defaultRawMode;
    if (activeNote && rawMode !== settings.defaultRawMode) void switchView(settings.defaultRawMode, false);
  }, [settings.defaultRawMode]);

  // Dashboard: render the mobile welcome screen only when the dashboard tab is
  // the active tab. While a note tab is active but its body hasn't loaded yet
  // (e.g. right after a reload), show a lightweight skeleton instead of flashing
  // the dashboard.
  if (isDashboard || !activeNote) {
    if (!isDashboard) {
      return (
        <div className="relative min-h-0 flex-1" style={{ background: "var(--mob-bg)" }}>
          <MobileTopBar onOpenSidebar={onOpenSidebar} onOverflow={onOverflow} />
          <div
            className="flex flex-col gap-2 px-5"
            style={{ paddingTop: "calc(env(safe-area-inset-top, 0px) + 84px)" }}
          >
            <Skeleton width="40%" height={28} />
            <Skeleton width="90%" height={16} />
            <Skeleton width="95%" height={16} />
            <Skeleton width="80%" height={16} />
          </div>
          {aiPanelOpen && (
            <AICommandPanel
              editorRef={editorRef}
              onClose={() => setAiPanelOpen(false)}
              mobile
            />
          )}
        </div>
      );
    }
    return (
      <div className="relative min-h-0 flex-1" style={{ background: "var(--mob-bg)" }}>
        <MobileTopBar onOpenSidebar={onOpenSidebar} onOverflow={onOverflow} onOpenSettings={onOpenSettings} showThemeToggle />
        <div
          className="h-full overflow-y-auto"
          style={{ paddingTop: "calc(env(safe-area-inset-top, 0px) + 60px)" }}
        >
          <MobileDashboard
            onOpenSearch={onSearch}
            onNewNote={onNewNote}
          />
      </div>

      {aiPanelOpen && (
        <AICommandPanel
          editorRef={editorRef}
          onClose={() => setAiPanelOpen(false)}
          mobile
        />
      )}
    </div>
  );
}

  return (
    <div
      className="relative min-h-0 flex-1"
      style={{ background: "var(--mob-bg)" }}
    >
      {/* Top bar — overlay that auto-hides on scroll-down, reappears
       * on scroll-up or at top. Transparent so the editor shows through.
       * In raw mode it stays pinned so the toggle-back button is always
       * reachable. Absolute (not fixed) so it pans with the editor pane. */}
      <MobileTopBar
        onOpenSidebar={onOpenSidebar}
        onOverflow={onOverflow}
        rawMode={rawMode}
        viewOnly={readOnly}
        isCollectionItem={activeNote?.type === "collection-item"}
        onCloseCollectionItem={onCloseCollectionItem}
        note={activeNote}
        onOpenHistory={onOpenHistory}
        noteId={activeNote.id}
      />

      {/* Pull-down indicator: follows the finger, fills in once a release
          would open the menu. */}
      {pull > 0 && (
        <div
          aria-hidden
          className="pointer-events-none absolute left-1/2 z-50 flex h-9 w-9 items-center justify-center rounded-full shadow-md"
          style={{
            top: "calc(env(safe-area-inset-top, 0px) + 8px)",
            transform: `translate(-50%, ${pull}px) scale(${0.6 + 0.4 * Math.min(1, pull / PULL_THRESHOLD)})`,
            opacity: Math.min(1, pull / (PULL_THRESHOLD * 0.6)),
            background: pull >= PULL_THRESHOLD ? "var(--mob-accent, #7c6ff0)" : "var(--mob-surface, var(--mob-bg))",
            color: pull >= PULL_THRESHOLD ? "#fff" : "var(--mob-text)",
            border: "1px solid color-mix(in srgb, var(--mob-text) 15%, transparent)",
          }}
        >
          <Ellipsis size={18} />
        </div>
      )}

      {/* Editor — fullscreen, fills the entire area behind the top bar. The
       * H2 note name is the first line inside the editor (editable). While the
       * touch keyboard is open the scrollport shrinks so the caret stays
       * visible above it. */}
      <div
        ref={editorScrollRef}
        className={
          "mob-editor-scroll h-full overflow-y-auto" +
          (activeNote?.type === "collection-item" ? " has-collection-header" : "")
        }
        style={
          {
            "--editor-font-size": `${settings.editorFontSize}px`,
            "--code-font-size": `${settings.codeFontSize}px`,
            "--editor-font-family": editorFontStack(settings.editorFontFamily) || undefined,
            // Readable line length (tablets; a phone is narrower anyway).
            "--editor-max-width": settings.readableLineLength ? "750px" : undefined,
            // With the keyboard open, end the scroll box above the format bar
            // floating over the keyboard (48px tall, 16px above it, plus the
            // safe area). Ending at the keyboard instead let ProseMirror
            // keep the caret "in view" right behind the bar.
            height: vv.isKeyboardOpen
              ? `calc(100% - ${kbdInset}px - 76px - env(safe-area-inset-bottom, 0px))`
              : undefined,
          } as React.CSSProperties
        }
      >
        <EditingNowBar noteId={activeNote.id} />
        {!rawMode && <ItemHero note={activeNote} variant="mobile" />}
        {rawMode ? (
          <RawMarkdownTextarea
            ref={rawTextareaRef}
            value={body}
            onChange={handleEditorChange}
            fontSize={settings.editorFontSize}
            readOnly={readOnly}
          />
        ) : (
          <div className="nexote-note-flow">
            <MilkdownEditorWrapper
              ref={editorRef}
              key={`${activeNote.id}-${bodyKey}`}
              defaultValue={activeNote.body}
              onChange={handleEditorChange}
              aiConfig={aiConfig}
              vaultId={isJournalNote(activeNote.id) ? "journal" : activeVault?.id ?? ""}
              noteId={activeNote.id}
              mobile
              onAskAI={() => setAiPanelOpen(true)}
              readOnly={readOnly}
            />
            <NoteBacklinks key={activeNote.id} noteId={activeNote.id} title={activeNote.title} touch />
          </div>
        )}
      </div>

      {/* Bottom toolbar — appears after the user taps the editor to set a
       * cursor (or selects text), pinned right above the on-screen keyboard.
       * Replaces the floating Milkdown selection toolbar. Hides on scroll. */}
      {!readOnly && (
        <MobileEditorToolbar
          editorRef={editorRef}
          aiAvailable={Boolean(aiConfig.baseUrl)}
        />
      )}

      {/* Floating buttons at the bottom right, above the keyboard or the
       * bottom nav pill: back to the top of a long note (off while typing),
       * and under it the raw/rendered toggle (hides with the pill on
       * scroll-down while reading). Both keep their places — one column,
       * one look — so nothing jumps around when the chrome comes back. */}
      <div
        className="pointer-events-none absolute z-40 flex flex-col items-center gap-3"
        style={{ right: 16, top: `calc(${vv.bottom}px - env(safe-area-inset-bottom, 0px) - 184px)` }}
      >
        <FloatingButton
          show={scrolledDown && !vv.isKeyboardOpen}
          ariaLabel="Back to top"
          onClick={() => editorScrollRef.current?.scrollTo({ top: 0, behavior: "smooth" })}
        >
          <ArrowUp size={18} />
        </FloatingButton>
        <FloatingButton
          show={chromeVisible}
          ariaLabel={rawMode ? "Rendered view" : "Raw markdown"}
          onClick={() => void switchView(!rawMode, true)}
        >
          {rawMode ? <BookOpen size={20} /> : <Braces size={20} />}
        </FloatingButton>
      </div>

      {aiPanelOpen && !readOnly && (
        <AICommandPanel
          editorRef={editorRef}
          onClose={() => setAiPanelOpen(false)}
          mobile
        />
      )}
    </div>
  );
}

function MobileTopBar({
  onOpenSidebar,
  onOverflow,
  onOpenSettings,
  rawMode = false,
  viewOnly = false,
  showThemeToggle = false,
  isCollectionItem = false,
  onCloseCollectionItem,
  note,
  onOpenHistory,
  noteId,
}: {
  onOpenSidebar: () => void;
  onOverflow: () => void;
  onOpenSettings?: () => void;
  rawMode?: boolean;
  viewOnly?: boolean;
  showThemeToggle?: boolean;
  isCollectionItem?: boolean;
  onCloseCollectionItem?: () => void;
  /** The open collection item, for its ⋯ menu. */
  note?: Note;
  onOpenHistory?: () => void;
  /** The open note: opening another one shows the bar again. */
  noteId?: string;
}) {
  const hideChrome = useScrollHideChrome(noteId);
  const visible = rawMode || hideChrome;
  const { theme, setTheme } = useTheme();
  const [mounted, setMounted] = useState(false);
  useEffect(() => setMounted(true), []);
  const isDark = mounted && theme === "dark";

  // Collection items use a minimal bar: a close X back to the gallery and the
  // item's own menu. No sidebar toggle / note menu.
  if (isCollectionItem) {
    return (
      <div
        className="pointer-events-none absolute left-0 right-0 z-40 flex items-center justify-between px-4"
        style={{
          paddingTop: "calc(env(safe-area-inset-top, 0px) + 8px)",
          paddingBottom: 8,
          transform: visible ? "translateY(0)" : "translateY(-150%)",
          opacity: visible ? 1 : 0,
          transition: "transform 0.25s ease, opacity 0.2s ease",
        }}
      >
        <div className="pointer-events-auto">
          <CircleButton onClick={onCloseCollectionItem} ariaLabel="Close collection item">
            <X size={20} />
          </CircleButton>
        </div>
        {viewOnly && <ViewOnlyPill />}
        <div className="flex items-center gap-2">
          <SyncDot look="floating" />
          {note && <ItemActionsButton note={note} onOpenHistory={onOpenHistory} />}
        </div>
      </div>
    );
  }

  return (
    <div
      className="pointer-events-none absolute left-0 right-0 z-40 flex items-center justify-between px-4"
      style={{
        paddingTop: "calc(env(safe-area-inset-top, 0px) + 8px)",
        paddingBottom: 8,
        transform: visible ? "translateY(0)" : "translateY(-150%)",
        opacity: visible ? 1 : 0,
        transition: "transform 0.25s ease, opacity 0.2s ease",
      }}
    >
      <div className="pointer-events-auto">
        <CircleButton onClick={onOpenSidebar} ariaLabel="Open notes list">
          <PanelLeft size={20} />
        </CircleButton>
      </div>
      {viewOnly && <ViewOnlyPill />}
      <div className="flex items-center gap-2">
        <SyncDot look="floating" />
        <div className="pointer-events-auto">
          {showThemeToggle && (
            <CircleButton
              ariaLabel="Settings"
              onClick={onOpenSettings}
            >
              <Settings size={20} />
            </CircleButton>
          )}
        </div>
        <div className="pointer-events-auto">
          {showThemeToggle ? (
            <CircleButton
              ariaLabel="Toggle theme"
              onClick={() => setTheme(isDark ? "light" : "dark")}
            >
              {isDark ? <Sun size={20} /> : <Moon size={20} />}
            </CircleButton>
          ) : (
            <CircleButton ariaLabel="More actions" onClick={onOverflow}>
              <Ellipsis size={20} />
            </CircleButton>
          )}
        </div>
      </div>
    </div>
  );
}

// Tells viewers of a shared space why the note doesn't take input.
function ViewOnlyPill() {
  return (
    <span
      className="pointer-events-auto mx-auto inline-flex items-center gap-1.5 rounded-full px-3 text-xs font-medium"
      style={{ height: 28, background: "var(--mob-surface)", color: "var(--mob-muted)" }}
    >
      <Eye size={14} />
      View only
    </span>
  );
}

// The ⋯ of an open collection item: edit details, pin, history, delete.
function ItemActionsButton({ note, onOpenHistory }: { note: Note; onOpenHistory?: () => void }) {
  const { settings, isJournalNote } = useNotes();
  const { sections, element } = useItemActions(note, { touch: true, onOpenHistory });
  const [menu, setMenu] = useState<MenuAnchor | null>(null);
  // A viewer without history has nothing to pick.
  if (sections.every((s) => s.length === 0)) return null;
  return (
    <div className="pointer-events-auto">
      <CircleButton ariaLabel="Item actions" onClick={(e) => setMenu(anchorBelow(e.currentTarget))}>
        <Ellipsis size={20} />
      </CircleButton>
      {menu && (
        <ActionMenu
          at={menu}
          touch
          title={shownNoteTitle(note.title || "Untitled", isJournalNote(note.id), settings.dailyDateFormat)}
          sections={sections}
          onClose={() => setMenu(null)}
        />
      )}
      {element}
    </div>
  );
}

function CircleButton({
  children,
  onClick,
  ariaLabel,
}: {
  children: React.ReactNode;
  onClick?: (e: React.MouseEvent<HTMLButtonElement>) => void;
  ariaLabel: string;
}) {
  return (
    <button
      type="button"
      aria-label={ariaLabel}
      onClick={onClick}
      className="flex items-center justify-center rounded-full transition-transform active:scale-95"
      style={{
        width: 40,
        height: 40,
        background: "var(--mob-surface)",
        color: "var(--mob-text)",
      }}
    >
      {children}
    </button>
  );
}

// A round button floating over the note: fades and settles in place when
// hidden (its slot stays, so the one above never moves).
function FloatingButton({
  show,
  children,
  onClick,
  ariaLabel,
}: {
  show: boolean;
  children: React.ReactNode;
  onClick: () => void;
  ariaLabel: string;
}) {
  return (
    <button
      type="button"
      aria-label={ariaLabel}
      aria-hidden={!show}
      tabIndex={show ? 0 : -1}
      onClick={onClick}
      className={
        "flex items-center justify-center rounded-full transition-[opacity,transform] duration-200 ease-out active:scale-95 " +
        (show ? "pointer-events-auto scale-100 opacity-100" : "pointer-events-none scale-90 opacity-0")
      }
      style={{
        width: 40,
        height: 40,
        background: "var(--mob-surface)",
        color: "var(--mob-text)",
        boxShadow: "0 1px 2px rgba(0, 0, 0, 0.08), 0 2px 8px rgba(0, 0, 0, 0.08)",
      }}
    >
      {children}
    </button>
  );
}

// A pulsing placeholder line used while a note body loads after a reload, so
// the UI never flashes back to the dashboard.
function Skeleton({ width, height }: { width: string; height: number }) {
  return (
    <div
      className="rounded-xl"
      style={{
        width,
        height,
        background: "var(--mob-surface)",
        animation: "mob-skeleton 1.2s ease-in-out infinite",
      }}
    />
  );
}