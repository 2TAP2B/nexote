"use client";

import { Camera, Check, KeyRound, LogOut, Pencil, Plus, Server, Trash2, X } from "lucide-react";
import { useCallback, useEffect, useRef, useState } from "react";

import { useAuth } from "@/components/auth/AuthProvider";
import { UserAvatar } from "@/components/spaces/SpaceAvatar";
import { api, type AuthUser, type PasskeyInfo } from "@/lib/api";
import { useLocalSync } from "@/lib/local-sync";
import { squareImage } from "@/lib/avatar-image";
import { passkeyErrorMessage, registerPasskey } from "@/lib/webauthn";
import {
  ActionRow,
  IconButton,
  InfoItem,
  SettingGroup,
  SettingItem,
  SettingsPage,
  StatusText,
  TextInput,
  TextSetting,
  cx,
  errorText,
  useIsMobileSettings,
  type Status,
} from "./ui";

const dateFormat: Intl.DateTimeFormatOptions = { year: "numeric", month: "short", day: "numeric" };

/** The signed-in account: name, passkeys, sign out. In the Android app
 *  paired with a server it is that server account (through the engine's
 *  remote API): passkeys are added in the browser, and the connection is
 *  ended in Settings › Server instead of signing out. */
export function AccountSettings() {
  const { user: authUser, remote, logout, refresh: refreshAuth } = useAuth();
  const sync = useLocalSync().status;
  const [fetched, setFetched] = useState<AuthUser | null>(null);
  // Until the server answers, the connection status already knows the name.
  const remoteBase: AuthUser | null =
    remote && sync?.connected
      ? { ...authUser, id: sync.user.id, username: sync.user.username, displayName: sync.user.displayName, role: remote.role, avatar: undefined }
      : null;
  const user = remote ? (fetched ?? remoteBase ?? authUser) : authUser;
  const server = remote && sync?.connected ? serverHost(sync.server) : null;
  const [displayName, setDisplayName] = useState(user.displayName);
  const [nameStatus, setNameStatus] = useState<Status | null>(null);
  const [passkeys, setPasskeys] = useState<PasskeyInfo[] | null>(null);
  const [status, setStatus] = useState<Status | null>(null);
  const [adding, setAdding] = useState(false);
  const [renaming, setRenaming] = useState<{ id: string; name: string } | null>(null);
  const [signingOut, setSigningOut] = useState(false);
  const [pictureStatus, setPictureStatus] = useState<Status | null>(null);
  const [pictureBusy, setPictureBusy] = useState(false);
  const fileRef = useRef<HTMLInputElement>(null);

  const load = useCallback(async () => {
    try {
      const me = await api.me();
      setPasskeys(me.passkeys);
      setFetched(me.user);
    } catch (e) {
      setStatus({ tone: "error", text: errorText(e, "Couldn't load your account") });
    }
  }, []);

  // The name arrives (or changes) after the first render in the app.
  useEffect(() => setDisplayName(user.displayName), [user.displayName]);

  const refresh = async () => {
    await refreshAuth();
    if (remote) await load();
  };

  useEffect(() => {
    void load();
  }, [load]);

  const saveName = async () => {
    const name = displayName.trim();
    if (!name || name === user.displayName) {
      setDisplayName(user.displayName);
      return;
    }
    try {
      await api.updateMe({ displayName: name });
      await refresh();
      setNameStatus({ tone: "ok", text: "Saved" });
    } catch (e) {
      setNameStatus({ tone: "error", text: errorText(e, "Couldn't save the name") });
    }
  };

  const uploadPicture = async (file: File) => {
    setPictureBusy(true);
    setPictureStatus(null);
    try {
      await api.setAvatar(await squareImage(file));
      await refresh();
      setPictureStatus({ tone: "ok", text: "Saved" });
    } catch (e) {
      setPictureStatus({ tone: "error", text: errorText(e, "Couldn't save the picture") });
    } finally {
      setPictureBusy(false);
    }
  };

  const removePicture = async () => {
    setPictureBusy(true);
    setPictureStatus(null);
    try {
      await api.removeAvatar();
      await refresh();
    } catch (e) {
      setPictureStatus({ tone: "error", text: errorText(e, "Couldn't remove the picture") });
    } finally {
      setPictureBusy(false);
    }
  };

  const addPasskey = async () => {
    setAdding(true);
    setStatus(null);
    try {
      const added = await registerPasskey(api.addPasskeyBegin, api.addPasskeyFinish);
      setStatus({ tone: "ok", text: `Added “${added.name}”` });
      await load();
    } catch (e) {
      setStatus({ tone: "error", text: passkeyErrorMessage(e) });
    } finally {
      setAdding(false);
    }
  };

  const commitRename = async () => {
    if (!renaming) return;
    const { id, name } = renaming;
    setRenaming(null);
    if (!name.trim()) return;
    try {
      await api.renamePasskey(id, name.trim());
      await load();
    } catch (e) {
      setStatus({ tone: "error", text: errorText(e, "Couldn't rename the passkey") });
    }
  };

  const remove = async (p: PasskeyInfo) => {
    if (!window.confirm(`Remove the passkey “${p.name}”? You can't sign in with it anymore.`)) return;
    try {
      await api.removePasskey(p.id);
      await load();
    } catch (e) {
      setStatus({ tone: "error", text: errorText(e, "Couldn't remove the passkey") });
    }
  };

  const signOut = async () => {
    setSigningOut(true);
    try {
      await logout();
    } catch (e) {
      setStatus({ tone: "error", text: errorText(e, "Couldn't sign out") });
      setSigningOut(false);
    }
  };

  return (
    <SettingsPage title="Account">
      <input
        ref={fileRef}
        type="file"
        accept="image/*"
        className="hidden"
        onChange={(e) => {
          const file = e.target.files?.[0];
          e.target.value = "";
          if (file) void uploadPicture(file);
        }}
      />
      <ProfileHeader
        user={user}
        server={server}
        busy={pictureBusy}
        status={pictureStatus}
        onPick={() => fileRef.current?.click()}
        onRemove={user.avatar ? () => void removePicture() : undefined}
      />

      <SettingGroup heading="Profile">
        <TextSetting
          name="Display name"
          description={nameStatus ? <StatusText status={nameStatus} /> : "Shown to people you share spaces with."}
          value={displayName}
          onChange={(v) => {
            setDisplayName(v);
            setNameStatus(null);
          }}
          onCommit={() => void saveName()}
        />
        <InfoItem name="Username" value={`@${user.username}`} mono />
      </SettingGroup>

      <SettingGroup
        heading={passkeys ? `Passkeys · ${passkeys.length}` : "Passkeys"}
        description={
          status ? (
            <StatusText status={status} />
          ) : (
            "Sign in with Face ID, a fingerprint, Windows Hello or a security key. Add one per device, so losing one doesn't lock you out."
          )
        }
      >
        {passkeys === null ? (
          <SettingItem name="Loading…" />
        ) : (
          passkeys.map((p) =>
            renaming?.id === p.id ? (
              <SettingItem key={p.id} name={<KeyRound className="h-4 w-4 text-muted-foreground" />}>
                <TextInput
                  value={renaming.name}
                  onChange={(name) => setRenaming({ id: p.id, name })}
                  onCommit={() => void commitRename()}
                  onEscape={() => setRenaming(null)}
                  label="Passkey name"
                  autoFocus
                />
                <IconButton label="Save name" onMouseDown={(e) => e.preventDefault()} onClick={() => void commitRename()}>
                  <Check className="h-4 w-4" />
                </IconButton>
                <IconButton label="Cancel" onMouseDown={(e) => e.preventDefault()} onClick={() => setRenaming(null)}>
                  <X className="h-4 w-4" />
                </IconButton>
              </SettingItem>
            ) : (
              <SettingItem
                key={p.id}
                leading={
                  <span className="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg bg-primary/12 text-primary">
                    <KeyRound className="h-4 w-4" />
                  </span>
                }
                name={p.name}
                description={
                  p.lastUsedAt
                    ? `Last used ${new Date(p.lastUsedAt).toLocaleDateString(undefined, dateFormat)}`
                    : `Added ${new Date(p.createdAt).toLocaleDateString(undefined, dateFormat)}`
                }
              >
                <IconButton label="Rename" onClick={() => setRenaming({ id: p.id, name: p.name })}>
                  <Pencil className="h-4 w-4" />
                </IconButton>
                <IconButton
                  label={passkeys.length === 1 ? "Your only passkey can't be removed" : "Remove"}
                  danger
                  disabled={passkeys.length === 1}
                  onClick={() => void remove(p)}
                >
                  <Trash2 className="h-4 w-4" />
                </IconButton>
              </SettingItem>
            ),
          )
        )}
        {server ? (
          <SettingItem
            name="Add a passkey"
            description={`Passkeys belong to the server's website: add new ones in the browser at ${server}.`}
          />
        ) : (
          <ActionRow onClick={() => void addPasskey()} disabled={adding}>
            <Plus className="h-4 w-4" />
            {adding ? "Waiting for the passkey…" : "Add a passkey"}
          </ActionRow>
        )}
      </SettingGroup>

      {server ? (
        <>
          <SettingGroup>
            <ActionRow
              onClick={() => window.dispatchEvent(new CustomEvent("nexote:open-settings", { detail: "server" }))}
            >
              <Server className="h-4 w-4" />
              Server connection
            </ActionRow>
          </SettingGroup>
          <p className="mt-2 px-4 text-center text-xs leading-snug text-muted-foreground">
            Sync status, Sync now and Disconnect live in Settings › Server.
          </p>
        </>
      ) : (
        <>
          <SettingGroup>
            <ActionRow danger onClick={() => void signOut()} disabled={signingOut}>
              <LogOut className="h-4 w-4" />
              Sign out
            </ActionRow>
          </SettingGroup>
          <p className="mt-2 px-4 text-center text-xs leading-snug text-muted-foreground">
            Signing out also removes the notes cached on this device.
          </p>
        </>
      )}
    </SettingsPage>
  );
}

