# Android app

The Android app runs Nexote on the phone itself, without a server. Notes are Markdown files in a folder on the phone, in the same format as on a server, and the app shows the same [touch interface](./mobile-app) as the browser. Paired with your Nexote server, the app keeps the phone and your account in sync both ways, and keeps working without a connection.

## Install

The app is not in the Play Store. Every [release](https://github.com/2TAP2B/nexote/releases) has the APK attached as `nexote-<version>.apk`. It needs Android 8 or later.

[![Get it on Obtainium](/badge-obtainium.png)](https://apps.obtainium.imranr.dev/redirect?r=obtainium://app/%7B%22id%22%3A%22app.nexote%22%2C%22url%22%3A%22https%3A%2F%2Fgithub.com%2F2TAP2B%2Fnexote%22%2C%22author%22%3A%222TAP2B%22%2C%22name%22%3A%22Nexote%22%7D)

- **With Obtainium (recommended):** install [Obtainium](https://github.com/ImranR98/Obtainium), then open the badge above on the phone: it adds Nexote to Obtainium in one tap. Or add it by hand: **Add app** › `https://github.com/2TAP2B/nexote`. Obtainium installs the APK and offers each new release as an update.
- **By hand:** download the APK on the phone and open it. Android asks once to allow installs from the browser or file manager you used.

Updates install over the old version; the notes stay where they are. Every release is signed with the same key, so Android accepts each update.

## First start

1. Pick the folder for your notes. **Use this folder** takes `Documents/Nexote` in the phone's storage; **Choose another folder** opens the system folder picker.
2. Turn on **Allow access to manage all files** for Nexote on the settings page Android opens, then go back.

Android only lets an app work with files in a folder of your choice through this permission. Nexote uses it for that folder only.

A new folder starts with an empty Default vault. A folder that already holds Nexote data opens with its notes, for example after reinstalling the app.

Each later start shows the app the way you left it, right away: the app keeps a picture of its last screen and shows it from the moment you tap the icon until your notes are loaded, then fades into the live app (on the very first start, after changing the folder, or after turning the phone, you see the Nexote logo with a spinning ring instead). Screens a start doesn't come back to (Settings, a menu or dialog, an open thread) are never kept: leaving the app from there, the next start shows the picture of the last start instead. When the app opens on the dashboard or on quick notes (**Settings › General › Open on start**), the picture is that page as it looked at the last start. Meanwhile the app starts its engine and the browser view at the same time, loads everything the last start needed in one go, and only shows the live page once it has its data, so you never see a half-loaded screen.

### Start time

**Settings › About › Start time** shows how long the last start took, from tapping the icon to your notes on screen, and where the time went: Android starting the app, the engine opening your folder (with its parts indented below), the browser view, loading the page and its data. Cold starts (the app wasn't running) take longer than warm ones (it was still in memory). **Copy debug info** on the same page includes the whole timeline, every request listed; with USB debugging, `adb logcat -s Nexote` prints it too.

## What works

Everything in the interface works on the phone alone: notes, the editor, journal, tags, search, collections, [Quick notes](./quick-notes) and threads, images, PDFs and note history. **Open** on a PDF shows it in the phone's PDF viewer.

- **Accounts:** there is no sign-in. The app has one local user, so sign-out, passkeys and git sync are hidden. Paired with a server, the app shows your account there and manages people: see [People and members](#people-and-members) and [Account](#account).
- **AI and voice memos:** the phone connects to your AI and speech-to-text endpoints directly. The addresses in **Settings › AI** must be reachable from the phone, for example in the home network or over Tailscale. See [AI](./ai).
- **Sharing to Nexote:** in the share menu of another app, **Nexote** opens Quick notes with the shared text or link in the composer and shared images attached. Nothing is posted until you send it.
- **Back button:** Back closes the open sheet, dialog or settings page first, then returns to the note pane, then to the previous note. With nothing left to go back to, it leaves the app.
- **Dark mode:** the status and navigation bars follow the app's theme.

## Settings › Storage

**Settings › Storage** shows the folder the app uses. **Change folder** opens the system folder picker. Another folder is a separate set of notes on the phone: the notes in the old folder stay there, and the app opens the new folder's notes, or an empty set. When the phone is paired, the new folder is merged with your account like a first sync.

## Sync with your server

### Pairing

1. On the server, open **Settings › Devices** and choose **Connect**. It shows a QR code, the server address and a code, valid for 10 minutes and usable once.
2. In the app, open **Settings › Server** and choose **Scan QR code**. Without a camera, or on the same phone, use **Copy link** on the server and paste the link in the app, or enter the address and the code.

The app gets a key of its own that only works for syncing: it can't sign in to the server or change the account. The server keeps only a hash of it; the app keeps it encrypted with a key from the Android keystore, outside the notes folder. **Settings › Devices** on the server lists the paired phones with their last sync, and **Disconnect** there stops the key at once. A phone that hasn't contacted the server for 180 days is disconnected automatically.

The server address has to start with `https://` and have a certificate Android trusts: a public one, or one from a certificate authority you installed on the phone under **Settings › Security › Encryption & credentials**. Plain `http://` only works for `localhost`, for development.

### What syncs

Everything in the spaces you own on the server and in the spaces other people share with you: vaults with their notes, folders and folder colors, images and PDFs, collections, bookmarks and shortcuts, plus your journal and Quick notes, and where your Notepad lives. Note history, AI settings and the server's settings don't sync.

Changes reach the other side within seconds: the server tells the phone immediately when something changed there, and the phone syncs about 2 seconds after you stop typing. A small indicator in the top bar shows it: a spinning circle while a sync runs or is waiting, a green check for a moment when it finished, and a red dot when the last sync failed (tap it for details). The phone also syncs when the app opens and, in the background, about every 15 minutes when there is a network connection — changes made while the app is closed reach the phone then. **Settings › Server** shows when it last synced and has **Sync now**.

### The first sync

The first sync after pairing merges both sides; nothing is deleted. The phone's own space, its Default vault and its Collections vault become the matching ones of your account, other vaults are copied over in both directions, and if both sides have a Notepad or a journal entry for the same day, their entries are combined into one.

### Changes on both sides

- A note changed only on one side is updated on the other side, and a deleted note is deleted on the other side too. The last version of a note that sync deletes stays in that side's note history.
- A note changed on both sides keeps the server's version. The phone's version is saved next to it as "*title* (offline copy)", on the phone and on the server. **Settings › Server** says how many offline copies the last sync made.
- A note deleted on one side but changed on the other is kept.
- An emptied or replaced notes folder never empties your account: the app keeps an id in the folder's hidden `.nexote` folder, and a folder it doesn't recognize is merged like a first sync.

**Disconnect** in the app unpairs the phone and stops syncing; the notes on it stay.

### Shared spaces

A space someone shares with you on the server shows up in the app's space switcher like on the server, with the same role, and works offline too:

- **Editor:** you read and change its notes, folders and collections on the phone, and the changes sync like those in your own spaces (a note changed on both sides keeps the server's version and gets an offline copy next to it). The space itself and its vaults belong to its owner: renaming them and adding or deleting vaults happen on the server, and the app refuses them.
- **Viewer:** the space is read-only on the phone, as on the server. Only your own bookmarks and shortcuts in it sync back.

When the owner changes your role, the app follows at the next sync. If you were an editor with changes the server hadn't received yet and are now a viewer, those changes are saved as "*title* (offline copy)" in your own space instead, in a folder named "*space* (offline copies)" in your first vault, and the shared note shows the server's version.

When the owner removes you from the space or deletes it, the app removes its copy at the next sync. Nothing is deleted on the server. Notes you changed or added on the phone that hadn't synced yet are saved first, the same way, as offline copies in your own space (with their images), so they reach your account. A vault the owner deletes from a shared space is handled the same way. Only the server's own answer counts: when the server can't be reached, or runs an older version that doesn't sync shared spaces, the app leaves its copies alone.

### People and members

While the app is paired, it manages people on the server, as your server account and with its rights. These pages need a connection; the server checks every change, as in the browser.

- **Space members:** in a space's settings (long-press the space in the space pane, or **Space settings**), the owner sees the members, changes their roles (Owner, Editor, Viewer), removes them and adds people with an account on the server. Members of a space shared with you see the member list and can leave the space. The app syncs right after a change, so roles and member counts arrive on the phone. Without a pairing, the space settings say that pairing is needed to share a space.
- **Users (admins):** if your server account is an admin, **Settings › Users** appears. The **Accounts** group lists them with a picture, their role and when they were last active; tapping one opens a menu with the role (Admin/Member), a recovery link and deactivating (with a confirmation; reactivating works the same way). **Open links** lists unused invite and recovery links with their expiry and can revoke them; used and expired ones are folded away below. **Create invite link** makes a link for a new member or admin. All links point to the server; copy and send them privately.

### Account

**Settings › Account** is your paired server account: the profile card with picture, display name, `@username` and role badge, then display name and username. The picture and the name can be changed here (the server accepts the change at once); the passkeys are listed and can be renamed or removed, but new ones are added in the browser — a passkey belongs to the server's website, and the page says where. Instead of signing out, the last row opens **Settings › Server** for the sync status and Disconnect. Without a pairing, the settings list shows a card that leads to the pairing instead.

## Your files

The folder has the same layout as a server's data directory (see [Data format](../reference/data-format)): the vaults are folders of `.md` files, next to a few JSON files for spaces and settings. Other apps can open and back up the notes, and a sync tool such as Syncthing can copy the folder to other devices. Nexote reads the files from disk, so changes made by other apps show up when a list or note loads again. Don't edit a note in another app while it is open in Nexote: the next save in Nexote can replace that edit.

The app's engine accepts connections only from the app itself on the phone: it listens on `127.0.0.1` and checks a secret that only the app's own window knows.

## Build it yourself

The app is the frontend's static export plus the Go backend, compiled for Android with gomobile, in a small Kotlin app (`android/`). With Nix:

```bash
nix develop .#android
android/build-engine.sh                       # frontend export + engine library
cd android && ./gradlew assembleDebug         # app/build/outputs/apk/debug/
```

`build-engine.sh` needs `ANDROID_HOME` and `ANDROID_NDK_HOME`, which the devshell sets. Debug builds can be inspected in Chrome's `chrome://inspect`.
