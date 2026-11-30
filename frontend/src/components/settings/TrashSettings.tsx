"use client";

import { RotateCcw, Trash2 } from "lucide-react";
import { useCallback, useEffect, useMemo, useState } from "react";

import { useAuth } from "@/components/auth/AuthProvider";
import { ConfirmDialog } from "@/components/ResponsiveDialog";
import { api, type TrashEntry } from "@/lib/api";
import { useNotes } from "@/lib/notes-context";
import { HOME_VAULT } from "@/lib/notepad";
import { loadThreads, THREADS_FOLDER } from "@/lib/threads";
import { timeAgo } from "@/lib/time-ago";
import {
  Button,
  cx,
  errorText,
  IconButton,
  InfoItem,
  SettingGroup,
  SettingItem,
  SettingRow,
  SettingsPage,
  StatusText,
  useIsMobileSettings,
  type Status,
} from "./ui";

const DAY_MS = 24 * 60 * 60 * 1000;
const MAX_DAYS = 3650;

/** A store that can hold trash: a vault, or the journal / quick notes. */
type TrashStore = { id: string; label: string; canEdit: boolean };

type Confirm =
  | { kind: "purge"; store: TrashStore; entry: TrashEntry }
  | { kind: "empty"; store: TrashStore; count: number };

function daysLeft(deletedAt: string, retentionDays: number): string {
  if (retentionDays <= 0) return "kept until deleted";
  const left = Math.ceil((new Date(deletedAt).getTime() + retentionDays * DAY_MS - Date.now()) / DAY_MS);
  if (left <= 1) return "deleted within a day";
  return `${left} days left`;
}

/** Settings › Trash: deleted notes of every vault the user can see (plus
 *  their journal and quick notes) with restore / delete forever, and the
 *  server-wide retention (admins change it). */
