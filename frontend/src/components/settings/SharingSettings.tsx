"use client";

import { Check, Copy, ExternalLink, FileText, Globe, Hash } from "lucide-react";
import { useCallback, useEffect, useState } from "react";

import { useAuth } from "@/components/auth/AuthProvider";
import { ConfirmDialog } from "@/components/ResponsiveDialog";
import SpaceSettingsDialog from "@/components/spaces/SpaceSettingsDialog";
import { api, type PublicShare, type ThreadShare } from "@/lib/api";
import { copyText } from "@/lib/clipboard";
import { useNotes } from "@/lib/notes-context";
import { timeAgo } from "@/lib/time-ago";
import {
  Button,
  IconButton,
  SettingGroup,
  SettingItem,
  SettingsPage,
  StatusText,
  ToggleSetting,
  errorText,
  useIsMobileSettings,
  type Status,
} from "./ui";

/** Server build: every note with a public link in the user's spaces, and
 *  for admins optionally every share on the server — what is visible to
 *  the outside, with copy / open / end. */
export function SharingSettings() {
  const touch = useIsMobileSettings();
  const { user } = useAuth();
  const isAdmin = user.role === "admin";
  const { openNoteInVault } = useNotes();
  const [all, setAll] = useState(false);
  const [shares, setShares] = useState<PublicShare[] | null>(null);
  const [status, setStatus] = useState<Status | null>(null);
  const [stopping, setStopping] = useState<PublicShare | null>(null);

  const load = useCallback(async () => {
    try {
      setShares((await api.listShares(all)).shares);
    } catch (e) {
      setStatus({ tone: "error", text: errorText(e, "Couldn't load the shared notes") });
    }
  }, [all]);

  useEffect(() => {
    setShares(null);
    void load();
  }, [load]);

  const stop = async (s: PublicShare) => {
    setStatus(null);
    try {
      await api.stopShare(s.token);
      setStatus({ tone: "ok", text: `“${s.title || "Untitled"}” is no longer public.` });
    } catch (e) {
      setStatus({ tone: "error", text: errorText(e, "Couldn't end the share") });
    }
    await load();
  };

  const open = (s: PublicShare) => {
    window.dispatchEvent(new Event("nexote:close-settings"));
    void openNoteInVault(s.vaultId, s.noteId);
  };

  return (
    <SettingsPage title="Sharing">
      {status && (
        <p className="mt-4 px-1 text-sm">
          <StatusText status={status} />
        </p>
      )}

      {isAdmin && (
        <SettingGroup>
          <ToggleSetting
            name="All shares on this server"
            description="Also the notes other people shared, in spaces you aren't a member of. As an admin you can end any of them."
            checked={all}
            onChange={setAll}
          />
        </SettingGroup>
      )}

      <SettingGroup
        heading={all ? "Public notes on this server" : "Your public notes"}
        description="Notes anyone with the link can read. Share a note from its ⋯ menu › Share publicly…; ending a share here turns its link off at once."
      >
        {shares === null ? (
          <SettingItem name="Loading…" />
        ) : shares.length === 0 ? (
          <SettingItem name="No public notes" description={all ? "Nobody on this server shares a note right now." : "None of the notes in your spaces is shared."} />
        ) : (
          shares.map((s) => (
            <SettingItem
              key={s.token}
              leading={<Globe className="h-4 w-4 shrink-0 text-primary" aria-hidden />}
              name={s.title || "Untitled"}
              description={[
                [s.space, s.vault, s.folder].filter(Boolean).join(" › "),
                s.sharedAt ? `shared ${timeAgo(s.sharedAt)}${s.sharedBy ? ` by ${s.sharedBy}` : ""}` : "shared earlier",
              ].join(" · ")}
            >
              <CopyLink url={s.url} />
              <IconButton label="Open the public page" onClick={() => window.open(s.url, "_blank", "noopener,noreferrer")}>
                <ExternalLink className="h-4 w-4" />
              </IconButton>
              {s.canOpen && (
                <IconButton label="Open the note" onClick={() => open(s)}>
                  <FileText className="h-4 w-4" />
                </IconButton>
              )}
              {s.canStop && (
                <Button variant="danger" onClick={() => setStopping(s)}>
                  {touch ? "End" : "End share"}
                </Button>
              )}
            </SettingItem>
          ))
        )}
      </SettingGroup>

      <SharedTags touch={touch} />

      {stopping && (
        <ConfirmDialog
          touch={touch}
          title={`Stop sharing “${stopping.title || "Untitled"}”?`}
          message="The public link stops working right away. Sharing the note again later makes a new link."
          confirmLabel="End share"
          onConfirm={() => void stop(stopping)}
          onClose={() => setStopping(null)}
        />
      )}
    </SettingsPage>
  );
}

