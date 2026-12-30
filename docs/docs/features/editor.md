# Editor

The editor is built on [Milkdown Crepe](https://milkdown.dev/). Notes are stored as markdown; the editor only changes how they are displayed while you write.

## Rendered and raw view

Each note can be edited in two views:

| View | What you see |
| --- | --- |
| Rendered | Formatted text with headings, lists, tables, images and link chips. |
| Raw markdown | The markdown source in a plain monospace text field. |

The toggle button in the note header (on mobile, the round floating button at the bottom right) switches the current note. Both views save the same way.

In a long note, a small arrow at the bottom right appears once you have scrolled down a good way; it scrolls back to the top. On phones it hides while the keyboard is open.

The view a note opens in is set in **Settings › Editor › Editing › Default view** ("Rendered view" or "Raw markdown"). Changing it also switches the note that is open.

Markdown pasted into the rendered view is formatted, whether it comes from a plain text editor, a code editor (VS Code, a web editor), a phone or Markdown source shown on a web page. This includes text a phone keyboard inserts from its clipboard history (such as Gboard's clipboard), which types the text in instead of pasting it. Formatted content (copied from a web page or a document) keeps its formatting. Code copied from VS Code in another language becomes a code block in that language.

Related display options in **Settings › Editor**:

- **Font**: Inter (default), System font, Lora or JetBrains Mono. Applies to the rendered view.
- **Readable line length**: limits the rendered text to a narrow column. On phones narrower than 800 px the option is hidden.
- **Code blocks › Font size**: 11 to 20 px, default 13. The text size of code blocks in the rendered view, independent of the body text.
- **Raw markdown › Font size**: 12 to 24 px, default 16. Applies to the raw view.

## Wikilinks

Notes link to each other with Obsidian-style wikilinks:

```markdown
See [[Project plan]] and [[Meeting notes|yesterday's meeting]].
```

In the rendered view a link appears as a chip showing the title or the label after `|`. The file keeps the plain `[[...]]` text, without escaping, so other markdown tools read it unchanged.

Clicking a chip opens the note with that title. Nexote looks in the active space first, then in your other spaces, then in your journal. If no note has that title, it creates one. A link to a heading, such as `[[Note#Heading]]`, opens the note.

## Backlinks

Below every note, **Linked mentions** lists the notes that link to it: every note in your vaults (all spaces you can open) and your journal whose text contains `[[Its title]]`, also with a label (`[[Its title|label]]`) or a heading (`[[Its title#Heading]]`). Titles match without regard to case. Each entry shows the note's title, where it lives, and the line its link sits in; click it to open that note. Links inside code blocks don't count.

On a short note the list sits at the bottom of the page, on a long one right after the text. A note nothing links to shows no list at all. It updates by itself when someone adds or removes a link elsewhere. In the raw markdown view it is hidden.

## Linking with @ and [[

Typing `@` (at the start of a line or after a space or an opening parenthesis) or `[[` opens a note picker:

- It lists up to eight matching titles from the vaults of the active space, prefix matches first. Collection items and the current note are left out.
- If no title matches exactly, the last entry creates a new note with the typed text.
- Use the arrow keys to move, Enter or Tab to pick, Escape to close.

The picked note is inserted as a wikilink chip.

## Slash menu

On desktop, typing `/` at the start of an empty line opens a block menu with the usual Crepe blocks (headings, lists, quotes, code, tables, images and more). Nexote adds an **Insert** group with **Today's date** and **Link to note**, and a **Callouts** group (Info, Tip, Warning, Danger, Note).

On mobile, the **+** button of the editor toolbar opens an insert sheet: Today's date, Link to note, Heading 1 to 3, bullet, ordered and task list, quote, the five callouts, highlight, inline code, code block, table and image.

## Inserting the date

**Today's date** in the slash menu (desktop) and the date button in the mobile editor toolbar insert the current date. Its format is set in **Settings › Editor › Insert date › Date format**. The presets are `YYYY-MM-DD` (default), `DD.MM.YYYY`, `DD/MM/YYYY`, `MM/DD/YYYY`, `DDD, DD MMM YYYY` and `DAY, DD.MM.YYYY`; **Custom...** allows your own pattern.

The same codes are used for the title template of new notes (**Settings › Editor › New notes › Title**, default `DAY DD-MM-YYYY HH:mm`):

| Code | Meaning | Example |
| --- | --- | --- |
| `YYYY` | Year, four digits | 2026 |
| `YY` | Year, two digits | 26 |
| `MMM` | Month, short name | Nov |
| `MM` | Month, number | 11 |
| `DD` | Day of the month | 16 |
| `DDD` | Weekday, short name | Mon |
| `DAY` | Weekday, full name | Monday |
| `HH` | Hour, 24-hour clock | 14 |
| `mm` | Minutes | 30 |
| `ss` | Seconds | 05 |

Any other text is kept as typed. An empty title template gives "Untitled". With **Title as heading** (on by default) a new note starts with its title as a heading.

## Block selection mode

Block selection is for copying, cutting, deleting or formatting whole blocks, which is easier than dragging a text selection on a touchscreen.

- Turn it on with **Select blocks** in the note header (desktop) or in the mobile editor toolbar. It is available in the rendered view.
- While it is on, the note is read-only. Each tap or click selects or deselects one block; list items are selected one by one. Blocks do not have to be next to each other.
- A floating bar offers **Copy**, **Cut** and **Delete**.
- A second row above it formats every selected block at once: **Bold**, **Italic**, **Strikethrough**, **Highlight** (when callouts and highlights are on), **Inline code**, **Heading 1–3** and **Plain text**. Text styles work like the toolbar: they are added to all of the text, or removed when all of it already has them. Headings apply to selected paragraphs and headings; pressing the same heading again turns them back into plain text. List items, quotes and code blocks keep their type. The selection stays, so you can apply several styles in a row; after leaving the mode, **Undo** takes them back one by one.

## Callouts and highlights

Callouts are colored boxes for notes, tips and warnings, written in the syntax Obsidian and GitHub use, so the files stay readable everywhere:

```markdown
> [!info] Optional title
> Text of the box, any blocks.

Some ==highlighted== text.
```

- **Insert a callout** with the callout button of the toolbar, which lists every type (wraps the current paragraph, or the selected blocks), from the `/` menu (the five common types), or by typing `[!type] ` at the start of a quote (`> `).
- **Change the type** by clicking the icon of the box. The types are Obsidian's: Note, Abstract, Info, Todo, Tip, Success, Question, Warning, Failure, Danger, Bug, Example and Quote, including their aliases (GitHub's `NOTE`, `TIP`, `IMPORTANT`, `WARNING` and `CAUTION` too). Any other type such as `[!recipe]` is kept and shown like a note.
- An empty title shows the type name. A fold marker (`[!tip]-`, `[!tip]+`) is kept in the file; Nexote shows the box open.
- **Highlight** text with the highlight button, or type `==text==`.

Other tools show a callout as an ordinary quote starting with `[!info]`, and a highlight as `==text==`.

**Settings › Editor › Callouts and highlights** turns the styled display and the buttons off: the same notes then show the plain markdown. Switching never changes a file.

## Formatting toolbar

On desktop, a formatting bar below the note offers the insert menu (**+**), Ask AI (when configured), Link to note, Insert date, bold, italic, strikethrough, highlight, headings 1 to 3, lists, task list, quote, callout (a menu with all callout types), code block, table and image. It works at the caret, without selecting text first. Turn it off in **Settings › Editor › Formatting toolbar**.

Selecting text also shows a floating toolbar with Crepe's formatting buttons plus highlight, headings 1 to 3, bullet and ordered lists, quote and code block.

On mobile, a toolbar sits above the keyboard with the same buttons. See [Mobile app](./mobile-app#editor-toolbar).

## Images

Paste an image from the clipboard, use the image block's upload button, or the image button on mobile. The file is stored next to the note, in the note's folder (the vault root for notes without a folder), and the note references it with a markdown image link. When a note moves to another folder or vault, its images move with it.

Images from other sites work too: `![A diagram of the setup](https://cdn.example.com/diagram.png)`. The text in the brackets (the alt text, read out by screen readers and shown when the image can't load) is kept as you wrote it. An image you resize in the editor and that has no alt text stores its size there instead (for example `![0.50](…)`), as the editor always did; with an alt text, the alt text wins and the image shows at full size again after reloading.

## PDFs

Embed a PDF with the PDF button in the toolbar, **PDF** in the `/` menu, or by pasting or dropping a PDF file into the note. Like images, the file is stored next to the note and moves with it; PDFs can be up to 50 MB (images up to 20 MB).

On desktop the PDF shows in an inline viewer; drag its bottom edge to make it taller. Phones and tablets have no inline PDF viewer, so there the PDF is a card with a preview of its first page and the page count; tap it to open the PDF in the system viewer. **Open** opens the PDF in a new tab on any device.

In the file, a PDF is an image link on its own line, the form Obsidian also embeds:

```markdown
![Lease 2026.pdf](/api/vaults/<vault>/images/Contracts/Lease-2026-x7Kq2b.pdf)
```

## Tags

Write tags inline as `#tag`. A tag starts with a lowercase letter or a digit; tags inside code blocks are ignored. When the note is saved, its tags become exactly the hashtags in its text, stored in lowercase in the frontmatter. Removing `#tag` from the text removes the tag.

Tags are highlighted in the editor; clicking one opens the Tags view in the sidebar. There, right-click a tag to rename it or delete it from all notes. Typing `#` in the command palette lists tags.

## Tasks

Checklist lines are tasks:

```markdown
- [ ] Buy milk
- [x] Call the bank
```

Nexote collects open and done tasks from every vault you can access in the active space and from your journal. They appear in the sidebar's **Tasks** view and in the dashboard's tasks section, where ticking the checkbox completes the task in its note.

### Dates, priority, reminder and repeat

A task can carry optional details. They live in the task's own line as Dataview fields, the format the Obsidian Tasks plugin uses in its Dataview mode, so the file stays plain markdown and Obsidian reads it too:

```markdown
- [ ] File taxes [priority:: high] [repeat:: every year] [start:: 2027-01-05] [due:: 2027-01-31] [reminder:: 2027-01-30 09:00]
```

| Field | Value | Effect |
|---|---|---|
| `due` | `YYYY-MM-DD` | Sorts the task into Overdue, Today or Upcoming |
| `start` | `YYYY-MM-DD` | Keeps the task under **Starts later** until that day |
| `priority` | `highest`, `high`, `medium`, `low`, `lowest` | Sorts within a day and colors the checkbox |
| `reminder` | `YYYY-MM-DD HH:MM` | Shows a notice in Nexote when the time comes |
| `repeat` | `every day`, `every week`, `every 2 weeks`, `every month`, `every 3 days`, … | Ticking the task adds the next one |

In the editor each field is a small chip ("Due Tomorrow", "High priority", "↻ Weekly"); an overdue due date is red. Click a chip to change it with a date picker or a list; clear the value to remove the field. Typing a field by hand, e.g. `[due:: 2027-01-31]`, turns into a chip at the closing bracket.

**New task** at the top of the Tasks view opens a form with the name and every optional field. The new task goes into today's daily note, which is created if the day has none yet. The pencil next to a task opens the same form for any task, wherever it was written; saving rewrites only that task's line.

The Tasks view lists open tasks in sections: **Overdue**, **Today**, **Upcoming** and **No date**, each sorted by due date and then priority. Tasks that start later and done tasks are folded away at the bottom. The dashboard's tasks section uses the same order and leaves out tasks that haven't started.

**Repeating tasks:** ticking a task with `repeat`, in the Tasks view, on the dashboard or in the editor, adds its next occurrence on the line above, unticked, with every date moved on by the interval (a month later on the 31st becomes the last day of a shorter month). A repeating task without dates gets a due date one interval after today. The ticked one stays as a record.

**Reminders** appear only inside Nexote: when a reminder's time comes while the app or web page is open, a notice shows the task at the top of the screen, once per device. There are no system notifications while Nexote is closed.

## Note history

Before every save, Nexote stores a full copy of the previous version of the note. **Note history** in the note header (or the note menu on mobile) lists the saved versions with their time and a short preview. Editors can restore a version, which writes it back as the current note. Journal notes have a history too.

History is kept indefinitely; there is no retention limit yet.

## Journal

Each account has a personal journal with one note per day, titled `YYYY-MM-DD`. Open today's note with Ctrl/Cmd+D, the dashboard's **Today's journal** action or **Daily notes** in the ribbon. A calendar on the desktop dashboard and in the Daily notes view marks days that have a note; clicking another day creates its note.

A day never keeps two notes. If two of them appear for the same date (for example the phone and the web app both wrote that day before they synced), Nexote merges them into one: the older note stays and gets the other's text below its own (without the second day heading), and the other note goes to the [trash](./trash), so nothing is lost. This happens when you open that day, whenever the server or the app starts, and right in the sync that brings the second note to the phone; the phone and the server merge the same way, so the sync has nothing to sort out afterwards. A tab showing the note that was merged away switches to the merged note.

Below the calendar, the Daily notes view lists the entries of the month shown, newest first. Each entry has a date tile (weekday and day; today's is filled), "Today", "Yesterday" or the weekday for the last week and the date for older days, and the first two lines of what you wrote. While today has no entry yet, the current month's list starts with **Write today's entry**.

**Settings › Editor › Daily notes** changes how daily notes are named (for example `DD.MM.YYYY` instead of "Today" and "Yesterday"): in this list, and as the first heading of a daily note — written when the note is created, so every device shows the same text. The note titles stay `YYYY-MM-DD` so the days keep matching.

## Note tree

The sidebar lists the vaults of the active space with their folders and notes. Folders come first (A–Z) and show how many notes they hold, subfolders included; thin guide lines show what belongs to an open folder.

The buttons above the tree, from left to right:

| Button | Does |
| --- | --- |
| New note, New folder | Create one in the active vault (editors only). Each vault's header and each folder also have a small **+** at the right that creates a note right there: in the vault's root or in that folder (always visible on touch; faint until you point at it on desktop). |
| Sort notes | Name (A–Z), Last edited or Created (newest first). |
| Card view | Shows each note as a small card: title, a two-line preview, when it was last edited and its first tags. Click again for compact rows. |
| Show current note | Opens the vault and folders of the open note, scrolls to it and highlights it briefly. |
| Collapse / Expand | Two steps each way: Expand opens every vault with its folders closed, then every folder; Collapse closes the folders, then the vaults down to their names. |

The tree follows the open note: opening a note (from search, a link or the dashboard) opens its folders so it is visible. Sort order, card view and which folders are open are remembered per device; folders with the same name in different vaults open and close independently.

### Pinning notes

Right-click a note (long press on a phone or tablet) and choose **Pin to top**: the note moves to the top of its folder — or of the vault's top level — above the other notes, whatever the sort order, and shows a small pin after its title. Several pinned notes keep the sort order among themselves. **Unpin** puts it back in line. Folders still come first. The pin is stored in the note's frontmatter (`pinned: true`), so it shows on every device and for everyone in a shared space.

### Icons and colors

Notes and folders can carry an icon and a color, anywhere in the tree, the vault's top level included. Right-click a note or folder (long press on a phone or tablet) and choose **Icon and color…**:

- the top row sets the color: red, orange, yellow, green, blue, purple or gray, or none; it shows as a small colored dot after the name in the tree (and in Bookmarks, Recent, Shortcuts and the Tags view);
- below are about 230 icons in groups (notes and writing, organizing, tasks and time, work and money, home, travel and nature, food, media, tech, …); the search field finds them by name, for example "cart", "plane" or "book";
- **Default icon** goes back to the normal note or folder icon.

Choosing a color keeps the picker open so you can pick an icon too; choosing an icon closes it. Vaults have an icon too (right-click the vault › **Pick icon**), from the same set. Icons and colors are stored with the data, so every device and every member of a shared space sees them: a note's in its frontmatter (`icon`, `color`), a folder's in the vault's `folder-icons.json` and `folders.json`.

## Dashboard

The dashboard is the pinned first tab: a greeting with counts, the search bar and sections for quick actions, recently edited notes, collections, the journal calendar, shortcuts, bookmarks, open tasks, open threads, tags and (desktop only) the hotkeys. The **Threads** section lists open (unsolved) threads: pinned ones first, then by priority (Critical first), then the most recent activity; a click opens the thread, **All** the Threads view.

**Settings › Dashboard** arranges them (also reachable with **Customize dashboard** at the end of the dashboard):

- The switch shows or hides a section.
- **Quick actions** lists the buttons it can show: New note, Today's journal, Search, Quick notes, Todo, Threads and New collection. Tick the ones you want; they keep that order (viewers of a shared space don't get New note and New collection).
- The arrows move it up or down. On the desktop, quick actions, recently edited notes and collections sit in the wide main column and the other sections in the side column; the arrows move a section within its column.
- Sections that have two looks offer **Detailed** and **Compact**:
  - Quick actions: large tiles, or a slim row of buttons.
  - Note lists (recently edited, shortcuts, bookmarks): detailed rows add the start of the note's text (on the phone also its folder; the desktop's recently edited shows cards), compact rows only the title.
  - Collections: tiles with covers, or small chips.
  - Todo: the task with its note's name, or the task alone.
  - Threads: the title with the latest post (and the number of replies on the phone), or the title alone.
  - Tags: every tag with its count, wrapped; or one line without counts that scrolls sideways.
- **Reset to default** brings back the original layout.

The desktop and the phone dashboards have separate layouts, each kept on the device. The phone adds the calendar as an option (off at first).

**Settings › General › Open on start** decides what the app shows when you open it: **Where you left off** (your tabs and the note you had in front, in the vault you used last), **Dashboard** (every start, with your tabs still open behind it) or **Quick notes** (the [quick notes](./quick-notes) stream, ready to type; on desktop in the main area, on the phone the dashboard's quick-notes pane; your tabs stay open behind it). Reloading the page keeps the note you are on either way.

## Navigation

- **Command palette** (Ctrl/Cmd+P or Ctrl/Cmd+Shift+F): runs commands, switches spaces, and searches notes. Title matches in the active vault appear immediately; after two characters a full-text search over the active space and your journal is added. Editors can create a note from the typed text.
- **Tabs**: open notes as tabs. The dashboard is a pinned first tab.
- **Bookmarks** and **shortcuts**: per-user lists of notes in each vault, shown in the sidebar and on the dashboard.
- **Table of contents**: a panel listing the note's headings.

## Keyboard shortcuts

Ctrl on Windows and Linux, Cmd on macOS. **Settings › Shortcuts** on desktop shows the same list.

| Shortcut | Action |
| --- | --- |
| Ctrl/Cmd+Shift+N | New note |
| Ctrl/Cmd+S | Save now |
| Ctrl/Cmd+D | Today's journal note |
| Ctrl/Cmd+Shift+D | Dashboard |
| Ctrl/Cmd+P, Ctrl/Cmd+Shift+F | Command palette |
| Ctrl/Cmd+Tab, Ctrl/Cmd+Shift+Tab | Next or previous tab |
| Ctrl/Cmd+W | Close tab |
| Ctrl/Cmd+B, Ctrl/Cmd+\ | Toggle sidebar |

## Appearance

**Settings › Appearance** offers a base color scheme (adapt to system, light or dark) and color schemes: Default, Nord, Catppuccin Frappé, Macchiato and Mocha, Dracula, Gruvbox, Pastel Dreams and Amethyst Haze.
