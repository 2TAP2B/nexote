// API client for the Nexote Go backend. All note/bookmark/folder routes are
// scoped under a vault ID; vaults belong to spaces. Every route except
// /api/auth/* needs a login session (an HttpOnly cookie). During development
// the requests are proxied to http://localhost:8080 via next.config.mjs
// rewrites.

import { isAndroidApp } from "./app-info";

export type NoteMeta = {
  id: string;
  title: string;
  path: string;
  createdAt: string;
  updatedAt: string;
  tags?: string[];
  snippet?: string;
  type?: string;
  artist?: string;
  year?: number;
  genre?: string;
  wantlist?: boolean;
  cover?: string;
  icon?: string;
  /** Label color in the tree ("red" | "orange" | …, see FOLDER_LABEL_COLORS). */
  color?: string;
  collection?: string;
  fields?: Record<string, string>;
  /** Threads: pinned to the top, priority 1 (highest) … 5, status "done" = solved. */
  pinned?: boolean;
  priority?: number;
  status?: string;
  /** Token of the public read-only link (/pub/<share>) when the note is shared. */
  share?: string;
};

export type Note = NoteMeta & {
  body: string;
  /** Set right after a save that moved the note to another vault (a
   *  thread entering or leaving a shared tag): it lives there now. */
  movedTo?: string;
};

/** A shared tag (threads shared by hashtag) the user is in. */
export type ThreadShare = {
  spaceId: string;
  /** Where the tag's threads live. */
  vaultId: string;
  tag: string;
  role: SpaceRole;
  owner: string;
  members: SpaceMember[];
  /** Create only: how many of your threads joined. */
  moved?: number;
};

export type NoteInput = {
  title?: string;
  body?: string;
  path?: string | null;
  type?: string | null;
  artist?: string | null;
  year?: number | null;
  genre?: string | null;
  wantlist?: boolean | null;
  cover?: string | null;
  icon?: string | null;
  /** "" clears it. */
  color?: string | null;
  collection?: string | null;
  fields?: Record<string, string> | null;
  pinned?: boolean;
  /** 0 clears it. */
  priority?: number;
  /** "" clears it. */
  status?: string;
  /** The note's updatedAt the change is based on: the server answers 409
   *  instead of overwriting a newer version. */
  expectedUpdatedAt?: string;
};

export type CollectionFieldType = "text" | "number" | "boolean" | "date";

export type CollectionField = {
  key: string;
  label: string;
  type: CollectionFieldType;
};

export type CollectionMeta = {
  id: string;
  name: string;
  icon?: string;
  pinned: boolean;
  fields: CollectionField[];
  builtIn?: boolean;
  hidden?: boolean;
};

export type FolderMeta = {
  path: string;
  name: string;
  /** Finder-style color label, e.g. "red" | "orange" | "yellow" | "green" | "blue" | "purple". */
  label?: string;
  /** Icon name (lib/icons.ts); none = the folder icon. */
  icon?: string;
};

// The six macOS label colors for folders and notes (icon and color picker).
export const FOLDER_LABEL_COLORS = [
  "red",
  "orange",
  "yellow",
  "green",
  "blue",
  "purple",
  "gray",
] as const;
export type FolderLabelColor = (typeof FOLDER_LABEL_COLORS)[number];

export const FOLDER_LABEL_HEX: Record<string, string> = {
  red: "#ff5f57",
  orange: "#ff9f43",
  yellow: "#febc2e",
  green: "#28c840",
  blue: "#0a84ff",
  purple: "#a259f7",
  gray: "#8e8e93",
};

export type ListResult = {
  notes: NoteMeta[];
  folders: FolderMeta[];
};

// A member's role in a space: owners manage members and delete vaults,
// editors change content, viewers only read.
export type SpaceRole = "owner" | "editor" | "viewer";

export type VaultMeta = {
  id: string;
  name: string;
  icon?: string;
  type?: string;
  spaceId: string;
  /** The logged-in user's role in the vault's space. */
  role: SpaceRole;
  /** Folder on the server; only sent to admins. */
  path?: string;
};

/** A space as the logged-in user sees it. Private = only its owner. */
export type SpaceInfo = {
  id: string;
  name: string;
  icon?: string;
  role: SpaceRole;
  memberCount: number;
  createdAt: string;
  /** Android app only: the device's copy of a space this owner shared with
   *  the paired account (vaults come from the server). */
  sharedBy?: string;
};

export type SpaceMember = {
  userId: string;
  username: string;
  displayName: string;
  /** Profile picture version, absent without one (see avatarUrl). */
  avatar?: string;
  role: SpaceRole;
  addedAt: string;
};

export type UserRole = "admin" | "member";

export type AuthUser = {
  id: string;
  username: string;
  displayName: string;
  role: UserRole;
  /** Profile picture version, absent without one (see avatarUrl). */
  avatar?: string;
};

export type AuthStatus = {
  /** No account exists yet: show first-time setup (creates the admin). */
  setupRequired: boolean;
  user: AuthUser | null;
  /** NEXOTE_PUBLIC_URL's origin; passkeys only work when opened there. */
  origin: string;
  /** The Android app's on-device engine: one account, always signed in, no
   *  login, invites, passkeys or anything else that needs a server. */
  local: boolean;
  /** Base of public share links (NEXOTE_SHARE_URL, else the origin); "" in
   *  local mode and from older servers. */
  shareUrl: string;
};

export const isAuthUser = (v: unknown): v is AuthUser =>
  typeof v === "object" &&
  v !== null &&
  "id" in v &&
  typeof v.id === "string" &&
  "username" in v &&
  typeof v.username === "string" &&
  "displayName" in v &&
  typeof v.displayName === "string" &&
  "role" in v &&
  (v.role === "admin" || v.role === "member");

/** Reads `GET /api/auth/status`. Servers without local mode omit `local`. */
export function parseAuthStatus(data: unknown): AuthStatus | null {
  if (typeof data !== "object" || data === null) return null;
  const user = "user" in data ? data.user : null;
  if (user !== null && user !== undefined && !isAuthUser(user)) return null;
  return {
    setupRequired: "setupRequired" in data && data.setupRequired === true,
    user: user ?? null,
    origin: "origin" in data && typeof data.origin === "string" ? data.origin : "",
    local: "local" in data && data.local === true,
    shareUrl: "shareUrl" in data && typeof data.shareUrl === "string" ? data.shareUrl : "",
  };
}

