package notes

import (
	"testing"
	"time"
)

// Two notes for one date (two devices, a sync race, a restore) become one:
// the older keeps its id and gets the other's text without its day heading
// and its tags; the other goes to the trash; other dates stay alone.
func TestDuplicateDailiesMergeIntoOne(t *testing.T) {
	s := newTestStore(t)
	t0 := time.Date(2026, 12, 17, 7, 0, 0, 0, time.UTC)
	daily := func(id, date, body string, created time.Time) {
		t.Helper()
		doc := Document{Meta: Meta{ID: id, Title: date, Path: JournalFolder, CreatedAt: created, UpdatedAt: created, Tags: extractInlineTags(body)}, Body: body}
		if err := s.write(doc); err != nil {
			t.Fatal(err)
		}
	}
	daily("phone", "2026-12-17", "## Thursday 17-12-2026\n\nfrom the phone #garden\n", t0.Add(time.Hour))
	daily("server", "2026-12-17", "## Thursday 17-12-2026\n\nfrom the server\n", t0)
	daily("other", "2026-12-16", "## Wednesday\n\nyesterday\n", t0)

	n, err := s.MergeDuplicateDailies()
	if err != nil || n != 1 {
		t.Fatalf("merged %d (%v), want 1", n, err)
	}
	list, _ := s.List()
	var ids []string
	for _, e := range list.Notes {
		ids = append(ids, e.ID)
	}
	if len(ids) != 2 {
		t.Fatalf("notes after the merge: %v", ids)
	}
	got, err := s.Get("server")
	if err != nil {
		t.Fatal(err)
	}
	want := "## Thursday 17-12-2026\n\nfrom the server\n\nfrom the phone #garden\n"
	if got.Body != want {
		t.Errorf("body %q, want %q", got.Body, want)
	}
	if !containsString(got.Meta.Tags, "garden") {
		t.Errorf("tags %v lost the merged note's", got.Meta.Tags)
	}
	if !got.Meta.UpdatedAt.Equal(t0.Add(time.Hour)) {
		t.Errorf("updatedAt %v, want the newest", got.Meta.UpdatedAt)
	}
	if trash, _ := s.ListTrash(); len(trash) != 1 || trash[0].ID != "phone" {
		t.Errorf("trash %+v, want the merged note", trash)
	}
	// Opening the day finds the one note; a second pass changes nothing.
	if d, _, err := s.Daily("2026-12-17", ""); err != nil || d.Meta.ID != "server" {
		t.Fatalf("Daily: %s (%v)", d.Meta.ID, err)
	}
	if n, _ := s.MergeDuplicateDailies(); n != 0 {
		t.Errorf("second pass merged %d", n)
	}
}

// Daily merges what it finds before answering.
func TestDailyMergesDuplicatesOfItsDate(t *testing.T) {
	s := newTestStore(t)
	t0 := time.Date(2026, 12, 18, 7, 0, 0, 0, time.UTC)
	for _, id := range []string{"b", "a"} {
		doc := Document{Meta: Meta{ID: id, Title: "2026-12-18", Path: JournalFolder, CreatedAt: t0, UpdatedAt: t0}, Body: "## 2026-12-18\n\nnote " + id + "\n"}
		if err := s.write(doc); err != nil {
			t.Fatal(err)
		}
	}
	d, _, err := s.Daily("2026-12-18", "")
	if err != nil {
		t.Fatal(err)
	}
	// Same creation time: the smaller id stays, so every side picks the same.
	if d.Meta.ID != "a" || d.Body != "## 2026-12-18\n\nnote a\n\nnote b\n" {
		t.Fatalf("got %s %q", d.Meta.ID, d.Body)
	}
}

func TestMergeDaily(t *testing.T) {
	const date = "2026-11-26"
	tests := []struct {
		name, keep, other, want string
	}{
		{
			name:  "heading stripped",
			keep:  "## 2026-11-26\n\nserver text\n",
			other: "## 2026-11-26\n\n\nphone text\n- task\n",
			want:  "## 2026-11-26\n\nserver text\n\nphone text\n- task\n",
		},
		{
			name:  "formatted heading like the kept one's stripped",
			keep:  "## Thursday, 26 November\n\nserver text\n",
			other: "## Thursday, 26 November\n\nphone text\n",
			want:  "## Thursday, 26 November\n\nserver text\n\nphone text\n",
		},
		{
			name:  "without heading",
			keep:  "## 2026-11-26\n\nserver text\n\n\n",
			other: "phone text\n",
			want:  "## 2026-11-26\n\nserver text\n\nphone text\n",
		},
		{
			name:  "other date heading is kept",
			keep:  "server text\n",
			other: "## 2026-11-25\nold\n",
			want:  "server text\n\n## 2026-11-25\nold\n",
		},
		{
			name:  "empty remainder",
			keep:  "## 2026-11-26\n\nserver text",
			other: "## 2026-11-26\n\n  \n",
			want:  "## 2026-11-26\n\nserver text",
		},
		{
			name:  "already contained",
			keep:  "## 2026-11-26\n\nserver text\n\nphone text\n",
			other: "## 2026-11-26\n\nphone text\n",
			want:  "## 2026-11-26\n\nserver text\n\nphone text\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := MergeDaily(tt.keep, tt.other, date)
			if got != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
			if again := MergeDaily(got, tt.other, date); again != got {
				t.Fatalf("repeated merge changed %q to %q", got, again)
			}
		})
	}
}
