"use client";

import { Check, Copy, Globe, RefreshCw, X } from "lucide-react";
import { useEffect, useRef, useState } from "react";

import { ResponsiveDialog } from "@/components/ResponsiveDialog";
import { useNotes } from "@/lib/notes-context";
import { api, ApiError } from "@/lib/api";
import { isAndroidApp } from "@/lib/app-info";
import { copyText } from "@/lib/clipboard";
import { useLocalSync } from "@/lib/local-sync";
import { errorText } from "@/components/settings/ui";

/** "https://notes.example.com/" → "https://notes.example.com" (null for junk). */
function originOf(url: string): string | null {
  try {
    return new URL(url).origin;
  } catch {
    return null;
  }
}

/**
 * The public read-only link of the open note: on, with the link to copy and
 * a rotate button, or off. Available wherever the note menu shows "Share
 * publicly…" (web, and the Android app when it is paired with a server —
 * the link points at the server, not the phone).
 */
export default function ShareDialog({
  noteId,
  touch = false,
  onClose,
}: {
  noteId: string;
  /** The touch shell: a bottom sheet instead of the desktop card. */
  touch?: boolean;
  onClose: () => void;
}) {
  const { notesById, refreshNoteBody, noteVaultMap } = useNotes();
  const note = notesById[noteId];
  const [token, setToken] = useState(note?.share ?? "");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [copied, setCopied] = useState(false);
  const copiedTimer = useRef(0);

  useEffect(() => () => window.clearTimeout(copiedTimer.current), []);

  // Where share links point. The server says so (NEXOTE_SHARE_URL: shares
  // may live on a public domain while the app stays private); the Android
  // app learns it through the pairing. Fallback: the server's own address.
  const sync = useLocalSync().status;
  const [webBase, setWebBase] = useState<string | null>(null);
  useEffect(() => {
    if (isAndroidApp) return;
    let live = true;
    api.authStatus().then(
      (s) => live && setWebBase(originOf(s.shareUrl) ?? window.location.origin),
      () => live && setWebBase(window.location.origin),
    );
    return () => {
      live = false;
    };
  }, []);
  const base = isAndroidApp
    ? sync?.connected
      ? (originOf(sync.shareUrl) ?? originOf(sync.server))
      : null
    : (webBase ?? window.location.origin);
  const link = token && base ? `${base}/pub/${token}` : "";

  const set = async (enabled: boolean) => {
    const vaultId = noteVaultMap[noteId];
    if (!vaultId) return;
    setBusy(true);
    setError(null);
    try {
      const { shareToken } = await api.setShare(vaultId, noteId, enabled);
      setToken(shareToken);
      void refreshNoteBody(noteId);
      if (enabled && shareToken && base && (await copyText(`${base}/pub/${shareToken}`))) {
        setCopied(true);
        window.clearTimeout(copiedTimer.current);
        copiedTimer.current = window.setTimeout(() => setCopied(false), 1500);
      }
    } catch (e) {
      setError(errorText(e as ApiError, enabled ? "Couldn't create the link" : "Couldn't turn the share off"));
    } finally {
      setBusy(false);
    }
  };

  const copy = async () => {
    if (link && (await copyText(link))) {
      setCopied(true);
      window.clearTimeout(copiedTimer.current);
      copiedTimer.current = window.setTimeout(() => setCopied(false), 1500);
    }
  };

  return (
    <ResponsiveDialog touch={touch} title="Share publicly" onClose={onClose}>
      <div className="flex flex-col gap-3 text-sm">
        <p className="flex items-start gap-2 text-[13px] leading-snug text-muted-foreground">
          <Globe className="mt-0.5 h-4 w-4 shrink-0" />
          Anyone with the link can read this note — no account, no edits. Images in the note are included; the
          rest of your vault is not.
        </p>
        {token ? (
          <>
            <div className="select-all break-all rounded-lg border border-border bg-muted/40 px-3 py-2.5 font-mono text-[12px] leading-relaxed">
              {link}
            </div>
            {error && <p className="text-[13px] text-red-600 dark:text-red-400">{error}</p>}
            <div className="flex justify-end gap-2">
              <button
                type="button"
                disabled={busy}
                onClick={() => void set(true)}
                className="inline-flex h-8 items-center gap-1.5 rounded-md border border-border bg-background px-3 text-[13px] font-medium hover:bg-muted disabled:opacity-50"
                title="Retire this link and make a new one"
              >
                <RefreshCw className="h-3.5 w-3.5" />
                New link
              </button>
              <button
                type="button"
                disabled={busy}
                onClick={() => void copy()}
                className="inline-flex h-8 items-center gap-1.5 rounded-md bg-primary px-3 text-[13px] font-medium text-primary-foreground hover:bg-primary/90 disabled:opacity-50"
              >
                {copied ? <Check className="h-3.5 w-3.5" /> : <Copy className="h-3.5 w-3.5" />}
                {copied ? "Copied" : "Copy link"}
              </button>
              <button
                type="button"
                disabled={busy}
                onClick={() => void set(false)}
                className="inline-flex h-8 items-center gap-1.5 rounded-md border border-red-500/40 bg-background px-3 text-[13px] font-medium text-red-600 hover:bg-red-500/10 disabled:opacity-50 dark:text-red-400"
              >
                <X className="h-3.5 w-3.5" />
                Turn off
              </button>
            </div>
            {isAndroidApp && (
              <p className="text-[12px] leading-snug text-muted-foreground">
                The link works once this note has synced to your server.
              </p>
            )}
          </>
        ) : (
          <>
            {error && <p className="text-[13px] text-red-600 dark:text-red-400">{error}</p>}
            <button
              type="button"
              disabled={busy}
              onClick={() => void set(true)}
              className="inline-flex h-9 items-center justify-center gap-1.5 rounded-md bg-primary px-3 text-sm font-medium text-primary-foreground hover:bg-primary/90 disabled:opacity-50"
            >
              <Globe className="h-4 w-4" />
              {busy ? "Creating…" : "Create public link"}
            </button>
          </>
        )}
      </div>
    </ResponsiveDialog>
  );
}