/** Threads shared by hashtag: the tags the user shares or is in, with the
 *  people, "Manage people" (the space's member list) and stop / leave. */
function SharedTags({ touch }: { touch: boolean }) {
  const [shares, setShares] = useState<ThreadShare[] | null>(null);
  const [status, setStatus] = useState<Status | null>(null);
  const [managing, setManaging] = useState<ThreadShare | null>(null);
  const [ending, setEnding] = useState<ThreadShare | null>(null);

  const load = useCallback(async () => {
    try {
      setShares((await api.listThreadShares()).shares);
    } catch (e) {
      setStatus({ tone: "error", text: errorText(e, "Couldn't load the shared tags") });
    }
  }, []);
  useEffect(() => {
    void load();
  }, [load]);

  const end = async (s: ThreadShare) => {
    setEnding(null);
    try {
      if (s.role === "owner") await api.deleteSpace(s.spaceId);
      else await api.leaveSpace(s.spaceId);
      setStatus({ tone: "ok", text: s.role === "owner" ? `#${s.tag} is no longer shared.` : `You left #${s.tag}.` });
      await load();
    } catch (e) {
      setStatus({ tone: "error", text: errorText(e, "Couldn't change the share") });
    }
  };

  return (
    <SettingGroup
      heading="Shared tags"
      description="Quick-notes threads shared by hashtag: everyone in a tag sees its threads, posts, comments and starts threads with it. Share a tag from a thread's ⋯ menu › Share by tag…; a thread that loses the tag goes back to the person sharing it."
    >
      {status && (
        <p className="px-1 py-2 text-sm">
          <StatusText status={status} />
        </p>
      )}
      {shares === null ? (
        <SettingItem name="Loading…" />
      ) : shares.length === 0 ? (
        <SettingItem name="No shared tags" description="You don't share a tag and nobody shares one with you." />
      ) : (
        shares.map((s) => {
          const others = s.members.filter((m) => m.role !== "owner").map((m) => m.displayName);
          return (
            <SettingItem
              key={s.spaceId}
              leading={<Hash className="h-4 w-4 shrink-0 text-primary" aria-hidden />}
              name={s.tag}
              description={
                s.role === "owner"
                  ? `You share it with ${others.join(", ") || "nobody yet"}`
                  : `Shared by ${s.owner}` + (others.length > 1 ? ` · with ${others.join(", ")}` : "")
              }
            >
              {s.role === "owner" && <Button onClick={() => setManaging(s)}>{touch ? "People" : "Manage people"}</Button>}
              <Button variant="danger" onClick={() => setEnding(s)}>
                {s.role === "owner" ? (touch ? "Stop" : "Stop sharing") : "Leave"}
              </Button>
            </SettingItem>
          );
        })
      )}
      {managing && (
        <SpaceSettingsDialog
          spaceId={managing.spaceId}
          platform={touch ? "mobile" : "desktop"}
          onClose={() => {
            setManaging(null);
            void load();
          }}
        />
      )}
      {ending && (
        <ConfirmDialog
          touch={touch}
          title={ending.role === "owner" ? `Stop sharing #${ending.tag}?` : `Leave #${ending.tag}?`}
          message={
            ending.role === "owner"
              ? "Every thread with the tag comes back to your own threads, including the ones others started; the others no longer see them. Nothing is deleted."
              : "You no longer see the tag's threads, including the ones you started there; they stay with the people still in it."
          }
          confirmLabel={ending.role === "owner" ? "Stop sharing" : "Leave"}
          onConfirm={() => void end(ending)}
          onClose={() => setEnding(null)}
        />
      )}
    </SettingGroup>
  );
}

function CopyLink({ url }: { url: string }) {
  const [done, setDone] = useState(false);
  return (
    <IconButton
      label={done ? "Copied" : "Copy link"}
      onClick={() =>
        void copyText(url).then(() => {
          setDone(true);
          window.setTimeout(() => setDone(false), 1500);
        })
      }
    >
      {done ? <Check className="h-4 w-4 text-green-600" /> : <Copy className="h-4 w-4" />}
    </IconButton>
  );
}
