# Nexote — agent orientation

A self-hosted markdown note-taking app: **Go** stdlib backend (notes are plain
`.md` files, no database) + **Next.js 16 / React 19 / Milkdown Crepe** frontend.
This file is the map. Read it once, then open **only the files your task
touches**. Do not re-read the whole repo per session.

## Context strategy (read first)
- This file replaces "explore everything." Use the **file index** and **task →
  files** tables below to jump straight to a target.
- If a task spans **>3 unrelated files**, delegate the read to an `explore`
  sub-agent and work from its summary instead of loading all of it into context.
- The backend is dense (`notes/store.go` ~1200 lines). Open the specific function
  you need, not the whole file.

## Stack & layout
| Path | What it is |
| --- | --- |
| `backend/` | Go 1.25 REST API. Module name `nexote`. Deps: `gopkg.in/yaml.v3`, `github.com/go-webauthn/webauthn` (passkeys; v0.17 is the newest release that builds with Go 1.25), `github.com/yuin/goldmark` + `goldmark-highlighting/v2` + `alecthomas/chroma/v2` (share page rendering). |
| `frontend/` | Next.js 16 (app router), React 19, Tailwind v4, Milkdown Crepe (`@milkdown/react`), `next-themes`. |
| `flake.nix` / `.envrc` | Nix devshell (`go_1_25`, `nodejs_22`, `pnpm`, gopls, tsserver, `gh`). `.envrc` = `use flake`. `nix develop .#android`: JDK 17, Android SDK (platform 35, build-tools 35.0.0, NDK, emulator + x86_64 image), `GRADLE_OPTS` points aapt2 at the SDK's NixOS-patched binary. |
| `android/` | Android app (Kotlin, plain Views, AGP 8.7, `app.nexote`): the Go engine (gomobile AAR from `android/build-engine.sh`) serves the frontend's static export on 127.0.0.1 in a WebView. `MainActivity.kt` (setup screen, engine start, WebView, file chooser, mic/camera grants (the manifest also carries MODIFY_AUDIO_SETTINGS — without it WebView getUserMedia fails with NotReadableError while Chrome works), back, theme, `NexoteAndroid` bridge via `addWebMessageListener`), `StorageFolders.kt` (default `Documents/Nexote`, picked tree URI → path, all-files access), `ShareReader.kt` (share intents → bridge message), `EngineDownloads.kt` (same-origin downloads → FileProvider → viewer), `EngineHost.kt` (gomobile `Host`: secrets AES-GCM with an AndroidKeyStore key, device name, user CAs from `AndroidCAStore`), `AppPrefs.kt` (folder, port, secret, theme). Start-up: the logo tile (`drawable/ic_logo_tile.xml`) is the Android 12+ system splash (`values-v31/themes.xml`, `ic_splash.xml`) and the older window background (`launch_background.xml`), then `screen_loading.xml` (same spot, spinning `loading_ring.xml`, breathing logo) until the page's bridge `ready` (`NotesProvider` after the first load, `markAndroidReady`) or 4 s after its first paint; the WebView is created while the engine starts; logcat tag `Nexote` logs `app ready … ms` (+ engine start time). |
| `Dockerfile`, `docker-compose.yml` | Single-container prod build (Next `output:"standalone"` + Go binary); compose pulls `ghcr.io/2tap2b/nexote` and keeps a `build:` for source builds. |
| `docs/` | User documentation (Rspress 2, own pnpm package; `docs/docs/` content, `docs/public/` logo + screenshots). Published to GitHub Pages. |
| `.github/workflows/` | `release.yml` (per `v*` tag: release + notes, GHCR image, signed APK `nexote-<version>.apk` from the `ANDROID_*` secrets), `docs.yml` (Pages). |
| `.notes-dev/` | Dev data dir (gitignored). Real default is `$NEXOTE_HOME` → `~/.nexote`. |

## Data model
- A **note** = one markdown file named after its title (`My Note.md`; a second
  note with that title in the folder is `My Note 1.md`). Frontmatter (YAML)
  holds `Meta`; the rest is markdown body. See `notes/frontmatter.go`,
  `notes/filenames.go`. The frontmatter `id` is the note's identity — every
  lookup, URL, tab and history dir uses it; never derive ids from file names.
  - `Meta`: `id, title, path, createdAt, updatedAt, tags[], type, artist, year,
    genre, wantlist, cover, collection, fields{}`. (`path` = folder relative to
    vault root; `""` = root.)
- **ID** = 16-char base64url random string → `notes/id.go` `NewID()` (some
  older notes carry 12-char ids).
- Storage under `$NEXOTE_HOME` (default `~/.nexote`, dev `.envrc`/local may set
  `.notes-dev`):
  - `vaults/<vault name>/…` — note files, nested folders. Registry:
    `vaults.json`, which stores **absolute** vault paths (a copied
    `$NEXOTE_HOME` still reads and writes the original vaults until those
    paths are rewritten) and each vault's `spaceId`. Vault names are unique
    per space; a folder name taken by another space gets a number suffix.
  - `spaces.json` — spaces + members (`owner|editor|viewer`). A space with only
    its owner is private. Each space has its own **Collections** vault
    (`type:"collections"`) and definitions in `spaces/<spaceId>/collections.json`.
  - `auth/` — `users.json` (accounts, passkeys, reserved OIDC identities),
    `sessions.json` and `invites.json` (only SHA-256 hashes of tokens). Files
    are 0600, re-read when they change on disk (the `recover` CLI writes them
    next to a live server). Git sync ignores everything in `auth/` except
    `users.json` (public keys only).
  - `users/<userId>/journal/` and `users/<userId>/home/` — each user's journal
    and quick-capture store (pseudo vault ids `"journal"` and `"home"`; the
    "Notepad" note lives in `home`).
  - Bookmarks/shortcuts are per user: `<vault>/.bookmarks-<userId>.json`,
    `.shortcuts-<userId>.json`.
  - Data from before accounts (space-less vaults, `collections/collections.json`,
    `journal/`, the Notepad, `.bookmarks.json`) is adopted by the first admin
    (`api/adopt.go`, idempotent, runs at setup and every start).
- **Vault** = a directory of notes. **Collection** = a typed set with custom
  fields (`text|number|boolean|date`) rendered as a gallery. Vinyl records are a
  `type:"vinyl"` note migrated into a "Vinyls" collection.
- **Accounts**: passkey-only login (no passwords). The first account (setup code
  printed in the server log) is the admin; admins create single-use invite links
  (7 days) and recovery links (24 h, add a passkey). Users are separate from login
  methods (`Passkeys`, `Identities`), so OIDC can be added without migration.

