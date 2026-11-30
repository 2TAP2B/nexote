package notes

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func createNote(t *testing.T, s *Store, title, folder, body string) Document {
	t.Helper()
	doc, err := s.Create(CreateInput{Title: title, Path: folder, Body: body})
	if err != nil {
		t.Fatalf("Create %q: %v", title, err)
	}
	return doc
}

func listedIDs(t *testing.T, s *Store) map[string]Entry {
	t.Helper()
	list, err := s.List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	out := map[string]Entry{}
	for _, e := range list.Notes {
		out[e.ID] = e
	}
	for _, f := range list.Folders {
		if strings.HasPrefix(f.Path, trashDirName) {
			t.Errorf("List shows the trash folder %q", f.Path)
		}
	}
	return out
}

func TestTrashDeleteListRestore(t *testing.T) {
	s := newTestStore(t)
	doc := createNote(t, s, "Plan", "Work/Q3", "## Plan\n\nship the #trash feature\n")

	if err := s.Delete(doc.Meta.ID); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := s.Get(doc.Meta.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Get after delete: %v, want ErrNotFound", err)
	}
	// The folder only existed for the note: pruned like before.
	if _, err := os.Stat(filepath.Join(s.Dir, "Work")); !os.IsNotExist(err) {
		t.Errorf("empty folder kept: %v", err)
	}

	trash, err := s.ListTrash()
	if err != nil {
		t.Fatalf("ListTrash: %v", err)
	}
	if len(trash) != 1 {
		t.Fatalf("trash = %+v, want one note", trash)
	}
	e := trash[0]
	if e.ID != doc.Meta.ID || e.Title != "Plan" || e.Path != "Work/Q3" {
		t.Errorf("entry = %+v", e)
	}
	if time.Since(e.DeletedAt) > time.Minute || !strings.Contains(e.Snippet, "ship the") {
		t.Errorf("entry deletedAt/snippet = %v / %q", e.DeletedAt, e.Snippet)
	}

	// The title got taken in the meantime: the restored note gets the next
	// numbered file name and keeps its id.
	other := createNote(t, s, "Plan", "Work/Q3", "")
	restored, err := s.RestoreTrash(doc.Meta.ID)
	if err != nil {
		t.Fatalf("RestoreTrash: %v", err)
	}
	if restored.Meta.ID != doc.Meta.ID || restored.Meta.Path != "Work/Q3" || restored.Body != doc.Body {
		t.Errorf("restored = %+v", restored.Meta)
	}
	if _, err := os.Stat(filepath.Join(s.Dir, "Work", "Q3", "Plan 1.md")); err != nil {
		t.Errorf("restored file name: %v", err)
	}
	got, err := s.Get(doc.Meta.ID)
	if err != nil || got.Body != doc.Body {
		t.Fatalf("Get restored: %v %q", err, got.Body)
	}
	ids := listedIDs(t, s)
	if _, ok := ids[doc.Meta.ID]; !ok {
		t.Error("restored note not listed")
	}
	if _, ok := ids[other.Meta.ID]; !ok {
		t.Error("other note gone")
	}
	if trash, _ := s.ListTrash(); len(trash) != 0 {
		t.Errorf("trash after restore = %+v", trash)
	}
	if _, err := os.Stat(filepath.Join(s.Dir, trashDirName)); !os.IsNotExist(err) {
		t.Errorf("empty trash folder kept: %v", err)
	}

	if _, err := s.RestoreTrash(doc.Meta.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("second restore: %v, want ErrNotFound", err)
	}
	if err := s.Delete("missing"); err != nil {
		t.Errorf("Delete missing: %v", err)
	}
}