export function TrashSettings() {
  const touch = useIsMobileSettings();
  const { user } = useAuth();
  const { allVaults, spaces, refreshVaultTree } = useNotes();
  const isAdmin = user?.role === "admin";

  const stores = useMemo<TrashStore[]>(() => {
    // With several spaces, vault names alone can repeat: prefix the space.
    const spaceNames = new Map(spaces.length > 1 ? spaces.map((s) => [s.id, s.name] as const) : []);
    return [
      ...allVaults.map((v) => {
        const space = spaceNames.get(v.spaceId);
        return { id: v.id, label: space ? `${space} › ${v.name}` : v.name, canEdit: v.role !== "viewer" };
      }),
      { id: "journal", label: "Journal", canEdit: true },
      { id: HOME_VAULT, label: "Quick notes", canEdit: true },
    ];
  }, [allVaults, spaces]);

  const [trash, setTrash] = useState<Record<string, TrashEntry[]> | null>(null);
  const [retention, setRetention] = useState<number | null>(null);
  const [daysDraft, setDaysDraft] = useState("");
  const [status, setStatus] = useState<Status | null>(null);
  const [busy, setBusy] = useState<string | null>(null);
  const [confirm, setConfirm] = useState<Confirm | null>(null);

  const load = useCallback(async () => {
    const results = await Promise.allSettled(stores.map((s) => api.listTrash(s.id)));
    const next: Record<string, TrashEntry[]> = {};
    let failed = false;
    results.forEach((r, i) => {
      if (r.status === "fulfilled") next[stores[i].id] = r.value.notes ?? [];
      else failed = true;
    });
    setTrash(next);
    if (failed) setStatus({ tone: "error", text: "Some trash couldn't be loaded." });
  }, [stores]);

  useEffect(() => {
    void load();
  }, [load]);

  useEffect(() => {
    void api
      .getTrashSettings()
      .then((s) => {
        setRetention(s.retentionDays);
        setDaysDraft(String(s.retentionDays));
      })
      .catch(() => setStatus({ tone: "error", text: "Couldn't load the trash settings." }));
  }, []);

  const saveRetention = async () => {
    if (retention === null) return;
    const days = Number(daysDraft.trim());
    if (!Number.isInteger(days) || days < 0 || days > MAX_DAYS) {
      setDaysDraft(String(retention));
      setStatus({ tone: "error", text: `Enter a whole number of days from 0 to ${MAX_DAYS}.` });
      return;
    }
    if (days === retention) return;
    try {
      const saved = await api.setTrashSettings(days);
      setRetention(saved.retentionDays);
      setDaysDraft(String(saved.retentionDays));
      setStatus(null);
      // A shorter retention purges right away on the server.
      void load();
    } catch (e) {
      setDaysDraft(String(retention));
      setStatus({ tone: "error", text: errorText(e, "Couldn't save the setting.") });
    }
  };

  const restore = async (store: TrashStore, entry: TrashEntry) => {
    setBusy(`${store.id}/${entry.id}`);
    setStatus(null);
    try {
      await api.restoreTrash(store.id, entry.id);
      await refreshVaultTree(store.id);
      // Threads live in a "Threads" folder and have their own cache (the
      // personal store isn't in the vault lists that refresh it).
      if (entry.path.split("/").pop() === THREADS_FOLDER) void loadThreads(store.id);
      setStatus({ tone: "ok", text: `Restored “${entry.title || "Untitled"}” to ${store.label}${entry.path ? ` › ${entry.path}` : ""}.` });
    } catch (e) {
      setStatus({ tone: "error", text: errorText(e, "Couldn't restore the note.") });
    }
    setBusy(null);
    await load();
  };

  const runConfirmed = async (c: Confirm) => {
    setStatus(null);
    try {
      if (c.kind === "purge") await api.purgeTrash(c.store.id, c.entry.id);
      else await api.emptyTrash(c.store.id);
    } catch (e) {
      setStatus({ tone: "error", text: errorText(e, "Couldn't delete the notes.") });
    }
    await load();
  };

  const filled = trash ? stores.filter((s) => (trash[s.id]?.length ?? 0) > 0) : [];
  const days = retention ?? 30;

  return (
    <SettingsPage title="Trash">
      <SettingGroup
        heading="Deleted notes"
        description="Deleted notes move to the trash of their vault. Restore puts a note back into its folder; after the time below it is deleted for good."
      >
        {isAdmin ? (
          <SettingItem
            name="Keep deleted notes for"
            description="Days, for every vault on this server. 0 keeps them until the trash is emptied."
            htmlFor="trash-retention"
          >
            <span className="flex items-center gap-2">
              <input
                id="trash-retention"
                type="number"
                inputMode="numeric"
                min={0}
                max={MAX_DAYS}
                value={daysDraft}
                disabled={retention === null}
                onChange={(e) => setDaysDraft(e.target.value)}
                onBlur={() => void saveRetention()}
                onKeyDown={(e) => {
                  if (e.key === "Enter") e.currentTarget.blur();
                }}
                className={cx(
                  "border bg-background text-right text-foreground outline-none transition-[border-color,box-shadow] focus:border-primary/60 focus:ring-2 focus:ring-primary/20 disabled:opacity-50",
                  touch ? "h-10 w-20 rounded-lg border-border/80 px-3 text-[15px]" : "h-8 w-20 rounded-md border-border px-2.5 text-[13px]",
                )}
              />
              <span className={cx("text-muted-foreground", touch ? "text-[15px]" : "text-[13px]")}>days</span>
            </span>
          </SettingItem>
        ) : (
          <InfoItem
            name="Keep deleted notes for"
            value={retention === null ? "…" : retention === 0 ? "Until the trash is emptied" : `${retention} days`}
          />
        )}
        {status && (
          <SettingRow>
            <StatusText status={status} />
          </SettingRow>
        )}
      </SettingGroup>

      {trash === null ? (
        <SettingGroup>
          <SettingRow>
            <span className="text-sm text-muted-foreground">Loading…</span>
          </SettingRow>
        </SettingGroup>
      ) : filled.length === 0 ? (
        <SettingGroup>
          <SettingRow>
            <span className={cx("text-muted-foreground", touch ? "text-[15px]" : "text-sm")}>The trash is empty.</span>
          </SettingRow>
        </SettingGroup>
      ) : (
        filled.map((store) => {
          const entries = trash[store.id] ?? [];
          return (
            <SettingGroup key={store.id} heading={store.label}>
              {entries.map((entry) => (
                <SettingItem
                  key={entry.id}
                  name={entry.title || "Untitled"}
                  description={
                    <>
                      {entry.path || "Top level"} · deleted {timeAgo(entry.deletedAt)} · {daysLeft(entry.deletedAt, days)}
                    </>
                  }
                >
                  {store.canEdit && (
                    <>
                      <IconButton
                        label="Restore"
                        disabled={busy !== null}
                        onClick={() => void restore(store, entry)}
                      >
                        <RotateCcw size={touch ? 19 : 15} />
                      </IconButton>
                      <IconButton
                        label="Delete forever"
                        danger
                        disabled={busy !== null}
                        onClick={() => setConfirm({ kind: "purge", store, entry })}
                      >
                        <Trash2 size={touch ? 19 : 15} />
                      </IconButton>
                    </>
                  )}
                </SettingItem>
              ))}
              {store.canEdit && (
                <SettingItem
                  name="Empty trash"
                  description={`Delete ${entries.length === 1 ? "this note" : `these ${entries.length} notes`} for good.`}
                >
                  <Button variant="danger" onClick={() => setConfirm({ kind: "empty", store, count: entries.length })}>
                    Empty
                  </Button>
                </SettingItem>
              )}
            </SettingGroup>
          );
        })
      )}

      {confirm && (
        <ConfirmDialog
          touch={touch}
          title={
            confirm.kind === "purge"
              ? `Delete “${confirm.entry.title || "Untitled"}” forever?`
              : `Empty the trash of ${confirm.store.label}?`
          }
          message={
            confirm.kind === "purge"
              ? "The note and its history are deleted for good. This cannot be undone."
              : `${confirm.count === 1 ? "1 note is" : `${confirm.count} notes are`} deleted for good. This cannot be undone.`
          }
          confirmLabel={confirm.kind === "purge" ? "Delete forever" : "Empty trash"}
          onConfirm={() => {
            const c = confirm;
            setConfirm(null);
            void runConfirmed(c);
          }}
          onClose={() => setConfirm(null)}
        />
      )}
    </SettingsPage>
  );
}
