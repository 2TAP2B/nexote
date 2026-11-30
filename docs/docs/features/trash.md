# Trash

Deleted notes are not gone right away. They move to the trash of their vault, where you can restore them or delete them for good. After a set number of days (30 unless an admin changes it) Nexote deletes them for good on its own.

## What goes to the trash

- Notes you delete, in any vault, in the journal and in your quick notes.
- The notes in a folder you delete, subfolders included. Pictures and PDFs those notes show are kept with them; other files in the folder are deleted with it.
- Collection items, also when you delete a whole collection. The collection itself (its name and fields) cannot be restored.
- Notes deleted on another device: a deletion that arrives through [phone sync](./sync-and-offline) moves the note to the trash too.

Moving a note to another vault does not leave a copy in the trash.

## Restoring a note

Open **Settings › Trash**. It lists the deleted notes of every vault you can see, grouped by vault, plus your journal and quick notes. Each note shows the folder it was deleted from, when it was deleted and how many days are left.

**Restore** puts the note back into its folder, which is created again if it no longer exists. The note keeps its id, so links, the note history and its pictures work as before; bookmarks are not restored. If a note with the same title was created in that folder in the meantime, the restored note gets a numbered file name (`Ideas 1.md`), like any second note with that title. A note that came back in another way (for example through sync) cannot be restored a second time.

Restoring, deleting forever and emptying the trash need a connection to the server; offline the buttons report an error.

## Deleting for good

**Delete forever** (the bin next to a note) deletes one note, **Empty** deletes every note in that vault's trash. Both ask for a confirmation and cannot be undone: the note and its [version history](./editor#note-history) are removed from the server.

Members who can only view a space see its trash but cannot restore or delete anything.

## How long notes stay

**Keep deleted notes for** at the top of Settings › Trash is the number of days a note stays in the trash. It applies to every vault on the server. `0` keeps deleted notes until someone deletes them from the trash. Only admins can change it; everyone else sees the current value. In the Android app without a server you are the admin.

The server checks for expired notes when it starts and then every hour. Shortening the time deletes notes that are older than the new limit right away.

## Where the files live

The trash is a hidden `.trash/` folder inside each vault (and in each user's journal and home store). Every deleted note is a folder `.trash/<timestamp>-<noteId>/` with the note file under its old name and a `trash.json` that records the original folder and the deletion time. The retention setting is stored in `$NEXOTE_HOME/trash.json`. Git sync does not commit the trash. See [Data format](../reference/data-format#trash).
