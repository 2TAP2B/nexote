package notes

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Tasks are markdown checklist items ("- [ ] text") in any note. Optional
// details live in the same line as Dataview inline fields, the format of the
// Obsidian Tasks plugin's Dataview mode:
//
//	- [ ] File taxes [priority:: high] [repeat:: every year] [start:: 2027-01-05] [due:: 2027-01-31] [reminder:: 2027-01-30 09:00]
//
// The line stays the only copy of a task, so sync, merge, history and export
// need nothing new.

// Task is a single checkbox item extracted from a note's body.
type Task struct {
	NoteID    string `json:"noteId"`
	NoteTitle string `json:"noteTitle"`
	// Text is the task without its fields; Raw the whole text after the
	// checkbox, as it stands in the note (it identifies the line).
	Text      string    `json:"text"`
	Raw       string    `json:"raw"`
	Checked   bool      `json:"checked"`
	Line      int       `json:"line"` // 0-based line index in the note body
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
	TaskFields
}

// TaskFields are a task's optional details; "" = not set.
type TaskFields struct {
	Start    string `json:"start,omitempty"`    // YYYY-MM-DD: hidden until then
	Due      string `json:"due,omitempty"`      // YYYY-MM-DD
	Priority string `json:"priority,omitempty"` // highest|high|medium|low|lowest
	Reminder string `json:"reminder,omitempty"` // YYYY-MM-DD HH:MM, local time
	Repeat   string `json:"repeat,omitempty"`   // "every week", "every 2 days", …
}

// ErrTaskMoved: the line a request names no longer holds that task (the note
// was edited since the client read it) and the task isn't found elsewhere.
var ErrTaskMoved = errors.New("the task changed in its note; reload and try again")

// ErrInvalidTask: a field value Nexote can't read back.
var ErrInvalidTask = errors.New("invalid task")

// taskLineRe matches markdown task list items: "- [ ] text" or "- [x] text",
// also allowing "*", "+", and leading whitespace.
var taskLineRe = regexp.MustCompile(`(?m)^(\s*[-*+]\s+)\[( |x|X)\]\s+(.+)$`)

var (
	taskFieldRe = regexp.MustCompile(`\[(start|due|priority|reminder|repeat)::[ \t]*([^\]\n]*?)[ \t]*\]`)
	spacesRe    = regexp.MustCompile(`[ \t]{2,}`)
	repeatRe    = regexp.MustCompile(`^every(?: (\d+))? (day|week|month|year)s?$`)
)

const (
	dateLayout     = "2006-01-02"
	reminderLayout = "2006-01-02 15:04"
)

// TaskPriorities, most urgent first.
var TaskPriorities = []string{"highest", "high", "medium", "low", "lowest"}

// ParseTaskText splits a task's text into its plain text and its fields.
// Unknown fields ("[scheduled:: …]") stay in the text; a repeated field
// keeps its first value.
func ParseTaskText(raw string) (string, TaskFields) {
	var f TaskFields
	if !strings.Contains(raw, "::") {
		return strings.TrimSpace(raw), f
	}
	text := taskFieldRe.ReplaceAllStringFunc(raw, func(m string) string {
		sub := taskFieldRe.FindStringSubmatch(m)
		key, value := sub[1], sub[2]
		set := func(p *string) {
			if *p == "" {
				*p = value
			}
		}
		switch key {
		case "start":
			set(&f.Start)
		case "due":
			set(&f.Due)
		case "priority":
			set(&f.Priority)
		case "reminder":
			set(&f.Reminder)
		case "repeat":
			set(&f.Repeat)
		}
		return ""
	})
	return strings.TrimSpace(spacesRe.ReplaceAllString(text, " ")), f
}

// FormatTaskText writes text and fields back as one line, fields in the
// Obsidian Tasks order.
func FormatTaskText(text string, f TaskFields) string {
	var b strings.Builder
	b.WriteString(strings.TrimSpace(text))
	add := func(key, value string) {
		if value != "" {
			fmt.Fprintf(&b, " [%s:: %s]", key, value)
		}
	}
	add("priority", f.Priority)
	add("repeat", f.Repeat)
	add("start", f.Start)
	add("due", f.Due)
	add("reminder", f.Reminder)
	return b.String()
}