/** Server half of a passkey prompt: pass `options` to lib/webauthn. */
export type CeremonyStart = { ceremonyId: string; options: unknown };

/** Browser's answer to a passkey prompt (credential as JSON). */
export type CeremonyFinish = { ceremonyId: string; credential: unknown; name?: string };

export type PasskeyInfo = {
  id: string;
  name: string;
  createdAt: string;
  lastUsedAt?: string;
};

/** Another account, as listed to pick space members. */
export type DirectoryUser = { id: string; username: string; displayName: string; avatar?: string };

// The Android app paired with a server manages people there: account and
// member requests go through its engine (/api/local/remote/…, which adds the
// device token) instead of to the local engine. AuthGate switches it.
let remoteAccounts = false;

/** Sends account and member requests to the paired server (Android app). */
export function setRemoteAccounts(on: boolean): void {
  remoteAccounts = on;
}

const accountPath = (path: string) => (remoteAccounts ? `/api/local/remote/${path.slice("/api/".length)}` : path);

/** URL of a user's profile picture; the version makes each upload a new URL. */
export function avatarUrl(userId: string, version: string): string {
  return accountPath(`/api/users/${encodeURIComponent(userId)}/avatar?v=${encodeURIComponent(version)}`);
}

export type AdminUser = AuthUser & {
  disabled: boolean;
  createdAt: string;
  lastSeenAt?: string;
  /** Number of registered passkeys. */
  passkeys: number;
};

export type AdminInvite = {
  id: string;
  kind: "signup" | "recovery";
  role?: UserRole;
  /** Recovery: display name of the account getting a passkey. */
  user?: string;
  createdBy?: string;
  createdAt: string;
  expiresAt: string;
  usedAt?: string;
  usedBy?: string;
  status: "pending" | "used" | "expired";
};

/** What an invite or recovery link does, shown before redeeming it. */
export type InviteInfo = {
  kind: "signup" | "recovery";
  role?: UserRole;
  invitedBy?: string;
  expiresAt: string;
  /** Recovery links: the account getting a new passkey. */
  username?: string;
  displayName?: string;
};

/** A one-time code that pairs the Android app with this server (10 minutes,
 *  single use). `link` is `<origin>/pair#<code>`, what the QR code shows. */
export type PairingCode = { code: string; link: string; expiresAt: string };

/** A phone paired with the account; its token may only call the sync API. */
export type PairedDevice = {
  id: string;
  name: string;
  platform: string;
  createdAt: string;
  /** Absent until the device first used its token. */
  lastSeenAt?: string;
  /** Absent until the device's first completed sync. */
  lastSyncAt?: string;
};

/** The Android app's link to a server (`GET /api/local/sync` on its engine).
 *  `revoked`: the server no longer accepts the token (device removed there).
 *  `pending`: local changes not yet sent; `lastConflicts`: notes the last sync
 *  found edited on both sides (the phone's version kept as a copy). */
export type LocalSyncStatus =
  | { connected: false }
  | {
      connected: true;
      server: string;
      /** The paired server account (id and role: "admin"/"member", "" from older engines). */
      user: { id: string; username: string; displayName: string; role: string };
      device: { id: string; name: string };
      revoked: boolean;
      syncing: boolean;
      lastSyncAt?: string;
      lastError?: string;
      lastConflicts: number;
      pending: number;
      /** The server's base for public share links ("" from older servers). */
      shareUrl: string;
    };

const isObject = (v: unknown): v is Record<string, unknown> => typeof v === "object" && v !== null;
const isString = (v: unknown): v is string => typeof v === "string";
const count = (v: unknown) => (typeof v === "number" && Number.isFinite(v) && v > 0 ? Math.floor(v) : 0);
// A timestamp, or undefined for "never" (missing, "" or Go's zero time).
const time = (v: unknown) => (isString(v) && v && !v.startsWith("0001-") ? v : undefined);

function parsePairingCode(data: unknown): PairingCode | null {
  if (!isObject(data) || !isString(data.code) || !isString(data.link) || !isString(data.expiresAt)) return null;
  return { code: data.code, link: data.link, expiresAt: data.expiresAt };
}

function parseDevices(data: unknown): PairedDevice[] | null {
  if (!isObject(data) || !Array.isArray(data.devices)) return null;
  const devices: PairedDevice[] = [];
  for (const d of data.devices) {
    if (!isObject(d) || !isString(d.id) || !isString(d.name) || !isString(d.createdAt)) return null;
    devices.push({
      id: d.id,
      name: d.name,
      platform: isString(d.platform) ? d.platform : "",
      createdAt: d.createdAt,
      lastSeenAt: time(d.lastSeenAt),
      lastSyncAt: time(d.lastSyncAt),
    });
  }
  return devices;
}

function parseLocalSync(data: unknown): LocalSyncStatus | null {
  if (!isObject(data)) return null;
  if (data.connected !== true) return data.connected === false ? { connected: false } : null;
  const { server, user, device } = data;
  if (!isString(server) || !isObject(user) || !isObject(device)) return null;
  if (!isString(user.username) || !isString(device.id) || !isString(device.name)) return null;
  return {
    connected: true,
    server,
    user: {
      id: isString(user.id) ? user.id : "",
      username: user.username,
      displayName: isString(user.displayName) ? user.displayName : user.username,
      role: isString(user.role) ? user.role : "",
    },
    device: { id: device.id, name: device.name },
    revoked: data.revoked === true,
    syncing: data.syncing === true,
    lastSyncAt: time(data.lastSyncAt),
    lastError: isString(data.lastError) && data.lastError ? data.lastError : undefined,
    lastConflicts: count(data.lastConflicts),
    pending: count(data.pending),
    shareUrl: isString(data.shareUrl) ? data.shareUrl : "",
  };
}

// Answers that don't match the contract (an old engine or server) surface
// as an error instead of half-rendered pages.
function parsed<T>(value: T | null, what: string): T {
  if (value === null) throw new ApiError(200, `Unexpected answer from ${what}`);
  return value;
}

// The auto-created system vault that holds collection folders. Hidden from
// every user-facing vault list (tree, move dialog, palette, settings); the
// Collections sidebar view/galleries still read its data. Name-comparison
// fallback covers vaults registered before the backend type field existed.
export function isCollectionsVault(v: Pick<VaultMeta, "name" | "type">): boolean {
  return v.type === "collections" || v.name === "Collections";
}

