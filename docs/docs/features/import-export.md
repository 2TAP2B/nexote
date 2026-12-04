# Import and export

Every vault can be downloaded as a ZIP archive and any ZIP of Markdown files can be added to a vault. You find both in **Settings › Vaults › Import and export**; with several vaults, pick the vault there first.

## Export

**Export** downloads the vault as `<vault>-export.zip`:

- Every note as a Markdown file named after its title, in its folder. The frontmatter (id, dates, tags, collection fields) stays in the file.
- Every image and PDF of the vault under `attachments/`, in the same folder structure. The notes' image and PDF links are rewritten to point there (`![map](attachments/Travel/map.png)`), so the notes show their pictures in any Markdown app that opens the folder.

Viewers of a vault may export it too; an export only reads.

Use it as a backup you can open anywhere, to move a vault to another Nexote server, or to take your notes to another app.

## Import

**Import ZIP** adds the notes of an archive to the chosen vault. It replaces and deletes nothing:

- A Nexote export imports back exactly: folders, titles, frontmatter and attachments, with the links rewritten to this vault.
- Any ZIP of `.md` files works too. Files without frontmatter become notes titled after their file name; folders in the archive become folders in the vault.
- A note whose id already exists in the vault (the same archive imported twice) gets a new id, so nothing is overwritten; a title that exists gets a numbered file, as usual.
- Attachments are written next to the note that links to them (`attachments/…` links). Public share links are not carried over: a share belongs to the server it was made on.

The archive can be up to 200 MB. Only editors and owners can import into a vault.

Links that other apps write differently (for example Obsidian's `![[image.png]]` embeds) stay as they are; the images then need to be added again.