/** "https://notes.example.com" → "notes.example.com". */
function serverHost(url: string): string {
  try {
    return new URL(url).host;
  } catch {
    return url;
  }
}

/** The account at a glance: picture (tap to change), name, username, role. */
function ProfileHeader({
  user,
  server,
  busy,
  status,
  onPick,
  onRemove,
}: {
  user: AuthUser;
  /** The paired server's host, in the Android app. */
  server: string | null;
  busy: boolean;
  status: Status | null;
  onPick: () => void;
  onRemove?: () => void;
}) {
  const mobile = useIsMobileSettings();
  const admin = user.role === "admin";
  return (
    <section
      className={cx(
        "flex rounded-xl border border-border/70 bg-muted/40",
        mobile ? "mt-4 flex-col items-center px-4 pb-5 pt-6 text-center" : "mt-7 items-center gap-5 px-5 py-5",
      )}
    >
      <button
        type="button"
        onClick={onPick}
        disabled={busy}
        aria-label={user.avatar ? "Change picture" : "Upload a picture"}
        title={user.avatar ? "Change picture" : "Upload a picture"}
        className="relative shrink-0 rounded-full outline-none focus-visible:ring-2 focus-visible:ring-primary/40 disabled:opacity-60"
      >
        <UserAvatar name={user.displayName} userId={user.id} avatar={user.avatar} size={mobile ? 88 : 72} />
        <span className="absolute -bottom-0.5 -right-0.5 flex h-7 w-7 items-center justify-center rounded-full border-2 border-background bg-primary text-primary-foreground">
          <Camera className="h-3.5 w-3.5" />
        </span>
      </button>
      <div className={cx("min-w-0", mobile ? "mt-3" : "flex-1")}>
        <div className={cx("truncate font-semibold text-foreground", mobile ? "text-xl" : "text-lg")}>{user.displayName}</div>
        <div className={cx("mt-1 flex flex-wrap items-center gap-2 text-[13px] text-muted-foreground", mobile && "justify-center")}>
          <span className="font-mono">@{user.username}</span>
          <span
            className={cx(
              "rounded-full px-2 py-0.5 text-[11px] font-semibold",
              admin ? "bg-primary/15 text-primary" : "bg-muted text-muted-foreground",
            )}
            title={admin ? "Manages users, invites and server settings." : undefined}
          >
            {admin ? "Admin" : "Member"}
          </span>
        </div>
        {server && <div className="mt-1 truncate text-xs text-muted-foreground">Account on {server}</div>}
        <div className={cx("mt-2 text-xs", mobile && "px-2")}>
          {status ? (
            <StatusText status={status} />
          ) : onRemove ? (
            <button
              type="button"
              onClick={onRemove}
              disabled={busy}
              className="font-medium text-red-600 hover:underline disabled:opacity-50 dark:text-red-400"
            >
              Remove picture
            </button>
          ) : (
            <span className="text-muted-foreground">
              {mobile ? "Tap" : "Click"} the picture to add one. Others see it next to your name.
            </span>
          )}
        </div>
      </div>
    </section>
  );
}
