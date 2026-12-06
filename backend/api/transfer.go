package api

// Export and import of a vault's notes as a ZIP archive: markdown files with
// their frontmatter in the folder structure, attachments under attachments/
// with the notes' links rewritten to them. The format round-trips (an export
// imports back) and is plain enough for other Markdown apps.

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"regexp"
	"strings"

	"nexote/notes"
)

// exportLink matches an attachment link in an exported note; on import it is
// rewritten to the vault's attachment URL.
var exportLink = regexp.MustCompile(`attachments/([^)\s"<>]+)`)

// imageLinkRe matches the private image URLs a note embeds; on export they
// become attachments/ links.
var imageLinkRe = regexp.MustCompile(`/api/vaults/[A-Za-z0-9_-]+/images/([^)\s"'<>]+)`)

// maxImportZip bounds an uploaded archive (the body is read fully).
const maxImportZip = 200 << 20

// exportVault streams the vault as a ZIP: <folder>/<Title>.md plus every
// attachment under attachments/ (the notes' links are rewritten to it).
func (h *Handler) exportVault(w http.ResponseWriter, r *http.Request) {
	vaultID := r.PathValue("vaultId")
	store, err := h.storeFor(currentUser(r), vaultID, notes.SpaceViewer)
	if err != nil {
		h.writeStoreError(w, err)
		return
	}
	list, err := store.List()
	if err != nil {
		h.writeStoreError(w, err)
		return
	}
	vaultName := vaultID
	for _, v := range vaultsOf(h, vaultID) {
		vaultName = v
	}

	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, notes.FileNameBase(vaultName)+"-export.zip"))
	w.Header().Set("Cache-Control", "no-store")

	zw := zip.NewWriter(w)
	defer zw.Close()

	used := map[string]int{}
	for _, e := range list.Notes {
		doc, err := store.Get(e.ID)
		if err != nil {
			continue
		}
		name := exportFileName(doc.Meta.Title, used)
		if doc.Meta.Path != "" {
			name = doc.Meta.Path + "/" + name
		}
		// The private image URLs become attachments/ links; the bytes are
		// collected below.
		f, err := zw.Create(name)
		if err != nil {
			return
		}
		body := imageLinkRe.ReplaceAllString(doc.Body, "attachments/$1")
		if _, err := f.Write(encodeDoc(doc, body)); err != nil {
			return
		}
	}
	// Attachments: every image/PDF in the vault, at attachments/<rel>.
	attachments, err := store.AttachmentPaths()
	if err != nil {
		return
	}
	for _, rel := range attachments {
		data, err := store.ReadImage(rel)
		if err != nil {
			continue
		}
		f, err := zw.Create("attachments/" + rel)
		if err != nil {
			return
		}
		if _, err := f.Write(data); err != nil {
			return
		}
	}
}

// vaultsOf returns the vault's name for the download file name ("" unknown).
func vaultsOf(h *Handler, vaultID string) map[string]string {
	out := map[string]string{}
	vaults, err := h.Registry.List()
	if err != nil {
		return out
	}
	for _, v := range vaults {
		if v.ID == vaultID {
			out[vaultID] = v.Name
		}
	}
	return out
}

// encodeDoc is notes.Encode with a rewritten body.
func encodeDoc(doc notes.Document, body string) []byte {
	doc.Body = body
	data, err := notes.Encode(doc)
	if err != nil {
		return []byte(body)
	}
	return data
}

// exportFileName gives a note's markdown file name in the archive,
// deduplicated ("Trip.md", "Trip 1.md", …).
func exportFileName(title string, used map[string]int) string {
	base := notes.FileNameBase(title)
	if base == "" {
		base = "Untitled"
	}
	n := used[base]
	used[base] = n + 1
	if n == 0 {
		return base + ".md"
	}
	return fmt.Sprintf("%s %d.md", base, n)
}

