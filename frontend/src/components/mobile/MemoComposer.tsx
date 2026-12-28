"use client";

import {
  ArrowUp,
  AtSign,
  Bold,
  Check,
  Code2,
  FileText,
  Highlighter,
  ImagePlus,
  Italic,
  List,
  ListOrdered,
  ListTodo,
  Loader2,
  Maximize2,
  Mic,
  Minimize2,
  Pencil,
  Quote,
  Strikethrough,
  Trash2,
  X,
  type LucideIcon,
} from "lucide-react";
import { Fragment, useEffect, useLayoutEffect, useRef, useState, type RefObject } from "react";

import { applyTextEdit, continueList, toggleInline, toggleLinePrefix, type LineKind, type TextEdit } from "@/lib/markdown-edit";
import type { NoteRef } from "./MemoBubble";

export type Attachment = {
  key: number;
  /** What the thumbnail shows: the picked file (blob: URL) or the image URL. */
  preview: string;
  /** Server URL once uploaded. */
  url?: string;
  status: "uploading" | "ready" | "error";
  /** Uploaded in this composer session, so removing it deletes the file again. */
  fresh: boolean;
};

// "@query" right before the caret, at the start or after whitespace.
const MENTION_QUERY = /(?:^|\s)@([^\s@[\]]*)$/;
const COMPACT_MAX_HEIGHT = 160;

export type VoiceState = "idle" | "recording" | "transcribing" | "cleaning";

/** The composer's wording: what is written, and where it goes. */
export type ComposerLabels = {
  send: string;
  save: string;
  placeholder: string;
  editPlaceholder: string;
  newTitle: string;
  editTitle: string;
  /** The banner while editing: the edited memo's time ("" when it has none). */
  editing: (time: string) => string;
  field: string;
};

const MEMO_LABELS: ComposerLabels = {
  send: "Post to notepad",
  save: "Save memo",
  placeholder: "Write a memo…",
  editPlaceholder: "Edit memo…",
  newTitle: "New memo",
  editTitle: "Edit memo",
  editing: (time) => `Editing the memo from ${time}`,
  field: "Quick note",
};

const formatElapsed = (ms: number) => {
  const s = Math.floor(ms / 1000);
  return `${Math.floor(s / 60)}:${String(s % 60).padStart(2, "0")}`;
};

/**
 * The quick-capture composer: a chat-style bar (Enter posts) that can expand
 * to full screen for longer memos (Enter adds a line and continues a list;
 * Ctrl/⌘+Enter posts), with a toolbar for images, voice, note links and
 * Markdown (lib/markdown-edit.ts).
 * "@" suggests notes to link ([[Title]]); the image button or pasting attaches
 * images; the mic records a voice memo that is transcribed into the text. The
 * textarea keeps its place in the tree in both layouts, so switching doesn't
 * drop focus (the phone keyboard stays up).
 */
