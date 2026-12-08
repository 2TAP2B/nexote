"use client";

import { Check, Hash } from "lucide-react";
import { useEffect, useMemo, useState } from "react";

import { useAuth } from "@/components/auth/AuthProvider";
import { showNotice } from "@/components/NoticeToast";
import { ResponsiveDialog } from "@/components/ResponsiveDialog";
import { Button, errorText } from "@/components/settings/ui";
import { api, type DirectoryUser, type ThreadShare } from "@/lib/api";
import { loadThreads, THREAD_MOVED_EVENT, type Thread } from "@/lib/threads";

/** A tag as the backend stores it: lower case, no "#". */
function cleanTag(tag: string): string {
  return tag.trim().replace(/^#+/, "").toLowerCase();
}

/**
 * "Share by tag…": every thread with the tag is shared with the chosen
 * people, who can read, post and start threads with it (editors). The
 * backend keeps the tag's threads in a space of their own (threadshares.go);
 * a thread that loses the tag goes back to the person sharing it.
 */
export function ShareTagDialog({ thread, touch, onClose }: { thread: Thread; touch: boolean; onClose: () => void }) {
  const { user } = useAuth();
  const [tag, setTag] = useState(thread.tags[0] ?? "");
  const [users, setUsers] = useState<DirectoryUser[] | null>(null);
  const [shares, setShares] = useState<ThreadShare[]>([]);
  const [picked, setPicked] = useState<Set<string>>(new Set());
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  useEffect(() => {
    api.listUsers().then(
      (r) => setUsers(r.users.filter((u) => u.id !== user.id)),
      (e) => setError(errorText(e, "Couldn't load the people on this server")),
    );
    api.listThreadShares().then((r) => setShares(r.shares), () => {});
  }, [user.id]);

  const clean = cleanTag(tag);
  const valid = /^[a-z0-9][\w-]*$/.test(clean);
  // People already in this tag's share (yours, or the one you're in).
  const existing = useMemo(() => shares.find((s) => s.tag === clean), [shares, clean]);
  const members = new Set(existing?.members.map((m) => m.userId) ?? []);
  const notOwner = existing !== undefined && existing.role !== "owner";

  const toggle = (id: string) =>
    setPicked((prev) => {
      const next = new Set(prev);
      if (next.has(id)) next.delete(id);
      else next.add(id);
      return next;
    });

  const share = async (close: () => void) => {
    if (!valid || picked.size === 0) return;
    setBusy(true);
    setError("");
    try {
      const res = await api.createThreadShare(clean, [...picked]);
      const names = users?.filter((u) => picked.has(u.id)).map((u) => u.displayName) ?? [];
      const joined = res.moved ?? 0;
      showNotice(
        `#${res.tag} is shared with ${names.join(", ")}.` +
          (joined > 0 ? ` ${joined} ${joined === 1 ? "thread" : "threads"} moved into the share.` : ""),
      );
      // The share took the tag's threads along: refresh both places, and
      // follow this one if it went too.
      void loadThreads(thread.vaultId);
      if (res.vaultId && res.vaultId !== thread.vaultId) {
        void loadThreads(res.vaultId);
        const moved = await api.get(res.vaultId, thread.id).then(() => true, () => false);
        if (moved) {
          window.dispatchEvent(
            new CustomEvent(THREAD_MOVED_EVENT, { detail: { id: thread.id, from: thread.vaultId, to: res.vaultId } }),
          );
        }
      }
      close();
    } catch (e) {
      setError(errorText(e, "Couldn't share the tag"));
    } finally {
      setBusy(false);
    }
  };

  return (
    <ResponsiveDialog
      touch={touch}
      title="Share by tag"
      subtitle="Everyone you add sees every thread with this tag, can post and comment, and can start threads with it."
      onClose={onClose}
      width={460}
      footer={(close) => (
        <>
          <Button className={touch ? "flex-1" : undefined} onClick={close}>
            Cancel
          </Button>
          <Button
            variant="cta"
            className={touch ? "flex-1" : undefined}
            disabled={busy || !valid || picked.size === 0 || notOwner}
            onClick={() => void share(close)}
          >
            {busy ? "Sharing…" : "Share"}
          </Button>
        </>
      )}
    >
      <div className="space-y-4 pt-1">
        <div className="space-y-2">
          <p className="text-xs font-medium text-muted-foreground">Tag</p>
          {thread.tags.length > 0 && (
            <div className="flex flex-wrap gap-1.5">
              {thread.tags.map((t) => (
                <button
                  key={t}
                  type="button"
                  onClick={() => setTag(t)}
                  className={
                    "rounded-full border px-2.5 py-1 text-sm " +
                    (t === clean ? "border-primary bg-primary/10 text-primary" : "border-border hover:bg-muted")
                  }
                >
                  #{t}
                </button>
              ))}
            </div>
          )}
          <label className="flex items-center gap-2 rounded-md border border-border px-2.5 py-1.5">
            <Hash className="h-4 w-4 shrink-0 text-muted-foreground" />
            <input
              value={tag.replace(/^#+/, "")}
              onChange={(e) => setTag(e.target.value)}
              placeholder="project"
              aria-label="Tag"
              className="min-w-0 flex-1 bg-transparent text-sm outline-none"
            />
          </label>
          {!thread.tags.includes(clean) && valid && (
            <p className="text-xs text-muted-foreground">
              This thread doesn't have #{clean}: add it to a post to share this thread too.
            </p>
          )}
          {notOwner && (
            <p className="text-xs text-muted-foreground">
              {existing.owner} shares #{clean} with you; only they can add people.
            </p>
          )}
        </div>

        <div className="space-y-2">
          <p className="text-xs font-medium text-muted-foreground">People</p>
          {users === null ? (
            <p className="text-sm text-muted-foreground">Loading…</p>
          ) : users.length === 0 ? (
            <p className="text-sm text-muted-foreground">No other accounts on this server yet.</p>
          ) : (
            <ul className="divide-y divide-border/60 rounded-md border border-border">
              {users.map((u) => {
                const already = members.has(u.id);
                const on = already || picked.has(u.id);
                return (
                  <li key={u.id}>
                    <button
                      type="button"
                      disabled={already}
                      onClick={() => toggle(u.id)}
                      className="flex w-full items-center gap-3 px-3 py-2 text-left text-sm hover:bg-muted disabled:opacity-60"
                    >
                      <span
                        className={
                          "flex h-5 w-5 shrink-0 items-center justify-center rounded border " +
                          (on ? "border-primary bg-primary text-primary-foreground" : "border-border")
                        }
                      >
                        {on && <Check className="h-3.5 w-3.5" />}
                      </span>
                      <span className="min-w-0 flex-1 truncate">{u.displayName}</span>
                      <span className="text-xs text-muted-foreground">{already ? "already in" : `@${u.username}`}</span>
                    </button>
                  </li>
                );
              })}
            </ul>
          )}
        </div>
        {error && <p className="text-sm text-red-600 dark:text-red-400">{error}</p>}
      </div>
    </ResponsiveDialog>
  );
}
