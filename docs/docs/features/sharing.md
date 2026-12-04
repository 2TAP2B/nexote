# Sharing

A note can be shared publicly: anyone with the link reads it in the browser — no account, no editing. Everything else stays private: the rest of the vault, the other notes and the app itself are not reachable through the link.

## Sharing a note

Open the note's ⋯ menu (long-press on the phone) and choose **Share publicly…**:

- **Create public link** turns the share on and copies the link.
- **New link** retires the current one and makes a new one — use it when a link was sent somewhere it shouldn't have been.
- **Turn off** ends the share; the link stops working at once.

The page shows the note as it is now, with its images. It has no JavaScript and no tracking; the footer names Nexote and the note's last update. Changes to the note appear with the next page load.

Who can share: editors of the note's vault. A link works while the note exists and the share is on; deleting the note (it lands in the trash) or turning the share off takes the page down.

The link points at your Nexote server. In the Android app the entry appears when the phone is paired with a server — the link leads there, not to the phone.

## Public shares behind a proxy

Nexote is normally private (a LAN, or behind a login). The share pages live under `/pub/` and need no login, so a reverse proxy can expose exactly that path without exposing the app:

```yaml
# docker-compose.yml (excerpt, Traefik labels on the nexote service)
labels:
  - "traefik.enable=true"
  - "traefik.http.routers.nexote-pub.rule=Host(`notes.example.com`) && PathPrefix(`/pub/`)"
  - "traefik.http.routers.nexote-pub.entrypoints=websecure"
  - "traefik.http.routers.nexote-pub.tls.certresolver=letsencrypt"
  - "traefik.http.services.nexote-pub.loadbalancer.server.port=8080"
```

The labels are in `docker-compose.yml`, commented out. With them on, Traefik serves `https://notes.example.com/pub/…` from the backend's port 8080 while your other router (or firewall) keeps the rest of the app off the internet.

Other proxies: route `PathPrefix(/pub/)` to the backend's port 8080. In the default compose that port is inside the container; publish it to localhost only if your proxy runs on the host:

```yaml
ports:
  - "127.0.0.1:8080:8080"
```

Nothing under `/pub/` lists notes; a token is a random 22-character string per note, and only the images a note's body references are served with it.

## What a share page includes

- The note's markdown, rendered: headings, lists, tables, code, callout quotes, links.
- The images embedded in the note.
- Not included: the note's history, its frontmatter tags, other notes, folders or attachments beyond the images the body references, and every private API route.