export type TagCount = {
  name: string;
  count: number;
};

// A note linking to another with a [[wikilink]] (GET /api/backlinks):
// `context` is the line of its first link as plain text.
export type Backlink = {
  vaultId: string; // "journal" for the user's journal
  noteId: string;
  title: string;
  path: string;
  context: string;
};

/** A task's optional details (Dataview inline fields in its line); absent = not set. */
export type TaskFields = {
  /** YYYY-MM-DD: the task stays out of the open lists until then. */
  start?: string;
  due?: string;
  priority?: TaskPriority;
  /** YYYY-MM-DD HH:MM, local time. */
  reminder?: string;
  /** "every week", "every 2 days", … */
  repeat?: string;
};

export type TaskPriority = "highest" | "high" | "medium" | "low" | "lowest";

export type TaskItem = TaskFields & {
  vaultId: string;
  vaultName: string;
  noteId: string;
  noteTitle: string;
  /** The task without its fields. */
  text: string;
  /** The whole text after the checkbox, as in the note: identifies the line. */
  raw: string;
  checked: boolean;
  line: number;
  createdAt: string;
  updatedAt: string;
};

export type ImageNote = {
  noteId: string;
  title: string;
};

export type HistoryVersion = {
  timestamp: string;
  snippet: string;
};

/** A deleted note in a vault's trash (`GET /api/vaults/{id}/trash`). */
export type TrashEntry = {
  id: string;
  title: string;
  /** The folder it was deleted from ("" = vault root). */
  path: string;
  deletedAt: string;
  snippet: string;
};

/** Server-wide trash retention; 0 keeps trashed notes until deleted by hand. */
export type TrashSettings = { retentionDays: number };

// The last retention the server reported, so delete confirmations can name
// it without a request of their own (NotesProvider loads it at start).
let trashRetentionDays = 30;
const rememberTrashSettings = (s: TrashSettings): TrashSettings => {
  trashRetentionDays = s.retentionDays;
  return s;
};

/** What a delete confirmation says about the trash. */
export function trashNotice(days = trashRetentionDays): string {
  if (days <= 0) return "It moves to the trash, where you can restore it.";
  return `It moves to the trash, where you can restore it for ${days} ${days === 1 ? "day" : "days"}.`;
}

export type ImageMeta = {
  name: string;
  path: string;
  url: string;
  size: number;
  updatedAt: string;
  usedBy?: ImageNote[];
};

export type GitConfig = {
  enabled: boolean;
  remote: string;
  branch: string;
  authorName: string;
  authorEmail: string;
  includeImages: boolean;
  autoPush: boolean;
  /** Commit+push every N minutes (0 = off). */
  autoSyncMinutes?: number;
  /** Credentials stored in git.json (0600) so background sync can auth. */
  username?: string;
  password?: string;
};

export type GitStatusInfo = {
  enabled: boolean;
  hasRepo: boolean;
  clean: boolean;
  ahead: number;
  behind: number;
  branch: string;
  remote: string;
  dirtyFiles: number;
};

export type GitCommitLogEntry = {
  hash: string;
  message: string;
  author: string;
  when: string;
};

export type SearchHit = {
  id: string;
  title: string;
  path?: string;
  updatedAt: string;
  /** "title" or "content" */
  match: string;
  snippet?: string;
  vaultId: string;
  vaultName: string;
};

/** A note id like the server's (16 base64url characters). */
export function newNoteId(): string {
  const bytes = crypto.getRandomValues(new Uint8Array(12));
  return btoa(String.fromCharCode(...bytes)).replace(/\+/g, "-").replace(/\//g, "_");
}

export class ApiError extends Error {
  status: number;
  constructor(status: number, message: string) {
    super(message);
    this.status = status;
    this.name = "ApiError";
  }
}

/** Fired on window when a request comes back 401 (session gone): the app
 *  returns to the login screen. */
export const AUTH_REQUIRED_EVENT = "nexote:auth-required";

// Turns a failed response into an ApiError carrying the server's message,
// and announces lost sessions (except from the login routes themselves).
async function failure(res: Response, path: string): Promise<ApiError> {
  let message = res.statusText;
  try {
    const body: unknown = await res.json();
    if (body && typeof body === "object" && "error" in body && typeof body.error === "string") {
      message = body.error;
    }
  } catch {
    // ignore json parse errors
  }
  if (res.status === 401 && !path.startsWith("/api/auth/") && typeof window !== "undefined") {
    window.dispatchEvent(new Event(AUTH_REQUIRED_EVENT));
  }
  return new ApiError(res.status, message);
}

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  // A change makes every listing started before it stale (see api.list).
  if (init?.method && init.method !== "GET") listsGeneration++;
  if (init === undefined) recordStartRead(path);
  const early = init === undefined ? await takePrefetched(path) : null;
  const res =
    early ??
    (await fetch(path, {
      headers: { "Content-Type": "application/json" },
      ...init,
    }));
  if (!res.ok) throw await failure(res, path);
  if (res.status === 204) return undefined as T;
  return (await res.json()) as T;
}

const json = (method: string, body?: unknown): RequestInit => ({
  method,
  ...(body !== undefined ? { body: JSON.stringify(body) } : {}),
});

const vaultBase = (vaultId: string) => `/api/vaults/${vaultId}`;

/** An API token of the signed-in user (for MCP clients). */
export type ApiToken = { id: string; name: string; createdAt: string; lastUsedAt?: string };

/** A public share as Settings › Sharing lists it. */
export type PublicShare = {
  token: string;
  url: string;
  noteId: string;
  title: string;
  vaultId: string;
  vault: string;
  space: string;
  folder: string;
  updatedAt: string;
  sharedAt?: string;
  /** Display name of who turned it on; absent for older shares. */
  sharedBy?: string;
  canStop: boolean;
  canOpen: boolean;
};

/** Note listings in flight, by vault id, and the generation they started
 *  in (see `api.list`). */
const listsInFlight = new Map<string, { gen: number; result: Promise<ListResult> }>();
let listsGeneration = 0;

