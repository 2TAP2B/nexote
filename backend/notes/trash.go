package notes

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// The trash: Delete, DeleteIf and DeleteFolder move notes into
// <store>/.trash/ instead of removing them. Each trashed note is one entry
// directory .trash/<unix-nanos>-<id>/ holding the note file under its old
// name, trash.json (id, title, folder, file name, deletion time) and, for
// notes removed together with their folder, the attachments they referenced
// under files/ (a single deleted note leaves its attachments in place, like
// before). There is one entry per note id: trashing a note again replaces
// the older entry, whose version goes to the note's history first.
//
// Like .history, the trash is hidden from every listing and walk (see
// isInternalDir), so trashed notes never show up as notes, in search, tags,
// tasks, images or sync manifests.

const (
	trashDirName  = ".trash"
	trashMetaName = "trash.json"
	trashFilesDir = "files"
)

// ErrRestoreConflict is returned by RestoreTrash when a live note already
// has the trashed note's id (it came back through sync, for example).
var ErrRestoreConflict = errors.New("a note with this id exists again")

// isInternalDir reports whether a directory of the store holds the app's
// own files (history snapshots, the trash, the list cache) rather than
// notes. Their .md files must never be read as notes.
func isInternalDir(name string) bool {
	return name == historyDirName || name == trashDirName || name == cacheDirName
}

// TrashEntry is one trashed note as listed by ListTrash.
type TrashEntry struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Path      string    `json:"path"` // the folder it was deleted from
	DeletedAt time.Time `json:"deletedAt"`
	Snippet   string    `json:"snippet"`
}

// trashMeta is an entry's trash.json.
type trashMeta struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Path      string    `json:"path"`
	File      string    `json:"file"`
	DeletedAt time.Time `json:"deletedAt"`
}

type trashItem struct {
	dir  string
	meta trashMeta
}

func (s *Store) trashDir() string { return filepath.Join(s.Dir, trashDirName) }

// safeTrashID rejects ids that could name a path outside an entry or the
// note's history directory (trash.json may have been edited by hand).
func safeTrashID(id string) bool {
	return id != "" && id != "." && id != ".." && !strings.ContainsAny(id, "/\\\x00")
}

// trashItems reads every trash entry. An entry whose trash.json is missing
// or unreadable is rebuilt from its directory name and note file; entries
// without a note file are skipped.
func (s *Store) trashItems() ([]trashItem, error) {
	entries, err := os.ReadDir(s.trashDir())
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read trash: %w", err)
	}
	var items []trashItem
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		dir := filepath.Join(s.trashDir(), e.Name())
		if m, ok := readTrashMeta(dir, e.Name()); ok {
			items = append(items, trashItem{dir: dir, meta: m})
		}
	}
	return items, nil
}

func readTrashMeta(dir, name string) (trashMeta, bool) {
	var m trashMeta
	if data, err := os.ReadFile(filepath.Join(dir, trashMetaName)); err == nil &&
		json.Unmarshal(data, &m) == nil && safeTrashID(m.ID) &&
		m.File != "" && m.File == filepath.Base(m.File) {
		if _, err := os.Stat(filepath.Join(dir, m.File)); err == nil {
			m.Path = sanitizePath(m.Path)
			return m, true
		}
	}
	nanos, id, ok := strings.Cut(name, "-")
	n, err := strconv.ParseInt(nanos, 10, 64)
	if !ok || err != nil || !safeTrashID(id) {
		return trashMeta{}, false
	}
	files, _ := os.ReadDir(dir)
	for _, f := range files {
		if !f.Type().IsRegular() || !strings.HasSuffix(f.Name(), ".md") {
			continue
		}
		m = trashMeta{
			ID:        id,
			Title:     strings.TrimSuffix(f.Name(), ".md"),
			File:      f.Name(),
			DeletedAt: time.Unix(0, n).UTC(),
		}
		if data, err := os.ReadFile(filepath.Join(dir, f.Name())); err == nil {
			if doc, err := Decode(data); err == nil {
				m.Path = sanitizePath(doc.Meta.Path)
				if doc.Meta.Title != "" {
					m.Title = doc.Meta.Title
				}
			}
		}
		return m, true
	}
	return trashMeta{}, false
}

// newestTrashItem returns the newest entry of note id.
func (s *Store) newestTrashItem(id string) (trashItem, bool, error) {
	items, err := s.trashItems()
	if err != nil {
		return trashItem{}, false, err
	}
	var best trashItem
	found := false
	for _, it := range items {
		if it.meta.ID == id && (!found || it.meta.DeletedAt.After(best.meta.DeletedAt)) {
			best, found = it, true
		}
	}
	return best, found, nil
}

