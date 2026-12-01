# Sync and offline

The server holds the only copy of the notes that counts. Browsers stay in sync with it through a live event stream, keep a local copy for offline use, and queue changes made without a connection. The [Android app](./android-app) keeps a full copy on the phone and syncs it with your account both ways, within seconds of a change. Separately, an admin can back up the whole data directory to a git repository.

## Live updates

Every open Nexote tab keeps a server-sent event connection to `/api/events`. The server sends these kinds of events:

| Event | Sent when | What the browser does |
| --- | --- | --- |
| `note-change` | A note was saved | Reloads the note if it is open and the server has another version of it (newer, or older from a phone with a slow clock). A note you typed in during the last 1.5 seconds is left alone. |
| `tree-change` | Notes or folders were created, moved or deleted | Reloads the note list of that vault. |
| `spaces-change` | Spaces, members or vaults changed | Reloads spaces and vaults. |
| `presence` | Someone types in a note (at most every 8 seconds) | Shows "*Name* is editing" at the top of that note for about 20 seconds. Nothing is stored. |

Events only go to people who can see the vault or space; changes to your journal and personal Notepad go only to you. If the connection drops, the browser reconnects after a few seconds.

A reverse proxy in front of Nexote must not buffer this stream. See [Reverse proxy and https](../guide/getting-started#reverse-proxy-and-https).

### Editing the same note together

Several people can have the same note open in a shared space. Each save says which version it was based on; when someone else saved in between, the server refuses it, and Nexote combines both versions line by line:

- **Different lines** (or paragraphs) changed: both changes are kept and saved together. Your editor shows the combined text as soon as you pause typing.
- **The same lines** (or neighbouring ones) changed by both: the note keeps the other person's text, your version is saved as a new note "*Title* (conflict copy)" next to it, and a message tells you so. Nothing is lost; every earlier version is also in the note's history.

This is not character-by-character live editing: you see the other person's changes when they pause (about a second after their last keystroke) and you pause too.

## Offline use

Nexote installs as an app (PWA) and keeps working without a connection. "Offline" includes the case where the network is fine but the Nexote server can't be reached. Production builds register a service worker; data is kept in the browser's IndexedDB.

**What is available offline:**

- The whole app (desktop and touch interface, including the editor), cached when the service worker installs. Each new version replaces the cache.
- Spaces, the vault list, each vault's note list and folders, bookmarks, shortcuts, tags, collections and the journal list, saved in the background while you're online.
- Note contents: notes you've opened, plus open tabs, bookmarked notes, the Notepad and the 50 most recently edited notes, which are downloaded in advance.
- Today's journal, if you opened it once while online.
- Images you've viewed or uploaded on that device.

If the server can't be reached when the app starts, it opens for the account that was last signed in on that device.

**What you can change offline:**

| Works offline (queued) | Needs a connection |
| --- | --- |
| Edit notes and journal entries, Notepad and quick notes | Move or copy notes, rename or delete folders |
| Create and delete notes | Image uploads and attachments |
| Bookmarks and shortcuts | Restoring a note from history, task changes from the task list |
| Create folders | Vault, space, collection and tag management, settings |

An action that needs a connection fails with "You're offline. This change needs a connection to the server." A note that isn't saved on the device shows "You're offline and this isn't saved on this device yet."

**How syncing works:**

- Queued changes are shown right away in the app, also after a reload, and survive closing the browser.
- Several edits of the same note are combined into one change.
- The indicator at the top shows "Offline" with the number of waiting changes, then "Syncing…".
- The app checks every 15 seconds whether the server is back, and also when the browser reports a connection or the app comes to the front. On Android, Chrome also syncs after the app was closed.
- Changes are sent in the order they were made. Notes created offline keep their id, so a change sent twice never creates a duplicate.
- If the session has expired, sending stops and the queue is kept until you sign in again.

**Conflicts never lose text.** Each queued edit remembers which version of the note it started from. If the note was changed on another device in the meantime, the server version stays and your offline text is saved as a new note "*Title* (offline copy)" next to it. The same happens if the note was deleted meanwhile. A notice tells you which notes this affected. Edits made while online are saved directly; the last save wins.

Requests to the AI, git, account and admin endpoints are never cached or queued. The [trash](./trash) can be looked at offline, but restoring or emptying it needs the server.

**Deletes go to the trash everywhere.** A note deleted offline, on another device or by the Android app's sync lands in the [trash](./trash) of the store it was deleted from, so a delete that reached the server by mistake can be undone there.

Signing out warns about changes that haven't been sent yet, then clears the cached data and the queue on that device (the app itself stays cached). Signing in as a different account warns the same way.

**Limits:** a daily journal for a day you haven't opened online can't be created offline.

## Git sync

Admins can enable git sync in **Settings › Git sync**. It turns the data directory (`NEXOTE_HOME`) into a git repository and commits changes automatically, which gives a full version history of all notes and an off-site backup when pushed to a remote.

**What is committed:** the whole data directory, with notes named after their titles, so the repository reads like the vaults themselves. Excluded are the `.history` snapshot folders, the `.trash` folders, `git.json` (it holds the remote credentials), and everything in `auth/` except `users.json`, which contains only public passkey data. Images can be excluded with **Include images**.

**Settings:**

| Setting | Effect |
| --- | --- |
| Git sync | Turns it on. The repository is created when needed. |
| Remote URL, Branch | Where to push and pull. The branch defaults to `main`. |
| Author name, Author email | Commit author. Defaults: `Nexote`, `nexote@localhost`. |
| Push after every commit | Push automatically after each commit. |
| Sync on a timer | Commit and push every 1 to 60 minutes. |
| Include images | Commit image files (on by default). |
| Username, Password or token | Credentials for HTTPS remotes. A token alone works for GitHub, GitLab and Gitea. |

Saves are committed shortly after they happen; a burst of edits produces one commit. The settings page shows the repository status (uncommitted changes, branch, remote, how far ahead or behind the remote it is) and has **Pull** and **Push** buttons.

For SSH remotes, the server uses its SSH agent (`SSH_AUTH_SOCK`) or a key in `~/.ssh` (`id_ed25519`, `id_ecdsa` or `id_rsa`) of the user running the backend. In the Docker container neither exists by default, so an HTTPS remote with a token is the simpler choice.

The settings, including the credentials, are stored in `NEXOTE_HOME/git.json` with file mode 0600.
