package notes

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// listTitle returns the listed title of the only note, failing otherwise.
func listTitle(t *testing.T, s *Store) string {
	t.Helper()
	list, err := s.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Notes) != 1 {
		t.Fatalf("listed %d notes, want 1", len(list.Notes))
	}
	return list.Notes[0].Title
}

func writeNoteFile(t *testing.T, p, title, body string, mod time.Time) {
	t.Helper()
	doc := "---\nid: n1\ntitle: " + title + "\n---\n" + body
	if err := os.WriteFile(p, []byte(doc), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(p, mod, mod); err != nil {
		t.Fatal(err)
	}
}

// A change that keeps the size and (on a coarse filesystem clock) the
// mtime is still seen while the file is fresh: such entries aren't trusted
// until the file is a few seconds old.
func TestListCacheSeesSameSizeChangesOfFreshFiles(t *testing.T) {
	s, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(s.Dir, "Note.md")
	now := time.Now().Truncate(time.Second)
	writeNoteFile(t, p, "AAAA", "x\n", now)
	if got := listTitle(t, s); got != "AAAA" {
		t.Fatalf("title %q", got)
	}
	writeNoteFile(t, p, "BBBB", "x\n", now) // same size, same mtime
	if got := listTitle(t, s); got != "BBBB" {
		t.Fatalf("a fresh file's same-size change was missed: title %q", got)
	}
}

// Old files are served from the cache — also by a new Store on the same
// folder (the saved cache: an app process started again) — and any change
// of size or mtime is read again; deleted files disappear.
func TestListCacheServesUnchangedFilesAndRereadsChanges(t *testing.T) {
	dir := t.TempDir()
	s, err := NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, "Note.md")
	old := time.Now().Add(-time.Hour)
	writeNoteFile(t, p, "Cached", "- [ ] one\n", old)
	if got := listTitle(t, s); got != "Cached" {
		t.Fatalf("title %q", got)
	}
	s.saveCache()

	// A new store (another process) answers from the saved cache: the
	// file's content is swapped behind its back with size and mtime kept,
	// which only a cache hit can explain.
	writeNoteFile(t, p, "Hidden", "- [ ] one\n", old)
	s2, err := NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := listTitle(t, s2); got != "Cached" {
		t.Fatalf("the saved cache wasn't used: title %q", got)
	}
	tasks, err := s2.Tasks()
	if err != nil || len(tasks) != 1 || tasks[0].Text != "one" {
		t.Fatalf("tasks from the cache: %+v, %v", tasks, err)
	}

	// A real change (other mtime) is read again.
	writeNoteFile(t, p, "Changed", "- [x] one\n- [ ] two\n", old.Add(time.Minute))
	if got := listTitle(t, s2); got != "Changed" {
		t.Fatalf("change missed: title %q", got)
	}
	tasks, _ = s2.Tasks()
	if len(tasks) != 2 || !tasks[0].Checked {
		t.Fatalf("tasks after the change: %+v", tasks)
	}

	// Gone from disk = gone from the list (the walk decides what exists).
	if err := os.Remove(p); err != nil {
		t.Fatal(err)
	}
	list, _ := s2.List()
	if len(list.Notes) != 0 {
		t.Fatalf("a deleted note is still listed: %+v", list.Notes)
	}
}

// The cache folder is the app's own: never a folder of the tree, and a
// pending save never recreates a store folder that was removed.
func TestListCacheFolderStaysInternal(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "Vault")
	s, err := NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	writeNoteFile(t, filepath.Join(dir, "Note.md"), "N", "x\n", time.Now().Add(-time.Hour))
	if _, err := s.List(); err != nil {
		t.Fatal(err)
	}
	s.saveCache()
	if _, err := os.Stat(s.cachePath()); err != nil {
		t.Fatalf("cache not saved: %v", err)
	}
	list, _ := s.List()
	for _, f := range list.Folders {
		if strings.HasPrefix(f.Path, cacheDirName) {
			t.Fatalf("the cache folder is listed: %+v", list.Folders)
		}
	}

	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	s.cache.mu.Lock()
	s.cache.dirty = true
	s.cache.mu.Unlock()
	s.saveCache()
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("saving the cache recreated a removed store folder (%v)", err)
	}
}
