package api

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"nexote/accounts"
	"nexote/notes"
)

// A shared note is readable under /pub/<token> without an account: the
// rendered note, its referenced images and nothing else. Turning the share
// off (or rotating it) retires the old link at once.
func TestPublicShareServesTheNote(t *testing.T) {
	e := newTestEnv(t)
	alice, token := e.user("alice", accounts.RoleAdmin)
	space, vault := e.space(alice, "Alice")
	id := e.createNote(vault, token, "Trip plan")
	rec := e.do("PUT", "/api/vaults/"+vault+"/notes/"+id, token, map[string]any{
		"body": "## Trip plan\n\nPack light. Photo:\n\n![map](/api/vaults/" + vault + "/images/map-abc123.png)\n\n![other](/api/vaults/" + vault + "/images/elsewhere/x.png)\n\n![cdn](https://cdn.example.com/hero.jpg)\n\n![1.00](https://cdn.example.com/sized.jpg)",
	})
	e.expect(rec, http.StatusOK, "body with images")

	// Only the referenced image exists; one more, referenced by nobody.
	vaults, err := e.h.Registry.ListSpace(space.ID)
	if err != nil {
		t.Fatal(err)
	}
	imgDir := ""
	for _, v := range vaults {
		if v.ID == vault {
			imgDir = v.Path
		}
	}
	if imgDir == "" {
		t.Fatal("vault dir not found")
	}
	if err := os.MkdirAll(imgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(imgDir, "map-abc123.png"), []byte("png"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(imgDir, "secret.png"), []byte("png"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Off by default.
	e.expect(e.do("GET", "/pub/some-token", "", nil), http.StatusNotFound, "unknown token")

	// Enabling returns the token; the page renders without a session.
	rec = e.do("POST", "/api/vaults/"+vault+"/notes/"+id+"/share", token, map[string]bool{"enabled": true})
	e.expect(rec, http.StatusOK, "enable share")
	var out struct {
		ShareToken string `json:"shareToken"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	if out.ShareToken == "" {
		t.Fatal("no share token")
	}

	rec = e.do("GET", "/pub/"+out.ShareToken, "", nil)
	e.expect(rec, http.StatusOK, "public page")
	if !strings.Contains(rec.Body.String(), "Pack light") || !strings.Contains(rec.Body.String(), "Trip plan") {
		t.Errorf("page misses the note text: %s", rec.Body.String()[:min(200, len(rec.Body.String()))])
	}
	if strings.Contains(rec.Body.String(), "/api/vaults/") {
		t.Error("page still references private image URLs")
	}
	// An image linked on another site over HTTPS is in the page and the
	// page's policy lets the browser load it.
	if !strings.Contains(rec.Body.String(), `<img src="https://cdn.example.com/hero.jpg" alt="cdn">`) {
		t.Error("page misses the linked image")
	}
	// An older editor's size in the alt ("1.00") is no alt text.
	if !strings.Contains(rec.Body.String(), `<img src="https://cdn.example.com/sized.jpg" alt="">`) {
		t.Error("the editor's size shows as alt text")
	}
	if csp := rec.Header().Get("Content-Security-Policy"); !strings.Contains(csp, "img-src 'self' data: https:;") || !strings.Contains(csp, "default-src 'none'") {
		t.Errorf("CSP blocks linked images or lost its default: %q", csp)
	}
	// The referenced image is public, the unreferenced one is not.
	rec = e.do("GET", "/pub/"+out.ShareToken+"/images/map-abc123.png", "", nil)
	e.expect(rec, http.StatusOK, "referenced image")
	rec = e.do("GET", "/pub/"+out.ShareToken+"/images/secret.png", "", nil)
	e.expect(rec, http.StatusNotFound, "unreferenced image")
	rec = e.do("GET", "/pub/"+out.ShareToken+"/images/..%2fsecret.png", "", nil)
	if rec.Code == http.StatusOK {
		t.Error("traversal must not pass")
	}

	// A private note stays unreachable without a session.
	e.expect(e.do("GET", "/api/vaults/"+vault+"/notes", "", nil), http.StatusUnauthorized, "API without session")

	// Rotating the share retires the old token and issues a new one.
	rec = e.do("POST", "/api/vaults/"+vault+"/notes/"+id+"/share", token, map[string]bool{"enabled": true})
	var out2 struct {
		ShareToken string `json:"shareToken"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &out2)
	e.expect(e.do("GET", "/pub/"+out.ShareToken, "", nil), http.StatusNotFound, "old token after rotate")
	e.expect(e.do("GET", "/pub/"+out2.ShareToken, "", nil), http.StatusOK, "new token after rotate")

	// Disabling retires the link.
	e.expect(e.do("POST", "/api/vaults/"+vault+"/notes/"+id+"/share", token, map[string]bool{"enabled": false}), http.StatusOK, "disable share")
	e.expect(e.do("GET", "/pub/"+out2.ShareToken, "", nil), http.StatusNotFound, "token after disable")

	// A viewer cannot share.
	bob, bobToken := e.user("bob", accounts.RoleMember)
	if _, err := e.h.Spaces.SetMember(space.ID, bob.ID, notes.SpaceViewer); err != nil {
		t.Fatal(err)
	}
	e.expect(e.do("POST", "/api/vaults/"+vault+"/notes/"+id+"/share", bobToken, map[string]bool{"enabled": true}), http.StatusForbidden, "viewer enables share")
}

// Share links may live on another domain than the app (NEXOTE_SHARE_URL,
// e.g. https://publicnotes.com behind a proxy that serves only /pub/): the
// auth status tells the web app, the device hello tells the paired app.
func TestShareBaseIsReported(t *testing.T) {
	e := newTestEnv(t)
	_, token := e.user("alice", accounts.RoleAdmin)
	shareURL := func() string {
		rec := e.do("GET", "/api/auth/status", token, nil)
		e.expect(rec, http.StatusOK, "auth status")
		var s struct {
			ShareURL string `json:"shareUrl"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &s)
		return s.ShareURL
	}
	if got := shareURL(); got != "http://localhost:3000" {
		t.Errorf("default share base %q, want the origin", got)
	}
	e.h.shareURL = "https://publicnotes.com"
	if got := shareURL(); got != "https://publicnotes.com" {
		t.Errorf("configured share base %q", got)
	}
}

// The share page shows the editor's own syntax like the editor does —
// callouts as boxes, ==highlights==, wikilinks as text — keeps code literal
// and never lets raw HTML from the note through.
func TestSharedBodyRendersEditorSyntax(t *testing.T) {
	got := string(renderSharedBody(strings.Join([]string{
		"> [!warning] Mind the gap",
		"> Step carefully.",
		"",
		"> [!tip]",
		"> Untitled tip.",
		"",
		"A ==marked== word and [[Packing list|the list]] and [[Other note]].",
		"",
		"`==not marked==` and",
		"",
		"```",
		"[[not a link]] ==raw==",
		"```",
		"",
		"```go",
		"func main() { fmt.Println(\"[[x]]\") }",
		"```",
		"",
		"<script>alert(1)</script>",
	}, "\n")))
	for _, want := range []string{
		`<blockquote class="callout callout-warning"><p class="callout-title">Mind the gap</p>`,
		`<blockquote class="callout callout-tip"><p class="callout-title">Tip</p>`,
		"<mark>marked</mark>",
		`<span class="wikilink">the list</span>`,
		`<span class="wikilink">Other note</span>`,
		"<code>==not marked==</code>",
		"<pre><code>[[not a link]] ==raw==",
		// Highlighted with a language label; [[ ]] inside stays literal.
		`<div class="code" data-lang="go"><span class="code-lang">go</span><pre class="chroma"`,
		`<span class="kd">func</span>`,
		"[[x]]",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	if strings.Contains(got, "<script>") || strings.Contains(got, "[!warning]") {
		t.Errorf("raw HTML or callout marker leaked:\n%s", got)
	}
}

// "Copy HTML" gets clean markup: the same note without the page's
// highlighting spans (a language class instead), callouts and highlights
// kept, raw HTML from the note still escaped.
func TestSharedHTMLIsPlainMarkup(t *testing.T) {
	got := string(renderSharedHTML(strings.Join([]string{
		"> [!tip] Hint",
		"> Read this.",
		"",
		"A ==marked== word.",
		"",
		"```go",
		"func main() {}",
		"```",
		"",
		"<script>alert(1)</script>",
	}, "\n")))
	for _, want := range []string{
		`<blockquote class="callout callout-tip"><p class="callout-title">Hint</p>`,
		"<mark>marked</mark>",
		`<pre><code class="language-go">func main() {}`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	if strings.Contains(got, "chroma") || strings.Contains(got, "<span") || strings.Contains(got, "<script>") {
		t.Errorf("highlighting or raw HTML in the copy markup:\n%s", got)
	}
}

// The highlighting colors follow the page's theme: GitHub light by default,
// GitHub dark when the toggle forces dark or the system is dark.
func TestHighlightCSSCoversBothThemes(t *testing.T) {
	css := string(highlightCSS)
	for _, want := range []string{
		".chroma .kd {",
		`:root[data-theme="dark"] .chroma .kd {`,
		"@media (prefers-color-scheme: dark)",
		`:root:not([data-theme="light"]) .chroma .kd {`,
	} {
		if !strings.Contains(css, want) {
			t.Errorf("highlight CSS misses %q", want)
		}
	}
	// Token backgrounds (diff lines) are fine; the block's own rule and
	// lexer errors must not be painted.
	for _, line := range strings.Split(css, "\n") {
		sel, _, found := strings.Cut(line, "{")
		if !found {
			continue
		}
		sel = strings.TrimSpace(sel)
		if strings.HasSuffix(sel, ".chroma") || strings.HasSuffix(sel, ".bg") || strings.HasSuffix(sel, ".err") {
			t.Errorf("block-level or error rule left in: %s", line)
		}
	}
	// Every token the light palette colors is recolored or reset in dark,
	// or it keeps a light-theme color (dark gray on the dark page).
	for _, line := range strings.Split(css, "\n") {
		sel, _, found := strings.Cut(line, " {")
		if !found || !strings.HasPrefix(sel, ".chroma ") {
			continue
		}
		if !strings.Contains(css, `:root[data-theme="dark"] `+sel+" {") {
			t.Errorf("dark theme leaves %s at its light color", sel)
		}
	}
}