// importVault replaces nothing and deletes nothing: the archive's notes are
// added to the vault (ids kept when free, fresh ones otherwise; a taken
// title gets a numbered file). Attachments land in the importing note's
// folder under their archive name, and attachments/ links are rewritten to
// the vault's attachment URLs.
func (h *Handler) importVault(w http.ResponseWriter, r *http.Request) {
	vaultID := r.PathValue("vaultId")
	store, err := h.storeFor(currentUser(r), vaultID, notes.SpaceEditor)
	if err != nil {
		h.writeStoreError(w, err)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxImportZip)
	file, _, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("send the archive as the multipart field %q (up to 200 MB)", "file"))
		return
	}
	defer file.Close()
	data, err := io.ReadAll(file)
	if err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("the archive is too large (up to 200 MB)"))
		return
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("not a ZIP archive"))
		return
	}

	// Notes first (they decide the folders), attachments after.
	type mdFile struct {
		dir, name string
		doc       notes.Document
	}
	var mds []mdFile
	files := map[string][]byte{} // archive path → data
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		clean := filepath.ToSlash(filepath.Clean(f.Name))
		if strings.HasPrefix(clean, "..") || strings.HasPrefix(clean, "/") || strings.Contains(clean, "/../") {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			continue
		}
		content, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			continue
		}
		if strings.HasSuffix(clean, ".md") && !strings.HasPrefix(clean, "attachments/") {
			doc, err := notes.Decode(content)
			if err != nil {
				continue
			}
			dir, base := filepath.Split(clean)
			dir = strings.TrimSuffix(dir, "/")
			mds = append(mds, mdFile{dir: notes.SanitizePath(dir), name: base, doc: doc})
		} else {
			files[clean] = content
		}
	}

	// An id that is already taken (importing the same archive twice) gets a
	// fresh one, so nothing is overwritten and nothing duplicated by id.
	existing, _ := store.List()
	taken := map[string]bool{}
	for _, e := range existing.Notes {
		taken[e.ID] = true
	}
	// Per folder: archive rel → the name the attachment got on disk.
	renamed := map[string]map[string]string{}
	imported, attachments, skipped := 0, 0, 0
	for i := range mds {
		m := &mds[i]
		doc := m.doc
		if doc.Meta.ID == "" || taken[doc.Meta.ID] {
			doc.Meta.ID = notes.NewID()
		}
		taken[doc.Meta.ID] = true
		if doc.Meta.Title == "" {
			doc.Meta.Title = strings.TrimSuffix(m.name, ".md")
		}
		doc.Meta.Path = m.dir
		// A share token belongs to the server it was made on.
		doc.Meta.Share, doc.Meta.SharedBy, doc.Meta.SharedAt = "", "", nil
		folder := renamed[m.dir]
		if folder == nil {
			folder = map[string]string{}
			renamed[m.dir] = folder
		}
		doc.Body = exportLink.ReplaceAllStringFunc(doc.Body, func(match string) string {
			rel := strings.TrimPrefix(match, "attachments/")
			name := folder[rel]
			if name == "" {
				name = filepath.Base(rel)
				folder[rel] = name
			}
			return store.AttachmentURL(vaultID, m.dir, name)
		})
		if err := store.Import(doc, nil); err != nil {
			skipped++
			continue
		}
		imported++
	}
	// Write the attachments the imported notes reference, into their note's
	// folder (under the name the rewritten links use).
	for i := range mds {
		m := &mds[i]
		for rel, name := range renamed[m.dir] {
			content, ok := files[rel]
			if !ok {
				// The archive may nest deeper: match by base name.
				for path, data := range files {
					if filepath.Base(path) == filepath.Base(rel) {
						content, ok = data, true
						break
					}
				}
			}
			if !ok {
				continue
			}
			relPath := name
			if m.dir != "" {
				relPath = m.dir + "/" + name
			}
			if err := store.WriteAttachment(relPath, content); err != nil {
				skipped++
				continue
			}
			attachments++
		}
	}
	writeJSON(w, http.StatusOK, map[string]int{"imported": imported, "attachments": attachments, "skipped": skipped})
}
