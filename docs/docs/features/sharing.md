# Sharing

A note can be shared publicly: anyone with the link reads it in the browser — no account, no editing. Everything else stays private: the rest of the vault, the other notes and the app itself are not reachable through the link.

## Sharing a note

Open the note's ⋯ menu and choose **Share publicly…**. This works the same on desktop, in the phone and tablet web app (the note's ⋯ menu at the top right; the dialog opens as a bottom sheet) and in the Android app once it is paired with a server:

- **Create public link** turns the share on and copies the link.
- **New link** retires the current one and makes a new one — use it when a link was sent somewhere it shouldn't have been.
- **Turn off** ends the share; the link stops working at once.

The page shows the note as it is now, with its images, in a clean reading layout: the title with the date of the last update and the reading time, callouts as colored boxes, highlights, tables and code like in the editor. Changes to the note appear with the next page load.

- **Code blocks** are syntax-highlighted when they name their language (```` ```go ````, ```` ```bash ````, ```` ```yaml ```` and some 250 others), in colors that fit the light and the dark theme; the language shows as a small label. Blocks without a language stay plain.
- **Copy** (top right) copies the note as plain text, as Markdown (headings, lists and links kept; image links point at the share), as HTML code (clean markup to paste into a blog, a CMS or an email template: headings, lists, tables, links, images with full addresses, callouts as `<blockquote class="callout …">`, code as `<pre><code class="language-…">` without the page's colors), or the page's link. Every code block has its own copy button.
- The **sun/moon** button switches between light and dark; the choice is remembered in that browser, otherwise the page follows the system setting.
- The bar with **Copy** and the theme switch stays at the top while you scroll; once the title has scrolled away, it shows as a small second line under the bar. When the note has a table of contents, tapping that title (with its small arrow) opens the contents right below the bar; otherwise it jumps back to the top. Headings get a `#` link on hover to point someone at a section; a thin bar at the top shows how far you've read. Printing leaves out the buttons.
- Two round buttons sit at the bottom right, on computers and phones alike. **Contents** (shown when the note has at least two headings) opens the table of contents above the buttons: the section you're reading is highlighted, and tapping an entry scrolls there and puts the section in the address. **Back to the top** appears once you've scrolled down a screen. Escape or a tap outside closes the contents.
- The footer links to Nexote on GitHub and to this documentation.
- Images show whether they are uploaded to Nexote or linked from elsewhere over HTTPS (a CDN, an image host: `![](https://…)`). Apart from such images the page loads nothing from other sites and has no tracking; when a reader opens it, linked images are fetched from their site, which doesn't learn the share's address. A strict content security policy allows only the page's own small built-in script; search engines are asked not to index it.

Who can share: editors of the note's vault. A link works while the note exists and the share is on; deleting the note (it lands in the trash) or turning the share off takes the page down.

## Overview of shared notes

Shared notes carry a small globe next to their title in the note tree, so you see what is public while you work.

**Settings › Sharing** lists every public note in your spaces: its title, space, vault and folder, and when and by whom it was shared (shares made before v0.45 show "shared earlier"). Each row has buttons to copy the link, open the public page and open the note, plus **End share** for editors, which turns the link off at once (after a confirmation).

Admins also get **All shares on this server**: the list then includes notes shared in spaces they aren't a member of, and an admin can end any of them — a quick check of everything on the server that is visible from outside.

The link points at your server's public share address (see below), or at the address you open Nexote at. In the Android app the entry appears when the phone is paired with a server — the link leads there, not to the phone, and works once the note has synced.

The same page also lists **Shared tags**: quick-notes threads shared with other accounts by hashtag (not public). See [Sharing threads by tag](./quick-notes.md#sharing-threads-by-tag).

## Shares on a public domain, the app on a private one

Nexote is normally private (a LAN, a VPN, or behind a login). The share pages live under `/pub/` and need no login, so they can be served on their own public domain while the app stays private. The recommended setup uses two Traefik routers on the same container:

| Domain | Router | Serves |
| --- | --- | --- |
| `nexote.privatedomain.com` | `nexote` | the whole app (port 3000) — keep it private |
| `publicnotes.com` | `nexote-pub` | only `/pub/…`, the share pages (port 8080) |

Anything else on `publicnotes.com` — the start page, the login, the API — has no route and answers 404.

In `.env` next to `docker-compose.yml`:

```bash
NEXOTE_PUBLIC_URL=https://nexote.privatedomain.com
NEXOTE_SHARE_URL=https://publicnotes.com
```

`NEXOTE_SHARE_URL` makes **Share publicly…** hand out `https://publicnotes.com/pub/…` links instead of links on the private domain. The Android app learns it through its pairing.

The labels (in `docker-compose.yml`, commented out; adjust entrypoint, certificate resolver and network):

```yaml
labels:
  - "traefik.enable=true"
  - "traefik.docker.network=traefik"
  # Private: the app
  - "traefik.http.routers.nexote.rule=Host(`nexote.privatedomain.com`)"
  - "traefik.http.routers.nexote.entrypoints=websecure"
  - "traefik.http.routers.nexote.tls.certresolver=letsencrypt"
  - "traefik.http.routers.nexote.service=nexote"
  - "traefik.http.services.nexote.loadbalancer.server.port=3000"
  # Public: share pages only
  - "traefik.http.routers.nexote-pub.rule=Host(`publicnotes.com`) && PathPrefix(`/pub/`)"
  - "traefik.http.routers.nexote-pub.entrypoints=websecure"
  - "traefik.http.routers.nexote-pub.tls.certresolver=letsencrypt"
  - "traefik.http.routers.nexote-pub.service=nexote-pub"
  - "traefik.http.services.nexote-pub.loadbalancer.server.port=8080"
```

To keep the private domain private, either resolve it only inside your LAN/VPN, or limit its router to your networks with Traefik's `ipallowlist` middleware (an example is in the compose file).

One domain for both works too: leave `NEXOTE_SHARE_URL` empty and give the public router the app's host with `PathPrefix(/pub/)`.

Other proxies: route `/pub/` on the public domain to the backend's port 8080. In the default compose that port is inside the container; publish it to localhost only if your proxy runs on the host (`"127.0.0.1:8080:8080"`).

Nothing under `/pub/` lists notes; a token is a random 22-character string per note, and only the images a note's body references are served with it.

## What a share page includes

- The note's markdown, rendered: headings, lists, tables, code, callout quotes, links.
- The images embedded in the note.
- Not included: the note's history, its frontmatter tags, other notes, folders or attachments beyond the images the body references, and every private API route.
