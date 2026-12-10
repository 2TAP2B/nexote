package api

// Public shares: a note (its frontmatter `share` token) is readable without
// an account under /pub/<token>, as a self-contained HTML page. The routes
// live outside the authenticated /api surface: a reverse proxy can expose
// exactly /pub/ (see docker-compose.yml's Traefik labels) while the app
// itself stays on the private network.
//
// Only what the page needs is public: the note's markdown (rendered, raw
// HTML in the note is never interpreted) and the images its body references
// under its /api/vaults/.../images/ URLs, re-served from
// /pub/<token>/images/…. Everything else, the vault and the other notes
// included, stays 404.

import (
	"crypto/rand"
	"encoding/base64"
	stdhtml "html"
	"html/template"
	"net/http"
	"regexp"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	gmhtml "github.com/yuin/goldmark/renderer/html"
	"nexote/notes"
)

// shareToken generates a URL-safe public token.
func shareToken() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic(err) // crypto/rand does not fail on Linux
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

// shareBase is where share links point: NEXOTE_SHARE_URL (e.g. a public
// domain whose proxy serves only /pub/), else the app's own origin.
func (h *Handler) shareBase() string {
	if h.shareURL != "" {
		return h.shareURL
	}
	return strings.TrimSuffix(h.origin.String(), "/")
}

// setShareNote turns a note's public share on (a fresh token each time, so
// calling it again rotates the link) or off.
func (h *Handler) setShareNote(w http.ResponseWriter, r *http.Request) {
	store, _, err := h.resolveStore(r)
	if err != nil {
		h.writeRegistryError(w, err)
		return
	}
	var in struct {
		Enabled bool `json:"enabled"`
	}
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	share := ""
	if in.Enabled {
		share = shareToken()
	}
	// An empty body keeps the note's text (Store.Update refuses to wipe it).
	doc, err := store.Update(r.PathValue("id"), notes.UpdateInput{Share: &share, SharedBy: currentUser(r).ID})
	if err != nil {
		h.writeStoreError(w, err)
		return
	}
	vaultID := r.PathValue("vaultId")
	h.publishNote(r, vaultID, doc.Meta.ID, doc.Meta.UpdatedAt)
	// The tree marks shared notes, and Settings › Sharing lists them.
	h.publishTree(r, vaultID)
	writeJSON(w, http.StatusOK, map[string]string{"shareToken": doc.Meta.Share})
}

// shareHit caches where a token's note lives.
type shareHit struct {
	vaultID string
	id      string
}

// publicShare resolves the token to its note, through a cache that self-heals:
// a hit is verified against the file (share removed, note deleted or re-keyed
// → the entry is dropped and the vaults are scanned again), and a miss scans
// every vault once. Personal stores (journal, Notepad) are never shared.
func (h *Handler) publicShare(token string) (*notes.Store, notes.Document, bool) {
	h.sharesMu.Lock()
	hit, ok := h.shares[token]
	h.sharesMu.Unlock()
	if ok {
		store, err := h.Registry.Store(hit.vaultID)
		if err == nil {
			if doc, err := store.Get(hit.id); err == nil && doc.Meta.Share == token {
				return store, doc, true
			}
		}
		h.sharesMu.Lock()
		delete(h.shares, token)
		h.sharesMu.Unlock()
	}

	vaults, err := h.Registry.List()
	if err != nil {
		return nil, notes.Document{}, false
	}
	for _, v := range vaults {
		store, err := h.Registry.Store(v.ID)
		if err != nil {
			continue
		}
		list, err := store.List()
		if err != nil {
			continue
		}
		for token, id := range list.Shares {
			h.sharesMu.Lock()
			h.shares[token] = shareHit{vaultID: v.ID, id: id}
			h.sharesMu.Unlock()
		}
		if id, ok := list.Shares[token]; ok {
			if doc, err := store.Get(id); err == nil && doc.Meta.Share == token {
				return store, doc, true
			}
		}
	}
	return nil, notes.Document{}, false
}

// sharedImagePattern matches the image URLs a note's body references
// (including the <URL with spaces> form), capturing the vault-relative path.
var sharedImagePattern = regexp.MustCompile(`/api/vaults/[A-Za-z0-9_-]+/images/([^)\s"'<>,]+)`)

func sharedImagePaths(body string) map[string]bool {
	out := map[string]bool{}
	for _, m := range sharedImagePattern.FindAllStringSubmatch(body, -1) {
		out[m[1]] = true
	}
	return out
}

// sharedImageURL rewrites the note's private image URLs to public ones.
var sharedImageURL = regexp.MustCompile(`/api/vaults/[A-Za-z0-9_-]+/images/`)