// trashFile moves the file p of note doc (id) into a new trash entry. The
// attachments (store-relative paths) are copied into the entry so they can
// come back with the note. Older entries of the same note are dropped once
// the new one is in place, their version kept in the note's history. The
// caller holds writeMu.
func (s *Store) trashFile(p string, doc Document, id string, attachments []string) error {
	if !safeTrashID(id) {
		return fmt.Errorf("can't trash a note with id %q", id)
	}
	now := time.Now().UTC()
	folder, _ := filepath.Rel(s.Dir, filepath.Dir(p))
	folder = filepath.ToSlash(folder)
	if folder == "." {
		folder = ""
	}
	title := doc.Meta.Title
	if title == "" {
		title = strings.TrimSuffix(filepath.Base(p), ".md")
	}
	m := trashMeta{ID: id, Title: title, Path: folder, File: filepath.Base(p), DeletedAt: now}
	dir := filepath.Join(s.trashDir(), fmt.Sprintf("%d-%s", now.UnixNano(), id))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create trash entry: %w", err)
	}
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		_ = os.RemoveAll(dir)
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, trashMetaName), data, 0o644); err != nil {
		_ = os.RemoveAll(dir)
		return fmt.Errorf("write trash entry: %w", err)
	}
	for _, rel := range attachments {
		// Best-effort: a missing picture must not keep the note around.
		_ = linkOrCopy(filepath.Join(s.Dir, filepath.FromSlash(rel)),
			filepath.Join(dir, trashFilesDir, filepath.FromSlash(rel)))
	}
	if err := os.Rename(p, filepath.Join(dir, m.File)); err != nil {
		_ = os.RemoveAll(dir)
		return err
	}
	if items, err := s.trashItems(); err == nil {
		for _, it := range items {
			if it.meta.ID != id || it.dir == dir {
				continue
			}
			if data, err := os.ReadFile(filepath.Join(it.dir, it.meta.File)); err == nil {
				if old, err := Decode(data); err == nil {
					old.Meta.ID = id
					_, _ = s.snapshotHistory(old)
				}
			}
			_ = os.RemoveAll(it.dir)
		}
	}
	return nil
}

// linkOrCopy puts a copy of file src at dst (a hard link where the
// filesystem allows it).
func linkOrCopy(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	if err := os.Link(src, dst); err == nil {
		return nil
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		_ = os.Remove(dst)
		return err
	}
	return out.Close()
}

// trashFolderNotes moves every note below folder (store-relative, not
// empty) into the trash, each with the attachments inside the folder it
// references, before the folder itself is removed. The caller holds
// writeMu.
func (s *Store) trashFolderNotes(folder string) error {
	root := filepath.Join(s.Dir, filepath.FromSlash(folder))
	err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return nil
			}
			return err
		}
		if d.IsDir() {
			if p != root && isInternalDir(d.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() || !strings.HasSuffix(d.Name(), ".md") {
			return nil
		}
		doc, err := s.readAt("", p)
		if err != nil {
			return nil // not a note: goes with the folder, as before
		}
		id := noteIDOf(doc, p)
		if err := s.trashFile(p, doc, id, s.folderAttachmentRefs(doc, folder)); err != nil {
			return fmt.Errorf("trash %s: %w", d.Name(), err)
		}
		s.untrackIndex(id)
		return nil
	})
	return err
}

// folderAttachmentRefs returns the existing attachments below folder that
// doc references (/api/vaults/<any>/images/<path> URLs in its body and
// cover; the store doesn't know its own vault id).
func (s *Store) folderAttachmentRefs(doc Document, folder string) []string {
	var out []string
	seen := map[string]bool{}
	for _, text := range []string{doc.Body, doc.Meta.Cover} {
		for _, m := range imageURLRe.FindAllStringSubmatch(text, -1) {
			p := strings.TrimRight(m[2], ">\"'")
			if unescaped, err := url.PathUnescape(p); err == nil {
				p = unescaped
			}
			p = sanitizePath(p)
			if seen[p] || !strings.HasPrefix(p, folder+"/") || !IsAttachmentName(p) {
				continue
			}
			if info, err := os.Lstat(filepath.Join(s.Dir, filepath.FromSlash(p))); err != nil || !info.Mode().IsRegular() {
				continue
			}
			seen[p] = true
			out = append(out, p)
		}
	}
	return out
}

// ListTrash returns the trashed notes, most recently deleted first.
func (s *Store) ListTrash() ([]TrashEntry, error) {
	items, err := s.trashItems()
	if err != nil {
		return nil, err
	}
	newest := map[string]trashItem{}
	for _, it := range items {
		if prev, ok := newest[it.meta.ID]; !ok || it.meta.DeletedAt.After(prev.meta.DeletedAt) {
			newest[it.meta.ID] = it
		}
	}
	out := make([]TrashEntry, 0, len(newest))
	for _, it := range newest {
		e := TrashEntry{ID: it.meta.ID, Title: it.meta.Title, Path: it.meta.Path, DeletedAt: it.meta.DeletedAt}
		if data, err := os.ReadFile(filepath.Join(it.dir, it.meta.File)); err == nil {
			if doc, err := Decode(data); err == nil {
				e.Snippet = makeSnippet(doc.Body, 150)
			}
		}
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].DeletedAt.Equal(out[j].DeletedAt) {
			return out[i].DeletedAt.After(out[j].DeletedAt)
		}
		return out[i].ID < out[j].ID
	})
	return out, nil
}

