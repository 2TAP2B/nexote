package api

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"nexote/accounts"
	"nexote/notes"
)

// The vault exports as a ZIP (notes with frontmatter in their folders,
// attachments under attachments/ with rewritten links) and imports back:
// an import of the same archive adds no duplicate notes by id.
func TestVaultExportImportRoundTrip(t *testing.T) {
	e := newTestEnv(t)
	alice, token := e.user("alice", accounts.RoleAdmin)
	space, vault := e.space(alice, "Alice")
	id := e.createNote(vault, token, "Trip plan")
	rec := e.do("PUT", "/api/vaults/"+vault+"/notes/"+id, token, map[string]any{
		"path": "Travel",
		"body": "Pack **light**.\n\n![map](/api/vaults/" + vault + "/images/Travel/map-abc123.png)",
	})
	e.expect(rec, http.StatusOK, "body with image")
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
	if err := os.MkdirAll(filepath.Join(imgDir, "Travel"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(imgDir, "Travel", "map-abc123.png"), []byte("png"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Export.
	rec = e.do("GET", "/api/vaults/"+vault+"/export", token, nil)
	e.expect(rec, http.StatusOK, "export")
	if ct := rec.Header().Get("Content-Type"); ct != "application/zip" {
		t.Fatalf("content type %q", ct)
	}
	archive := rec.Body.Bytes()
	zr, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		t.Fatal(err)
	}
	var noteFile, attFile *zip.File
	for _, f := range zr.File {
		if strings.HasSuffix(f.Name, ".md") {
			noteFile = f
		}
		if strings.HasPrefix(f.Name, "attachments/") && strings.HasSuffix(f.Name, ".png") {
			attFile = f
		}
	}
	if noteFile == nil || attFile == nil {
		t.Fatalf("archive misses note or attachment")
	}
	if !strings.Contains(noteFile.Name, "Travel/") {
		t.Errorf("note file %q, want it under Travel/", noteFile.Name)
	}
	rc, _ := noteFile.Open()
	data, _ := io.ReadAll(rc)
	rc.Close()
	if !strings.Contains(string(data), "attachments/Travel/map-abc123.png") {
		t.Errorf("note body links not rewritten: %s", data)
	}

	// Import the same archive into a second vault.
	_, vault2 := e.space(alice, "Second")
	rec = e.doZip("POST", "/api/vaults/"+vault2+"/import", token, archive)
	e.expect(rec, http.StatusOK, "import")
	var counts struct {
		Imported    int `json:"imported"`
		Attachments int `json:"attachments"`
		Skipped     int `json:"skipped"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &counts)
	if counts.Imported != 1 || counts.Attachments != 1 || counts.Skipped != 0 {
		t.Fatalf("counts %+v", counts)
	}
	store2, err := e.h.Registry.Store(vault2)
	if err != nil {
		t.Fatal(err)
	}
	list, err := store2.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Notes) != 1 || list.Notes[0].Title != "Trip plan" || list.Notes[0].Path != "Travel" {
		t.Fatalf("imported notes %+v", list.Notes)
	}
	doc, err := store2.Get(list.Notes[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(doc.Body, "/api/vaults/"+vault2+"/images/Travel/map-abc123.png") {
		t.Errorf("imported link not rewritten: %s", doc.Body)
	}
	if doc.Meta.Share != "" {
		t.Errorf("imported note kept a share token")
	}

	// Importing again: the taken id gets a fresh one, so the vault holds two
	// notes and the title gets a numbered file.
	rec = e.doZip("POST", "/api/vaults/"+vault2+"/import", token, archive)
	e.expect(rec, http.StatusOK, "import again")
	list, _ = store2.List()
	if len(list.Notes) != 2 {
		t.Fatalf("second import made %d notes, want 2", len(list.Notes))
	}

	// A viewer of the vault may export it (a read) but not import into it.
	bob, bobToken := e.user("bob", accounts.RoleMember)
	if _, err := e.h.Spaces.SetMember(space.ID, bob.ID, notes.SpaceViewer); err != nil {
		t.Fatal(err)
	}
	e.expect(e.do("GET", "/api/vaults/"+vault+"/export", bobToken, nil), http.StatusOK, "viewer exports")
	e.expect(e.doZip("POST", "/api/vaults/"+vault+"/import", bobToken, archive), http.StatusForbidden, "viewer imports")
}

// doZip sends a multipart body with the archive as the "file" field.
func (e *testEnv) doZip(method, path, token string, archive []byte) *httptest.ResponseRecorder {
	e.t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	fw, err := w.CreateFormFile("file", "export.zip")
	if err != nil {
		e.t.Fatal(err)
	}
	if _, err := fw.Write(archive); err != nil {
		e.t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		e.t.Fatal(err)
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", w.FormDataContentType())
	if token != "" {
		req.AddCookie(&http.Cookie{Name: sessionCookie, Value: token})
	}
	rec := httptest.NewRecorder()
	e.routes.ServeHTTP(rec, req)
	return rec
}
