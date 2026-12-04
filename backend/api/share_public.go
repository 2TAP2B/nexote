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
	doc, err := store.Update(r.PathValue("id"), notes.UpdateInput{Share: &share})
	if err != nil {
		h.writeStoreError(w, err)
		return
	}
	vaultID := r.PathValue("vaultId")
	h.publishNote(r, vaultID, doc.Meta.ID, doc.Meta.UpdatedAt)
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

// calloutMarker strips the editor's callout markers (`> [!info] Title`) so a
// callout quote reads as a quote with its title, not as "[!info] Title".
var calloutMarker = regexp.MustCompile(`(?m)^> \[![a-z]+\][+-]?[ ]?`)

func (h *Handler) publicSharePage(w http.ResponseWriter, r *http.Request) {
	token := r.PathValue("token")
	_, doc, ok := h.publicShare(token)
	if !ok {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if err := publicPageTemplate.Execute(w, publicPageData{
		Title:   doc.Meta.Title,
		Updated: doc.Meta.UpdatedAt.Format("January 2, 2006"),
		Body:    renderSharedBody(token, doc.Meta.Title, doc.Body),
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

// renderSharedBody renders the note's markdown. Raw HTML in the note is
// escaped (goldmark's default); wikilinks stay text.
func renderSharedBody(token, title, body string) template.HTML {
	// The page shows the title itself; a first heading that repeats it is noise.
	if line, rest, found := strings.Cut(body, "\n"); found && strings.TrimSpace(line) == "# "+title {
		body = strings.TrimLeft(rest, "\n")
	}
	body = sharedImageURL.ReplaceAllString(body, "/pub/"+token+"/images/")
	body = calloutMarker.ReplaceAllString(body, "> ")
	var out strings.Builder
	md := goldmark.New(
		goldmark.WithExtensions(extension.Table, extension.Strikethrough, extension.Linkify, extension.TaskList),
		goldmark.WithParserOptions(parser.WithAutoHeadingID()),
		goldmark.WithRendererOptions(gmhtml.WithHardWraps()),
	)
	if err := md.Convert([]byte(body), &out); err != nil {
		return template.HTML("<p>" + stdhtml.EscapeString(body) + "</p>")
	}
	return template.HTML(out.String())
}

type publicPageData struct {
	Title   string
	Updated string
	Body    template.HTML
}

// The page is self-contained (inline styles, no JavaScript, no external
// assets): the public proxy has nothing else to serve.
var publicPageTemplate = template.Must(template.New("share").Parse(`<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="color-scheme" content="light dark">
<title>{{.Title}} · Nexote</title>
<style>
  :root { color-scheme: light dark; }
  body {
    margin: 0 auto; max-width: 46rem; padding: 2.5rem 1.25rem 4rem;
    font: 16px/1.65 -apple-system, "Segoe UI", Roboto, "Helvetica Neue", Arial, sans-serif;
    color: #1e1e21; background: #ffffff;
  }
  @media (prefers-color-scheme: dark) {
    body { color: #e0e0e0; background: #1a1d29; }
    code, pre { background: #252836 !important; }
    th, td { border-color: #33364a !important; }
    blockquote { color: #9a9ab0 !important; }
    a { color: #9d92ff !important; }
  }
  h1, h2, h3 { line-height: 1.3; margin: 1.6em 0 0.5em; }
  h1 { font-size: 1.7em; margin-top: 0; }
  a { color: #6c5ce7; }
  code, pre {
    font: 0.875em ui-monospace, "SF Mono", Menlo, Consolas, monospace;
    background: #f5f5f5; border-radius: 6px;
  }
  code { padding: 0.15em 0.4em; }
  pre { padding: 0.9em 1em; overflow-x: auto; }
  pre code { padding: 0; background: none; }
  blockquote {
    margin: 1em 0; padding: 0.1em 1em;
    border-left: 3px solid #7c6ff0; color: #6a6a6a;
  }
  img, video { max-width: 100%; height: auto; border-radius: 8px; }
  table { border-collapse: collapse; margin: 1em 0; }
  th, td { border: 1px solid #e0e0e0; padding: 0.4em 0.8em; text-align: left; }
  th { background: #f5f5f5; }
  hr { border: none; border-top: 1px solid #e0e0e0; margin: 2em 0; }
  li.task-list-item { list-style: none; margin-left: -1.2em; }
  footer {
    margin-top: 3rem; padding-top: 1rem; border-top: 1px solid #e0e0e0;
    font-size: 0.8rem; color: #9a9a9a; display: flex; justify-content: space-between; gap: 1rem;
  }
</style>
</head>
<body>
<article>
{{.Body}}
</article>
<footer>
  <span>Shared from Nexote</span>
  <span>Updated {{.Updated}}</span>
</footer>
</body>
</html>
`))