// RestoreTrash puts trashed note id back into the folder it was deleted
// from (recreated if needed) through the normal write path, so a title
// taken there in the meantime gets the next numbered file name. Its
// attachments that went with a deleted folder come back where nothing has
// taken their place. Returns ErrNotFound for an id not in the trash and
// ErrRestoreConflict when a live note has the id.
func (s *Store) RestoreTrash(id string) (Document, error) {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	it, ok, err := s.newestTrashItem(id)
	if err != nil {
		return Document{}, err
	}
	if !ok {
		return Document{}, ErrNotFound
	}
	if _, err := s.resolvePath(id); err == nil {
		return Document{}, ErrRestoreConflict
	} else if !errors.Is(err, ErrNotFound) {
		return Document{}, err
	}
	data, err := os.ReadFile(filepath.Join(it.dir, it.meta.File))
	if err != nil {
		return Document{}, fmt.Errorf("read trashed note: %w", err)
	}
	doc, err := Decode(data)
	if err != nil {
		return Document{}, fmt.Errorf("decode trashed note: %w", err)
	}
	doc.Meta.ID = id
	doc.Meta.Path = it.meta.Path
	if doc.Meta.Title == "" {
		doc.Meta.Title = it.meta.Title
	}
	s.restoreTrashFiles(filepath.Join(it.dir, trashFilesDir))
	if err := s.write(doc); err != nil {
		return Document{}, err
	}
	_ = os.RemoveAll(it.dir)
	s.pruneTrashDir()
	s.afterWrite()
	return doc, nil
}

// restoreTrashFiles moves an entry's saved attachments back into the store,
// skipping paths that exist again.
func (s *Store) restoreTrashFiles(filesDir string) {
	_ = filepath.WalkDir(filesDir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(filesDir, p)
		if err != nil {
			return nil
		}
		dst, ok := s.safeImagePath(filepath.ToSlash(rel))
		if !ok {
			return nil
		}
		if _, err := os.Lstat(dst); err == nil {
			return nil
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err == nil {
			_ = os.Rename(p, dst)
		}
		return nil
	})
}

// pruneTrashDir removes .trash once it is empty.
func (s *Store) pruneTrashDir() {
	_ = os.Remove(s.trashDir()) // fails (harmlessly) unless empty
}

// purgeItems deletes trash entries for good. A purged note's history goes
// too, unless the note lives again (or has another entry left). The caller
// holds writeMu. Returns how many notes were purged.
func (s *Store) purgeItems(all []trashItem, drop func(trashItem) bool) (int, error) {
	gone := map[string]bool{}
	kept := map[string]bool{}
	var firstErr error
	for _, it := range all {
		if !drop(it) {
			kept[it.meta.ID] = true
			continue
		}
		if err := os.RemoveAll(it.dir); err != nil {
			if firstErr == nil {
				firstErr = fmt.Errorf("purge trash: %w", err)
			}
			kept[it.meta.ID] = true
			continue
		}
		gone[it.meta.ID] = true
	}
	for id := range gone {
		if kept[id] {
			continue
		}
		if _, err := s.resolvePath(id); errors.Is(err, ErrNotFound) {
			_ = os.RemoveAll(s.historyDir(id))
		}
	}
	s.pruneTrashDir()
	return len(gone), firstErr
}

// PurgeTrash deletes trashed note id for good. An id not in the trash is
// success, so the call is idempotent.
func (s *Store) PurgeTrash(id string) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	items, err := s.trashItems()
	if err != nil {
		return err
	}
	_, err = s.purgeItems(items, func(it trashItem) bool { return it.meta.ID == id })
	return err
}

// EmptyTrash deletes every trashed note for good and returns how many.
func (s *Store) EmptyTrash() (int, error) {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	items, err := s.trashItems()
	if err != nil {
		return 0, err
	}
	n, err := s.purgeItems(items, func(trashItem) bool { return true })
	if err != nil {
		return n, err
	}
	// Leftovers that aren't entries (stray files) go too.
	if err := os.RemoveAll(s.trashDir()); err != nil {
		return n, fmt.Errorf("empty trash: %w", err)
	}
	return n, nil
}

// PurgeTrashOlderThan deletes for good every note trashed more than d ago
// and returns how many. d <= 0 purges nothing (keep forever).
func (s *Store) PurgeTrashOlderThan(d time.Duration) (int, error) {
	if d <= 0 {
		return 0, nil
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	items, err := s.trashItems()
	if err != nil || len(items) == 0 {
		return 0, err
	}
	cutoff := time.Now().Add(-d)
	return s.purgeItems(items, func(it trashItem) bool { return it.meta.DeletedAt.Before(cutoff) })
}