// Normalize trims the fields and checks that each can be read back.
func (f TaskFields) Normalize() (TaskFields, error) {
	f.Start = strings.TrimSpace(f.Start)
	f.Due = strings.TrimSpace(f.Due)
	f.Priority = strings.ToLower(strings.TrimSpace(f.Priority))
	f.Reminder = strings.Join(strings.Fields(f.Reminder), " ")
	f.Repeat = strings.ToLower(strings.Join(strings.Fields(f.Repeat), " "))
	for _, d := range []string{f.Start, f.Due} {
		if _, err := time.Parse(dateLayout, d); d != "" && err != nil {
			return f, fmt.Errorf("%w: date %q is not YYYY-MM-DD", ErrInvalidTask, d)
		}
	}
	if _, err := time.Parse(reminderLayout, f.Reminder); f.Reminder != "" && err != nil {
		return f, fmt.Errorf("%w: reminder %q is not YYYY-MM-DD HH:MM", ErrInvalidTask, f.Reminder)
	}
	if f.Priority != "" && !contains(TaskPriorities, f.Priority) {
		return f, fmt.Errorf("%w: priority %q", ErrInvalidTask, f.Priority)
	}
	if f.Repeat != "" && !repeatRe.MatchString(f.Repeat) {
		return f, fmt.Errorf("%w: repeat %q (use e.g. \"every week\" or \"every 2 days\")", ErrInvalidTask, f.Repeat)
	}
	return f, nil
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// NextOccurrence returns the fields of a recurring task's next copy: every
// date moves on by the interval. A task without start or due date gets a due
// date one interval after today (YYYY-MM-DD, the user's day). Mirrored by
// nextOccurrence in frontend/src/lib/tasks.ts — keep both in step.
func NextOccurrence(f TaskFields, today string) (TaskFields, bool) {
	m := repeatRe.FindStringSubmatch(f.Repeat)
	if m == nil {
		return f, false
	}
	n := 1
	if m[1] != "" {
		n, _ = strconv.Atoi(m[1])
	}
	if n < 1 {
		return f, false
	}
	shift := func(t time.Time) time.Time {
		switch m[2] {
		case "day":
			return t.AddDate(0, 0, n)
		case "week":
			return t.AddDate(0, 0, 7*n)
		case "month":
			return addMonths(t, n)
		default:
			return addMonths(t, 12*n)
		}
	}
	shiftLayout := func(v, layout string) string {
		t, err := time.Parse(layout, v)
		if err != nil {
			return v
		}
		return shift(t).Format(layout)
	}
	next := f
	if f.Start == "" && f.Due == "" {
		base, err := time.Parse(dateLayout, today)
		if err != nil {
			base = time.Now().UTC()
		}
		next.Due = shift(base).Format(dateLayout)
	}
	if f.Start != "" {
		next.Start = shiftLayout(f.Start, dateLayout)
	}
	if f.Due != "" {
		next.Due = shiftLayout(f.Due, dateLayout)
	}
	if f.Reminder != "" {
		next.Reminder = shiftLayout(f.Reminder, reminderLayout)
	}
	return next, true
}

// addMonths keeps the day of the month, clamped to the target month's last
// day (Jan 31 + 1 month = Feb 28), unlike time.AddDate which spills over.
func addMonths(t time.Time, n int) time.Time {
	first := time.Date(t.Year(), t.Month()+time.Month(n), 1, t.Hour(), t.Minute(), 0, 0, t.Location())
	last := first.AddDate(0, 1, -1).Day()
	day := t.Day()
	if day > last {
		day = last
	}
	return first.AddDate(0, 0, day-1)
}

// Tasks extracts every task list item from the store's notes (from the
// list cache: only changed files are read). Notes come in listing order,
// tasks by line number within each note.
func (s *Store) Tasks() ([]Task, error) {
	list, byID, err := s.scan()
	if err != nil {
		return nil, err
	}
	var tasks []Task
	for _, e := range list.Notes {
		for _, t := range byID[e.ID].Tasks {
			text, fields := ParseTaskText(t.Text)
			tasks = append(tasks, Task{
				NoteID:     e.ID,
				NoteTitle:  e.Title,
				Text:       text,
				Raw:        t.Text,
				Checked:    t.Checked,
				Line:       t.Line,
				CreatedAt:  e.CreatedAt,
				UpdatedAt:  e.UpdatedAt,
				TaskFields: fields,
			})
		}
	}
	return tasks, nil
}

// findTaskLine returns the body line holding the task: line itself when it
// is a task with text raw ("" = any task), else the line with that text
// nearest to it (the note was edited since the client read it).
func findTaskLine(lines []string, line int, raw string) (int, []string, error) {
	matches := func(i int) []string {
		m := taskLineRe.FindStringSubmatch(lines[i])
		if m == nil || (raw != "" && strings.TrimSpace(m[3]) != raw) {
			return nil
		}
		return m
	}
	if line >= 0 && line < len(lines) {
		if m := matches(line); m != nil {
			return line, m, nil
		}
	}
	if raw == "" {
		return 0, nil, ErrTaskMoved
	}
	best, bestM := -1, []string(nil)
	for i := range lines {
		if m := matches(i); m != nil && (best < 0 || abs(i-line) < abs(best-line)) {
			best, bestM = i, m
		}
	}
	if best < 0 {
		return 0, nil, ErrTaskMoved
	}
	return best, bestM, nil
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// SetTaskChecked ticks or unticks a task. raw (the task's text as the client
// saw it, "" = trust the line) guards against a note edited meanwhile.
// Ticking a recurring task first adds its next occurrence, unticked, on the
// line above (like Obsidian Tasks); today (YYYY-MM-DD) dates a recurring
// task that has no dates.
func (s *Store) SetTaskChecked(id string, line int, raw string, checked bool, today string) (Document, error) {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	defer s.afterWrite()
	doc, err := s.read(id)
	if err != nil {
		return Document{}, err
	}
	lines := strings.Split(doc.Body, "\n")
	at, m, err := findTaskLine(lines, line, raw)
	if err != nil {
		return doc, err
	}
	wasChecked := m[2] != " "
	mark := " "
	if checked {
		mark = "x"
	}
	text := strings.TrimSpace(m[3])
	lines[at] = m[1] + "[" + mark + "] " + text
	if checked && !wasChecked {
		plain, fields := ParseTaskText(text)
		if next, ok := NextOccurrence(fields, today); ok {
			copyLine := m[1] + "[ ] " + FormatTaskText(plain, next)
			lines = append(lines[:at], append([]string{copyLine}, lines[at:]...)...)
		}
	}
	doc.Body = strings.Join(lines, "\n")
	doc.Meta.UpdatedAt = time.Now().UTC()
	if err := s.write(doc); err != nil {
		return Document{}, err
	}
	return doc, nil
}

// UpdateTask rewrites a task's text and fields in place; the checkbox, the
// list marker and the indent stay.
func (s *Store) UpdateTask(id string, line int, raw, text string, fields TaskFields) (Document, error) {
	fields, err := fields.Normalize()
	if err != nil {
		return Document{}, err
	}
	text = strings.Join(strings.Fields(text), " ")
	if text == "" {
		return Document{}, fmt.Errorf("%w: the task needs a name", ErrInvalidTask)
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	defer s.afterWrite()
	doc, err := s.read(id)
	if err != nil {
		return Document{}, err
	}
	lines := strings.Split(doc.Body, "\n")
	at, m, err := findTaskLine(lines, line, raw)
	if err != nil {
		return doc, err
	}
	lines[at] = m[1] + "[" + m[2] + "] " + FormatTaskText(text, fields)
	doc.Body = strings.Join(lines, "\n")
	doc.Meta.UpdatedAt = time.Now().UTC()
	if err := s.write(doc); err != nil {
		return Document{}, err
	}
	return doc, nil
}

// AppendTask adds an open task at the end of note id: right below a list
// that ends the note, else as a new paragraph.
func (s *Store) AppendTask(id, text string, fields TaskFields) (Document, error) {
	fields, err := fields.Normalize()
	if err != nil {
		return Document{}, err
	}
	text = strings.Join(strings.Fields(text), " ")
	if text == "" {
		return Document{}, fmt.Errorf("%w: the task needs a name", ErrInvalidTask)
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	defer s.afterWrite()
	doc, err := s.read(id)
	if err != nil {
		return Document{}, err
	}
	body := strings.TrimRight(doc.Body, " \t\n")
	lines := strings.Split(body, "\n")
	item := "- [ ] " + FormatTaskText(text, fields)
	switch {
	case body == "":
		body = item
	case taskLineRe.MatchString(lines[len(lines)-1]) || listItemRe.MatchString(lines[len(lines)-1]):
		body += "\n" + item
	default:
		body += "\n\n" + item
	}
	doc.Body = body + "\n"
	doc.Meta.UpdatedAt = time.Now().UTC()
	if err := s.write(doc); err != nil {
		return Document{}, err
	}
	return doc, nil
}

var listItemRe = regexp.MustCompile(`^\s*([-*+]|\d+[.)])\s+`)
