<div align="center">

<img src="docs/public/logo.svg" alt="Nexote logo" width="96" height="96">

# Nexote

Obsidian-style markdown notes - as a local editor on your Android phone, on your own server in any browser, or both, synced.

[![Latest release](https://img.shields.io/github/v/release/2TAP2B/nexote?style=flat)](https://github.com/2TAP2B/nexote/releases/latest)
[![License: AGPL-3.0](https://img.shields.io/badge/license-AGPL--3.0-blue?style=flat)](LICENSE)
[![Docs](https://img.shields.io/badge/docs-2tap2b.github.io%2Fnexote-7c6ff0?style=flat)](https://2tap2b.github.io/nexote/)
[![Go 1.25](https://img.shields.io/badge/Go-1.25-00ADD8?style=flat&logo=go&logoColor=white)](https://go.dev/)
[![Next.js 16](https://img.shields.io/badge/Next.js-16-000000?style=flat&logo=nextdotjs&logoColor=white)](https://nextjs.org/)

</div>

## What it is

Nexote is a small, fast markdown editor heavily influenced by Obsidian. You can use it in three ways:

- **As a local markdown editor on your phone.** The Android app keeps your notes as `.md` files in a folder on the phone. No server, no account.
- **On your own server, in any browser.** A Go backend and a Next.js frontend: a desktop interface with mouse and keyboard, and a touch-first interface for phones and tablets at the same address.
- **Both, synced.** Pair the Android app with your server by QR code and they sync both ways; a note changed on both sides is kept as an offline copy instead of being lost.

There is no database: a note is a `.md` file with YAML frontmatter, named after its title, in a folder of a vault. You can read, back up or move it with any tool.

## Why I built it

- **I want a nicely designed app.** My day-to-day notes lived in Obsidian, so I took a lot of design decisions from there: vaults, wikilinks, the command palette, the settings layout, the calm look.
- **I need super fast quick notes.** For years my fastest notebook was a message to myself in Telegram or Signal. Nexote's Quick notes work the same way - open, type, send - but the memos land in my own notes.
- **I need speech-to-text.** Voice memos are transcribed by my own speech-to-text server (speaches, whisper.cpp) or any OpenAI-compatible endpoint.
- **I need threads for my software projects.** A memo grows into a thread with replies over days, priorities, pins and solved/done marks - a small issue board per project.
- **I want everything small, fast and browser compatible,** with sync to an Android app that also works on its own.

## Security status

> [!WARNING]
> I run Nexote only in my private network, behind a local DNS with TLS certificates from a DNS-01 challenge. There is no public-facing instance, and the server has **not** been hardened or audited for the public internet (no rate limiting, no security review). Keep it in your LAN or behind a VPN such as Tailscale or WireGuard.

<p align="center">
  <img src="docs/public/screenshots/readme-dashboard.png" alt="The Nexote dashboard" width="100%">
</p>

More screenshots, including the phone app, are in the [documentation](https://2tap2b.github.io/nexote/).

## Features

**Editor**
- Rendered and raw markdown views, with a per-device default.
- `[[Title]]` and `[[Title|label]]` wikilinks shown as clickable chips; a missing note is created on click.
- Obsidian/GitHub callouts (`> [!info]`) as colored boxes and `==highlights==`, stored as plain, portable markdown (optional).
- Formatting toolbar on desktop and above the keyboard on phones.
- Note picker on `@` or `[[`, slash menu, and a date insert with a configurable format.
- Block selection mode to copy, cut or delete whole blocks on touchscreens.
- Inline `#tags`, `- [ ]` tasks collected across vaults, and a full history of every note with restore.
- Trash: deleted notes can be restored for 30 days (configurable), then they are removed for good.
- Daily journal, command palette with full-text search, tabs, bookmarks, table of contents, color schemes.
- Customizable dashboard: quick actions, recent notes, collections, calendar, shortcuts, bookmarks, tasks, open threads, tags.
- Note tree with card view (previews), sort by name, last edited or created, note counts, a **+** on every vault and folder for a new note right there, and a tree that follows the open note.

**Mobile and tablet app**
- Touch interface for phones and tablets at the same address as the desktop one, chosen per device (switchable in Settings › General).
- Four swipeable panes: spaces, note tree, note, and table of contents or quick notes.
- Bottom pill navigation, bottom sheets, a toolbar above the keyboard, chrome that hides while scrolling, haptic feedback.
- Android app that works without a server: notes stay as Markdown files in a folder on the phone, "Share to Nexote" opens Quick notes, and once paired with your server by QR code (Settings › Devices) it syncs both ways, with offline copies when a note changed on both sides. The signed APK is attached to every [release](https://github.com/2TAP2B/nexote/releases) (Obtainium works with this repository).

**Quick notes**
- Messenger-style Notepad for short memos, with images and `@` note links.
- Select memos to edit, copy, delete (with undo), turn them into a note or add them to a thread.
- Swipe a memo left to turn it into a thread: replies over days, comments, `#tags`, priorities, pins, solved threads and done posts (with a switch to hide them), posts sorted by time or by priority, and a Threads view on desktop and phone.
- Voice memos, transcribed by your own speech-to-text server (speaches, whisper.cpp) or your OpenAI-compatible endpoint.
- The Notepad is private by default or lives in a vault of your choice.

**Collections**
- Typed sets of notes with text, number, yes/no and date fields, shown as a cover gallery.
- Built-in Books and Vinyls collections.
- Lookups from Google Books, Open Library, the Deutsche Nationalbibliothek and Discogs, with an ISBN barcode scanner.

**Spaces and accounts**
- Passkey-only sign-in, no passwords.
- Admin-created invite links (7 days) and recovery links (24 hours).
- Shared spaces with owner, editor and viewer roles; private by default.

**Sync and offline**
- Live updates in every open tab over server-sent events.
- Installable PWA that works offline: edit, create and delete notes without a connection; changes sync in order on reconnect, and a conflicting offline edit is kept as a copy instead of being lost.
- Optional git sync of the whole data directory, with push and pull to a remote.

**AI**
- Any OpenAI-compatible endpoint: rewrite, change tone, translate, custom prompts, note titles.
- Requests go through the backend; the connection is configured per device.

## Install the Android app

<a href="https://apps.obtainium.imranr.dev/redirect?r=obtainium://app/%7B%22id%22%3A%22app.nexote%22%2C%22url%22%3A%22https%3A%2F%2Fgithub.com%2F2TAP2B%2Fnexote%22%2C%22author%22%3A%222TAP2B%22%2C%22name%22%3A%22Nexote%22%7D"><img src="docs/public/badge-obtainium.png" alt="Get it on Obtainium" height="48"></a>

The app is not in the Play Store. Install [Obtainium](https://github.com/ImranR98/Obtainium) on your phone and open the badge above there: Nexote is added in one tap, and Obtainium offers every new release as an update. By hand in Obtainium: **Add app** › `https://github.com/2TAP2B/nexote`. Or download `nexote-<version>.apk` from the [latest release](https://github.com/2TAP2B/nexote/releases/latest). Android 8 or later; every release is signed with the same key. The app works on its own; pairing it with a server is optional ([Android app docs](https://2tap2b.github.io/nexote/features/android-app)).

## Quick start (server)

Nexote ships as one container image for `linux/amd64` and `linux/arm64`: `ghcr.io/2tap2b/nexote`.

```bash
git clone https://github.com/2TAP2B/nexote.git
cd nexote
echo "NEXOTE_PUBLIC_URL=https://notes.example.com" > .env
docker compose pull
docker compose up -d
```

`NEXOTE_PUBLIC_URL` must be the address people open in the browser. Sign-in uses passkeys, which browsers only allow over https on a domain name (or on `localhost`), so put a reverse proxy with TLS in front of port 3000. A certificate from a DNS-01 challenge (for example with Caddy or Traefik) works for a domain that only resolves inside your network, so you get https without exposing the server. Without `.env` the URL defaults to `http://localhost:3000`, which is enough to try Nexote on the same machine.

On first start the server prints a setup code:

```bash
docker compose logs nexote
# No account exists yet. Open https://notes.example.com and create the admin account with the setup code: XXXX-XXXX
```

Open the URL, enter the code, choose a username and create a passkey. This first account is the admin.

To update: `docker compose pull && docker compose up -d`. To pin a release, set `NEXOTE_TAG=0.1.0` in `.env`. Lost all passkeys: `docker exec nexote nexote-backend recover <username>` prints a one-time recovery link.

See [Getting started](https://2tap2b.github.io/nexote/guide/getting-started) and [Configuration](https://2tap2b.github.io/nexote/guide/configuration) for reverse proxy notes, building from source and all environment variables.

## Development

The repository has a Nix flake with Go 1.25, Node.js 22, pnpm and the language servers. With [direnv](https://direnv.net/):

```bash
direnv allow        # or: nix develop
```

Backend (from `backend/`):

```bash
go build ./... && go vet ./... && go test ./...
go run .                       # serves :8080 (NEXOTE_PORT); prints the setup code while no account exists
go run . recover <username>    # one-time link that adds a passkey to an account
```

Frontend (from `frontend/`):

```bash
pnpm install                   # first time
pnpm typecheck                 # tsc --noEmit
pnpm dev                       # Next.js on :3000, proxies /api/* to the backend
```

Both at once, from the repository root, then open http://localhost:3000:

```bash
(cd backend && go run .) & (cd frontend && pnpm dev) & wait
```

Android app (JDK, Android SDK/NDK and an emulator come from the flake's `android` shell):

```bash
nix develop .#android
android/build-engine.sh                          # frontend export + Go engine (gomobile) → android/app/libs
(cd android && ./gradlew assembleDebug)          # android/app/build/outputs/apk/debug/
# The app's engine on desktop (:8092), serving frontend/out from `NEXOTE_EXPORT=1 pnpm build`;
# a browser needs the cookie nexote_engine=dev.
(cd backend && go run ./cmd/nexote-local -home /tmp/nexote-local -secret dev)
```

[AGENTS.md](AGENTS.md) is a file index and map of the code base. The [development guide](https://2tap2b.github.io/nexote/reference/development) describes the architecture.

## Documentation

Full documentation: https://2tap2b.github.io/nexote/

## License

Nexote is licensed under the [GNU Affero General Public License v3.0](LICENSE).