## File index — backend
| File | Responsibility |
| --- | --- |
| `backend/main.go` | Entrypoint: env (`$NEXOTE_HOME`, port, `NEXOTE_PUBLIC_URL`, `NEXOTE_SHARE_URL` = base of public share links when shares live on another domain → `server.Options.ShareURL` → `api.Config.ShareURL`), `recover <username>` CLI, setup-code log, listen. The setup itself is `server.Open`. |
| `server/server.go` | `Open(home, origin, Options{Local})`: accounts + spaces + registry, legacy collections until adopted, git sync, `AdoptLegacyData`, file-name normalization; shared by the server and the Android engine. |
| `api/local.go` | Local mode (Android engine): `StartLocalMode` picks the first active admin or creates `me`/`Me`; it creates a "Personal" space unless the user owns one (shared copies don't count); every request acts as that user (`requestUser`), `/api/auth/status` says `local: true`, logout is a no-op. |
| `engine/` · `mobile/` · `cmd/nexote-local` | The app's engine: `engine.Start` (local mode, 127.0.0.1 with port fallback, secret cookie `nexote_engine` on every request, static export with SPA fallbacks in `static.go`, `/api/local/*` engine routes) · `engine/serversync` (pairing with a server: link/URL rules, HTTPS client with Android system roots incl. `/apex/com.android.conscrypt/cacerts` + user CAs, connection stored only via the host secret `"sync"`; `/api/local/sync` status/pair/disconnect) · gomobile facade `mobile.Start(home, port, secret)`/`Stop`/`SetHost`/`SetUserCAs` embedding `mobile/web/` (filled by `build-engine.sh`; in git only its `.gitignore`) · desktop runner of the engine (`-secrets`, `-device-name`, `-ca`). |
| `accounts/devices.go` · `api/devices.go` · `api/sync_remote.go` | Paired devices: pairing codes (`auth/pairings.json`, 16 Crockford chars, 10 min, single use, hashed) and devices (`auth/devices.json`, token hash, 180 days without contact) · routes `POST /api/devices/pairing`, `GET`/`DELETE /api/devices`, public `POST /api/auth/pair`, `GET /api/sync/hello` (user incl. server `role`), `DELETE /api/sync/device`. `authenticate`: `/api/sync/*` takes only a device bearer token (`currentDevice(r)`), never a session; bearer tokens work nowhere else; all of it 404 in local mode. `ANY /api/sync/remote/{path...}` dispatches a WHITELIST (`remoteRoutes`: users directory + avatars, the device user's own profile `/api/me` (GET/PATCH, avatar PUT/DELETE, passkey rename/remove), space members, admin users/invites/recovery) to the normal handlers as the device's user, so their permission checks apply unchanged; anything else 404. Tests: `api/sync_remote_test.go`. Engine side: `engine/serversync/remote.go` proxies `ANY /api/local/remote/{path...}` with the token (401 → 409 + revoked; offline → 503); `/api/local/sync` status carries the server user's `id` and `role`. |
| `api/sync.go` · `api/sync_routes.go` · `notes/sync.go` | Sync primitives shared by both sides (exported `Handler.Sync*` taking a user id): structure (owned spaces first, then spaces shared with the user; each `SyncSpace` has `Role`, shared ones `Owner`/`Members` display names; `SyncStructure.Shared` = "shared spaces are listed"; vaults, collections, prefs), per-scope manifests via strict `Store.SyncSnapshot` (`ContentHash`, attachments, `refs`, folders, labels, lists), note put/delete with an `expect` hash (`Store.Import` keeps the source's meta + snapshots; deletes go to the trash), attachments (`IsSyncAttachmentPath`), local-only `SyncRekey` (+ `rekey` event). Role rules like the web (`syncSpace`): viewer reads (manifest, note, attachment, own bookmarks/shortcuts), editor changes notes/attachments/folders/collection definitions, owner changes the space and its vaults; not a member → 404 `not-found`, lower role → 409 `refused`. In local mode `contentNeed` lets the engine write the server's state into its copies whatever the role (the user's own edits go through REST and `access.go`). Local-only primitives for the engine's copies: `SyncMirrorSpace` (create/update a copy, or move a space between own ↔ copy on a role change), `SyncMirrorVault`, `SyncDropVault`, `SyncDropSpace`. `/api/sync/*` wraps them for the device's user; `GET /api/sync/structure` lists shared spaces only with `?shared=1` (older apps would take them for their own); `GET /api/sync/events` has the web stream's audience (shared spaces included) and never forwards `presence`; errors carry `code` conflict/refused/not-found/invalid/unreadable; `POST /api/sync/done` records the device's `lastSyncAt`. Tests: `api/sync_test.go`. |
| `api/handler.go` | `Handler` (registries, accounts, events, git sync, per-user stores, per-space collections) + **all** REST routes (table in `Routes()`) + CORS. Vault/collection/note/folder/image/bookmark/tag/task/journal/git handlers. |
| `api/access.go` | Who is asking and what they may do: session cookie → `currentUser(r)`, `authenticate` middleware (401 outside `/api/auth/`, Origin check on writes), `spaceAccess`/`vaultAccess`/`storeFor`/`resolveStore` (viewer reads, editor writes, owner manages; no access = 404), personal stores. `vaultsAccess`/`vaultStructureAccess`: creating/renaming/re-iconing a vault takes an editor, except in the Android engine's copy of a shared space (`errSharedVaults`, 403): its vaults come from the server only (the UI hides those actions via `useCanEdit().canChangeVaults`, fed by `SpaceInfo.sharedBy`). |
| `api/auth.go` | Public auth routes: status, first-admin setup (setup code), passkey login, logout, invite/recovery redemption. |
| `api/account.go` · `api/admin.go` | `/api/me` (profile, passkeys), `/api/users` directory · admin users (role, deactivate), invites, recovery links. |
| `api/spaces.go` | Spaces + members routes, `createSpace` (first "Notes" vault + Collections vault), per-space collections (`collections`, `spaceCollections`). |
| `api/adopt.go` | `AdoptLegacyData`: pre-account data → first admin. |
| `accounts/store.go` · `accounts/passkeys.go` | Users/sessions/invites JSON store (hashed tokens, sliding 30-day sessions, last-admin and last-passkey guards) · WebAuthn config from the public origin + in-memory ceremonies (5 min, single use). |
| `notes/spaces.go` | `Space`, `SpaceMember`, `SpaceRole`, `SpaceRegistry` (`spaces.json`, last-owner guard). `Space.Shared *SharedSpace` (owner + member display names) marks the Android engine's copy of someone else's space: the local user is its only member, with their server role (editor/viewer), no local owner (the guard accepts that); `CreateShared`, `SetShared` (nil = the user's own again). `/api/spaces` reports it as `sharedBy` (owner name). |
| `notes/store.go` | Core `Store`: filesystem notes, in-memory id→path index (verified on every hit), two locks, create/update/delete/daily/copy/move, path sanitization. |
| `notes/filenames.go` | Title → file name (`fileNameBase`), numbered duplicates (`noteFileTarget`), id-by-frontmatter lookups, startup `NormalizeFileNames` (renames legacy `<id>.md` files). |
| `notes/frontmatter.go` | `Meta` + `Document` types; encode/parse markdown+YAML frontmatter. |
| `notes/id.go` | `NewID()` 16-char base64url generator. |
| `notes/vaults.go` | `VaultMeta` + `VaultRegistry` (`vaults.json`, ensures default "Default" vault, caches **one shared `Store` per vault**). |
| `notes/collections.go` | `CollectionMeta`/`CollectionField`/`CollectionFieldType` + `CollectionRegistry`. A collection's name is also the folder of its items in the Collections vault, so `Update` refuses a name another collection has; the handlers move the folder on rename, delete it (the items) with the collection, and refuse to delete built-ins (they come back on start — hide them instead). Tests: `api/collections_test.go`. |
| `notes/history.go` | Per-note full snapshots under `<store>/.history/<noteId>/<unix-nanos>.md`. |
| `notes/trash.go` | Trash per store: `Delete`, sync's `DeleteIf` and `DeleteFolder` move notes to `<store>/.trash/<unix-nanos>-<id>/` (note file under its old name + `trash.json` {id, title, path, file, deletedAt}; notes of a deleted folder also get the attachments they reference under `files/`). One entry per id (re-trashing replaces the old entry, its version → history). `ListTrash`, `RestoreTrash` (normal `write` path → numbered file name on a taken title, folder recreated, `ErrRestoreConflict` when a live note has the id), `PurgeTrash`, `EmptyTrash`, `PurgeTrashOlderThan` (purging also drops the note's `.history` unless it lives again). `isInternalDir` (`.history`, `.trash`) is what every walk skips. Cross-store `MoveNote` deletes for good (`deleteNote(id, false)`). Tests: `notes/trash_test.go`. |
| `api/trash.go` | Routes `GET /api/vaults/{vaultId}/trash` (viewer), `POST …/trash/{id}/restore`, `DELETE …/trash/{id}`, `DELETE …/trash` (editor; `journal`/`home` = own stores; restore publishes `tree-change`), `GET`/`PUT /api/trash/settings` (PUT admin-only) backed by `$NEXOTE_HOME/trash.json` (0600, `retentionDays`, default 30, 0 = keep forever). `StartTrashCleanup(interval)` (started hourly by `server.Open`, stopped by `Handler.Close`) runs `PurgeExpiredTrash` over every vault store and every user's journal/home store. Tests: `api/trash_test.go`. |
| `api/share_public.go` · `api/share_highlight.go` | Public read-only links: `POST /api/vaults/{vaultId}/notes/{id}/share` `{enabled}` (editor; a fresh 22-char token in the note's frontmatter `share` each time, `""` = off; `notes.UpdateInput.Share`). Public routes `GET /pub/{token}` and `GET /pub/{token}/images/{path...}` (only images the body references) live outside `authenticate` (`Routes()` dispatches `/pub/` first). The page (`publicPageTemplate`): `sharedMarkdown` (title heading dropped, image URLs → `/pub/…`), `renderSharedBody` (goldmark, raw HTML escaped; code blocks with a language highlighted by chroma with CSS classes (`codeHighlighting`: `<div class="code" data-lang>` wrapper + label; the wrapper must write `<pre><code>` itself for unhighlighted blocks), `highlightCSS` = GitHub light + GitHub dark scoped to the theme toggle / system dark, light-only tokens reset in dark; post-processed: callouts → `callout callout-<type>` boxes with title, `==mark==`, `[[wikilinks]]` as text — both only `outsideCode`), sticky bar with a Copy menu (text / Markdown from a hidden `<textarea id="markdown">` / link), light-dark toggle (`localStorage nexote-share-theme`, system default), code-block copy, heading anchors, reading progress, print CSS; strict CSP (`default-src 'none'`, inline script/style only), `noindex`, no-referrer. Token → note via the self-healing `h.shares` cache, refilled from `ListResult.Shares`. Link base: `shareBase()` = `NEXOTE_SHARE_URL` or the origin, reported as `shareUrl` in `/api/auth/status` (server mode) and `/api/sync/hello` → engine `credentials.ShareURL` → `/api/local/sync` `shareUrl` (the app's links). Next proxies `/pub/*` like `/api/*`; `docker-compose.yml` carries commented Traefik labels for two routers: the private app host → port 3000, the public share host with `PathPrefix(/pub/)` → port 8080. UI: `ShareDialog.tsx` from the note ⋯ menu (desktop `EditorPane`, phone `MobileOverflowMenu` via `MobileApp`; hidden in the unpaired app, journal notes and threads). Tests: `api/share_public_test.go`. |
| `api/transfer.go` | Vault ZIP export/import: `GET /api/vaults/{vaultId}/export` (viewer; `<folder>/<Title>.md` with frontmatter, deduped names, every attachment under `attachments/<rel>`, private image URLs rewritten to `attachments/…`), `POST /api/vaults/{vaultId}/import` (editor; multipart `file`, ≤200 MB; adds only: taken ids get fresh ones, `share` cleared, `attachments/…` links → this vault's URLs, files written next to the note via `Store.WriteAttachment`; returns `{imported, attachments, skipped}`). Helpers `Store.AttachmentPaths`, `Store.AttachmentURL`, `notes.FileNameBase`, `notes.SanitizePath`. UI: Settings › Vaults › Import and export (`VaultSettings.tsx` `TransferGroup`). Tests: `api/transfer_test.go`. |
| `notes/snippet.go` | Plain-text note previews (`makeSnippet`, `contentSnippet`) for lists/history/search. Mirrored by `makeSnippet` in `src/lib/note-utils.ts` — keep both in sync. |
| `notes/images.go` | Image + PDF upload/list/read/delete + cross-folder & cross-vault migration on note move (`IsAttachmentName` = image or PDF; `ListImages`/Images view stay images-only). `SavePDF` checks the `%PDF-` signature and names the file `<slug of original>-<6 chars>.pdf` (no spaces/parens: the URL regexes stop there). Traversal-guarded. |
| `notes/bookmarks.go` | `idList` (order-preserving ID set) backing per-user `Bookmarks` and `Shortcuts`; legacy-file adoption. |
| `api/events.go` | SSE hub: `note-change`, `tree-change`, `spaces-change`, `presence` (ephemeral "X is editing", `POST /api/vaults/{vaultId}/notes/{id}/presence`, editors only, never to the sender, never on the device stream), each delivered only to users who can see the vault/space (personal stores: only their owner). Tests: `api/access_test.go`, `api/presence_test.go`. |
| `api/ai.go` | AI proxy: forwards chat/test to an OpenAI-compatible endpoint, relays upstream SSE; `POST /api/ai/transcribe` sends a voice memo to the endpoint's `/v1/audio/transcriptions` (multipart, ≤25 MB, file name keeps the format extension). Tests: `api/ai_test.go`. |

## File index — frontend (key files)
| Path | Responsibility |
| --- | --- |
| `src/lib/api.ts` | API client + all shared types (`Note`, `VaultMeta` with `spaceId`/`role`, `SpaceInfo`, `AuthUser`, …). Mirror of the Go routes. Any 401 (outside `/api/auth/`) fires `AUTH_REQUIRED_EVENT`. |
| `src/components/NotesProvider.tsx` | **Central context.** All app state + every CRUD action, SSE refetch, offline queue. Use `useNotes()`. Spaces: `vaults` = the active space's vaults, `allVaults` = every accessible one; `switchSpace` swaps vaults and the per-space tab strip; `listCollections()` reads the active space; `refreshVaultTree(vaultId)` refetches one vault's tree now (instead of waiting for the SSE echo). Start-up: `settings.startPage` (`"last"` = stored tabs + `nexote:active-id` + last vault; `"dashboard"` = same tabs, dashboard in front; `startsOnDashboard()` reads it from storage before settings load; a non-reload start whose URL is the stored active note — installed web app, Android restoring its last URL — counts as a start, a reload or another note's link still opens it). |
| `src/components/auth/*` · `src/lib/webauthn.ts` · `src/app/invite/[token]/page.standalone.tsx` | `AuthGate` (wraps `NotesProvider` in both shells: setup / login / app, login overlay on session loss, offline start with the cached last user; local mode = `/api/auth/status` `local: true` from the Android engine: signed in, no setup/login) + `useAuth()` (`local` hides sign-out, passkeys, git sync; `remote` = the paired server account `{id, role}` from `RemoteAccountWatcher` (local-sync poll), which calls `setRemoteAccounts` so `api.ts` `accountPath` routes account/users/admin/members requests (`/api/me` profile + passkey rename/remove + avatar, `/api/users`, admin routes, space members) to `/api/local/remote/…`; Settings › Account and › Users (`remoteOk`, server role admin) and the space dialog's members/add/leave then work against the server, "you" = `remote.id`; adding passkeys stays in the browser, WebAuthn binds them to the server's site); `session.ts` wipes per-account data on sign-out or account switch; passkey ceremony helpers; public invite/recovery page. |
| `src/components/spaces/*` · `src/components/useCanEdit.ts` | Desktop `RibbonSpaces` (bottom of the Ribbon: `SpaceSwitcher` = active space avatar → upward panel to switch/create/manage spaces, right above `AccountButton`), `MobileSpacesPane` (pager pane left of the sidebar), `SpaceDialog` (new space), `SpaceSettingsDialog` (name, icon, members, leave/delete) · read-only checks for viewers. |
| `public/sw.js` / `src/app/sw-assets/route.standalone.ts` / `src/lib/offline-status.tsx` / `offline-db.ts` / `ServiceWorkerRegister.tsx` | Offline/PWA layer (server build only: the Android app build unregisters workers and has no offline layer). The SW is the only sync engine: caches every build file at install (`/sw-assets`), mirrors data GETs to IndexedDB, queues an allowlist of writes (note create/update/delete, journal, bookmarks, shortcuts, folder create; the rest → 503 offline), applies them locally, replays in order (one at a time, stops on 401/network, `expectedUpdatedAt` → conflict copy). Client note ids (`newNoteId`) make replayed creates idempotent. Never caches/queues `/api/{auth,admin,me,users,ai,git,events,devices,sync}`. |
| `next.config.mjs` · `src/lib/app-info.ts` (`isAndroidApp`) · `src/lib/android-bridge.ts` | Two builds: standalone (server, default) and `NEXOTE_EXPORT=1` static export into `out/` for the Android app (`NEXOTE_BUILD_TARGET` = `"server"`/`"app"`). Server-only routes are `*.standalone.ts(x)` (only the standalone build's `pageExtensions` lists them). The bridge talks to the app's injected `NexoteAndroid` (JSON messages: `hello` → `info` with the data folder for Settings › Storage, `share` → quick-notes composer via `takeAndroidShares` in `QuickCapturePane`, `chooseFolder`). |
| `src/components/MilkdownEditor.tsx` + `editor/*` | The editor (Milkdown Crepe). `editor/wikilink.ts`: `[[Title]]`/`[[Title\|label]]` chips (parsed and written back unescaped; in the editor a node view without text, label via CSS — phone keyboards duplicated chip text; a click fires `nexote:open-wikilink`, NotesProvider opens or creates the note). `editor/callout.ts`: `> [!type]± title` callouts (remark transform blockquote→callout + stringify handler: written back verbatim, never `\[!`; node `callout` = `callout_title` + blocks; icon node view with a native type picker; input rule `[!type] ` in a quote; `InsertCallout` command; `CALLOUT_TYPES` = all 13 built-in types). `editor/highlight.ts`: `==text==` mark (`ToggleHighlight`). Both are ALWAYS registered — `settings.calloutsAndHighlights` only switches the look (`html.nexote-plain-markup`) and the menu/toolbar entries, so files round-trip unchanged either way. `editor/toolbarActions.ts`: the button list shared by `mobile/MobileEditorToolbar.tsx` and the desktop `EditorToolbar.tsx` (bar below the note, `settings.formattingToolbar`; the desktop new-note FAB moves up while it shows); a button with `menu` (callout → every type) opens `editor/ToolbarMenu.tsx` upward. `editor/mention.ts`: "@"/"[[" note picker. `editor/blockSelect.ts`: block selection mode (taps pick blocks, list items one by one; copy/cut/delete; `formatSelectedBlocks` = the format row above the selection bar: marks toggle over all selected text, h1–h3/plain text on top-level paragraphs and headings; selected positions follow re-typed nodes by content, since a setNodeMarkup "deletes" the start token). `editor/inlineCode.ts`: "Code" at a bare caret starts a typing session (the inline code mark isn't inclusive). `editor/clickBelow.ts`: a click below the last block (ProseMirror's padding, or the wrappers/scroll container `.nexote-editor-scroll`/`.mob-editor-scroll` around it) puts the caret at the end of a trailing paragraph or a new one after a heading/list/…, never into the title; beside the column → the line at that height. Date button format: `settings.dateFormat` (Settings › Editor, `formatTitle` codes). Shell-facing event names: `lib/editor-events.ts`. Mobile sheet rows act on a tap (pointerup near pointerdown), never on pointerdown. |
| `src/components/{FileTree,EditorPane,Ribbon,TopBar}.tsx` | Desktop shell panes. `FileTree` (also inside `mobile/MobileSidebar.tsx` with `touch`): vault sections → folders → notes; folder open state per vault (`nexote:folders-open`, keys `<vaultId>:<path>`); note order and card view from `settings.treeSort`/`treeCards`; `TreeControls` (`allExpanded`, `toggleExpandCollapse` = folders + sections, `revealActive`) feed the desktop header (`page.tsx` `SidebarHeader`) and the phone bottom bar; the tree follows the open note (reveal scrolls only the tree's own box, never the phone pager); `touch` = 44 px rows, long press → `MobileActionSheet` instead of `ContextMenu`. Vault headers (`CollapsibleSection` `onAdd`) and folder rows have a "+" = `create({ vaultId, path })` (always shown on touch, faint until hover on desktop). |
| `src/components/{NoteHistoryPanel,AICommandPanel,CommandPalette}.tsx` | Feature panels. |
| `src/components/DailyNotesView.tsx` · `JournalCalendar.tsx` | The Daily-notes sidebar view (FileTree `journal`, desktop and phone): the shared calendar (also on the desktop dashboard), then the shown month's entries — date tile, Today/Yesterday/weekday/date (or `settings.dailyDateFormat`, set in Settings › Editor › Daily notes; titles stay `YYYY-MM-DD` so the days keep matching), two-line server snippet; "Write today's entry" while today has none. A journal note's day is its `YYYY-MM-DD` title, else its creation day. The phone sidebar's Daily tab only switches to this view (no auto-open of today's note). |
| `src/components/collections/*` | Collections UI, built like threads. `useCollections()` (one shared store of the active space's definitions; `upsertCollection`/`dropCollection` after API calls), `items.ts` (`useCollectionItems()` across the space's vaults, subtitle/facts/search/sort), `actions.ts` (`openCollection(id)` / `newCollection()` events — the hosts show the gallery in the desktop main view (`MainView` kind `collection`) or the phone overlay (swipe right closes); `useCollectionActions()` pin/delete items, pin/hide/delete collections), `menus.tsx` (the one collection / item menu + confirmation texts), `CollectionArt.tsx` (icon tile, cover), `formParts.tsx`. Views: `CollectionsList` (sidebar), `CollectionView` (gallery: search, sort, grid/list, Yes/No chips; sort + view per collection in localStorage), `ItemEditor` / `CollectionEditor` (lookup, scanner, covers; field keys are camelCase from the label and never change), `ItemHero` + `useItemActions` (item header and ⋯ menu in `EditorPane` / `MobileNoteView`). |
| `src/components/ActionMenu.tsx` · `ResponsiveDialog.tsx` · `mobile/mobileTheme.ts` | Shared chrome: one menu from `SheetAction` groups (desktop `ContextMenu` for right-click/buttons, `MobileActionSheet` for touch) · forms and confirmations as a bottom sheet (touch) or a centered card (desktop; Escape closes the top one) · `SHELL_PALETTE` maps `--mob-*` to the theme for views shown outside the touch shell. |
| `src/components/settings/*` | Settings pages shared by desktop and mobile: `ui.tsx` (Obsidian-style groups/rows/controls; a platform context only changes sizes; `ActionRow` = full-width accent/danger button row), one `*Settings.tsx` per page (`AccountSettings`: profile card (picture = upload button, name, @username, role badge; in the paired app it is the server account, "Add a passkey" becomes a pointer to the server site and the last row opens Server settings), display name, passkeys, sign out; `UsersSettings`: admins' users — rows with avatar/badges opening an `ActionMenu` (role, recovery link, deactivate with `ConfirmDialog`), open links with revoke, used/expired folded below, invite creation with role — invites, recovery links), `categories.tsx` (nav registry; `settingsNav(role, platform)` hides admin-only pages; `nexote:open-settings` with a category in `detail` opens that page). Shells: `SettingsPanel.tsx` (desktop dialog) and `mobile/MobileSettings.tsx` (list → page; the account is a profile card on top of the list — the paired app's server account, unpaired: a pairing pointer card). Options live in `AppSettings` (`NotesProvider.tsx`, localStorage). |
| `src/components/settings/TrashSettings.tsx` | Settings › Trash (desktop + mobile via `categories.tsx`): retention (admins edit, others read), trashed notes of `allVaults` + journal + home with Restore / Delete forever / Empty (`ConfirmDialog`), `refreshVaultTree` after restore. `api.trashNotice()` / `trashNotice()` (`lib/api.ts`) = the delete confirmations' text (notes, folders, threads), using the retention NotesProvider loads at start. |
| `src/lib/ai.ts` / `note-utils.ts` / `notepad.ts` | AI client (streams via `/api/ai/chat`) + note helpers (title heading, `makeSnippet` preview) + the quick-capture "Notepad" format (`- HH:MM text` items under `### YYYY-MM-DD`; links are `[[Title]]`, images are `![](url)` continuation lines; edits replace an entry found by content in the latest body). |
| `src/lib/merge3.ts` · `EditingNow.tsx` · `NoticeToast.tsx` | Editing a note together: `merge3(base, ours, theirs)` line-based diff3 (null = same or neighbouring lines changed on both sides); `NotesProvider.save` sends `expectedUpdatedAt`, on 409 fetches the server version and merges (clean → saved, cache keeps our text at the old version until `showServerVersion` reloads the editor once the user pauses; conflict → `"<title> (conflict copy)"` + `showNotice`, server text shown at once). Typing is detected on `beforeinput`/`keydown` (the editor's own change events are debounced). `EditingNowBar` (desktop `EditorPane`, `MobileNoteView`) shows presence for 20 s; `setDraft` sends a heartbeat at most every 8 s. `NoticeToast` (mounted in `app/layout.tsx`, all builds) shows `showNotice` texts until dismissed. |
| `src/lib/app-info.ts` / `clipboard.ts` / `notebooks.ts` | About-page metadata (repo links; version/commit/build time inlined by `next.config.mjs` from the latest `v*` git tag, or the `NEXOTE_VERSION`/`NEXOTE_COMMIT` Docker build args) + copy-to-clipboard with a fallback for plain-http origins + vault/folder choices ("notebooks") for quick notes' "Make note". |
| `src/lib/threads.ts` + `src/components/threads/*` | Quick-notes threads: each thread is a note `type: "thread"` in `<Notepad folder>/Threads` of the Notepad's vault (default personal `home`, which the editor can't open — `ThreadView` is the only UI). New threads go to the account's Notepad location (server-side prefs; the location is per account, so every device uses the same note — `useAllThreads()` (`threads/useAllThreads.ts`) reads `home` + every vault whose `allVaultData` metas hold a `type: "thread"` note anyway, via `useThreadsIn(vaultIds)` and `syncThreads` (reloads a vault when its metas disagree with the cache)). Used by `ThreadsList`, the quick-notes stream and "Add to thread", `CommandPalette`, `useNoteRefs`, the Tags view; `useSharedTags(vaults)` = note + thread tags as one namespace (Tags view, dashboards, palette `#`). Thread notes are left out of Recent, dashboards' recent lists and note counts. Body: `## title` + one `### YYYY-MM-DD HH:MM` section per post; posts are found by content in the latest body (`mutateThread` always re-reads). Shared per-vault cache `useThreads(vaultId)` (ThreadView; fed by `NOTE_CHANGE_EVENT`, which NotesProvider re-fires from SSE; a change while nobody listens marks the vault stale). Events: `OPEN_THREAD_EVENT` → hosts (desktop `<aside data-thread-panel>` in `page.tsx`, mobile portal overlay in `MobileApp`, closed by a right swipe: `useSwipeToClose`); a #tag in a thread fires `nexote:select-tag` like the editor (Tags view with notes + threads). `useMemoDraft` = composer state shared by `QuickCapturePane` and `ThreadView`; `useSwipeAction` = touch swipe-left that claims only leftward drags (stops propagation so the pager doesn't move). Stream merges memos + `ThreadCard`s by `lastActivity` (newest post time). |
| Marks (pin / priority / done) | Threads: frontmatter `pinned`, `priority` (1–5, 0 none; backend clamps), `status: "done"` — `notes.Meta` + `UpdateInput` pointers, `setThreadMeta`. Posts: tokens after the time in the heading `### 2026-11-19 09:14 📌 P2 ✅` (`setPostFlags`; editing keeps them). Memos: `- 09:14 📌 text` (`setNotepadEntryPinned`; `NotepadEntry.text` excludes the mark). UI: `threads/priority.tsx` (names + colors; the heading token stays "P1"–"P5"), `threadActions.tsx` (`markSections` → the same menu everywhere; `doneVisibilitySection` + `useHideDoneTopics` = the persisted "Hide done & solved" toggle in thread menus: solved threads leave the stream and the Threads list, done posts leave the open `ThreadView` behind a "N done posts hidden · Show" button), `useSortByPriority` (same file, `persistedFlag`) = "Sort by priority" in the open thread's menu (`sortPostsByPriority`: done on top, then none, Someday … Critical at the bottom), `PinnedBar.tsx`, `JumpButton.tsx` (`useScrolledAway`; also back-to-top in `EditorPane`/`MobileNoteView`), `useLongPress.ts`. Delete thread → `ConfirmDialog`. |
| Account preferences (v0.11) | `accounts/prefs.go`: whitelisted keys on `User.Prefs` (users.json), `GET/PATCH /api/me/prefs` (`api/account.go`). `NotesProvider` applies them over the local settings on sign-in (server wins; first use uploads this device's) and `updateSettings` pushes them — covers `notepadVault/Folder`, `notepadInTree`, `memoNoteVault/Folder`, so the Notepad is one note per account. Booleans travel as `"true"/"false"`. Offline or old backend: the device's own values stay. Not merged: existing Notepads at different locations stay separate. |
| Comments, menus, desktop main view (v0.10) | Post comments: `#### YYYY-MM-DD HH:MM` sub-sections under a post (`ThreadPost.comments`; `addThreadComment`/`replaceThreadComment`/`removeThreadComment`; `post.text` excludes them; they don't count for `lastActivity` and never show in the quick-notes stream), rendered by `threads/PostComments.tsx`; swiping a post left / the desktop hover button / the post sheet's Comment write a comment — on the phone under that post behind a count chip (`ThreadView` `detailPostKey` opens the topic page, whose composer sends to `detailPost`); on desktop inline (no page). Spinning a post off into a new thread is gone. Long press / right-click on a memo, post or comment opens a `MobileActionSheet` (the ⋮-menu look; `MemoBubble onLongPress`); multi-select only via the header select button. Desktop: no side panel — `page.tsx` `mainView` (`quick` | `thread`) replaces the editor in `<main>` (still `data-thread-panel` for FileTree's key handling); `QuickCapturePane`/`ThreadView` `variant="desktop"` center a `max-w-3xl` column; TopBar has a quick-notes tab next to the dashboard tab; palette command fires `OPEN_QUICK_NOTES_EVENT` (`threads/threadEvents.ts`, MobileApp handles it too). Opening a note/tab, a tab click or Escape leaves the view; closing a thread opened from quick notes returns there. |
| `src/app/page.tsx` · `layout.tsx` · `src/lib/shell.ts` | The only app page (`/`, `/note/…`, `/journal/…`; old `/m/…` redirects): picks the touch shell (`MobileApp`) or the desktop shell once at start, always automatically — `pickShell()`: touch screen without mouse (phones, tablets) or < 768 px → touch. Desktop shell composition lives here too. |
| `src/components/mobile/*` | Touch shell (`MobileApp`, phones and tablets): 4-pane pager (spaces · sidebar · note · right pane = TOC, or quick notes on the dashboard: `QuickCapturePane` (Notepad in the personal `home` store or a chosen notebook, optionally hidden from the tree — Settings › Features, `lib/notepad.ts` `notepadLocation`; selection mode (header button or long press) shows circles, the header then copies, edits, makes one note of, adds to an existing note (`NoteChooser` sheet: writable notes across spaces, search; `appendMemosToBody` at the end, written with `expectedUpdatedAt`, 409 → re-read and retry) or deletes memos with Undo) + `MemoBubble` (`@` chips, images) + `MemoComposer` (messenger-style pill: images, text, full screen, mic; round send button; full screen has a Markdown toolbar and continues lists on Enter — `lib/markdown-edit.ts` returns span edits, applied via `execCommand("insertText")` so native undo works; no headings: `###` lines are Notepad days / thread posts) + `useVoiceRecorder` (MediaRecorder; needs https) + `NotebookSheet`/`NotebookPicker` (bottom sheet of writable notebooks across spaces: memo-note target, Notepad location, "Move to…")). Menus (⋮ note menu, pill hamburger) are `MobileActionSheet` (Obsidian-style grouped bottom sheet); `CommandPalette` and `NoteHistoryPanel` use the same look (grab handle, rounded groups). `useScrollHideChrome` hides the note top bar, pill and floating buttons on scroll-down. Never focus a field in a pane that's off screen without `preventScroll`: the browser scrolls the pager to it. |

## Task → open these files
| You want to… | Open |
| --- | --- |
| Edit the note editor / toolbar | `MilkdownEditor.tsx`, `editor/toolbarActions.ts`, `NotesProvider.tsx` |
| Add/change a REST route | `api/handler.go` **and** `src/lib/api.ts` (keep in sync) |
| Change note metadata / frontmatter | `notes/frontmatter.go` (+ `store.go` if persistence changes) |
| Vault or collection management | `notes/vaults.go`, `notes/collections.go`, `handler.go`, `src/components/collections/*` |
| Collection item lookup (records, books) | `api/metadata.go` (Discogs; books: Google Books → Open Library → `api/dnb.go` Deutsche Nationalbibliothek, which goes first after Google for 978-3 ISBNs; search hits without an ISBN carry `gb:`/`ol:` ids), `collections/ItemEditor.tsx` |
| Note history / restore | `notes/history.go`, `NoteHistoryPanel.tsx` |
| Image / PDF upload / migration | `notes/images.go`, `handler.go` image routes (`uploadImage`: images 20MB, PDFs 50MB; `getImage`: PDFs served inline without the `sandbox` CSP, which breaks the browser's PDF viewer), `editor/pdfEmbed.ts` (`![name.pdf](url)` alone in a paragraph ↔ `pdf_embed` node; desktop: `<iframe>` viewer; touch and the Android app build: card + first page drawn by lazily imported pdf.js legacy build, worker via `new URL(…, import.meta.url)`; the app opens the card's "Open" download in the phone's PDF viewer; PDF file paste/drop lives in `MilkdownEditor.tsx` `handlePaste`/`handleDrop` because Crepe's upload plugin swallows every file; picking: `pickFile` there, `showOpenFilePicker` when available, else hidden input) |
| AI features | `api/ai.go`, `src/lib/ai.ts`, `AICommandPanel.tsx`; voice memos: `api.transcribeAudio` (`src/lib/api.ts`) + `mobile/useVoiceRecorder.ts`, endpoint from `transcriptionConfig()` in `lib/ai.ts` (own speech-to-text server `aiTranscribeBaseUrl`/`ApiKey` — its key is never mixed with the chat key — else the AI connection; optional `aiTranscribeLanguage`, forwarded only when set). The backend makes every upstream request, so base URLs must be reachable from the server (Docker: not 127.0.0.1). AI settings are per device (localStorage). |
| Accounts, login, invites | `backend/accounts/*`, `api/{auth,account,admin,access}.go`, `src/lib/api.ts` |
| Spaces, members, permissions | `notes/spaces.go`, `api/{spaces,access}.go`, `NotesProvider.tsx` (spaces state) |
| Offline / sync | `public/sw.js`, `offline-status.tsx`, `NotesProvider.tsx` (precache, refresh after sync/SSE reconnect) |
| Mobile / tablet UI | `src/components/mobile/*`, shell choice in `src/lib/shell.ts` |
| Add or change a setting | `AppSettings` + `DEFAULT_SETTINGS` in `NotesProvider.tsx`, the page in `src/components/settings/`, and the code that reads it (only add options that visibly do something) |
| Dashboard sections / layout | `src/lib/dashboard.ts` (section registry `DASH_SECTIONS`: name, column, has compact look; per-interface defaults; `dashLayout()` validates and fills new sections; `moveSection`; migration of the old `dash*` switches; quick action registry `QUICK_ACTIONS` + `dashActions(layout, shell)` = the `actions` section's `items`, default per interface), `settings.dashboardDesktop` / `dashboardTouch` (null = default), `settings/DashboardSettings.tsx` (edits the layout of the interface in use; `ActionPicker` chips under Quick actions), `components/dashboardActions.tsx` (icons + `useQuickActions` handlers shared by both dashboards), `WelcomeDashboard.tsx` (main + side column) and `mobile/MobileDashboard.tsx` render each section by id; the `threads` section reads `useOpenThreads()` (`threads/useAllThreads.ts`: unsolved, pinned → priority → activity). Every section with `modes` must look clearly different in Compact (one line, title only) and Detailed (preview/secondary line), on both shells. |
| Real-time updates | `api/events.go`, SSE handling in `NotesProvider.tsx` |
| Android app | `android/` (Kotlin shell), `backend/engine` + `backend/mobile` + `api/local.go` (engine, local mode), `src/lib/android-bridge.ts` + `android-back.ts` (`window.__nexoteAndroidBack`) + `isAndroidApp` branches (no SW, local mode UI, Settings › Storage, Settings › Server = `settings/ServerSettings.tsx`), `next.config.mjs` export build. Contracts: cookie `nexote_engine`, bridge messages `hello`/`info`/`share`/`chooseFolder`/`theme`/`ready` (both sides must change together). Try it: emulator from the android devshell, debug builds are inspectable over adb (`webview_devtools_remote_<pid>`); a local server is reachable from the emulator as `http://localhost:<port>` after `adb reverse tcp:<port> tcp:<port>`. Start time: `adb logcat -s Nexote` (the emulator's software GPU makes cold starts several seconds slower than a phone). |
| Pairing / devices | Server: `accounts/devices.go`, `api/devices.go` · web: `settings/DevicesSettings.tsx` (QR via `QrCode.tsx` = `uqr`, polls the list while the dialog is open), `lib/pairing.ts` (link/code parsing), `CodeScanner.tsx` (camera scanner shared with `IsbnScanner.tsx`), `next.config.mjs` rewrites `/pair` → `/` · engine: `engine/serversync` · app: `EngineHost.kt`. Dialogs opened from a settings page carry `data-overlay-dialog`, so Escape closes only them. |
| Sync (phone ↔ server) | `engine/serversync/{sync,side,state,scheduler,merge,listen}.go` (three-way merge against a base per device + local user + `<folder>/.nexote/folder-id` in `Host.StateDir()`, alignment re-key, offline copies, Notepad/daily merges; triggers: start, 2 s after local changes, server event stream `GET /api/sync/events` (device token, skips own writes, tags others'), every 2 min, `/api/local/sync/now`, gomobile `SyncNow`/`SyncNowWait`). Shared spaces: `structure` splits own vs shared (`splitShared`); `roleChanges` (owner ↔ editor/viewer moves a space between own and copies, keeping its base); the owned loops never see shared ids; `sharedSpaces` mirrors the server's shared structure one way and lets go of copies/vaults the server no longer lists (`letGoSpace`, `keepUnsynced`, `keep` → offline copies in `"<space> (offline copies)/<path>"` of the first regular vault of the user's oldest own space, attachments copied, `/api/vaults/<id>/` URLs rewritten; `keepVault` makes a "Personal" space if none). Scope sync: shared scopes first; `readOnly` (viewer) = server's notes/attachments/folders/labels/collections win, the device's changes become offline copies (`keepLocal`), only bookmarks/shortcuts go up. `e2e_test.go` (two real handlers, the main safety net; shared: `TestSharedSpaceAsEditorSyncsBothWays`, `…AsViewerIsReadOnly`, `TestSharedRoleChangesApplyOnTheNextSync`, `TestRevokedShareKeepsPhoneEditsAndTheServer`, `TestSharedCopiesNeedTheServersWord`, `TestSharedSpaceChangesReachTheDeviceStream`, `TestSpacesOutsideTheAccountStayOnTheServer`), `api/sync*.go`, app: `SyncWorker.kt` (15-min WorkManager job, `Mobile.startIfIdle`, skips when unpaired), `Engine.kt`; web: `SyncDot.tsx` + `lib/local-sync.ts` (shared 2-s status poll; spinner/tick/red dot in the app headers), `ServerSettings.tsx` (status, Sync now), `NotesProvider.tsx` (`rekey` map, any-different-`updatedAt` refetch), `QuickCapturePane.tsx` (`readNotepad()` re-resolves a merged-away Notepad, reloads on `NOTE_CHANGE_EVENT`/`TREE_CHANGE_EVENT`). |

## Do-not-break invariants
These are the things that silently corrupt data or hang clients if changed
carelessly. Comments already live next to each one — read them before editing.
- **Two locks in `Store`** (`store.go` struct): `mu` guards only the in-memory
  id→path index; `writeMu` serializes every read-modify-write mutation. Keep
  mutations under `writeMu`. Don't merge them or reads stop being concurrent /
  writes race (duplicate daily notes, clobbered edits, two notes picking one
  file name). Vault stores must come from `VaultRegistry.Store` (one cached
  instance per vault) — a fresh `NewStore` per request has its own `writeMu`
  and serializes nothing.
- **Note files are written write-then-delete** (`Store.write`): the new
  title-named file is renamed into place first; the previous file is removed
  only if it still holds the same id and isn't the same file (case-only rename
  on macOS/Windows). Keep that order on any new write path.
- **Optimistic concurrency** (`store.go` `Update`): `Update` returns
  `ErrConflict` if the note's `updatedAt` changed since read. Preserve this
  guard on any new mutation path. Editor saves always send
  `expectedUpdatedAt` (the cached version the editor started from) and merge
  on 409 — never drop that, or two people in a shared space overwrite each
  other's text again.
- **History snapshots** (`notes/history.go`): full-file copies under `.history/`,
  best-effort, nanosecond + counter suffix on collision. Don't delete on update.
- **SSE heartbeat** (`api/events.go:57-95`): a `: keepalive` comment every 20s
  keeps the Next.js `/api` proxy from timing out; slow readers are dropped, never
  block a writer. Requires `compress:false` in `frontend/next.config.mjs`.
- **Sync never deletes on a guess** (`engine/serversync`): the base only records
  what both sides accepted; a scope that became completely empty, an unknown data
  folder (new `.nexote/folder-id`) or an unreadable note propagates no deletions;
  offline copies exist on both sides before the server's version replaces the
  phone's. A shared copy (or one of its vaults) is removed only when a
  successful structure fetch that says `Shared: true` no longer lists it, and
  only after every note the scope's base doesn't hold in its current version
  was saved as an offline copy in the user's own space; a failed copy keeps it
  for the next run. Nothing is ever deleted on the server for a revoked share.
  Keep these guards (and their e2e tests) on any change to the merge.
- **The trash is not a note folder** (`notes/trash.go`): deleted notes live in
  `<store>/.trash/`, and every tree walk (List, findPath, SyncSnapshot,
  NormalizeFileNames, images, search, attachments) must skip it via
  `isInternalDir`, or trashed notes reappear as notes and sync re-uploads them.
  New delete paths go through `trashFile` (user/sync deletes) or
  `deleteNote(id, false)` only when the note lives on elsewhere (cross-store
  move). Git sync ignores `.trash/`.
- **Image path-traversal guard** (`notes/images.go` `safeImagePath`): all image
  reads/writes must stay under the vault root. Keep the guard on any new image route.
- **Every route is authorized** (`api/access.go`): handlers get stores only via
  `resolveStore`/`storeFor` (role check per request; no access → 404, read-only
  → 403). Never call `Registry.Store` from a handler without a role check, and
  route the pseudo vaults `journal`/`home` to the caller's own stores. In local
  mode a shared copy's member role is the server role, so viewer copies are
  read-only through the normal checks; the sync primitives' relaxed check
  (`contentNeed`) applies only in local mode, where `/api/sync/*` isn't served.
  The one deliberate exception is the public share (`api/share_public.go`):
  `/pub/{token}` and `/pub/{token}/images/…` are served outside `cors`/
  `authenticate` (dispatched in `Routes()` before the mux), resolve the note
  by its frontmatter `share` token across vault stores (never `journal`/`home`)
  and serve only the note itself plus the images its body references. Keep
  that allowlist; never route anything else under `/pub/`.
- **Sessions and invites store only token hashes**; changing requests must come
  from `NEXOTE_PUBLIC_URL`'s origin. SSE events go only to their audience.

## Commands
```bash
# backend (from backend/)
go build ./... && go vet ./... && go test ./...
go run .                       # serves :8080 (NEXOTE_PORT); prints the setup code while no account exists
go run . recover <username>    # one-time link that adds a passkey to an account

# frontend (from frontend/)
pnpm install                   # first time
pnpm typecheck                 # tsc --noEmit (there is no lint script)
pnpm dev                       # Next on :3000, proxies /api/* -> Go

# run both locally:
(cd backend && go run .) & (cd frontend && pnpm dev) & wait

# Docker: CI publishes ghcr.io/2tap2b/nexote (docker-compose.yml pulls it). Local
# builds have no .git, so pass the version for Settings › About:
NEXOTE_VERSION=$(git describe --tags --abbrev=0) NEXOTE_COMMIT=$(git rev-parse --short HEAD) docker compose up -d --build

# docs site (from docs/): Rspress, published to GitHub Pages by .github/workflows/docs.yml
pnpm install && pnpm dev

# Android app (nix develop .#android): engine AAR, then the APK
android/build-engine.sh        # NEXOTE_EXPORT=1 frontend build → backend/mobile/web → gomobile bind
(cd android && ./gradlew assembleDebug)   # release: NEXOTE_KEYSTORE_FILE/_PASSWORD, NEXOTE_KEY_ALIAS/_PASSWORD + -PnexoteVersion=X.Y.Z
(cd backend && go run ./cmd/nexote-local -home /tmp/nl -secret dev)   # engine on desktop :8092 (frontend/out; cookie nexote_engine=dev)
```
Dev proxy: `frontend/next.config.mjs` rewrites `/api/* → NEXOTE_BACKEND_URL ||
http://localhost:8080`. Prod = reverse proxy in front of both, or the Docker build.
`NEXOTE_PUBLIC_URL` (default `http://localhost:3000`) must be the address people
open: passkeys are bound to its host (https + a domain, or localhost) and the
backend refuses changing requests from other origins. In Docker set it in a
`.env` next to `docker-compose.yml`; recovery: `docker exec nexote nexote-backend recover <username>`.

Releases: pushing a `v*` tag runs `.github/workflows/release.yml`, which creates the
GitHub release with the commits since the previous tag, pushes the multi-arch
image to GHCR and attaches the signed APK (release key: repository secrets
`ANDROID_KEYSTORE_BASE64`, `ANDROID_KEYSTORE_PASSWORD`, `ANDROID_KEY_ALIAS`,
`ANDROID_KEY_PASSWORD`; never rotate it, installed apps only accept updates
signed with it); pushes to `main` alone release nothing. One minor release per
change request (`v0.6.0`), a patch for bugfixes (`v0.6.1`): annotated tag, push the
tag after `main`. User docs live
in `docs/` (https://2tap2b.github.io/nexote/) — update them with user-visible changes.

**Release notes are the annotated tag's message** (`release.yml` puts it above
the commit list). Write them long and detailed, in English, for the user, not
as a commit list: a `## What's new` section with one `###` heading per change
saying what changed, why (the bug or wish behind it), how to use it and where
it lives (e.g. Settings › Dashboard), plus a `## Fixes` section for bugfixes
and `## Upgrade notes` for anything a user must know (removed settings,
migrations, new defaults). Write the message to a file and tag with
`git tag -a --cleanup=verbatim -F notes.md vX.Y.Z` (without
`--cleanup=verbatim` git drops every line starting with `#`, i.e. all
headings); the first line is the title (`vX.Y.Z: short summary`), dropped
from the notes.

## Roadmap
Current backlog (trash, new-note location, templates, wikilinks, editor
behavior, …) and the settings rules: `wip-features.md`. Older feature plan
(tags, previews, multi-select, search filters, properties, dual-pane, calendar,
settings toggles): `.opencode/plans/notebook-navigator-features.md`.
