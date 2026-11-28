# Introduction

Nexote is a markdown editor heavily influenced by Obsidian. It works in three ways:

- **On the phone only.** The [Android app](../features/android-app) is a local markdown editor: notes stay as `.md` files in a folder on the phone, no server and no account needed.
- **On your own server.** A small Go backend and a Next.js frontend, used in any browser: a desktop interface with mouse and keyboard, and a touch-first interface on phones and tablets, at the same address.
- **Both, synced.** Pair the Android app with your server by QR code, and the phone's folder and your account sync both ways.

![The desktop editor](/screenshots/desktop-editor.png)

## Why Nexote

Nexote started as a personal tool, built around how its author works every day:

- **A nicely designed app.** Day-to-day work happened in Obsidian, so many design decisions come from there: vaults of plain markdown files, wikilinks, the command palette, the settings layout. Nexote should feel as calm and polished, on the desktop and on the phone.
- **Super fast quick notes.** The quickest way to remember something was a message to yourself in Telegram or Signal. [Quick notes](../features/quick-notes) work the same way: open, type, send - the memo lands in a Notepad note, not in a chat app.
- **Speech-to-text.** Talking is faster than typing on a phone, so voice memos are transcribed by your own speech-to-text server (speaches, whisper.cpp) or an AI endpoint.
- **Threads for software projects.** A memo can grow into a thread with replies over days, priorities, pins, solved and done marks - a small issue board for each project.
- **Small, fast and browser compatible.** No database, no Electron: a Go binary, plain files and a web app that runs in any modern browser.
- **Sync with an Android app.** The same interface as an app on the phone, which works offline and on its own, and syncs with the server when you want it to.

## Security status

Nexote is developed for a private network. The author runs it behind a local DNS with TLS certificates from a DNS-01 challenge, so there is no public-facing instance. Accounts use passkeys, tokens are stored only as hashes and changing requests must come from the configured origin, but the server has **not** been hardened or audited for exposure on the public internet: no route is rate limited (including the short setup code shown before the first account exists) and there has been no security review. Keep it inside your LAN or a VPN such as Tailscale or WireGuard; if you do expose it, put an authenticating reverse proxy in front of it.

## Influence of Obsidian

Much of the vocabulary and behavior comes from Obsidian:

- Notes are grouped in **vaults**, which are directories of markdown files with nested folders.
- Notes link to each other with `[[Title]]` wikilinks.
- Tags are written inline as `#tag`, tasks as `- [ ]` checklist lines.
- There is a command palette, a daily note (the journal), bookmarks and a table of contents.
- The settings follow the Obsidian 1.11 layout: pages of grouped rows, each change applies immediately, there is no save button.
- Notes always save automatically.

Nexote is not compatible with Obsidian plugins or its `.obsidian` configuration folder. Because a note is an ordinary markdown file, the files themselves can be opened in other editors.

## Data model

Nexote stores everything under one data directory (`NEXOTE_HOME`, by default `~/.nexote`). Each vault is a folder of note files. A note is a single `.md` file named after its title; a YAML frontmatter block holds its metadata (a stable random `id`, the title, the folder path, timestamps, tags and collection fields) and the rest of the file is the markdown body. Accounts, spaces and vault registrations are small JSON files next to the vaults. Every save keeps a full copy of the previous version in a hidden `.history` folder. See [Data format](../reference/data-format) for the details.

![The desktop dashboard](/screenshots/desktop-dashboard.png)

## Planned

The following are not implemented yet and are tracked as planned work:

- A trash folder instead of permanent deletion.
- Updating `[[links]]` when a note is renamed, and a backlinks pane.
- Note templates and journal settings (date format, folder, template).
- A choice of default location for new notes.
- Retention limits for note history.
- Editable keyboard shortcuts.

## Next steps

- [Getting started](./getting-started): run Nexote with Docker Compose.
- [Configuration](./configuration): environment variables and where settings are stored.
- [Editor](../features/editor) and [Mobile app](../features/mobile-app): what the interface can do.