func (h *Handler) publicSharePage(w http.ResponseWriter, r *http.Request) {
	token := r.PathValue("token")
	_, doc, ok := h.publicShare(token)
	if !ok {
		http.NotFound(w, r)
		return
	}
	body := sharedMarkdown(token, doc.Meta.Title, doc.Body)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	// The page is the note and its own inline script/styles; nothing else
	// loads but images — the note's own (served under /pub/) and those it
	// links on other sites over HTTPS (a CDN, an image host); no-referrer
	// keeps the share's address from them. Nothing can be framed, no form
	// goes anywhere.
	w.Header().Set("Content-Security-Policy",
		"default-src 'none'; img-src 'self' data: https:; media-src 'self'; style-src 'unsafe-inline'; "+
			"script-src 'unsafe-inline'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
	if err := publicPageTemplate.Execute(w, publicPageData{
		Title:    doc.Meta.Title,
		Updated:  doc.Meta.UpdatedAt.Format("January 2, 2006"),
		Minutes:  readingMinutes(body),
		Body:     renderSharedBody(body),
		HTML:     renderSharedHTML(body),
		Markdown: body,
		Code:     highlightCSS,
	}); err != nil {
		return
	}
}

func (h *Handler) publicShareImage(w http.ResponseWriter, r *http.Request) {
	token := r.PathValue("token")
	store, doc, ok := h.publicShare(token)
	if !ok {
		http.NotFound(w, r)
		return
	}
	rel := r.PathValue("path")
	if !sharedImagePaths(doc.Body)[rel] {
		http.NotFound(w, r)
		return
	}
	data, err := store.ReadImage(rel)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	contentType := http.DetectContentType(data)
	// Images render in the page; a PDF link opens as a file.
	if !strings.HasPrefix(contentType, "image/") && notes.IsPDFName(rel) {
		contentType = "application/pdf"
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", "public, max-age=3600")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = w.Write(data)
}

// sharedMarkdown is the note's body as the page shows and copies it: the
// title heading dropped (the page shows the title itself), the private
// image URLs rewritten to the public route, and the editor's image sizes
// ("1.00") taken out of the alt texts, where older versions wrote them.
func sharedMarkdown(token, title, body string) string {
	if line, rest, found := strings.Cut(body, "\n"); found && strings.TrimSpace(line) == "# "+title {
		body = strings.TrimLeft(rest, "\n")
	}
	body = ratioAlt.ReplaceAllString(body, "![](")
	return sharedImageURL.ReplaceAllString(body, "/pub/"+token+"/images/")
}

// ratioAlt matches an image whose alt is the editor's size (two decimals).
var ratioAlt = regexp.MustCompile(`!\[\d+\.\d{2}\]\(`)

// readingMinutes estimates the reading time (200 words a minute, at least 1).
func readingMinutes(body string) int {
	return max(1, (len(strings.Fields(body))+199)/200)
}

// renderSharedBody renders the note's markdown for the page. Raw HTML in
// the note is escaped (goldmark's default); the editor's own syntax is
// shown like the editor shows it: callouts as colored boxes, ==highlights==,
// wikilinks as their text; code with a language is highlighted.
func renderSharedBody(body string) template.HTML { return renderShared(body, true) }

// renderSharedHTML is the same without syntax highlighting — plain
// `<pre><code class="language-…">` — for "Copy HTML": markup to paste
// into a blog or CMS, without the page's color spans.
func renderSharedHTML(body string) template.HTML { return renderShared(body, false) }

func renderShared(body string, highlight bool) template.HTML {
	var out strings.Builder
	exts := []goldmark.Extender{extension.Table, extension.Strikethrough, extension.Linkify, extension.TaskList}
	if highlight {
		exts = append(exts, codeHighlighting())
	}
	md := goldmark.New(
		goldmark.WithExtensions(exts...),
		goldmark.WithParserOptions(parser.WithAutoHeadingID()),
		goldmark.WithRendererOptions(gmhtml.WithHardWraps()),
	)
	if err := md.Convert([]byte(body), &out); err != nil {
		return template.HTML("<p>" + stdhtml.EscapeString(body) + "</p>")
	}
	html := calloutBlock.ReplaceAllStringFunc(out.String(), func(m string) string {
		parts := calloutBlock.FindStringSubmatch(m)
		kind, title := parts[1], strings.TrimSpace(parts[2])
		if title == "" {
			title = strings.ToUpper(kind[:1]) + kind[1:]
		}
		// kind is [a-z]+ and title is goldmark's escaped text: both safe here.
		return `<blockquote class="callout callout-` + kind + `"><p class="callout-title">` + title + "</p>\n<p>"
	})
	// A callout made only of its title leaves an empty paragraph behind.
	html = strings.ReplaceAll(html, "<p>\n</p>", "")
	html = strings.ReplaceAll(html, "<p></p>", "")
	html = outsideCode(html, func(s string) string {
		s = highlightMark.ReplaceAllString(s, "<mark>$1</mark>")
		return wikiLink.ReplaceAllStringFunc(s, func(m string) string {
			parts := wikiLink.FindStringSubmatch(m)
			label := parts[1]
			if parts[2] != "" {
				label = parts[2]
			}
			return `<span class="wikilink">` + label + "</span>"
		})
	})
	return template.HTML(html)
}

// calloutBlock matches the start of a rendered callout: a quote whose first
// paragraph begins with the editor's marker (`> [!info] Title`).
var calloutBlock = regexp.MustCompile(`<blockquote>\n<p>\[!([a-z]+)\][+-]?[ ]?([^<\n]*)(?:<br>\n|\n)?`)

// highlightMark is the editor's ==highlight== (already escaped text).
var highlightMark = regexp.MustCompile(`==([^=<>\n]+)==`)

// wikiLink is [[Title]] or [[Title|label]]; other notes aren't public, so it
// shows as text.
var wikiLink = regexp.MustCompile(`\[\[([^\]|<>\n]+)(?:\|([^\]<>\n]+))?\]\]`)

// outsideCode applies fn to the HTML outside <pre>…</pre> and <code>…</code>,
// so code keeps its literal == and [[ ]].
func outsideCode(html string, fn func(string) string) string {
	var out strings.Builder
	for html != "" {
		start := strings.Index(html, "<pre")
		if i := strings.Index(html, "<code"); i >= 0 && (start < 0 || i < start) {
			start = i
		}
		if start < 0 {
			out.WriteString(fn(html))
			break
		}
		closing := "</code>"
		if strings.HasPrefix(html[start:], "<pre") {
			closing = "</pre>"
		}
		end := strings.Index(html[start:], closing)
		if end < 0 {
			out.WriteString(fn(html[:start]))
			out.WriteString(html[start:])
			break
		}
		end += start + len(closing)
		out.WriteString(fn(html[:start]))
		out.WriteString(html[start:end])
		html = html[end:]
	}
	return out.String()
}

type publicPageData struct {
	Title   string
	Updated string
	Minutes int
	Body    template.HTML
	// HTML is the body for "Copy HTML" (renderSharedHTML), kept in an
	// inert <template>.
	HTML     template.HTML
	Markdown string
	// Code is the syntax-highlighting stylesheet (share_highlight.go).
	Code template.CSS
}

// The page is self-contained (inline styles and one small inline script, no
// external assets): the public proxy has nothing else to serve. Without
// JavaScript it still reads fine; the script adds the copy buttons, the
// theme toggle, heading anchors, the reading progress and, bottom right, the
// table of contents and back to top.
var publicPageTemplate = template.Must(template.New("share").Parse(`<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="color-scheme" content="light dark">
<meta name="robots" content="noindex">
<title>{{.Title}} · Nexote</title>
<script>
  // Before the first paint: the saved theme, else the system's.
  try { var t = localStorage.getItem("nexote-share-theme"); if (t) document.documentElement.dataset.theme = t; } catch (e) {}
</script>
<style>
  :root {
    --bg: #ffffff; --fg: #1e1e21; --muted: #6b6b76; --faint: #9a9aa5;
    --border: #e7e7ec; --surface: #f6f6f8; --code: #f3f3f6;
    --accent: #7c6ff0; --accent-strong: #6c5ce7; --accent-soft: rgba(124,111,240,.12);
    --bar: rgba(255,255,255,.82); --mark: #fff1a8; --shadow: 0 1px 2px rgba(0,0,0,.04), 0 8px 24px rgba(0,0,0,.06);
    color-scheme: light;
  }
  @media (prefers-color-scheme: dark) {
    :root:not([data-theme="light"]) {
      --bg: #16181f; --fg: #e4e4ea; --muted: #a0a0b0; --faint: #6f7080;
      --border: #2a2d3a; --surface: #1e2029; --code: #222532;
      --accent: #9d92ff; --accent-strong: #b3aaff; --accent-soft: rgba(157,146,255,.14);
      --bar: rgba(22,24,31,.82); --mark: rgba(250,204,21,.28); --shadow: 0 1px 2px rgba(0,0,0,.3), 0 8px 24px rgba(0,0,0,.35);
      color-scheme: dark;
    }
  }
  :root[data-theme="dark"] {
    --bg: #16181f; --fg: #e4e4ea; --muted: #a0a0b0; --faint: #6f7080;
    --border: #2a2d3a; --surface: #1e2029; --code: #222532;
    --accent: #9d92ff; --accent-strong: #b3aaff; --accent-soft: rgba(157,146,255,.14);
    --bar: rgba(22,24,31,.82); --mark: rgba(250,204,21,.28); --shadow: 0 1px 2px rgba(0,0,0,.3), 0 8px 24px rgba(0,0,0,.35);
    color-scheme: dark;
  }
  * { box-sizing: border-box; }
  html { scroll-padding-top: 6.5rem; }
  body {
    margin: 0; background: var(--bg); color: var(--fg);
    font: 17px/1.7 -apple-system, BlinkMacSystemFont, "Segoe UI", Inter, Roboto, "Helvetica Neue", Arial, sans-serif;
    -webkit-font-smoothing: antialiased; transition: background .2s, color .2s;
  }
  .progress { position: fixed; inset: 0 0 auto 0; height: 2px; z-index: 20; background: var(--accent); transform-origin: 0 50%; transform: scaleX(0); }
  header.bar {
    position: sticky; top: 0; z-index: 10; backdrop-filter: saturate(1.4) blur(12px); -webkit-backdrop-filter: saturate(1.4) blur(12px);
    background: var(--bar); border-bottom: 1px solid var(--border);
  }
  .bar-inner { max-width: 48rem; margin: 0 auto; padding: .55rem 1.25rem; display: flex; align-items: center; gap: .75rem; }
  /* The note title as a second bar line once the big title has scrolled
     under the bar (grid 0fr → 1fr animates the height). */
  .bar-title { display: grid; grid-template-rows: 0fr; transition: grid-template-rows .22s ease; }
  .bar-title > div { min-height: 0; overflow: hidden; }
  .bar-title-row { max-width: 48rem; margin: 0 auto; padding: .1rem 1.25rem .45rem; }
  .bar-title a {
    display: inline-flex; align-items: center; gap: .3rem; max-width: calc(100% + .5rem); margin-left: -.5rem; padding: .15rem .5rem; border-radius: .5rem;
    color: var(--fg); text-decoration: none; font-weight: 650; font-size: .95rem; letter-spacing: -.01em; line-height: 1.35;
    opacity: 0; transform: translateY(-.3rem); transition: opacity .2s, transform .2s, background .15s;
  }
  .bar-title a span { white-space: nowrap; overflow: hidden; text-overflow: ellipsis; min-width: 0; }
  .bar-title a:hover, .bar-title a[aria-expanded="true"] { background: var(--surface); }
  .bar-title a:focus-visible { outline: 2px solid var(--accent); outline-offset: -2px; }
  /* With a table of contents the title opens it (chevron); without, it goes back to the top. */
  .bar-title .chev { display: none; width: 15px; height: 15px; flex: none; color: var(--muted); transition: transform .2s; }
  .has-toc .bar-title .chev { display: block; }
  .bar-title a[aria-expanded="true"] .chev { transform: rotate(180deg); }
  .show-title .bar-title { grid-template-rows: 1fr; }
  .show-title .bar-title a { opacity: 1; transform: none; }
  .brand { display: flex; align-items: center; gap: .5rem; font-weight: 600; font-size: .9rem; color: var(--fg); min-width: 0; }
  .brand svg { flex: none; }
  .brand span { white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .brand .sub { color: var(--faint); font-weight: 500; }
  .actions { margin-left: auto; display: flex; gap: .25rem; }
  .btn {
    display: inline-flex; align-items: center; gap: .4rem; height: 2.1rem; padding: 0 .7rem; border-radius: .6rem;
    border: 1px solid transparent; background: transparent; color: var(--muted); font: 500 .82rem/1 inherit; cursor: pointer;
    transition: background .15s, color .15s, border-color .15s;
  }
  .btn:hover { background: var(--surface); color: var(--fg); }
  .btn:focus-visible { outline: 2px solid var(--accent); outline-offset: 1px; }
  .btn.primary { border-color: var(--border); color: var(--fg); }
  .btn.icon { width: 2.1rem; padding: 0; justify-content: center; }
  .btn svg { width: 16px; height: 16px; flex: none; }
  .btn .label { white-space: nowrap; }
  @media (max-width: 560px) { .btn .label { display: none; } .btn.primary { width: 2.1rem; padding: 0; justify-content: center; } .brand .sub { display: none; } }
  .menu { position: relative; }
  .menu-list {
    position: absolute; right: 0; top: calc(100% + .35rem); min-width: 12.5rem; padding: .3rem; display: none;
    background: var(--bg); border: 1px solid var(--border); border-radius: .75rem; box-shadow: var(--shadow);
  }
  .menu.open .menu-list { display: block; }
  .menu-list button {
    display: flex; width: 100%; align-items: center; gap: .6rem; padding: .55rem .65rem; border: 0; border-radius: .5rem;
    background: none; color: var(--fg); font: 500 .85rem/1.2 inherit; cursor: pointer; text-align: left;
  }
  .menu-list button:hover { background: var(--surface); }
  .menu-list button svg { width: 16px; height: 16px; color: var(--muted); }
  .menu-list small { display: block; color: var(--faint); font-weight: 400; font-size: .75rem; margin-top: .1rem; }
  .toast {
    position: fixed; left: 50%; bottom: 1.5rem; transform: translate(-50%, 1rem); opacity: 0; pointer-events: none; z-index: 30;
    background: var(--fg); color: var(--bg); font-size: .85rem; font-weight: 500; padding: .55rem .9rem; border-radius: 999px;
    transition: opacity .2s, transform .2s;
  }
  .toast.show { opacity: 1; transform: translate(-50%, 0); }
  /* Bottom right: the table of contents (2+ headings) above back to top
     (once scrolled); the contents open as a panel above the buttons. */
  .fab { position: fixed; right: max(1rem, env(safe-area-inset-right)); bottom: max(1rem, env(safe-area-inset-bottom)); z-index: 15; display: flex; flex-direction: column; align-items: flex-end; gap: .6rem; }
  .fab-btn {
    width: 2.9rem; height: 2.9rem; border-radius: 999px; display: inline-flex; align-items: center; justify-content: center; padding: 0;
    border: 1px solid var(--border); background: var(--bg); color: var(--fg); box-shadow: var(--shadow); cursor: pointer;
    transition: opacity .2s, transform .2s, background .15s, color .15s;
  }
  .fab-btn:hover, .fab-btn[aria-expanded="true"] { background: var(--surface); color: var(--accent-strong); }
  .fab-btn:focus-visible { outline: 2px solid var(--accent); outline-offset: 2px; }
  .fab-btn svg { width: 19px; height: 19px; }
  .fab-btn[hidden] { display: none; }
  #top-btn { opacity: 0; transform: translateY(.5rem); pointer-events: none; }
  .scrolled #top-btn { opacity: 1; transform: none; pointer-events: auto; }
  .toc {
    position: fixed; right: max(1rem, env(safe-area-inset-right)); bottom: calc(max(1rem, env(safe-area-inset-bottom)) + 6.9rem); z-index: 16;
    width: min(20rem, calc(100vw - 2rem)); max-height: min(60vh, 30rem); overflow-y: auto; overscroll-behavior: contain; padding: .45rem;
    background: var(--bg); border: 1px solid var(--border); border-radius: .9rem; box-shadow: var(--shadow);
    opacity: 0; visibility: hidden; transform: translateY(.5rem) scale(.98); transform-origin: 100% 100%; transition: opacity .18s, transform .18s, visibility .18s;
  }
  .toc.open { opacity: 1; visibility: visible; transform: none; }
  /* Opened from the title in the bar: hangs below the bar (top/left set by the script). */
  .toc.at-top { bottom: auto; transform: translateY(-.4rem) scale(.98); transform-origin: 0 0; max-height: min(65vh, 30rem); }
  .toc.at-top.open { transform: none; }
  .toc-head { font-size: .7rem; font-weight: 600; letter-spacing: .06em; text-transform: uppercase; color: var(--faint); padding: .4rem .65rem .35rem; }
  .toc a { display: block; padding: .42rem .65rem; border-radius: .5rem; color: var(--muted); text-decoration: none; font-size: .88rem; line-height: 1.35; }
  .toc a:hover { background: var(--surface); color: var(--fg); }
  .toc a.active { color: var(--accent-strong); background: var(--accent-soft); font-weight: 600; }
  .toc a.l1 { padding-left: 1.4rem; } .toc a.l2 { padding-left: 2.15rem; } .toc a.l3 { padding-left: 2.9rem; }
  main { max-width: 48rem; margin: 0 auto; padding: 3rem 1.25rem 5rem; }
  .kicker { display: inline-flex; align-items: center; gap: .4rem; font-size: .75rem; font-weight: 600; letter-spacing: .06em; text-transform: uppercase; color: var(--accent); background: var(--accent-soft); padding: .25rem .6rem; border-radius: 999px; }
  h1.title { font-size: clamp(1.9rem, 4.5vw, 2.6rem); line-height: 1.15; letter-spacing: -.02em; margin: .9rem 0 .6rem; }
  .meta { color: var(--muted); font-size: .9rem; display: flex; flex-wrap: wrap; gap: .4rem .9rem; padding-bottom: 1.6rem; margin-bottom: 2rem; border-bottom: 1px solid var(--border); }
  .meta span { display: inline-flex; align-items: center; gap: .35rem; }
  .meta svg { width: 15px; height: 15px; }
  article > :first-child { margin-top: 0; }
  article h1, article h2, article h3, article h4 { line-height: 1.3; letter-spacing: -.01em; margin: 2em 0 .6em; position: relative; }
  article h1 { font-size: 1.7em; } article h2 { font-size: 1.4em; } article h3 { font-size: 1.15em; }
  .anchor { position: absolute; left: -1.1em; padding-right: .3em; color: var(--faint); text-decoration: none; opacity: 0; transition: opacity .15s; font-weight: 400; }
  article h1:hover .anchor, article h2:hover .anchor, article h3:hover .anchor, article h4:hover .anchor, .anchor:focus { opacity: 1; }
  p, ul, ol, blockquote, pre, table, figure { margin: 0 0 1.1em; }
  a { color: var(--accent-strong); text-decoration-thickness: 1px; text-underline-offset: 3px; }
  a:hover { text-decoration-thickness: 2px; }
  strong { font-weight: 650; }
  mark { background: var(--mark); color: inherit; padding: .05em .2em; border-radius: .25em; }
  .wikilink { color: var(--accent-strong); border-bottom: 1px dashed currentColor; }
  ul, ol { padding-left: 1.4em; }
  li { margin: .25em 0; }
  li > p { margin: 0; }
  li:has(> input[type="checkbox"]) { list-style: none; margin-left: -1.4em; }
  li > input[type="checkbox"] { margin: 0 .55em 0 0; accent-color: var(--accent); transform: translateY(.1em); opacity: 1; }
  code, pre { font-family: ui-monospace, "SF Mono", "JetBrains Mono", Menlo, Consolas, monospace; }
  code { font-size: .86em; background: var(--code); padding: .15em .4em; border-radius: .35em; }
  pre { position: relative; background: var(--code); border: 1px solid var(--border); border-radius: .75rem; padding: 1rem 1.1rem; overflow-x: auto; font-size: .8em; line-height: 1.6; tab-size: 4; }
  pre.chroma { background: var(--code); color: var(--fg); }
  pre code { background: none; padding: 0; font-size: inherit; }
  .code { position: relative; margin: 0 0 1.1em; }
  .code pre { margin: 0; }
  .code[data-lang] pre { padding-top: 2.2rem; }
  .code-lang { position: absolute; top: .7rem; left: 1.1rem; z-index: 1; pointer-events: none; font: 600 .68rem/1 ui-monospace, "SF Mono", Menlo, monospace; letter-spacing: .05em; text-transform: lowercase; color: var(--faint); }
  .code-copy { position: absolute; top: .45rem; right: .45rem; z-index: 1; height: 1.8rem; padding: 0 .55rem; font-size: .75rem; opacity: 0; background: var(--bg); border-color: var(--border); }
  .code:hover .code-copy, pre:hover .code-copy, .code-copy:focus { opacity: 1; }
  @media (hover: none) { .code-copy { opacity: 1; } }
  blockquote { margin-left: 0; padding: .6rem 1.1rem; border-left: 3px solid var(--border); color: var(--muted); }
  blockquote > :last-child { margin-bottom: 0; }
  .callout { --c: 124,111,240; border-left: 3px solid rgb(var(--c)); background: rgba(var(--c), .09); border-radius: 0 .75rem .75rem 0; color: var(--fg); padding: .8rem 1.1rem; }
  .callout-title { font-weight: 650; color: rgb(var(--c)); margin-bottom: .35em; display: flex; align-items: center; gap: .45em; }
  .callout-title::before { content: ""; width: .55em; height: .55em; border-radius: 50%; background: currentColor; flex: none; }
  .callout-note, .callout-info, .callout-todo { --c: 59,130,246; }
  .callout-abstract, .callout-tip { --c: 20,184,166; }
  .callout-success { --c: 34,197,94; }
  .callout-question { --c: 234,179,8; }
  .callout-warning { --c: 249,115,22; }
  .callout-failure, .callout-danger, .callout-bug { --c: 239,68,68; }
  .callout-example { --c: 168,85,247; }
  .callout-quote { --c: 148,148,160; }
  img, video { max-width: 100%; height: auto; border-radius: .75rem; display: block; margin: 1.2em auto; box-shadow: var(--shadow); }
  .table-wrap { overflow-x: auto; margin: 0 0 1.1em; border: 1px solid var(--border); border-radius: .75rem; }
  table { border-collapse: collapse; width: 100%; font-size: .93em; margin: 0; }
  th, td { padding: .55em .9em; text-align: left; border-bottom: 1px solid var(--border); }
  th { background: var(--surface); font-weight: 600; }
  tr:last-child td { border-bottom: 0; }
  hr { border: 0; height: 1px; background: var(--border); margin: 2.5em 0; }
  footer.foot { max-width: 48rem; margin: 0 auto; padding: 1.5rem 1.25rem 5.5rem; color: var(--faint); font-size: .82rem; display: flex; flex-wrap: wrap; justify-content: space-between; gap: .4rem 1rem; border-top: 1px solid var(--border); }
  footer.foot span { white-space: nowrap; }
  footer.foot a { color: inherit; text-decoration: none; }
  footer.foot a:hover { color: var(--fg); text-decoration: underline; }
  .copying .anchor, .copying .code-copy { display: none !important; }
  @media print {
    header.bar, .progress, .toast, .code-copy, .anchor, .fab, .toc { display: none !important; }
    main { padding-top: 0; }
    body { background: #fff; color: #000; }
  }
  {{.Code}}
</style>
</head>
<body>
<div class="progress" aria-hidden="true"></div>
<header class="bar">
  <div class="bar-inner">
    <div class="brand">
      <svg width="22" height="22" viewBox="0 0 512 512" aria-hidden="true"><rect width="512" height="512" rx="110" fill="#1a1d29"/><rect x="138" y="96" width="236" height="320" rx="26" fill="none" stroke="#7c6ff0" stroke-width="28"/><path d="M186 176h140" stroke="#7c6ff0" stroke-width="24" stroke-linecap="round"/><path d="M186 236h140M186 296h140M186 356h84" stroke="#5c5f6b" stroke-width="24" stroke-linecap="round"/></svg>
      <span>Nexote</span><span class="sub">· Shared note</span>
    </div>
    <div class="actions">
      <div class="menu" id="copy-menu">
        <button class="btn primary" type="button" id="copy-btn" aria-haspopup="true" aria-expanded="false" title="Copy">
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect x="9" y="9" width="13" height="13" rx="2"/><path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"/></svg>
          <span class="label">Copy</span>
        </button>
        <div class="menu-list" role="menu">
          <button type="button" role="menuitem" data-copy="text">
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M17 6.1H3M21 12.1H3M15.1 18H3"/></svg>
            <span>Copy text<small>The note as plain text</small></span>
          </button>
          <button type="button" role="menuitem" data-copy="markdown">
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="m16 18 6-6-6-6M8 6l-6 6 6 6"/></svg>
            <span>Copy Markdown<small>With headings, lists and links</small></span>
          </button>
          <button type="button" role="menuitem" data-copy="html">
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z"/><path d="M14 2v6h6"/><path d="m10 13-2 2 2 2M14 13l2 2-2 2"/></svg>
            <span>Copy HTML<small>The note as HTML code</small></span>
          </button>
          <button type="button" role="menuitem" data-copy="link">
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M10 13a5 5 0 0 0 7.54.54l3-3a5 5 0 0 0-7.07-7.07l-1.72 1.71"/><path d="M14 11a5 5 0 0 0-7.54-.54l-3 3a5 5 0 0 0 7.07 7.07l1.71-1.71"/></svg>
            <span>Copy link<small>This page's address</small></span>
          </button>
        </div>
      </div>
      <button class="btn icon" type="button" id="theme-btn" title="Switch light / dark" aria-label="Switch light / dark">
        <svg class="sun" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="4"/><path d="M12 2v2M12 20v2M4.93 4.93l1.41 1.41M17.66 17.66l1.41 1.41M2 12h2M20 12h2M6.34 17.66l-1.41 1.41M19.07 4.93l-1.41 1.41"/></svg>
        <svg class="moon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 3a6 6 0 0 0 9 9 9 9 0 1 1-9-9Z"/></svg>
      </button>
    </div>
  </div>
  <div class="bar-title"><div><div class="bar-title-row"><a href="#" id="bar-title" tabindex="-1" aria-hidden="true" aria-controls="toc" aria-expanded="false" title="Back to the top"><span>{{.Title}}</span><svg class="chev" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="m6 9 6 6 6-6"/></svg></a></div></div></div>
</header>
<main>
  <span class="kicker">Shared note</span>
  <h1 class="title">{{.Title}}</h1>
  <div class="meta">
    <span><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="4" width="18" height="18" rx="2"/><path d="M16 2v4M8 2v4M3 10h18"/></svg>Updated {{.Updated}}</span>
    <span><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="10"/><path d="M12 6v6l4 2"/></svg>{{.Minutes}} min read</span>
  </div>
  <article id="content">
{{.Body}}
  </article>
</main>
<footer class="foot">
  <span>Shared with Nexote · <a href="https://github.com/2tap2b/nexote" target="_blank" rel="noopener">GitHub</a> · <a href="https://2tap2b.github.io/nexote/" target="_blank" rel="noopener">Docs</a></span>
  <span>Read-only · updated {{.Updated}}</span>
</footer>
<nav class="toc" id="toc" aria-label="Contents">
  <div class="toc-head">Contents</div>
  <div id="toc-list"></div>
</nav>
<div class="fab">
  <button class="fab-btn" type="button" id="toc-btn" hidden aria-controls="toc" aria-expanded="false" title="Contents" aria-label="Contents">
    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M8 6h13M8 12h13M8 18h13M3 6h.01M3 12h.01M3 18h.01"/></svg>
  </button>
  <button class="fab-btn" type="button" id="top-btn" title="Back to the top" aria-label="Back to the top">
    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="m5 12 7-7 7 7M12 19V5"/></svg>
  </button>
</div>
<div class="toast" id="toast" role="status" aria-live="polite"></div>
<textarea id="markdown" hidden readonly>{{.Markdown}}</textarea>
<template id="html"><h1>{{.Title}}</h1>
{{.HTML}}</template>
<script>
(function () {
  var root = document.documentElement;
  var toastEl = document.getElementById("toast"), toastTimer;
  function toast(text) {
    toastEl.textContent = text; toastEl.classList.add("show");
    clearTimeout(toastTimer); toastTimer = setTimeout(function () { toastEl.classList.remove("show"); }, 1600);
  }
  // Clipboard API where allowed (https), else the old textarea trick.
  function copy(text, done) {
    function fallback() {
      var ta = document.createElement("textarea");
      ta.value = text; ta.setAttribute("readonly", ""); ta.style.position = "fixed"; ta.style.opacity = "0";
      document.body.appendChild(ta); ta.select();
      var ok = false; try { ok = document.execCommand("copy"); } catch (e) {}
      document.body.removeChild(ta); toast(ok ? done : "Couldn't copy");
    }
    if (navigator.clipboard && window.isSecureContext) navigator.clipboard.writeText(text).then(function () { toast(done); }, fallback);
    else fallback();
  }

  // Theme: light/dark toggle over the system default, remembered.
  var themeBtn = document.getElementById("theme-btn");
  function isDark() {
    var t = root.dataset.theme;
    return t ? t === "dark" : window.matchMedia("(prefers-color-scheme: dark)").matches;
  }
  function paintToggle() {
    var dark = isDark();
    themeBtn.querySelector(".sun").style.display = dark ? "block" : "none";
    themeBtn.querySelector(".moon").style.display = dark ? "none" : "block";
    themeBtn.title = dark ? "Switch to light" : "Switch to dark";
  }
  themeBtn.addEventListener("click", function () {
    var next = isDark() ? "light" : "dark";
    root.dataset.theme = next;
    try { localStorage.setItem("nexote-share-theme", next); } catch (e) {}
    paintToggle();
  });
  window.matchMedia("(prefers-color-scheme: dark)").addEventListener("change", paintToggle);
  paintToggle();

  // Copy menu.
  var menu = document.getElementById("copy-menu"), copyBtn = document.getElementById("copy-btn");
  function setOpen(open) { menu.classList.toggle("open", open); copyBtn.setAttribute("aria-expanded", String(open)); }
  copyBtn.addEventListener("click", function (e) { e.stopPropagation(); setToc(false); setOpen(!menu.classList.contains("open")); });
  document.addEventListener("click", function () { setOpen(false); setToc(false); });
  document.addEventListener("keydown", function (e) { if (e.key === "Escape") { setOpen(false); setToc(false); } });
  var title = document.querySelector("h1.title").textContent;
  var content = document.getElementById("content");
  menu.querySelectorAll("[data-copy]").forEach(function (b) {
    b.addEventListener("click", function () {
      var kind = b.getAttribute("data-copy");
      if (kind === "text") {
        // Without the page's own buttons and # anchors.
        content.classList.add("copying");
        var text = content.innerText.trim();
        content.classList.remove("copying");
        copy(title + "\n\n" + text, "Text copied");
      }
      else if (kind === "markdown") copy("# " + title + "\n\n" + document.getElementById("markdown").value.trim().replace(/\]\(\/pub\//g, "](" + location.origin + "/pub/"), "Markdown copied");
      // The server's plain rendering (no highlighting spans, no buttons or
      // anchors), with the share's image links made absolute.
      else if (kind === "html") copy(document.getElementById("html").innerHTML.trim().replace(/(src|href)="\/pub\//g, '$1="' + location.origin + "/pub/"), "HTML copied");
      else copy(location.href, "Link copied");
      setOpen(false);
    });
  });

  // Code blocks: a copy button each.
  content.querySelectorAll("pre").forEach(function (pre) {
    var b = document.createElement("button");
    b.type = "button"; b.className = "btn code-copy"; b.textContent = "Copy";
    var code = pre.querySelector("code") || pre;
    b.addEventListener("click", function () { copy(code.textContent.replace(/\n$/, ""), "Code copied"); });
    // On the wrapper (not the scrolling <pre>), so it stays put.
    var holder = pre.parentNode && pre.parentNode.classList && pre.parentNode.classList.contains("code") ? pre.parentNode : pre;
    holder.appendChild(b);
  });
  // Tables scroll on their own on narrow screens.
  content.querySelectorAll("table").forEach(function (t) {
    var w = document.createElement("div"); w.className = "table-wrap";
    t.parentNode.insertBefore(w, t); w.appendChild(t);
  });
  // Table of contents (2+ headings), built before the # anchors go in.
  var heads = Array.prototype.slice.call(content.querySelectorAll("h1[id],h2[id],h3[id],h4[id]"));
  var toc = document.getElementById("toc"), tocBtn = document.getElementById("toc-btn"), tocList = document.getElementById("toc-list");
  var barTitle = document.getElementById("bar-title");
  var tocLinks = [];
  // fromTitle: opened from the title in the bar, so it hangs below the bar;
  // else above the bottom-right buttons.
  function setToc(open, fromTitle) {
    if (!tocLinks.length) return;
    if (open) {
      toc.classList.toggle("at-top", !!fromTitle);
      if (fromTitle) {
        var r = barTitle.getBoundingClientRect();
        toc.style.top = Math.round(header.getBoundingClientRect().bottom + 8) + "px";
        toc.style.left = Math.round(Math.max(16, Math.min(r.left, innerWidth - toc.offsetWidth - 16))) + "px";
        toc.style.right = "auto";
      } else toc.style.top = toc.style.left = toc.style.right = "";
    }
    toc.classList.toggle("open", open);
    tocBtn.setAttribute("aria-expanded", String(open && !fromTitle));
    barTitle.setAttribute("aria-expanded", String(open && !!fromTitle));
    var active = open && tocList.querySelector(".active");
    if (active) active.scrollIntoView({ block: "nearest" });
  }
  function tocOpenAtTop() { return toc.classList.contains("open") && toc.classList.contains("at-top"); }
  if (heads.length >= 2) {
    var topLevel = Math.min.apply(null, heads.map(function (h) { return +h.tagName.charAt(1); }));
    heads.forEach(function (h) {
      var a = document.createElement("a");
      a.href = "#" + h.id; a.textContent = h.textContent.trim(); a.className = "l" + (+h.tagName.charAt(1) - topLevel);
      a.addEventListener("click", function (e) {
        e.preventDefault(); setToc(false);
        h.scrollIntoView({ behavior: "smooth", block: "start" });
        history.replaceState(null, "", "#" + h.id);
      });
      tocList.appendChild(a); tocLinks.push(a);
    });
    tocBtn.hidden = false;
    document.body.classList.add("has-toc"); barTitle.title = "Contents";
    tocBtn.addEventListener("click", function (e) {
      e.stopPropagation(); setOpen(false);
      setToc(!(toc.classList.contains("open") && !toc.classList.contains("at-top")));
    });
    toc.addEventListener("click", function (e) { e.stopPropagation(); });
  }
  document.getElementById("top-btn").addEventListener("click", function () {
    setToc(false);
    scrollTo({ top: 0, behavior: "smooth" });
  });
  // Headings: a # link to share a section.
  content.querySelectorAll("h1[id],h2[id],h3[id],h4[id]").forEach(function (h) {
    var a = document.createElement("a");
    a.className = "anchor"; a.href = "#" + h.id; a.textContent = "#"; a.setAttribute("aria-label", "Link to this section");
    h.insertBefore(a, h.firstChild);
  });
  // Reading progress, and the title in the bar once the big one is gone.
  var bar = document.querySelector(".progress");
  var header = document.querySelector("header.bar");
  var barInner = header.querySelector(".bar-inner");
  var bigTitle = document.querySelector("h1.title");
  function progress() {
    var max = document.documentElement.scrollHeight - innerHeight;
    bar.style.transform = "scaleX(" + (max > 0 ? Math.min(1, scrollY / max) : 0) + ")";
    var gone = bigTitle.getBoundingClientRect().bottom < barInner.getBoundingClientRect().bottom;
    header.classList.toggle("show-title", gone);
    barTitle.tabIndex = gone ? 0 : -1; barTitle.setAttribute("aria-hidden", String(!gone));
    // The title's contents go with the title.
    if (!gone && tocOpenAtTop()) setToc(false);
    // Back to top once a screen down; the section in view is marked in the contents.
    document.body.classList.toggle("scrolled", scrollY > innerHeight * 0.6);
    var line = header.getBoundingClientRect().bottom + 24, current = -1;
    for (var i = 0; i < heads.length && heads[i].getBoundingClientRect().top <= line; i++) current = i;
    tocLinks.forEach(function (a, i) { a.classList.toggle("active", i === current); });
  }
  addEventListener("scroll", progress, { passive: true }); addEventListener("resize", progress); progress();
  barTitle.addEventListener("click", function (e) {
    e.preventDefault(); e.stopPropagation(); setOpen(false);
    if (tocLinks.length) setToc(!tocOpenAtTop(), true);
    else scrollTo({ top: 0, behavior: "smooth" });
  });
})();
</script>
</body>
</html>
`))