// --- Start-up prefetch (Android app) ---
// A start is a chain of round trips: the sign-in check, then spaces and
// vaults, then the notes, then tags and bookmarks, each waiting until the
// page has handled the one before. The app remembers which reads its last
// start made (the first few seconds) and sends all of them at once as soon
// as this module runs; each read then takes its prefetched answer, once,
// and only while nothing was written. A path this start doesn't need costs
// one cheap request to the engine on the phone.
const START_READS_KEY = "nexote:start-reads";
const START_WINDOW_MS = 6000;
// Up to the engine's batch limit (engine/batch.go maxBatchPaths).
const MAX_START_READS = 200;
const startReads: string[] = [];
let startReadsOpen = false;
// Until the window closes or something is written, every read of a path
// takes its prefetched answer (the start reads some paths twice).
const prefetched = new Map<string, Promise<BatchResult | null>>();
const prefetchGeneration = listsGeneration;

function recordStartRead(path: string) {
  if (startReadsOpen && !startReads.includes(path) && startReads.length < MAX_START_READS) startReads.push(path);
}

/** The start is done (the page shows its data): what was read so far is
 *  what the next start prefetches; later reads (background tabs, …) aren't. */
export function endStartReads(): void {
  if (!startReadsOpen) return;
  startReadsOpen = false;
  try {
    localStorage.setItem(START_READS_KEY, JSON.stringify(startReads));
  } catch {
    // storage full or off: the next start just doesn't prefetch
  }
}

async function takePrefetched(path: string): Promise<Response | null> {
  const early = prefetched.get(path);
  if (!early || listsGeneration !== prefetchGeneration) return null;
  const hit = await early;
  if (!hit || hit.status === 400) return null;
  const empty = hit.status === 204 || hit.status === 304;
  return new Response(empty ? null : hit.body, { status: hit.status, headers: { "Content-Type": "application/json" } });
}

type BatchResult = { path: string; status: number; body: string };

if (isAndroidApp && typeof window !== "undefined") {
  startReadsOpen = true;
  try {
    const saved: unknown = JSON.parse(localStorage.getItem(START_READS_KEY) ?? "[]");
    const paths = Array.isArray(saved)
      ? saved.filter((p): p is string => typeof p === "string" && p.startsWith("/api/") && !p.startsWith("/api/events"))
      : [];
    if (paths.length > 0) {
      // One request for all of them (the engine's /api/local/batch): one by
      // one they would queue behind the WebView's six connections per host.
      // The page's <head> sent it already (app/layout.tsx), while the app's
      // scripts loaded; this module only arrives after them.
      const early: unknown = Reflect.get(window, "__nexoteStartBatch");
      const answer: Promise<unknown> =
        early instanceof Promise
          ? early
          : fetch("/api/local/batch", {
              method: "POST",
              headers: { "Content-Type": "application/json" },
              body: JSON.stringify({ paths }),
            }).then((res) => (res.ok ? res.json() : null));
      const batch: Promise<Map<string, BatchResult> | null> = answer
        .then((out) => {
          const results: unknown = out && typeof out === "object" ? Reflect.get(out, "results") : null;
          return Array.isArray(results) ? new Map((results as BatchResult[]).map((r) => [r.path, r])) : null;
        })
        .catch(() => null);
      for (const path of paths) prefetched.set(path, batch.then((results) => results?.get(path) ?? null));
    }
  } catch {
    // no list yet, or an unreadable one: this start records a new one
  }
  // Unused answers go; a start that never got ready still saves its list.
  window.setTimeout(() => {
    prefetched.clear();
    endStartReads();
  }, START_WINDOW_MS);
}