export function MemoComposer({
  value,
  onChange,
  inputRef,
  attachments,
  onAttach,
  onRemoveAttachment,
  fullscreen,
  onFullscreenChange,
  editing,
  onCancelEdit,
  canSend,
  posting,
  onSend,
  suggest,
  keyboardOpen,
  voice,
  labels = MEMO_LABELS,
  allowFullscreen = true,
  composing = false,
}: {
  value: string;
  onChange: (value: string) => void;
  inputRef: RefObject<HTMLTextAreaElement | null>;
  attachments: Attachment[];
  onAttach: (files: File[]) => void;
  onRemoveAttachment: (key: number) => void;
  fullscreen: boolean;
  onFullscreenChange: (fullscreen: boolean) => void;
  /** The memo or post being edited (only its time is shown). */
  editing: { time: string } | null;
  onCancelEdit: () => void;
  canSend: boolean;
  posting: boolean;
  onSend: () => void;
  suggest: (query: string) => NoteRef[];
  keyboardOpen: boolean;
  voice: {
    state: VoiceState;
    elapsedMs: number;
    onStart: () => void;
    onStop: () => void;
    onCancel: () => void;
  };
  labels?: ComposerLabels;
  /** False hides the expand button (desktop: the panel is the writing room). */
  allowFullscreen?: boolean;
  /**
   * The banner shows, but this writes something new (a comment), so the
   * composer behaves as for a new post: mic, send arrow, labels.send.
   */
  composing?: boolean;
}) {
  const fileRef = useRef<HTMLInputElement>(null);
  const [mention, setMention] = useState<{ start: number; query: string } | null>(null);
  const [active, setActive] = useState(0);
  const suggestions = mention ? suggest(mention.query) : [];

  // The compact bar grows with the text up to ~6 lines; full screen fills the pane.
  useLayoutEffect(() => {
    const el = inputRef.current;
    if (!el) return;
    if (fullscreen) {
      el.style.height = "";
      return;
    }
    el.style.height = "auto";
    el.style.height = `${Math.min(el.scrollHeight, COMPACT_MAX_HEIGHT)}px`;
  }, [value, fullscreen, inputRef]);

  const updateMention = (el: HTMLTextAreaElement) => {
    const caret = el.selectionStart ?? el.value.length;
    const m = el.value.slice(0, caret).match(MENTION_QUERY);
    setMention(m ? { start: caret - m[1].length - 1, query: m[1] } : null);
    setActive(0);
  };

  const pick = (note: NoteRef) => {
    const el = inputRef.current;
    if (!mention || !el) return;
    const caret = el.selectionStart ?? value.length;
    const link = `[[${note.title}]] `;
    const pos = mention.start + link.length;
    onChange(value.slice(0, mention.start) + link + value.slice(caret));
    setMention(null);
    requestAnimationFrame(() => {
      el.focus({ preventScroll: true });
      el.setSelectionRange(pos, pos);
    });
  };

  // Buttons that must not take focus from the textarea (the phone keyboard
  // stays up) act on pointerdown and prevent it: some mobile browsers drop the
  // click after a prevented pointerdown. Keyboard activation (a click with
  // detail 0) still works.
  const tap = (action: () => void) => ({
    onPointerDown: (e: React.PointerEvent) => {
      if (e.button !== 0) return;
      e.preventDefault();
      action();
    },
    onClick: (e: React.MouseEvent) => {
      if (e.detail === 0) action();
    },
  });
  // The toolbar's version: the keyboard stays up the same way, but the
  // action waits for the pointerup of a tap — the bar scrolls sideways, and
  // a swipe along it (pointercancel or a longer move) must not format.
  const toolPress = useRef<{ id: number; x: number; y: number } | null>(null);
  const toolTap = (action: () => void) => ({
    onPointerDown: (e: React.PointerEvent) => {
      if (e.button !== 0) return;
      e.preventDefault();
      toolPress.current = { id: e.pointerId, x: e.clientX, y: e.clientY };
    },
    onPointerUp: (e: React.PointerEvent) => {
      const p = toolPress.current;
      toolPress.current = null;
      if (p && p.id === e.pointerId && Math.hypot(e.clientX - p.x, e.clientY - p.y) < 10) action();
    },
    onPointerCancel: () => {
      toolPress.current = null;
    },
    onClick: (e: React.MouseEvent) => {
      if (e.detail === 0) action();
    },
  });
  const setFullscreen = (next: boolean) => {
    onFullscreenChange(next);
    requestAnimationFrame(() => inputRef.current?.focus({ preventScroll: true }));
  };

  // A Markdown edit on the text (toolbar, list continuation), applied as one
  // native insert over the changed span: the browser's undo keeps working
  // and the input event reaches onChange like typing. Setting the value is
  // the fallback where insertText isn't supported.
  const applyEdit = (edit: TextEdit) => {
    const el = inputRef.current;
    if (!el) return;
    el.focus({ preventScroll: true });
    el.setSelectionRange(edit.from, edit.to);
    const inserted = typeof document.execCommand === "function" && document.execCommand("insertText", false, edit.insert);
    if (!inserted || el.value !== applyTextEdit(value, edit)) onChange(applyTextEdit(value, edit));
    requestAnimationFrame(() => el.setSelectionRange(edit.selStart, edit.selEnd));
  };
  const runEdit = (make: (text: string, start: number, end: number) => TextEdit | null) => {
    const el = inputRef.current;
    if (!el) return;
    const edit = make(el.value, el.selectionStart ?? el.value.length, el.selectionEnd ?? el.value.length);
    if (edit) applyEdit(edit);
  };
  const applyEditRef = useRef(applyEdit);
  applyEditRef.current = applyEdit;

  // In full screen Enter adds a line: on a list or quote line the next one
  // continues it (an empty item ends it). beforeinput, not keydown: phone
  // keyboards don't always report Enter as a key.
  useEffect(() => {
    const el = inputRef.current;
    if (!el || !fullscreen) return;
    const onBeforeInput = (e: InputEvent) => {
      if (e.inputType !== "insertLineBreak" && e.inputType !== "insertParagraph") return;
      const edit = continueList(el.value, el.selectionStart ?? 0, el.selectionEnd ?? 0);
      if (!edit) return;
      e.preventDefault();
      // After this event: an editing command inside beforeinput may be refused.
      queueMicrotask(() => applyEditRef.current(edit));
    };
    el.addEventListener("beforeinput", onBeforeInput);
    return () => el.removeEventListener("beforeinput", onBeforeInput);
  }, [fullscreen, inputRef]);

  const inline = (marker: string) => () => runEdit((t, s, e) => toggleInline(t, s, e, marker));
  const lines = (kind: LineKind) => () => runEdit((t, s, e) => toggleLinePrefix(t, s, e, kind));
  // The full-screen toolbar: what memos and posts render (headings are left
  // out — "###" lines are the Notepad's days and a thread's posts).
  const formatGroups: { key: string; label: string; Icon: LucideIcon; run: () => void }[][] = [
    [
      { key: "bold", label: "Bold", Icon: Bold, run: inline("**") },
      { key: "italic", label: "Italic", Icon: Italic, run: inline("_") },
      { key: "strike", label: "Strikethrough", Icon: Strikethrough, run: inline("~~") },
      { key: "highlight", label: "Highlight", Icon: Highlighter, run: inline("==") },
      { key: "code", label: "Code", Icon: Code2, run: inline("`") },
    ],
    [
      { key: "bullet", label: "Bullet list", Icon: List, run: lines("bullet") },
      { key: "ordered", label: "Ordered list", Icon: ListOrdered, run: lines("ordered") },
      { key: "task", label: "Task list", Icon: ListTodo, run: lines("task") },
      { key: "quote", label: "Quote", Icon: Quote, run: lines("quote") },
    ],
  ];
  // "@" opens the note suggestions; it needs a space (or the start) before it.
  const insertMention = () =>
    runEdit((t, s, e) => {
      const insert = s > 0 && !/\s/.test(t[s - 1]) ? " @" : "@";
      return { from: s, to: e, insert, selStart: s + insert.length, selEnd: s + insert.length };
    });

  const sendLabel = editing && !composing ? labels.save : labels.send;
  const sendDisabled = !canSend || posting;
  const send = () => {
    if (!sendDisabled) onSend();
  };
  const sendIcon = posting ? (
    <Loader2 size={20} className="animate-spin" />
  ) : editing && !composing ? (
    <Check size={20} />
  ) : (
    <ArrowUp size={20} />
  );
  const recordingVoice = voice.state === "recording";
  const voiceControls = (
    <>
      <button
        type="button"
        aria-label={recordingVoice ? "Discard recording" : "Cancel transcription"}
        {...tap(voice.onCancel)}
        className="flex h-[42px] w-[42px] shrink-0 items-center justify-center rounded-full"
        style={{ background: "var(--mob-surface)", color: "var(--mob-text)" }}
      >
        {recordingVoice ? <Trash2 size={18} /> : <X size={18} />}
      </button>
      <div
        role="status"
        className="flex h-[42px] min-w-0 flex-1 items-center gap-2.5 rounded-2xl border px-3.5"
        style={{ background: "var(--mob-card)", borderColor: "var(--mob-surface)" }}
      >
        {recordingVoice ? (
          <>
            <span className="h-2.5 w-2.5 shrink-0 animate-pulse rounded-full bg-red-500" />
            <span className="text-[15px] tabular-nums" style={{ color: "var(--mob-text)" }}>
              {formatElapsed(voice.elapsedMs)}
            </span>
            <span className="truncate text-sm" style={{ color: "var(--mob-muted)" }}>
              Recording…
            </span>
          </>
        ) : (
          <>
            <Loader2 size={16} className="shrink-0 animate-spin" style={{ color: "var(--mob-muted)" }} />
            <span className="truncate text-sm" style={{ color: "var(--mob-muted)" }}>
              {voice.state === "cleaning" ? "Cleaning up…" : "Transcribing…"}
            </span>
          </>
        )}
      </div>
      <button
        type="button"
        aria-label="Stop and transcribe"
        {...tap(voice.onStop)}
        disabled={!recordingVoice}
        className="flex h-[42px] w-[42px] shrink-0 items-center justify-center rounded-full transition-opacity disabled:opacity-40"
        style={{ background: "var(--mob-accent)", color: "#fff" }}
      >
        <Check size={20} />
      </button>
    </>
  );
  // The compact bar offers the mic where the send button goes while there is
  // nothing to send, like voice messages in chat apps.
  const showMic = (!editing || composing) && !value.trim() && attachments.length === 0;
  const attachmentStrip = attachments.length > 0 && (
    <div className={`flex gap-2 overflow-x-auto pb-1 ${fullscreen ? "px-4 pt-2" : "mb-2"}`}>
      {attachments.map((a) => (
        <div
          key={a.key}
          className="relative h-16 w-16 shrink-0 overflow-hidden rounded-xl"
          style={{ background: "var(--mob-surface)" }}
        >
          {/* eslint-disable-next-line @next/next/no-img-element -- local preview / vault image */}
          <img
            src={a.preview}
            alt=""
            className={`h-full w-full object-cover ${a.status === "uploading" ? "opacity-60" : ""}`}
          />
          {a.status === "uploading" && (
            <span className="absolute inset-0 flex items-center justify-center">
              <Loader2 size={18} className="animate-spin text-white" />
            </span>
          )}
          {a.status === "error" && (
            <span className="absolute inset-0 flex items-center justify-center bg-red-500/60 text-[10px] font-semibold text-white">
              Failed
            </span>
          )}
          <button
            type="button"
            aria-label="Remove image"
            {...tap(() => onRemoveAttachment(a.key))}
            className="absolute right-0.5 top-0.5 flex h-6 w-6 items-center justify-center rounded-full bg-black/60 text-white"
          >
            <X size={14} />
          </button>
        </div>
      ))}
    </div>
  );

  return (
    <div
      className={fullscreen ? "absolute inset-0 z-20 flex flex-col" : "shrink-0 px-2 pt-1.5"}
      style={
        fullscreen
          ? { background: "var(--mob-bg)" }
          : {
              background: "var(--mob-bg)",
              paddingBottom: keyboardOpen ? 6 : "calc(env(safe-area-inset-bottom, 0px) + 8px)",
            }
      }
    >
      <input
        ref={fileRef}
        type="file"
        accept="image/*"
        multiple
        hidden
        onChange={(e) => {
          onAttach(Array.from(e.target.files ?? []));
          e.target.value = "";
        }}
      />

      {fullscreen && (
        <div
          className="flex shrink-0 items-center gap-3 px-3"
          style={{
            paddingTop: "calc(env(safe-area-inset-top, 0px) + 8px)",
            paddingBottom: 8,
            borderBottom: "1px solid var(--mob-surface)",
          }}
        >
          <button
            type="button"
            aria-label="Exit full screen"
            {...tap(() => setFullscreen(false))}
            className="flex h-10 w-10 items-center justify-center rounded-full transition-transform active:scale-95"
            style={{ background: "var(--mob-surface)", color: "var(--mob-text)" }}
          >
            <Minimize2 size={18} />
          </button>
          <span className="flex-1 text-lg font-semibold" style={{ color: "var(--mob-text)" }}>
            {editing ? labels.editTitle : labels.newTitle}
          </span>
          <button
            type="button"
            aria-label={sendLabel}
            {...tap(send)}
            disabled={sendDisabled}
            className="flex h-10 items-center gap-1.5 rounded-full px-4 text-[15px] font-medium transition-opacity disabled:opacity-40"
            style={{ background: "var(--mob-accent)", color: "#fff" }}
          >
            {posting ? <Loader2 size={18} className="animate-spin" /> : null}
            {composing ? labels.send : editing ? "Save" : "Post"}
          </button>
        </div>
      )}

      {editing && (
        <div
          className={`flex items-center gap-2 rounded-xl px-3 py-1.5 text-xs ${fullscreen ? "mx-3 mt-2" : "mb-2"}`}
          style={{ background: "var(--mob-surface)", color: "var(--mob-muted)" }}
        >
          <Pencil size={13} className="shrink-0" />
          <span className="flex-1">{labels.editing(editing.time)}</span>
          <button
            type="button"
            {...tap(onCancelEdit)}
            className="font-medium"
            style={{ color: "var(--mob-accent)" }}
          >
            Cancel
          </button>
        </div>
      )}

      {mention && (
        <ul
          role="listbox"
          aria-label="Link a note"
          className={`overflow-hidden rounded-xl border shadow-sm ${fullscreen ? "mx-3 mt-2" : "mb-2"}`}
          style={{ background: "var(--mob-card)", borderColor: "var(--mob-surface)" }}
        >
          {suggestions.length === 0 ? (
            <li className="px-3 py-2 text-xs" style={{ color: "var(--mob-muted)" }}>
              No note matches “{mention.query}”
            </li>
          ) : (
            suggestions.map((note, i) => (
              <li key={`${note.vaultId ?? "journal"}-${note.id}`}>
                {/* Acts on pointerdown: a tap must not blur the textarea first. */}
                <button
                  type="button"
                  role="option"
                  aria-selected={i === active}
                  onPointerDown={(e) => {
                    e.preventDefault();
                    pick(note);
                  }}
                  className="flex w-full items-center gap-2.5 px-3 py-2 text-left"
                  style={{
                    background: i === active ? "color-mix(in oklab, var(--mob-accent) 12%, transparent)" : undefined,
                  }}
                >
                  <FileText size={16} className="shrink-0" style={{ color: "var(--mob-muted)" }} />
                  <span className="min-w-0 flex-1 truncate text-[15px]" style={{ color: "var(--mob-text)" }}>
                    {note.title}
                  </span>
                  <span className="max-w-[45%] shrink-0 truncate text-xs" style={{ color: "var(--mob-muted)" }}>
                    {note.where}
                  </span>
                </button>
              </li>
            ))
          )}
        </ul>
      )}

      {!fullscreen && attachmentStrip}

      {/* Messenger layout (Signal-like): one rounded pill holds the image
          button, the text, full screen and (while empty) the mic; the round
          send button sits next to it. */}
      <div className={fullscreen ? "flex min-h-0 flex-1 flex-col" : "relative flex items-end gap-1.5"}>
        <div
          className={fullscreen ? "relative min-h-0 flex-1" : "relative flex min-w-0 flex-1 items-end rounded-[22px] px-1"}
          style={fullscreen ? undefined : { background: "var(--mob-surface)", minHeight: 44 }}
        >
          {!fullscreen && (
            <PillIcon label="Add images" onClick={() => fileRef.current?.click()}>
              <ImagePlus size={21} />
            </PillIcon>
          )}
          <textarea
            ref={inputRef}
            value={value}
            onChange={(e) => {
              onChange(e.target.value);
              updateMention(e.target);
            }}
            onSelect={(e) => updateMention(e.currentTarget)}
            onBlur={() => setMention(null)}
            onKeyDown={(e) => {
              if (mention && suggestions.length > 0) {
                if (e.key === "ArrowDown" || e.key === "ArrowUp") {
                  e.preventDefault();
                  const step = e.key === "ArrowDown" ? 1 : -1;
                  setActive((i) => (i + step + suggestions.length) % suggestions.length);
                  return;
                }
                if ((e.key === "Enter" || e.key === "Tab") && !e.nativeEvent.isComposing) {
                  e.preventDefault();
                  pick(suggestions[active] ?? suggestions[0]);
                  return;
                }
              }
              if (mention && e.key === "Escape") {
                e.preventDefault();
                setMention(null);
                return;
              }
              if (e.key !== "Enter" || e.shiftKey || e.nativeEvent.isComposing) return;
              if (fullscreen && !(e.metaKey || e.ctrlKey)) return; // a new line
              e.preventDefault();
              onSend();
            }}
            onPaste={(e) => {
              const files = Array.from(e.clipboardData.files).filter((f) => f.type.startsWith("image/"));
              if (files.length === 0) return;
              e.preventDefault();
              onAttach(files);
            }}
            rows={1}
            enterKeyHint={fullscreen ? "enter" : "send"}
            placeholder={editing ? labels.editPlaceholder : labels.placeholder}
            aria-label={labels.field}
            className={
              fullscreen
                ? "block h-full w-full resize-none bg-transparent px-4 py-3 text-[16px] leading-relaxed outline-none"
                : "block min-h-[44px] min-w-0 flex-1 resize-none bg-transparent px-1 py-[11px] text-[16px] leading-[22px] outline-none"
            }
            style={{ color: "var(--mob-text)" }}
          />
          {!fullscreen && allowFullscreen && (
            <PillIcon label="Write in full screen" tapHandlers={tap(() => setFullscreen(true))}>
              <Maximize2 size={18} />
            </PillIcon>
          )}
          {!fullscreen && showMic && (
            <PillIcon label="Record a voice memo" onClick={voice.onStart}>
              <Mic size={21} />
            </PillIcon>
          )}
        </div>
        {!fullscreen && (
          <button
            type="button"
            aria-label={sendLabel}
            {...tap(send)}
            disabled={sendDisabled}
            className="flex h-[44px] w-[44px] shrink-0 items-center justify-center rounded-full transition-opacity disabled:opacity-40"
            style={{ background: "var(--mob-accent)", color: "#fff" }}
          >
            {sendIcon}
          </button>
        )}
        {!fullscreen && voice.state !== "idle" && (
          <div className="absolute inset-0 z-10 flex items-end gap-2" style={{ background: "var(--mob-bg)" }}>
            {voiceControls}
          </div>
        )}
      </div>

      {fullscreen && attachmentStrip}
      {fullscreen && (
        <div
          className="flex shrink-0 items-center gap-2 px-2 pt-2"
          style={{ paddingBottom: keyboardOpen ? 8 : "calc(env(safe-area-inset-bottom, 0px) + 10px)" }}
        >
          {voice.state === "idle" ? (
            // The note editor's bar above the keyboard, for memos: images,
            // voice, a note link, then Markdown. It scrolls sideways on
            // narrow phones (touch-action: a swipe pans it, never formats).
            <div
              role="toolbar"
              aria-label="Formatting"
              className="no-scrollbar flex min-w-0 flex-1 items-center gap-0.5 overflow-x-auto rounded-2xl px-1"
              style={{ height: 48, background: "var(--mob-surface)", touchAction: "pan-x" }}
            >
              {/* A real click: the file picker and the microphone need one. */}
              <ToolButton label="Add images" onClick={() => fileRef.current?.click()}>
                <ImagePlus size={20} />
              </ToolButton>
              <ToolButton label="Record a voice memo" onClick={voice.onStart}>
                <Mic size={20} />
              </ToolButton>
              <ToolButton label="Link to note (@)" handlers={toolTap(insertMention)}>
                <AtSign size={20} />
              </ToolButton>
              {formatGroups.map((group) => (
                <Fragment key={group[0].key}>
                  <ToolDivider />
                  {group.map(({ key, label, Icon, run }) => (
                    <ToolButton key={key} label={label} handlers={toolTap(run)}>
                      <Icon size={20} />
                    </ToolButton>
                  ))}
                </Fragment>
              ))}
            </div>
          ) : (
            <div className="flex min-w-0 flex-1 items-center gap-2">{voiceControls}</div>
          )}
        </div>
      )}
    </div>
  );
}

