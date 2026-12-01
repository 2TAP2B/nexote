# Development

Nexote is a Go backend and a Next.js frontend in one repository. In development they run as two processes; the Next.js dev server forwards `/api/*` to the backend, so the browser talks to a single origin.

## Development shell

The repository has a Nix flake with a development shell that provides Go 1.25, gopls, gotools, Node.js 22, pnpm, typescript-language-server, ripgrep and the GitHub CLI.

With [direnv](https://direnv.net/) the shell loads when you enter the directory (`.envrc` contains `use flake`):

```bash
direnv allow
```

Without direnv:

```bash
nix develop
```

Without Nix, install Go 1.25, Node.js 22 and pnpm yourself.

## Commands

Backend, from `backend/`:

```bash
go build ./... && go vet ./... && go test ./...
go run .                       # serves :8080 (NEXOTE_PORT); prints the setup code while no account exists
go run . recover <username>    # one-time link that adds a passkey to an account
```

Frontend, from `frontend/`:

```bash
pnpm install                   # first time
pnpm typecheck                 # tsc --noEmit (there is no lint script)
pnpm dev                       # Next.js on :3000, proxies /api/* to the backend
```

Both at once, from the repository root:

```bash
(cd backend && go run .) & (cd frontend && pnpm dev) & wait
```

Then open `http://localhost:3000`. The default `NEXOTE_PUBLIC_URL` is `http://localhost:3000`, so passkeys work locally without further setup. Point `NEXOTE_HOME` at a scratch directory (for example `.notes-dev/`, which is gitignored) to keep development data apart from `~/.nexote`.

Docker image from source:

```bash
NEXOTE_VERSION=$(git describe --tags --abbrev=0) \
NEXOTE_COMMIT=$(git rev-parse --short HEAD) \
docker compose up -d --build
```

This documentation site lives in `docs/` and is built with [Rspress](https://rspress.rs/):

```bash
cd docs
pnpm install
pnpm dev       # local preview
pnpm build     # static site in docs/doc_build
```

## Project layout

| Path | Contents |
| --- | --- |
| `backend/main.go` · `backend/server/` | Entry point: reads the environment, serves HTTP, and the `recover` command. `server.Open` opens the registries and accounts, starts git sync, adopts legacy data and normalizes file names; the Android engine uses it too. |
| `backend/engine/`, `backend/mobile/`, `backend/cmd/nexote-local/` | The Android app's engine: the API in local mode plus the frontend's static export on `127.0.0.1`, the gomobile facade, and a desktop runner of the engine. |
| `backend/api/` | HTTP layer. `handler.go` holds every route; `access.go` authorization; `auth.go`, `account.go`, `admin.go` accounts; `spaces.go` spaces and collections; `events.go` the SSE hub; `ai.go` the AI proxy; `metadata.go` and `dnb.go` collection lookups. |
| `backend/notes/` | Storage. `store.go` the note store; `frontmatter.go` the file format; `filenames.go` title-based file names; `vaults.go`, `spaces.go`, `collections.go` registries; `history.go` snapshots; `images.go` images; `bookmarks.go`; `gitsync.go`. |
| `backend/accounts/` | Users, sessions and invites (`store.go`), WebAuthn configuration and ceremonies (`passkeys.go`). |
| `frontend/src/app/` | Next.js app router: the desktop shell (`page.tsx`), the mobile app (`m/`), the invite page (`invite/[token]/`). |
| `frontend/src/components/` | UI. `NotesProvider.tsx` holds the app state; `MilkdownEditor.tsx` and `editor/` the editor; `mobile/` the mobile app; `settings/` the settings pages shared by both shells; `auth/` and `spaces/`. |
| `frontend/src/lib/` | `api.ts` (API client and shared types), `ai.ts`, `offline-db.ts`, `notepad.ts`, `note-utils.ts` and other helpers. |
| `frontend/public/sw.js` | Service worker for offline use. |
| `Dockerfile`, `docker-compose.yml`, `docker-entrypoint.sh` | Single-container build that runs both servers. |
| `android/` | The Android app: a Kotlin WebView shell around the engine, and `build-engine.sh`, which builds the frontend export and the engine library. |
| `docs/` | This site. |

`AGENTS.md` in the repository root is a detailed file index with a "task to files" table, written for coding agents and useful for people too.

## Architecture

### Backend

The backend uses only the Go standard library for HTTP, with method-pattern routing (`mux.HandleFunc("GET /api/vaults/{vaultId}/notes/{id}", ...)`). Its dependencies are `gopkg.in/yaml.v3` for frontmatter, `go-webauthn/webauthn` for passkeys and `go-git` for git sync.

- **Store.** Each vault is served by one `Store`, which reads and writes the note files and keeps an in-memory index from note id to file path. A store has two locks: one guards the index, the other serializes every read-modify-write change. Stores are cached per vault in the `VaultRegistry`, so all requests for a vault share the same locks.
- **Safe writes.** A changed note is first written under its new, title-based file name; the old file is removed afterwards, and only if it still holds the same id.
- **Conflicts.** An update carries the `updatedAt` the client last saw. If the note changed in the meantime, the store returns a conflict instead of overwriting it.
- **History.** Before each update the old version is copied to `.history/` (best effort; a failed snapshot never blocks a save).
- **Authorization.** Every request passes through `authenticate` (session cookie, origin check on changes). Handlers obtain stores only through `resolveStore`/`storeFor`, which check the caller's space role per request: viewers read, editors write, owners manage. A vault without access answers 404. The pseudo vault ids `journal` and `home` map to the caller's personal stores.
- **Events.** `events.go` fans out `note-change`, `tree-change` and `spaces-change` events over SSE to the users who can see them. A keep-alive comment every 20 seconds keeps proxies from closing idle streams, and slow clients are dropped rather than blocking writers.
- **AI and lookups.** The backend proxies AI requests to OpenAI-compatible services and queries Google Books, Open Library, the Deutsche Nationalbibliothek and Discogs for collections.

### Frontend

- **Two shells, one state.** `app/page.tsx` is the only app page. When it starts it picks the touch shell (`components/mobile/MobileApp`) or the desktop shell with `lib/shell.ts` (touch screen without a mouse, or a window under 768 px, gets touch; always automatic). Both wrap their UI in `AuthGate` and `NotesProvider`. `NotesProvider` holds all application state (spaces, vaults, notes, tabs, collections, tasks, bookmarks) and every create, update and delete action; components use it through `useNotes()`.
- **Editor.** `MilkdownEditor.tsx` configures Milkdown Crepe and adds Nexote's plugins from `editor/`: wikilink chips, the `@`/`[[` picker, block selection and inline code handling. Saves are debounced and serialized per note.
- **API client.** `lib/api.ts` mirrors the Go routes and holds the shared types. A route change touches both `backend/api/handler.go` and `frontend/src/lib/api.ts`.
- **Live updates.** `NotesProvider` listens on `/api/events` and reloads what changed.
- **Offline.** `public/sw.js` is the sync engine: it caches the app (every build file, listed by the `/sw-assets` route) and mirrors data GETs into IndexedDB, queues allowed writes in an outbox, applies them to the local copies, and replays them in order with `expectedUpdatedAt` (a conflict becomes an "(offline copy)" note). Notes get client-chosen ids (`newNoteId` in `lib/api.ts`), so a replayed create is idempotent. `lib/offline-status.tsx` detects the server and shows queue and sync reports; `lib/offline-db.ts` only counts and clears the outbox. AI, git, account and admin requests are never cached or queued.
- **Settings.** The pages in `components/settings/` are shared by the desktop dialog and the mobile settings screen. Options live in `AppSettings` in `NotesProvider.tsx` and are stored per device. A new option should only be added if it visibly changes something on every platform that shows it.
- **Production build.** `next.config.mjs` builds a standalone server and turns off response compression, which would otherwise break the SSE stream through the `/api` rewrite. `NEXOTE_EXPORT=1` builds the static export for the Android app instead (`out/`); routes that only exist on a server are named `*.standalone.ts(x)` and left out of it.

### Android app

The app runs the backend on the phone. `android/build-engine.sh` builds the frontend's static export, copies it into `backend/mobile/web/` and compiles `backend/mobile` with `gomobile bind` into an Android library. The Kotlin app (`android/`) starts the engine with the chosen data folder (`mobile.Start(folder, port, secret)`), sets the secret as a cookie and loads `http://127.0.0.1:<port>/` in a WebView.

- **Local mode.** The engine opens the folder with `server.Open` in local mode: there is one user, created on first start or taken from the folder's first admin, and every request acts as that user. `/api/auth/status` reports `local: true`, so the frontend shows no sign-in, accounts or sharing.
- **Only the app gets in.** Every request has to carry the `nexote_engine` cookie; the engine listens on `127.0.0.1` only, so other apps on the phone get 403.
- **Same origin across starts.** The app keeps the port, so the WebView's origin, and with it localStorage and IndexedDB, stays the same.
- **Bridge.** The app injects a `NexoteAndroid` object (`addWebMessageListener`, restricted to the engine's origin). The page sends `hello`, `chooseFolder` and `theme`; the app answers with `info` (data folder, version) and delivers content shared from other apps as `share`. System Back first asks the page through `window.__nexoteAndroidBack()` whether it closed an overlay.
- **No service worker.** The app build unregisters service workers: the engine is always on the phone, and a cached shell would outlive app updates.
- **Pairing.** The server's `POST /api/devices/pairing` creates a one-time code (16 Crockford base32 characters, 10 minutes, stored as a hash); the pairing link `<origin>/pair#<code>` keeps the code in the fragment. The engine (`backend/engine/serversync`) redeems it at `POST /api/auth/pair` for a device token, checks it with `GET /api/sync/hello` and stores the connection through the gomobile `Host` (Kotlin encrypts it with an Android keystore key), never in the data folder. On the server a device token is accepted only on `/api/sync/*`, and session cookies are not accepted there. The engine's HTTPS client trusts Android's system roots (including the updatable `/apex/com.android.conscrypt/cacerts`) plus the user-installed CAs the app passes in (`Mobile.setUserCAs`).
- **Sync.** Both sides run the same primitives (`backend/api/sync.go`): a manifest per scope (`journal`, `home`, every vault of a space the user owns or that is shared with them) with a content hash per note (`notes.ContentHash`, ids and timestamps blanked), attachments, folders, labels and lists, plus the structure (spaces with the user's role, vaults, collections, prefs). The server serves them for the device's user at `/api/sync/*` with the web's role rules (viewers read, editors change notes, folders and collections, owners the space and its vaults; a lower role is refused with `code: refused`); spaces shared with the user are listed only for `GET /api/sync/structure?shared=1`. The engine (`engine/serversync`) calls them in-process for the local user and runs a three-way merge against the base state of the last run, kept per device, local user and data folder id (`<folder>/.nexote/folder-id`) in the app's private state dir. Writes keep the source's timestamps (`Store.Import`) and snapshot the previous version; edits on both sides keep the server's version and create an "(offline copy)" note on both sides first; the Notepad and daily notes merge instead. The base only records what both sides accepted, a scope that became completely empty propagates no deletions, and an unreadable note skips its scope. Shared spaces live on the phone as copies (`notes.Space.Shared`: the local user is their only member, with the server role, so the local role checks apply); their structure follows the server only, a viewer's scope takes the server's state, and a copy the server no longer lists is removed after the phone's unsynced notes were saved as offline copies in the user's own space. The first sync re-keys the phone's own space and built-in vaults to the server's ids (rewriting `/api/vaults/<id>/` image URLs) and tells the page with a `rekey` event. Triggers: engine start, 10 s after a local change, every 2 minutes, `POST /api/local/sync/now`, the app's resume, and a 15-minute WorkManager job (`SyncWorker.kt`, `Mobile.startIfIdle` + `Mobile.syncNowWait`).

## Releases

Pushing a `v*` tag creates the GitHub release (with the commits since the previous tag as notes), publishes the Docker image `ghcr.io/2tap2b/nexote` for `linux/amd64` and `linux/arm64`, tagged `latest` and with the version number, and attaches the Android app as `nexote-<version>.apk`, signed with the release key from the repository secrets. Pushes to `main` alone don't release. Features get a minor version (`v0.6.0`), bugfixes a patch (`v0.6.1`).

## License

Nexote is licensed under the GNU Affero General Public License v3.0 (AGPL-3.0). If you run a modified version as a network service, you must offer its source code to its users.