export const api = {
  // --- Vaults ---
  listVaults: () =>
    request<{ vaults: VaultMeta[] }>("/api/vaults"),
  createVault: (name: string, spaceId: string, icon?: string) =>
    request<VaultMeta>("/api/vaults", {
      method: "POST",
      body: JSON.stringify({ name, icon, spaceId }),
    }),
  renameVault: (id: string, name: string) =>
    request<VaultMeta>(`/api/vaults/${id}`, {
      method: "PUT",
      body: JSON.stringify({ name }),
    }),
  setVaultIcon: (id: string, icon: string) =>
    request<VaultMeta>(`/api/vaults/${id}`, {
      method: "PATCH",
      body: JSON.stringify({ icon }),
    }),
  deleteVault: (id: string) =>
    request<void>(`/api/vaults/${id}`, { method: "DELETE" }),

  // --- Collections (one set per space) ---
  listCollections: (spaceId: string) =>
    request<{ collections: CollectionMeta[] }>(`/api/collections?${new URLSearchParams({ space: spaceId })}`),
  createCollection: (
    spaceId: string,
    input: {
      name: string;
      icon?: string;
      fields: CollectionField[];
    },
  ) =>
    request<CollectionMeta>(`/api/collections?${new URLSearchParams({ space: spaceId })}`, {
      method: "POST",
      body: JSON.stringify(input),
    }),
  updateCollection: (
    spaceId: string,
    id: string,
    input: { name?: string; icon?: string; fields?: CollectionField[] },
  ) =>
    request<CollectionMeta>(`/api/collections/${id}?${new URLSearchParams({ space: spaceId })}`, {
      method: "PUT",
      body: JSON.stringify(input),
    }),
  setCollectionPinned: (spaceId: string, id: string, pinned: boolean) =>
    request<CollectionMeta>(`/api/collections/${id}/pin?${new URLSearchParams({ space: spaceId })}`, {
      method: "PATCH",
      body: JSON.stringify({ pinned }),
    }),
  setCollectionHidden: (spaceId: string, id: string, hidden: boolean) =>
    request<CollectionMeta>(`/api/collections/${id}/hidden?${new URLSearchParams({ space: spaceId })}`, {
      method: "PATCH",
      body: JSON.stringify({ hidden }),
    }),
  deleteCollection: (spaceId: string, id: string) =>
    request<void>(`/api/collections/${id}?${new URLSearchParams({ space: spaceId })}`, { method: "DELETE" }),

  // --- Notes (vault-scoped) ---
  // A call for a vault while a listing of it is in flight shares it — at
  // start the all-vault load and the active vault's refresh ask at once,
  // and every listing walks the vault on the server — unless something
  // changed since that listing started: a write request from here, or a
  // change event from the server (`listsStale`). Callers get their own
  // copy of the arrays (some sort them in place).
  list: (vaultId: string) => {
    let pending = listsInFlight.get(vaultId);
    if (!pending || pending.gen !== listsGeneration) {
      const entry = {
        gen: listsGeneration,
        result: request<ListResult>(`${vaultBase(vaultId)}/notes`).finally(() => {
          if (listsInFlight.get(vaultId) === entry) listsInFlight.delete(vaultId);
        }),
      };
      listsInFlight.set(vaultId, entry);
      pending = entry;
    }
    return pending.result.then((r) => ({ ...r, notes: [...(r.notes ?? [])], folders: [...(r.folders ?? [])] }));
  },
  /** The server reported a change: listings in flight may predate it. */
  listsStale: () => {
    listsGeneration++;
  },
  // Search: over the user's vaults (one space when spaceId is given) + their
  // journal (title & content; ranked).
  search: (q: string, spaceId?: string) => {
    const qs = new URLSearchParams({ q, ...(spaceId ? { space: spaceId } : {}) }).toString();
    return request<{ results: SearchHit[] }>(`/api/search?${qs}`);
  },
  get: (vaultId: string, id: string) =>
    request<Note>(`${vaultBase(vaultId)}/notes/${id}`),
  // Journal (vault-independent) — always available. Opens-or-creates the note
  // for date (local YYYY-MM-DD), past and future days included. heading names
  // a created note's first heading in the client's date format (only used at
  // creation; the title stays the date).
  journalDaily: (date: string, heading?: string) => {
    const q = new URLSearchParams({ date });
    if (heading) q.set("heading", heading);
    return request<Note>(`/api/journal/daily?${q}`);
  },
  journalList: () =>
    request<ListResult>("/api/journal/notes"),
  journalGet: (id: string) =>
    request<Note>(`/api/journal/notes/${id}`),
  journalUpdate: (
    id: string,
    input: { title?: string; body?: string; icon?: string | null; color?: string | null; pinned?: boolean },
  ) =>
    request<Note>(`/api/journal/notes/${id}`, {
      method: "PUT",
      body: JSON.stringify(input),
    }),
  journalDelete: (id: string) =>
    request<void>(`/api/journal/notes/${id}`, {
      method: "DELETE",
    }),
  // The id is chosen here so a note created offline keeps it after the sync
  // (later edits address it; a replayed create is recognized, not doubled).
  create: (vaultId: string, input: NoteInput) =>
    request<Note>(`${vaultBase(vaultId)}/notes`, {
      method: "POST",
      body: JSON.stringify({ id: newNoteId(), ...input }),
    }),
  copy: (vaultId: string, id: string) =>
    request<Note>(`${vaultBase(vaultId)}/notes/copy`, {
      method: "POST",
      body: JSON.stringify({ id }),
    }),
  move: (srcVaultId: string, id: string, dstVaultId: string, dstPath?: string) =>
    request<Note>(`${vaultBase(srcVaultId)}/notes/move`, {
      method: "POST",
      body: JSON.stringify({ id, dstVaultId, ...(dstPath !== undefined ? { dstPath } : {}) }),
    }),
  update: (vaultId: string, id: string, input: NoteInput) =>
    request<Note>(`${vaultBase(vaultId)}/notes/${id}`, {
      method: "PUT",
      body: JSON.stringify(input),
    }),
  remove: (vaultId: string, id: string) =>
    request<void>(`${vaultBase(vaultId)}/notes/${id}`, {
      method: "DELETE",
    }),
  /** "I'm editing this note": others with the vault open see it for a moment. */
  presence: (vaultId: string, id: string) =>
    request<void>(`${vaultBase(vaultId)}/notes/${id}/presence`, { method: "POST" }),

  // --- Note history (vault-scoped) ---
  listHistory: (vaultId: string, id: string) =>
    request<{ versions: HistoryVersion[] }>(
      `${vaultBase(vaultId)}/notes/${id}/history`,
    ),
  getHistoryVersion: (vaultId: string, id: string, ts: string) =>
    request<Note>(`${vaultBase(vaultId)}/notes/${id}/history/${ts}`),
  restoreHistoryVersion: (vaultId: string, id: string, ts: string) =>
    request<Note>(`${vaultBase(vaultId)}/notes/${id}/history/${ts}/restore`, {
      method: "POST",
    }),

  // --- Journal note history (vault-independent) ---
  journalListHistory: (id: string) =>
    request<{ versions: HistoryVersion[] }>(`/api/journal/notes/${id}/history`),
  journalGetHistoryVersion: (id: string, ts: string) =>
    request<Note>(`/api/journal/notes/${id}/history/${ts}`),
  journalRestoreHistoryVersion: (id: string, ts: string) =>
    request<Note>(`/api/journal/notes/${id}/history/${ts}/restore`, {
      method: "POST",
    }),

  // --- Trash (vault-scoped; "journal"/"home" = your own) ---
  listTrash: (vaultId: string) =>
    request<{ notes: TrashEntry[] }>(`${vaultBase(vaultId)}/trash`),
  restoreTrash: (vaultId: string, id: string) =>
    request<Note>(`${vaultBase(vaultId)}/trash/${encodeURIComponent(id)}/restore`, { method: "POST" }),
  purgeTrash: (vaultId: string, id: string) =>
    request<void>(`${vaultBase(vaultId)}/trash/${encodeURIComponent(id)}`, { method: "DELETE" }),
  emptyTrash: (vaultId: string) =>
    request<void>(`${vaultBase(vaultId)}/trash`, { method: "DELETE" }),
  getTrashSettings: () =>
    request<TrashSettings>("/api/trash/settings").then(rememberTrashSettings),
  setTrashSettings: (retentionDays: number) =>
    request<TrashSettings>("/api/trash/settings", json("PUT", { retentionDays })).then(rememberTrashSettings),
  /** trashNotice() for files that only import `api`. */
  trashNotice: () => trashNotice(),

  // --- Folders (vault-scoped) ---
  createFolder: (vaultId: string, path: string) =>
    request<{ path: string }>(`${vaultBase(vaultId)}/folders`, {
      method: "POST",
      body: JSON.stringify({ path }),
    }),
  renameFolder: (vaultId: string, oldPath: string, newPath: string) =>
    request<{ path: string }>(`${vaultBase(vaultId)}/folders/${oldPath}`, {
      method: "PUT",
      body: JSON.stringify({ newPath }),
    }),
  setFolderLabel: (vaultId: string, path: string, color: string) =>
    request<void>(`${vaultBase(vaultId)}/folders/label`, {
      method: "PUT",
      body: JSON.stringify({ path, color }),
    }),
  /** "" clears the icon. Same route as the label: the server sets what's sent. */
  setFolderIcon: (vaultId: string, path: string, icon: string) =>
    request<void>(`${vaultBase(vaultId)}/folders/label`, {
      method: "PUT",
      body: JSON.stringify({ path, icon }),
    }),
  removeFolder: (vaultId: string, path: string) =>
    request<void>(`${vaultBase(vaultId)}/folders/${path}`, {
      method: "DELETE",
    }),

  // --- Bookmarks (vault-scoped) ---
  listBookmarks: (vaultId: string) =>
    request<{ bookmarks: string[] }>(`${vaultBase(vaultId)}/bookmarks`),
  addBookmark: (vaultId: string, id: string) =>
    request<void>(`${vaultBase(vaultId)}/bookmarks`, {
      method: "POST",
      body: JSON.stringify({ id }),
    }),
  removeBookmark: (vaultId: string, id: string) =>
    request<void>(`${vaultBase(vaultId)}/bookmarks/${id}`, {
      method: "DELETE",
    }),

  // --- Shortcuts (vault-scoped) ---
  listShortcuts: (vaultId: string) =>
    request<{ shortcuts: string[] }>(`${vaultBase(vaultId)}/shortcuts`),
  addShortcut: (vaultId: string, id: string) =>
    request<void>(`${vaultBase(vaultId)}/shortcuts`, {
      method: "POST",
      body: JSON.stringify({ id }),
    }),
  removeShortcut: (vaultId: string, id: string) =>
    request<void>(`${vaultBase(vaultId)}/shortcuts/${id}`, {
      method: "DELETE",
    }),

  // --- Tags (vault-scoped) ---
  listTags: (vaultId: string) =>
    request<{ tags: TagCount[] }>(`${vaultBase(vaultId)}/tags`),
  removeTag: (vaultId: string, id: string, tag: string) =>
    request<Note>(`${vaultBase(vaultId)}/notes/${id}/tags/${encodeURIComponent(tag)}`, {
      method: "DELETE",
    }),
  renameTag: (vaultId: string, from: string, to: string) =>
    request<{ renamed: number }>(`${vaultBase(vaultId)}/tags/rename`, {
      method: "POST",
      body: JSON.stringify({ from, to }),
    }),
  deleteTag: (vaultId: string, tag: string) =>
    request<{ removed: number }>(`${vaultBase(vaultId)}/tags/${encodeURIComponent(tag)}`, {
      method: "DELETE",
    }),

  // Notes linking to `title`, across every vault the user can see + journal.
  backlinks: (title: string) =>
    request<{ backlinks: Backlink[] | null }>(`/api/backlinks?${new URLSearchParams({ title })}`),

  // --- Tasks (vault-independent: the user's vaults, one space when given, + journal) ---
  listTasks: (spaceId?: string) =>
    request<{ tasks: TaskItem[] }>(`/api/tasks${spaceId ? `?${new URLSearchParams({ space: spaceId })}` : ""}`),
  // Ticking a recurring task adds its next copy; `today` (local) dates one
  // without dates. A note edited since → 409 (the task is looked up by `raw`).
  toggleTask: (task: Pick<TaskItem, "vaultId" | "noteId" | "line" | "raw">, checked: boolean, today: string) =>
    request<Note>("/api/tasks", {
      method: "PUT",
      body: JSON.stringify({ vaultId: task.vaultId, noteId: task.noteId, line: task.line, raw: task.raw, checked, today }),
    }),
  updateTask: (task: Pick<TaskItem, "vaultId" | "noteId" | "line" | "raw">, text: string, fields: TaskFields) =>
    request<Note>("/api/tasks", {
      method: "PATCH",
      body: JSON.stringify({ vaultId: task.vaultId, noteId: task.noteId, line: task.line, raw: task.raw, text, ...fields }),
    }),
  /** Adds a task to the daily note of `date` (created when missing); returns that note. */
  createTask: (date: string, heading: string, text: string, fields: TaskFields) =>
    request<Note>("/api/tasks", {
      method: "POST",
      body: JSON.stringify({ date, heading, text, ...fields }),
    }),

  // --- Images (vault-scoped) ---
  uploadImage: async (vaultId: string, noteId: string, file: File) => {
    // Multipart upload — the browser sets the boundary, so no Content-Type
    // header is sent (request() forces application/json).
    const form = new FormData();
    form.append("file", file);
    const path = `${vaultBase(vaultId)}/notes/${noteId}/images`;
    const res = await fetch(path, {
      method: "POST",
      body: form,
    });
    if (!res.ok) throw await failure(res, path);
    return (await res.json()) as ImageMeta;
  },
  /** Download URL of a vault's ZIP export (notes in their folders, frontmatter
   *  kept, attachments under attachments/). The session cookie authorizes it. */
  exportVaultUrl: (vaultId: string) => `${vaultBase(vaultId)}/export`,
  /** Adds the notes of a ZIP (a Nexote export or any folder of .md files) to
   *  the vault; nothing is replaced or deleted. */
  importNotes: async (vaultId: string, file: File) => {
    const form = new FormData();
    form.append("file", file);
    const path = `${vaultBase(vaultId)}/import`;
    listsGeneration++;
    const res = await fetch(path, { method: "POST", body: form });
    if (!res.ok) throw await failure(res, path);
    return (await res.json()) as { imported: number; attachments: number; skipped: number };
  },
  listImages: (vaultId: string) =>
    request<{ images: ImageMeta[] }>(`${vaultBase(vaultId)}/images`),
  removeImage: (vaultId: string, relPath: string) =>
    request<void>(`${vaultBase(vaultId)}/images/${relPath}`, {
      method: "DELETE",
    }),

  // --- AI (proxied through the backend to avoid CORS + key leakage) ---
  testAI: (config: { baseUrl: string; apiKey: string; model: string }) =>
    request<{ ok: boolean; error?: string }>("/api/ai/test", {
      method: "POST",
      body: JSON.stringify(config),
    }),
  // Speech-to-text for voice memos: the backend forwards the clip to the
  // endpoint's /v1/audio/transcriptions. The file name's extension tells the
  // API the audio format. No language: the model detects it.
  transcribeAudio: async (
    config: { baseUrl: string; apiKey: string; model: string; language?: string },
    audio: Blob,
    fileName: string,
    signal?: AbortSignal,
  ) => {
    const form = new FormData();
    form.append("file", audio, fileName);
    form.append("baseUrl", config.baseUrl);
    form.append("apiKey", config.apiKey);
    form.append("model", config.model);
    if (config.language) form.append("language", config.language);
    const res = await fetch("/api/ai/transcribe", { method: "POST", body: form, signal });
    if (!res.ok) throw await failure(res, "/api/ai/transcribe");
    const data: unknown = await res.json();
    if (data && typeof data === "object" && "text" in data && typeof data.text === "string") return data.text;
    throw new ApiError(502, "Unexpected response from the transcription endpoint");
  },

  // --- Git sync (vault-independent, operates on $NEXOTE_HOME root) ---
  gitGetConfig: () =>
    request<GitConfig>("/api/git/config"),
  gitSetConfig: (config: GitConfig) =>
    request<GitConfig>("/api/git/config", {
      method: "PUT",
      body: JSON.stringify(config),
    }),
  gitInit: () =>
    request<{ ok: boolean }>("/api/git/init", { method: "POST" }),
  gitStatus: () =>
    request<GitStatusInfo>("/api/git/status"),
  gitPush: (creds?: { username?: string; password?: string }) =>
    request<{ ok: boolean }>("/api/git/push", {
      method: "POST",
      body: JSON.stringify(creds ?? {}),
    }),
  gitPull: (creds?: { username?: string; password?: string }) =>
    request<{ ok: boolean }>("/api/git/pull", {
      method: "POST",
      body: JSON.stringify(creds ?? {}),
    }),
  gitLog: (limit?: number) =>
    request<{ commits: GitCommitLogEntry[] }>(`/api/git/log${limit ? `?limit=${limit}` : ""}`),

  // --- Metadata lookup (Discogs + Books, proxied through the backend) ---
  getMetadataConfig: () =>
    request<MetadataConfig>("/api/metadata/config"),
  setMetadataConfig: (config: MetadataConfig) =>
    request<MetadataConfig>("/api/metadata/config", {
      method: "PUT",
      body: JSON.stringify(config),
    }),
  discogsRelease: (id: string) =>
    request<MetadataResult>(`/api/metadata/discogs/release?id=${encodeURIComponent(id)}`),
  discogsSearch: (q: string) =>
    request<{ results: MetadataSearchResult[] }>(
      `/api/metadata/discogs/search?q=${encodeURIComponent(q)}`,
    ),
  bookLookup: (isbn: string) =>
    request<MetadataResult>(`/api/metadata/book?isbn=${encodeURIComponent(isbn)}`),
  bookSearch: (q: string) =>
    request<{ results: MetadataSearchResult[] }>(
      `/api/metadata/book/search?q=${encodeURIComponent(q)}`,
    ),
  metadataCover: (input: { vaultId: string; noteId: string; url: string }) =>
    request<{ url: string }>("/api/metadata/cover", {
      method: "POST",
      body: JSON.stringify(input),
    }),

  // --- Accounts: passkey login, setup, invites (see lib/webauthn.ts) ---
  authStatus: async (): Promise<AuthStatus> => {
    const status = parseAuthStatus(await request<unknown>("/api/auth/status"));
    if (!status) throw new ApiError(200, "unexpected answer to the sign-in check");
    return status;
  },
  setupBegin: (input: { setupCode: string; username: string; displayName: string }) =>
    request<CeremonyStart>("/api/auth/setup/begin", json("POST", input)),
  setupFinish: (input: CeremonyFinish) =>
    request<{ user: AuthUser }>("/api/auth/setup/finish", json("POST", input)),
  loginBegin: () => request<CeremonyStart>("/api/auth/login/begin", json("POST", {})),
  loginFinish: (input: CeremonyFinish) =>
    request<{ user: AuthUser }>("/api/auth/login/finish", json("POST", input)),
  logout: () => request<void>("/api/auth/logout", json("POST")),
  inviteInfo: (token: string) => request<InviteInfo>(`/api/auth/invites/${encodeURIComponent(token)}`),
  /** Signup links need username + displayName; recovery links nothing. */
  inviteBegin: (token: string, input: { username?: string; displayName?: string }) =>
    request<CeremonyStart>(`/api/auth/invites/${encodeURIComponent(token)}/begin`, json("POST", input)),
  inviteFinish: (token: string, input: CeremonyFinish) =>
    request<{ user: AuthUser }>(`/api/auth/invites/${encodeURIComponent(token)}/finish`, json("POST", input)),

  // --- The logged-in account (in the paired Android app: the server account;
  //     adding passkeys stays in the browser, WebAuthn binds them to its site) ---
  me: () => request<{ user: AuthUser; passkeys: PasskeyInfo[] }>(accountPath("/api/me")),
  updateMe: (input: { displayName: string }) => request<{ user: AuthUser }>(accountPath("/api/me"), json("PATCH", input)),
  /** Cross-device preferences ({} when none): where the Notepad lives, … */
  getPrefs: () => request<{ prefs: Record<string, string> }>("/api/me/prefs"),
  updatePrefs: (
    patch: Partial<Record<"notepadVault" | "notepadFolder" | "notepadInTree" | "memoNoteVault" | "memoNoteFolder", string>>,
  ) => request<{ prefs: Record<string, string> }>("/api/me/prefs", json("PATCH", { prefs: patch })),
  /** Profile picture (PNG, JPEG, GIF or WebP up to 2 MB); multipart like image uploads. */
  setAvatar: async (picture: Blob) => {
    const form = new FormData();
    form.append("file", picture, "avatar");
    const path = accountPath("/api/me/avatar");
    const res = await fetch(path, { method: "PUT", body: form });
    if (!res.ok) throw await failure(res, path);
    return (await res.json()) as { user: AuthUser };
  },
  removeAvatar: () => request<{ user: AuthUser }>(accountPath("/api/me/avatar"), json("DELETE")),
  addPasskeyBegin: () => request<CeremonyStart>("/api/me/passkeys/begin", json("POST", {})),
  addPasskeyFinish: (input: CeremonyFinish) => request<PasskeyInfo>("/api/me/passkeys/finish", json("POST", input)),
  renamePasskey: (id: string, name: string) =>
    request<void>(accountPath(`/api/me/passkeys/${encodeURIComponent(id)}`), json("PATCH", { name })),
  removePasskey: (id: string) => request<void>(accountPath(`/api/me/passkeys/${encodeURIComponent(id)}`), json("DELETE")),
  /** Public read-only link: turns a note's share on (fresh token, so calling
   *  again rotates the link) or off. The page lives under /pub/ on the server. */
  setShare: (vaultId: string, id: string, enabled: boolean) =>
    request<{ shareToken: string }>(`${vaultBase(vaultId)}/notes/${id}/share`, json("POST", { enabled })),

  /** Active accounts, to add as space members. */
  listUsers: () => request<{ users: DirectoryUser[] }>(accountPath("/api/users")),

  // --- Paired devices (the Android app; server build) ---
  /** A new pairing code; earlier unused codes stop working. */
  createPairing: async () =>
    parsed(parsePairingCode(await request<unknown>("/api/devices/pairing", json("POST", {}))), "the server"),
  /** The account's paired devices, newest first. */
  listDevices: async () => parsed(parseDevices(await request<unknown>("/api/devices")), "the server"),
  /** Unpairs a device: its token stops working at once. */
  removeDevice: (id: string) => request<void>(`/api/devices/${encodeURIComponent(id)}`, json("DELETE")),

  // --- API tokens for the MCP endpoint (server build) ---
  listApiTokens: () => request<{ tokens: ApiToken[] }>("/api/me/tokens"),
  /** The new token (`token`) is in this answer only. */
  createApiToken: (name: string) =>
    request<{ token: string; record: ApiToken }>("/api/me/tokens", json("POST", { name })),
  /** Revokes a token: MCP clients using it stop working at once. */
  removeApiToken: (id: string) => request<void>(`/api/me/tokens/${encodeURIComponent(id)}`, json("DELETE")),

  // --- Public shares overview (Settings › Sharing) ---
  /** Shares in the user's spaces; `all` (admins): every share on the server. */
  listShares: (all = false) => request<{ shares: PublicShare[] }>(`/api/shares${all ? "?all=1" : ""}`),
  /** Ends a share by its token (the note's editors, or an admin). */
  stopShare: (token: string) => request<void>(`/api/shares/${encodeURIComponent(token)}`, json("DELETE")),

  // --- Server connection (the Android app's engine only) ---
  localSyncStatus: async () => parsed(parseLocalSync(await request<unknown>("/api/local/sync")), "the app"),
  /** Starts a sync right away (202); the status shows its progress. */
  localSyncNow: () => request<unknown>("/api/local/sync/now", json("POST", {})),
  /** Pairs with a server: either the whole link or the address and the code.
   *  Failures carry a sentence for the user (ApiError message). */
  localSyncPair: async (input: { link: string } | { server: string; code: string }) =>
    parsed(parseLocalSync(await request<unknown>("/api/local/sync/pair", json("POST", input))), "the app"),
  /** Unpairs (tells the server when it can) and forgets the credentials. */
  localSyncDisconnect: async () =>
    parsed(parseLocalSync(await request<unknown>("/api/local/sync", json("DELETE"))), "the app"),

  // --- Administration (admins only) ---
  adminListUsers: () => request<{ users: AdminUser[] }>(accountPath("/api/admin/users")),
  adminUpdateUser: (id: string, input: { role?: UserRole; disabled?: boolean }) =>
    request<{ user: AuthUser }>(accountPath(`/api/admin/users/${id}`), json("PATCH", input)),
  /** Single-use link (24h) adding a passkey to the account. */
  adminCreateRecovery: (id: string) =>
    request<{ url: string; expiresAt: string }>(accountPath(`/api/admin/users/${id}/recovery`), json("POST", {})),
  adminListInvites: () => request<{ invites: AdminInvite[] }>(accountPath("/api/admin/invites")),
  /** Single-use signup link (7 days); the URL is only returned here. */
  adminCreateInvite: (role: UserRole) =>
    request<{ url: string; id: string; expiresAt: string }>(accountPath("/api/admin/invites"), json("POST", { role })),
  adminDeleteInvite: (id: string) => request<void>(accountPath(`/api/admin/invites/${id}`), json("DELETE")),

  // --- Spaces and members ---
  listSpaces: () => request<{ spaces: SpaceInfo[] }>("/api/spaces"),
  /** Creates a space owned by the user, with a first "Notes" vault. */
  createSpace: (input: { name: string; icon?: string }) => request<SpaceInfo>("/api/spaces", json("POST", input)),
  updateSpace: (id: string, input: { name?: string; icon?: string }) =>
    request<SpaceInfo>(`/api/spaces/${id}`, json("PATCH", input)),
  /** Deletes the space with all its vaults and notes (owners only). */
  deleteSpace: (id: string) => request<void>(`/api/spaces/${id}`, json("DELETE")),
  listMembers: (id: string) => request<{ members: SpaceMember[] }>(accountPath(`/api/spaces/${id}/members`)),
  /** Adds an existing user or changes their role (owners only). */
  setMember: (id: string, userId: string, role: SpaceRole) =>
    request<{ members: SpaceMember[] }>(accountPath(`/api/spaces/${id}/members/${userId}`), json("PUT", { role })),
  removeMember: (id: string, userId: string) =>
    request<void>(accountPath(`/api/spaces/${id}/members/${userId}`), json("DELETE")),
  leaveSpace: (id: string) => request<void>(accountPath(`/api/spaces/${id}/members/me`), json("DELETE")),

  // --- Shared tags: quick-notes threads shared by hashtag (server build) ---
  /** The shared tags the user is in. */
  listThreadShares: () => request<{ shares: ThreadShare[] }>("/api/thread-shares"),
  /** Shares #tag with accounts (as editors), reusing the caller's own share
   *  of it; the caller's threads with the tag move into it. */
  createThreadShare: (tag: string, members: string[]) =>
    request<ThreadShare>("/api/thread-shares", json("POST", { tag, members })),
};

export type MetadataConfig = {
  discogsToken: string;
  // Optional Google Books API key. Raises Google's anonymous per-IP 429
  // limit; when set it is sent server-side only. Configured in Settings ›
  // Metadata lookup, metadata.json or GOOGLE_BOOKS_API_KEY.
  googleBooksKey?: string;
};

export type MetadataResult = {
  source: string;
  externalId: string;
  title: string;
  artists?: string[];
  year?: string;
  genres?: string[];
  label?: string;
  catno?: string;
  pages?: string;
  coverUrl?: string;
  description?: string;
};

export type MetadataSearchResult = {
  source: string;
  externalId: string;
  title: string;
  subtitle?: string;
  coverUrl?: string;
};