package notes

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func newTestStore(t *testing.T) *Store {
	t.Helper()
	dir := t.TempDir()
	s, err := NewStore(dir)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	return s
}

func TestCreateAndRead(t *testing.T) {
	s := newTestStore(t)

	doc, err := s.Create(CreateInput{Title: "First"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if doc.Meta.ID == "" {
		t.Fatal("id is empty")
	}
	if doc.Meta.Title != "First" {
		t.Errorf("title = %q, want %q", doc.Meta.Title, "First")
	}
	// New notes are seeded with their title as an H2 heading (the editor's
	// title convention).
	if doc.Body != "## First\n\n" {
		t.Errorf("body = %q, want the seeded title heading", doc.Body)
	}

	// File exists on disk, named after the title.
	if _, err := os.Stat(filepath.Join(s.Dir, "First.md")); err != nil {
		t.Fatalf("file not created: %v", err)
	}

	got, err := s.Get(doc.Meta.ID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Meta.ID != doc.Meta.ID {
		t.Errorf("Get id = %q, want %q", got.Meta.ID, doc.Meta.ID)
	}
}

func TestCreateDefaultsUntitled(t *testing.T) {
	s := newTestStore(t)
	doc, err := s.Create(CreateInput{})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if doc.Meta.Title != "Untitled" {
		t.Errorf("title = %q, want Untitled", doc.Meta.Title)
	}
}

func TestUpdateBumpsUpdatedAt(t *testing.T) {
	s := newTestStore(t)
	doc, err := s.Create(CreateInput{Title: "Orig"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	before := doc.Meta.UpdatedAt

	updated, err := s.Update(doc.Meta.ID, UpdateInput{
		Title: "Renamed",
		Body:  "# Body\n",
	})
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if updated.Meta.Title != "Renamed" {
		t.Errorf("title = %q, want Renamed", updated.Meta.Title)
	}
	if updated.Body != "# Body\n" {
		t.Errorf("body = %q, want # Body\\n", updated.Body)
	}
	if !updated.Meta.UpdatedAt.After(before) {
		t.Errorf("updatedAt not bumped: before=%v after=%v", before, updated.Meta.UpdatedAt)
	}
	// createdAt preserved
	if !updated.Meta.CreatedAt.Equal(doc.Meta.CreatedAt) {
		t.Errorf("createdAt changed: %v -> %v", doc.Meta.CreatedAt, updated.Meta.CreatedAt)
	}
}

func TestUpdateNotFound(t *testing.T) {
	s := newTestStore(t)
	_, err := s.Update("nope", UpdateInput{Title: "x"})
	if err != ErrNotFound {
		t.Errorf("err = %v, want ErrNotFound", err)
	}
}

func TestGetNotFound(t *testing.T) {
	s := newTestStore(t)
	_, err := s.Get("missing")
	if err != ErrNotFound {
		t.Errorf("err = %v, want ErrNotFound", err)
	}
}

func TestDelete(t *testing.T) {
	s := newTestStore(t)
	doc, err := s.Create(CreateInput{Title: "To delete"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if err := s.Delete(doc.Meta.ID); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := os.Stat(filepath.Join(s.Dir, doc.Meta.ID+".md")); !os.IsNotExist(err) {
		t.Fatalf("file still exists: %v", err)
	}
}

func TestDeleteIdempotent(t *testing.T) {
	s := newTestStore(t)
	// Deleting a non-existent note is not an error.
	if err := s.Delete("never-existed"); err != nil {
		t.Errorf("Delete missing: %v", err)
	}
}

func TestList(t *testing.T) {
	s := newTestStore(t)
	a, _ := s.Create(CreateInput{Title: "A"})
	b, _ := s.Create(CreateInput{Title: "B"})

	result, err := s.List()
	list := result.Notes
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("len = %d, want 2", len(list))
	}
	ids := map[string]bool{a.Meta.ID: true, b.Meta.ID: true}
	for _, e := range list {
		if !ids[e.ID] {
			t.Errorf("unexpected id %q", e.ID)
		}
	}
}

func TestListIgnoresNonMarkdown(t *testing.T) {
	s := newTestStore(t)
	if _, err := s.Create(CreateInput{Title: "Real"}); err != nil {
		t.Fatalf("Create: %v", err)
	}
	// Drop a stray file that isn't a note.
	if err := os.WriteFile(filepath.Join(s.Dir, "README.txt"), []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}
	result, err := s.List()
	list := result.Notes
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(list) != 1 {
		t.Fatalf("len = %d, want 1 (should ignore .txt)", len(list))
	}
}

func TestNewIDUniqueAndSafe(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 1000; i++ {
		id := NewID()
		if seen[id] {
			t.Fatalf("duplicate id after %d: %q", i, id)
		}
		seen[id] = true
		// base64url: no padding, no + or /
		if strings.ContainsAny(id, "+/=") {
			t.Fatalf("id not base64url-safe: %q", id)
		}
	}
}

func TestCreateWithPath(t *testing.T) {
	s := newTestStore(t)
	doc, err := s.Create(CreateInput{Title: "Nested", Path: "Folder/Sub"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if doc.Meta.Path != "Folder/Sub" {
		t.Fatalf("path = %q, want Folder/Sub", doc.Meta.Path)
	}
	// File lives in the nested folder, named after the title.
	p := filepath.Join(s.Dir, "Folder", "Sub", "Nested.md")
	if _, err := os.Stat(p); err != nil {
		t.Fatalf("file not in nested folder: %v", err)
	}
	// Get returns the path.
	got, err := s.Get(doc.Meta.ID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Meta.Path != "Folder/Sub" {
		t.Fatalf("Get path = %q, want Folder/Sub", got.Meta.Path)
	}
}

func TestListRecursive(t *testing.T) {
	s := newTestStore(t)
	if _, err := s.Create(CreateInput{Title: "Root"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Create(CreateInput{Title: "A", Path: "Folder"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Create(CreateInput{Title: "B", Path: "Folder/Sub"}); err != nil {
		t.Fatal(err)
	}
	result, err := s.List()
	list := result.Notes
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(list) != 3 {
		t.Fatalf("len = %d, want 3", len(list))
	}
}

func TestSanitizePath(t *testing.T) {
	cases := []struct{ in, want string }{
		{"", ""},
		{"  ", ""},
		{"Folder", "Folder"},
		{"Folder/Sub", "Folder/Sub"},
		{"Folder\\Sub", "Folder/Sub"},
		{"/absolute", ""},
		{"../escape", ""},
		{"Folder/../../../etc", ""},
		{"./Folder", "Folder"},
	}
	for _, c := range cases {
		if got := sanitizePath(c.in); got != c.want {
			t.Errorf("sanitizePath(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestDailyCreatesAndReuses(t *testing.T) {
	s := newTestStore(t)
	d1, _, err := s.Daily("", "")
	if err != nil {
		t.Fatalf("Daily: %v", err)
	}
	if d1.Meta.Path != "Journal" {
		t.Fatalf("path = %q, want Journal", d1.Meta.Path)
	}
	if d1.Body == "" {
		t.Fatal("daily body should be seeded")
	}
	// Second call returns the same note (not a new one).
	d2, _, err := s.Daily("", "")
	if err != nil {
		t.Fatalf("Daily 2: %v", err)
	}
	if d2.Meta.ID != d1.Meta.ID {
		t.Fatalf("Daily created a second note: %q vs %q", d1.Meta.ID, d2.Meta.ID)
	}
}

// The heading names the day in the client's format; the title (what days
// are matched by) always stays the date, and a bad or too-long heading
// falls back to it. The heading is only written at creation: an existing
// day's note is returned untouched.
func TestDailyHeadingNamesTheDay(t *testing.T) {
	s := newTestStore(t)
	d1, _, err := s.Daily("2026-11-28", " 28.11.2026 ")
	if err != nil {
		t.Fatalf("Daily: %v", err)
	}
	if d1.Meta.Title != "2026-11-28" {
		t.Errorf("title = %q, want the date", d1.Meta.Title)
	}
	if d1.Body != "## 28.11.2026\n\n" {
		t.Errorf("body = %q", d1.Body)
	}
	for _, bad := range []string{"", "line1\nline2", strings.Repeat("x", 200)} {
		d2, _, err := s.Daily("2026-11-29", bad)
		if err != nil {
			t.Fatalf("Daily: %v", err)
		}
		if d2.Body != "## 2026-11-29\n\n" {
			t.Errorf("Daily %q: body = %q, want the date fallback", bad, d2.Body)
		}
	}
	// The existing day is returned as it is, whatever the heading says.
	d3, _, err := s.Daily("2026-11-28", "something else")
	if err != nil || d3.Meta.ID != d1.Meta.ID || d3.Body != d1.Body {
		t.Errorf("existing day changed: %v, %q vs %q", err, d3.Body, d1.Body)
	}
}

func TestDailyForExplicitDate(t *testing.T) {
	s := newTestStore(t)
	past, _, err := s.Daily("2020-02-29", "")
	if err != nil {
		t.Fatalf("Daily past: %v", err)
	}
	if past.Meta.Title != "2020-02-29" || past.Meta.Path != "Journal" {
		t.Fatalf("got title %q path %q", past.Meta.Title, past.Meta.Path)
	}
	future, _, err := s.Daily("2999-12-31", "")
	if err != nil || future.Meta.ID == past.Meta.ID {
		t.Fatalf("Daily future: %v (id %q)", err, future.Meta.ID)
	}
	again, _, err := s.Daily("2020-02-29", "")
	if err != nil || again.Meta.ID != past.Meta.ID {
		t.Fatalf("Daily reuse: %v, %q vs %q", err, again.Meta.ID, past.Meta.ID)
	}
	for _, bad := range []string{"2020-02-30", "20200229", "../etc", "2020-1-1"} {
		if _, _, err := s.Daily(bad, ""); !errors.Is(err, ErrInvalidDate) {
			t.Errorf("Daily(%q) err = %v, want ErrInvalidDate", bad, err)
		}
	}
}

// TestUpdateSyncsInlineTags verifies that a note's frontmatter tags mirror the
// inline #hashtags in its body: adding a tag shows up, and removing a #tag from
// the text drops it from the note.
func TestUpdateSyncsInlineTags(t *testing.T) {
	s := newTestStore(t)

	doc, err := s.Create(CreateInput{Title: "Tagged"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	// Add inline tags.
	doc, err = s.Update(doc.Meta.ID, UpdateInput{Title: "Tagged", Body: "#work and #ideas notes\n"})
	if err != nil {
		t.Fatalf("Update (add): %v", err)
	}
	if len(doc.Meta.Tags) != 2 {
		t.Fatalf("tags = %v, want [ideas work]", doc.Meta.Tags)
	}
	if !containsString(doc.Meta.Tags, "work") || !containsString(doc.Meta.Tags, "ideas") {
		t.Fatalf("tags = %v, want to include work and ideas", doc.Meta.Tags)
	}

	// Remove one inline tag — it must disappear from the note's tags.
	doc, err = s.Update(doc.Meta.ID, UpdateInput{Title: "Tagged", Body: "#work notes\n"})
	if err != nil {
		t.Fatalf("Update (remove): %v", err)
	}
	if len(doc.Meta.Tags) != 1 || doc.Meta.Tags[0] != "work" {
		t.Fatalf("tags = %v, want [work]", doc.Meta.Tags)
	}

	// Removing all inline tags empties the tag list.
	doc, err = s.Update(doc.Meta.ID, UpdateInput{Title: "Tagged", Body: "no tags here\n"})
	if err != nil {
		t.Fatalf("Update (clear): %v", err)
	}
	if len(doc.Meta.Tags) != 0 {
		t.Fatalf("tags = %v, want empty", doc.Meta.Tags)
	}

	// The tag index reflects the drop.
	idx, err := s.TagIndex()
	if err != nil {
		t.Fatalf("TagIndex: %v", err)
	}
	if len(idx) != 0 {
		t.Fatalf("tag index = %v, want empty", idx)
	}
}

func TestCreateIndexesInlineTags(t *testing.T) {
	s := newTestStore(t)

	doc, err := s.Create(CreateInput{Title: "From memo", Body: "## From memo\n\nCall Sam #work\n"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if len(doc.Meta.Tags) != 1 || doc.Meta.Tags[0] != "work" {
		t.Fatalf("tags = %v, want [work]", doc.Meta.Tags)
	}
	idx, err := s.TagIndex()
	if err != nil {
		t.Fatalf("TagIndex: %v", err)
	}
	found := false
	for _, tc := range idx {
		if tc.Name == "work" {
			found = true
		}
	}
	if !found {
		t.Fatalf("tag index %v lacks work", idx)
	}
}

// Thread marks: set by a marks-only update, kept by a normal save that
// doesn't mention them, cleared with 0 / "" (priority clamped to 1–5).
func TestUpdateMarks(t *testing.T) {
	s := newTestStore(t)
	doc, err := s.Create(CreateInput{Title: "Issue", Body: "## Issue\n\nText\n"})
	if err != nil {
		t.Fatal(err)
	}
	pinned, prio, status := true, 9, "done"
	if _, err := s.Update(doc.Meta.ID, UpdateInput{Pinned: &pinned, Priority: &prio, Status: &status}); err != nil {
		t.Fatalf("marks update: %v", err)
	}
	got, _ := s.Get(doc.Meta.ID)
	if !got.Meta.Pinned || got.Meta.Priority != 5 || got.Meta.Status != "done" || got.Body != "## Issue\n\nText\n" || got.Meta.Title != "Issue" {
		t.Fatalf("after marks: %+v body %q", got.Meta, got.Body)
	}
	if _, err := s.Update(doc.Meta.ID, UpdateInput{Title: "Issue", Body: "## Issue\n\nMore\n"}); err != nil {
		t.Fatal(err)
	}
	got, _ = s.Get(doc.Meta.ID)
	if !got.Meta.Pinned || got.Meta.Priority != 5 || got.Meta.Status != "done" {
		t.Fatalf("marks lost on save: %+v", got.Meta)
	}
	off, zero, empty := false, 0, ""
	if _, err := s.Update(doc.Meta.ID, UpdateInput{Pinned: &off, Priority: &zero, Status: &empty}); err != nil {
		t.Fatal(err)
	}
	got, _ = s.Get(doc.Meta.ID)
	if got.Meta.Pinned || got.Meta.Priority != 0 || got.Meta.Status != "" {
		t.Fatalf("marks not cleared: %+v", got.Meta)
	}
}

// Quick-notes threads are found by their type: it must survive a reread and
// later saves that don't mention it.
func TestCreateWithType(t *testing.T) {
	s := newTestStore(t)

	doc, err := s.Create(CreateInput{Title: "Garden", Path: "Threads", Type: "thread", Body: "## Garden\n\n### 2026-11-18 09:14\nSeeds #garden\n"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if _, err := s.Update(doc.Meta.ID, UpdateInput{Title: "Garden", Body: doc.Body + "\n### 2026-11-19 08:02\nReply\n"}); err != nil {
		t.Fatalf("Update: %v", err)
	}
	got, err := s.Get(doc.Meta.ID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Meta.Type != "thread" || len(got.Meta.Tags) != 1 || got.Meta.Tags[0] != "garden" {
		t.Fatalf("type %q tags %v, want thread [garden]", got.Meta.Type, got.Meta.Tags)
	}
}

func TestCreateWithClientID(t *testing.T) {
	s := newTestStore(t)

	doc, err := s.Create(CreateInput{ID: "offlineNote_0001", Title: "Offline"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if doc.Meta.ID != "offlineNote_0001" {
		t.Fatalf("id = %q, want the client's", doc.Meta.ID)
	}
	// A replayed create must not make a second note.
	if _, err := s.Create(CreateInput{ID: "offlineNote_0001", Title: "Offline"}); !errors.Is(err, ErrExists) {
		t.Fatalf("second create err = %v, want ErrExists", err)
	}
	list, err := s.List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(list.Notes) != 1 {
		t.Fatalf("notes = %d, want 1", len(list.Notes))
	}
	for _, bad := range []string{"short", "has/slash_000000", "../../etc/passwd0"} {
		if _, err := s.Create(CreateInput{ID: bad, Title: "Bad"}); !errors.Is(err, ErrInvalidID) {
			t.Fatalf("Create(id=%q) err = %v, want ErrInvalidID", bad, err)
		}
	}
}

// The API serves updatedAt with milliseconds while the file keeps
// nanoseconds: echoing the served value must count as "unchanged", and an
// older value must still be refused.
func TestUpdateExpectedUpdatedAtServedPrecision(t *testing.T) {
	s := newTestStore(t)
	doc, err := s.Create(CreateInput{Title: "Base", Body: "v1"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	served := doc.Meta.UpdatedAt.Format("2006-01-02T15:04:05.000Z07:00")
	time.Sleep(2 * time.Millisecond)
	updated, err := s.Update(doc.Meta.ID, UpdateInput{Title: "Base", Body: "v2", ExpectedUpdatedAt: &served})
	if err != nil {
		t.Fatalf("Update with served updatedAt: %v", err)
	}
	if _, err := s.Update(doc.Meta.ID, UpdateInput{Title: "Base", Body: "v3", ExpectedUpdatedAt: &served}); !errors.Is(err, ErrConflict) {
		t.Fatalf("Update with stale updatedAt err = %v, want ErrConflict", err)
	}
	got, err := s.Get(doc.Meta.ID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Body != "v2" || !got.Meta.UpdatedAt.Equal(updated.Meta.UpdatedAt) {
		t.Fatalf("body = %q, want v2 kept after the refused update", got.Body)
	}
}