// A button of the full-screen toolbar (on the bar's surface, no own fill).
function ToolButton({
  label,
  onClick,
  handlers,
  children,
}: {
  label: string;
  onClick?: () => void;
  handlers?: Record<string, unknown>;
  children: React.ReactNode;
}) {
  return (
    <button
      type="button"
      aria-label={label}
      title={label}
      onClick={onClick}
      {...handlers}
      className="flex h-10 w-10 shrink-0 items-center justify-center rounded-full transition-transform active:scale-90"
      style={{ color: "var(--mob-text)" }}
    >
      {children}
    </button>
  );
}

function ToolDivider() {
  return <span aria-hidden className="mx-1 h-5 w-px shrink-0" style={{ background: "color-mix(in srgb, var(--mob-muted) 60%, transparent)" }} />;
}

// An icon button inside the composer pill (no background of its own).
function PillIcon({
  label,
  onClick,
  tapHandlers,
  children,
}: {
  label: string;
  onClick?: () => void;
  tapHandlers?: Record<string, unknown>;
  children: React.ReactNode;
}) {
  return (
    <button
      type="button"
      aria-label={label}
      onClick={onClick}
      {...tapHandlers}
      className="mb-[4px] flex h-9 w-9 shrink-0 items-center justify-center rounded-full transition-transform active:scale-90"
      style={{ color: "var(--mob-muted)" }}
    >
      {children}
    </button>
  );
}
