package notes

import (
	"errors"
	"strings"
	"testing"
)

func TestTaskFieldsRoundTrip(t *testing.T) {
	raw := "File [[Taxes]] [due:: 2027-01-31] now [priority:: high] [scheduled:: 2027-01-02] [repeat:: every year]"
	text, f := ParseTaskText(raw)
	if text != "File [[Taxes]] now [scheduled:: 2027-01-02]" {
		t.Errorf("text = %q (unknown fields stay)", text)
	}
	if f.Due != "2027-01-31" || f.Priority != "high" || f.Repeat != "every year" || f.Start != "" {
		t.Errorf("fields = %+v", f)
	}
	got := FormatTaskText(text, f)
	if want := "File [[Taxes]] now [scheduled:: 2027-01-02] [priority:: high] [repeat:: every year] [due:: 2027-01-31]"; got != want {
		t.Errorf("format = %q, want %q", got, want)
	}
	if again, f2 := ParseTaskText(got); again != text || f2 != f {
		t.Errorf("reparse = %q %+v", again, f2)
	}
}

func TestTaskFieldsValidation(t *testing.T) {
	for _, bad := range []TaskFields{
		{Due: "31.01.2027"},
		{Start: "2027-02-30"},
		{Reminder: "2027-01-30"},
		{Priority: "urgent"},
		{Repeat: "sometimes"},
	} {
		if _, err := bad.Normalize(); !errors.Is(err, ErrInvalidTask) {
			t.Errorf("%+v: err = %v", bad, err)
		}
	}
	f, err := TaskFields{Priority: " High ", Repeat: "Every  2 Weeks", Reminder: "2027-01-30  09:00"}.Normalize()
	if err != nil || f.Priority != "high" || f.Repeat != "every 2 weeks" || f.Reminder != "2027-01-30 09:00" {
		t.Errorf("normalize = %+v, %v", f, err)
	}
}

func TestNextOccurrence(t *testing.T) {
	cases := []struct {
		in   TaskFields
		want TaskFields
	}{
		{TaskFields{Repeat: "every month", Due: "2027-01-31"}, TaskFields{Repeat: "every month", Due: "2027-02-28"}},
		{TaskFields{Repeat: "every 2 weeks", Start: "2027-01-01", Due: "2027-01-05", Reminder: "2027-01-04 18:30"},
			TaskFields{Repeat: "every 2 weeks", Start: "2027-01-15", Due: "2027-01-19", Reminder: "2027-01-18 18:30"}},
		{TaskFields{Repeat: "every year", Due: "2028-02-29"}, TaskFields{Repeat: "every year", Due: "2029-02-28"}},
		// No dates: due one interval after today.
		{TaskFields{Repeat: "every 3 days", Priority: "low"}, TaskFields{Repeat: "every 3 days", Priority: "low", Due: "2027-01-03"}},
	}
	for _, c := range cases {
		got, ok := NextOccurrence(c.in, "2026-12-31")
		if !ok || got != c.want {
			t.Errorf("NextOccurrence(%+v) = %+v, %v; want %+v", c.in, got, ok, c.want)
		}
	}
	if _, ok := NextOccurrence(TaskFields{Due: "2027-01-01"}, "2026-12-31"); ok {
		t.Error("a task without repeat has no next occurrence")
	}
}

func TestSetTaskCheckedRepeatsAndFollowsEdits(t *testing.T) {
	s := newTestStore(t)
	doc, err := s.Create(CreateInput{Title: "Chores", Body: "## Chores\n\n- [ ] Water plants [repeat:: every week] [due:: 2027-01-04]\n  - [ ] Sub\n- [ ] Plain\n"})
	if err != nil {
		t.Fatal(err)
	}
	// Line 2 is the recurring task; ticking it adds the next copy above.
	doc, err = s.SetTaskChecked(doc.Meta.ID, 2, "Water plants [repeat:: every week] [due:: 2027-01-04]", true, "2027-01-04")
	if err != nil {
		t.Fatal(err)
	}
	want := "## Chores\n\n- [ ] Water plants [repeat:: every week] [due:: 2027-01-11]\n- [x] Water plants [repeat:: every week] [due:: 2027-01-04]\n  - [ ] Sub\n- [ ] Plain\n"
	if doc.Body != want {
		t.Fatalf("body =\n%s\nwant\n%s", doc.Body, want)
	}
	// Unticking and ticking again (already done once) adds another copy only
	// on the open → done step; unticking never removes one.
	doc, _ = s.SetTaskChecked(doc.Meta.ID, 3, "", false, "2027-01-04")
	if strings.Count(doc.Body, "Water plants") != 2 {
		t.Errorf("untick changed the copies: %s", doc.Body)
	}

	// The client still thinks "Plain" is on line 4 — it moved to line 5.
	doc, err = s.SetTaskChecked(doc.Meta.ID, 4, "Plain", true, "")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(doc.Body, "- [x] Plain") || strings.Contains(doc.Body, "- [x] Sub") {
		t.Errorf("ticked the wrong line: %s", doc.Body)
	}
	if _, err := s.SetTaskChecked(doc.Meta.ID, 4, "Gone", true, ""); !errors.Is(err, ErrTaskMoved) {
		t.Errorf("missing task: err = %v", err)
	}
}

func TestUpdateAndAppendTask(t *testing.T) {
	s := newTestStore(t)
	doc, err := s.Create(CreateInput{Title: "Day", Body: "## Day\n\nSome text.\n"})
	if err != nil {
		t.Fatal(err)
	}
	doc, err = s.AppendTask(doc.Meta.ID, " Call  Anna ", TaskFields{Due: "2027-01-02"})
	if err != nil {
		t.Fatal(err)
	}
	doc, err = s.AppendTask(doc.Meta.ID, "Buy milk", TaskFields{})
	if err != nil {
		t.Fatal(err)
	}
	if want := "## Day\n\nSome text.\n\n- [ ] Call Anna [due:: 2027-01-02]\n- [ ] Buy milk\n"; doc.Body != want {
		t.Fatalf("body = %q, want %q", doc.Body, want)
	}
	doc, err = s.UpdateTask(doc.Meta.ID, 4, "Call Anna [due:: 2027-01-02]", "Call Anna back", TaskFields{Priority: "highest", Reminder: "2027-01-02 08:00"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(doc.Body, "- [ ] Call Anna back [priority:: highest] [reminder:: 2027-01-02 08:00]\n") {
		t.Errorf("update: %s", doc.Body)
	}
	if _, err := s.AppendTask(doc.Meta.ID, "  ", TaskFields{}); !errors.Is(err, ErrInvalidTask) {
		t.Errorf("empty name: err = %v", err)
	}
	tasks, err := s.Tasks()
	if err != nil || len(tasks) != 2 || tasks[0].Text != "Call Anna back" || tasks[0].Priority != "highest" || tasks[1].Raw != "Buy milk" {
		t.Errorf("tasks = %+v, %v", tasks, err)
	}
}