func TestTrashRestoreConflict(t *testing.T) {
	s := newTestStore(t)
	doc := createNote(t, s, "Back again", "", "")
	if err := s.Delete(doc.Meta.ID); err != nil {
		t.Fatal(err)
	}
	// The note came back with the same id (e.g. through sync).
	if err := s.Import(doc, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RestoreTrash(doc.Meta.ID); !errors.Is(err, ErrRestoreConflict) {
		t.Fatalf("RestoreTrash: %v, want ErrRestoreConflict", err)
	}
	if trash, _ := s.ListTrash(); len(trash) != 1 {
		t.Errorf("trash = %+v, want the entry kept", trash)
	}
}

func TestTrashedNotesHidden(t *testing.T) {
	s := newTestStore(t)
	kept := createNote(t, s, "Kept", "", "")
	gone := createNote(t, s, "Gone", "Inbox", "- [ ] task in #secret\n")
	_ = createNote(t, s, "Stays", "Inbox", "")
	if err := s.Delete(gone.Meta.ID); err != nil {
		t.Fatal(err)
	}

	ids := listedIDs(t, s)
	if _, ok := ids[gone.Meta.ID]; ok || len(ids) != 2 {
		t.Errorf("List = %v", ids)
	}
	snap, err := s.SyncSnapshot()
	if err != nil {
		t.Fatalf("SyncSnapshot: %v", err)
	}
	if _, ok := snap.Notes[gone.Meta.ID]; ok || len(snap.Notes) != 2 {
		t.Errorf("snapshot notes = %d, has trashed: %v", len(snap.Notes), ok)
	}
	for _, f := range snap.Folders {
		if strings.HasPrefix(f, trashDirName) {
			t.Errorf("snapshot folder %q", f)
		}
	}
	if hits, _ := s.Search("Gone", 10); len(hits) != 0 {
		t.Errorf("Search finds trashed note: %+v", hits)
	}
	if tags, _ := s.TagIndex(); len(tags) != 0 {
		t.Errorf("tags = %+v", tags)
	}
	if tasks, _ := s.Tasks(); len(tasks) != 0 {
		t.Errorf("tasks = %+v", tasks)
	}
	if n, err := s.NormalizeFileNames(); err != nil || n != 0 {
		t.Errorf("NormalizeFileNames = %d, %v", n, err)
	}
	// A cold store (fresh index) must not resolve the trashed note either.
	cold, _ := NewStore(s.Dir)
	if _, err := cold.Get(gone.Meta.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("cold Get trashed: %v", err)
	}
	if _, err := cold.Get(kept.Meta.ID); err != nil {
		t.Errorf("cold Get kept: %v", err)
	}
}

func TestTrashDeleteFolderAndDeleteIf(t *testing.T) {
	s := newTestStore(t)
	img := filepath.Join(s.Dir, "Trip", "Day 1", "img-abc.png")
	if err := os.MkdirAll(filepath.Dir(img), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(img, []byte("png"), 0o644); err != nil {
		t.Fatal(err)
	}
	day := createNote(t, s, "Day 1", "Trip/Day 1", "![](/api/vaults/v1/images/Trip/Day%201/img-abc.png)\n")
	createNote(t, s, "Overview", "Trip", "")
	if err := s.DeleteFolder("Trip"); err != nil {
		t.Fatalf("DeleteFolder: %v", err)
	}
	if _, err := os.Stat(filepath.Join(s.Dir, "Trip")); !os.IsNotExist(err) {
		t.Fatalf("folder kept: %v", err)
	}
	if trash, _ := s.ListTrash(); len(trash) != 2 {
		t.Fatalf("trash = %+v, want both notes", trash)
	}
	if _, err := s.RestoreTrash(day.Meta.ID); err != nil {
		t.Fatalf("RestoreTrash: %v", err)
	}
	if data, err := os.ReadFile(img); err != nil || string(data) != "png" {
		t.Errorf("attachment not restored: %v", err)
	}
	if err := s.DeleteFolder(trashDirName); err == nil {
		t.Error("DeleteFolder(.trash) allowed")
	}

	// A peer's delete trashes the note too.
	if err := s.DeleteIf(day.Meta.ID, nil); err != nil {
		t.Fatalf("DeleteIf: %v", err)
	}
	trash, _ := s.ListTrash()
	if len(trash) != 2 || trash[0].ID != day.Meta.ID {
		t.Errorf("trash after DeleteIf = %+v", trash)
	}
}

func TestTrashPurge(t *testing.T) {
	s := newTestStore(t)
	old := createNote(t, s, "Old", "", "")
	recent := createNote(t, s, "Recent", "", "")
	third := createNote(t, s, "Third", "", "")
	if _, err := s.Update(old.Meta.ID, UpdateInput{Body: "edited"}); err != nil {
		t.Fatal(err)
	}
	for _, d := range []Document{old, recent, third} {
		if err := s.Delete(d.Meta.ID); err != nil {
			t.Fatal(err)
		}
	}
	// Backdate the old note's deletion by 40 days, and drop the recent one's
	// trash.json (the entry is rebuilt from its name and note file).
	items, _ := s.trashItems()
	for _, it := range items {
		switch it.meta.ID {
		case old.Meta.ID:
			it.meta.DeletedAt = time.Now().Add(-40 * 24 * time.Hour)
			data, _ := json.Marshal(it.meta)
			if err := os.WriteFile(filepath.Join(it.dir, trashMetaName), data, 0o644); err != nil {
				t.Fatal(err)
			}
		case recent.Meta.ID:
			if err := os.Remove(filepath.Join(it.dir, trashMetaName)); err != nil {
				t.Fatal(err)
			}
		}
	}
	if trash, _ := s.ListTrash(); len(trash) != 3 || trash[2].ID != old.Meta.ID {
		t.Fatalf("trash = %+v, want the old note last", trash)
	}

	if n, err := s.PurgeTrashOlderThan(0); err != nil || n != 0 {
		t.Errorf("PurgeTrashOlderThan(0) = %d, %v", n, err)
	}
	n, err := s.PurgeTrashOlderThan(30 * 24 * time.Hour)
	if err != nil || n != 1 {
		t.Fatalf("PurgeTrashOlderThan = %d, %v, want 1", n, err)
	}
	trash, _ := s.ListTrash()
	if len(trash) != 2 {
		t.Fatalf("trash = %+v", trash)
	}
	for _, e := range trash {
		if e.ID == old.Meta.ID {
			t.Error("old note still in the trash")
		}
	}
	if _, err := os.Stat(s.historyDir(old.Meta.ID)); !os.IsNotExist(err) {
		t.Errorf("purged note's history kept: %v", err)
	}

	if err := s.PurgeTrash(recent.Meta.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.PurgeTrash(recent.Meta.ID); err != nil {
		t.Errorf("second PurgeTrash: %v", err)
	}
	if n, err := s.EmptyTrash(); err != nil || n != 1 {
		t.Errorf("EmptyTrash = %d, %v", n, err)
	}
	if _, err := os.Stat(s.trashDir()); !os.IsNotExist(err) {
		t.Errorf("trash folder kept: %v", err)
	}
}

func TestTrashSameNoteTwice(t *testing.T) {
	s := newTestStore(t)
	doc := createNote(t, s, "Twice", "", "first")
	if err := s.Delete(doc.Meta.ID); err != nil {
		t.Fatal(err)
	}
	doc.Body = "second"
	if err := s.Import(doc, nil); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete(doc.Meta.ID); err != nil {
		t.Fatal(err)
	}
	trash, _ := s.ListTrash()
	if len(trash) != 1 || !strings.Contains(trash[0].Snippet, "second") {
		t.Fatalf("trash = %+v, want the newest version only", trash)
	}
	versions, _ := s.ListHistory(doc.Meta.ID)
	found := false
	for _, v := range versions {
		found = found || strings.Contains(v.Snippet, "first")
	}
	if !found {
		t.Errorf("replaced trash version not in history: %+v", versions)
	}
}

func TestMoveNoteSkipsTrash(t *testing.T) {
	src, dst := newTestStore(t), newTestStore(t)
	doc := createNote(t, src, "Moving", "", "")
	if _, err := MoveNote(src, doc.Meta.ID, dst, "v2", nil); err != nil {
		t.Fatal(err)
	}
	if trash, _ := src.ListTrash(); len(trash) != 0 {
		t.Errorf("moved note in the source's trash: %+v", trash)
	}
}
