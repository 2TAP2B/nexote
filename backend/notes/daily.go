package notes

import (
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"
)

// Daily notes: one journal note per date, titled YYYY-MM-DD, in the folder
// "Journal". Two notes for one date can still appear: two devices that
// wrote the day before syncing, a sync racing a new note, a note restored
// from the trash. They are merged into one whenever the day is opened and
// at every start (MergeDuplicateDailies), the same way on every side, so
// the sync sees identical results instead of new conflicts.

// JournalFolder is where daily notes live.
const JournalFolder = "Journal"

// ErrInvalidDate is returned by Daily for a date not in YYYY-MM-DD form.
var ErrInvalidDate = errors.New("invalid date, want YYYY-MM-DD")

var dailyTitle = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

// Daily opens (and creates) the day's journal note (date YYYY-MM-DD; ""
// means today in UTC). The title is the date, which the app matches days
// by; heading is how the note's first heading names the day (the client
// sends its date format, empty or invalid values fall back to the date) —
// written once at creation, so every device shows the same content. The
// check-then-create runs under the write mutex, so concurrent calls never
// create two notes; notes the date already has twice are merged first.
// changed reports a new note or a merge (the journal's listing changed).
func (s *Store) Daily(date, heading string) (doc Document, changed bool, err error) {
	now := time.Now().UTC()
	if date == "" {
		date = now.Format("2006-01-02")
	} else if _, err := time.Parse("2006-01-02", date); err != nil {
		return Document{}, false, ErrInvalidDate
	}
	// The heading is display data: one line, no markdown surprises.
	heading = strings.Join(strings.Fields(heading), " ")
	if heading == "" || len(heading) > 120 {
		heading = date
	}

	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	defer s.afterWrite()

	byDate, err := s.dailyIDs()
	if err != nil {
		return Document{}, false, err
	}
	if ids := byDate[date]; len(ids) > 0 {
		doc, err := s.mergeDailiesLocked(date, ids)
		return doc, len(ids) > 1, err
	}

	// Created inline (s.Create would take the write mutex again). One `now`
	// for both timestamps so updatedAt is never earlier than createdAt.
	doc = Document{
		Meta: Meta{
			ID:        NewID(),
			Title:     date,
			Path:      JournalFolder,
			CreatedAt: now,
			UpdatedAt: now,
		},
		Body: fmt.Sprintf("## %s\n\n", heading),
	}
	if err := s.write(doc); err != nil {
		return Document{}, false, err
	}
	return doc, true, nil
}

// MergeDuplicateDailies merges every date with more than one daily note
// into one (see mergeDailiesLocked). Returns how many notes went into
// another one.
func (s *Store) MergeDuplicateDailies() (int, error) {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	byDate, err := s.dailyIDs()
	if err != nil {
		return 0, err
	}
	dates := make([]string, 0, len(byDate))
	for date, ids := range byDate {
		if len(ids) > 1 {
			dates = append(dates, date)
		}
	}
	sort.Strings(dates)
	merged := 0
	for _, date := range dates {
		if _, err := s.mergeDailiesLocked(date, byDate[date]); err != nil {
			return merged, fmt.Errorf("merge the daily notes of %s: %w", date, err)
		}
		merged += len(byDate[date]) - 1
	}
	if merged > 0 {
		s.afterWrite()
	}
	return merged, nil
}

// dailyIDs lists the daily notes by date. The caller holds writeMu.
func (s *Store) dailyIDs() (map[string][]string, error) {
	list, err := s.List()
	if err != nil {
		return nil, err
	}
	byDate := map[string][]string{}
	for _, e := range list.Notes {
		if e.Path == JournalFolder && dailyTitle.MatchString(e.Title) {
			byDate[e.Title] = append(byDate[e.Title], e.ID)
		}
	}
	return byDate, nil
}

// mergeDailiesLocked turns the daily notes ids of one date into one and
// returns it. The oldest note (then the smaller id) stays; the others'
// text is appended to it in the same order (MergeDaily: without their
// date heading, and only text it doesn't already hold), it takes the
// newest updatedAt and the tags of all, and the others go to the trash.
// Only the inputs decide the result, so two sides merging the same notes
// end up with the same note. The caller holds writeMu.
func (s *Store) mergeDailiesLocked(date string, ids []string) (Document, error) {
	docs := make([]Document, 0, len(ids))
	for _, id := range ids {
		d, err := s.read(id)
		if errors.Is(err, ErrNotFound) {
			continue
		}
		if err != nil {
			return Document{}, err
		}
		docs = append(docs, d)
	}
	if len(docs) == 0 {
		return Document{}, ErrNotFound
	}
	sort.Slice(docs, func(i, j int) bool {
		a, b := docs[i].Meta, docs[j].Meta
		if !a.CreatedAt.Equal(b.CreatedAt) {
			return a.CreatedAt.Before(b.CreatedAt)
		}
		return a.ID < b.ID
	})
	keep := docs[0]
	if len(docs) == 1 {
		return keep, nil
	}
	merged := keep
	merged.Meta.Tags = append([]string(nil), keep.Meta.Tags...)
	for _, d := range docs[1:] {
		merged.Body = MergeDaily(merged.Body, d.Body, date)
		if d.Meta.UpdatedAt.After(merged.Meta.UpdatedAt) {
			merged.Meta.UpdatedAt = d.Meta.UpdatedAt
		}
		for _, t := range d.Meta.Tags {
			if !containsString(merged.Meta.Tags, t) {
				merged.Meta.Tags = append(merged.Meta.Tags, t)
			}
		}
	}
	if ContentHash(merged) != ContentHash(keep) {
		_, _ = s.snapshotHistory(keep)
		if err := s.write(merged); err != nil {
			return Document{}, err
		}
	}
	for _, d := range docs[1:] {
		p, err := s.resolvePath(d.Meta.ID)
		if errors.Is(err, ErrNotFound) {
			continue
		}
		if err != nil {
			return Document{}, err
		}
		if err := s.trashFile(p, d, d.Meta.ID, nil); err != nil {
			return Document{}, fmt.Errorf("move the merged daily note to the trash: %w", err)
		}
		s.untrackIndex(d.Meta.ID)
	}
	return merged, nil
}

// MergeDaily appends the other daily note's text to the kept one's, unless
// the kept one already holds it. The other's first line goes when it is a
// "## " heading naming the day like the kept one's (or the date itself):
// every daily note starts with one.
func MergeDaily(keep, other, date string) string {
	lines := trimBlankLines(strings.Split(other, "\n"))
	if len(lines) > 0 {
		if h, ok := dayHeading(lines[0]); ok {
			if k, _ := dayHeading(firstLine(keep)); h == date || h == k {
				lines = trimBlankLines(lines[1:])
			}
		}
	}
	rest := strings.TrimRight(strings.Join(lines, "\n"), " \t\r\n")
	if strings.TrimSpace(rest) == "" || strings.Contains(keep, rest) {
		return keep
	}
	if strings.TrimSpace(keep) == "" {
		return other
	}
	return strings.TrimRight(keep, " \t\r\n") + "\n\n" + rest + "\n"
}

// dayHeading is the text of a "## …" line.
func dayHeading(line string) (string, bool) {
	t := strings.TrimSpace(line)
	if !strings.HasPrefix(t, "## ") {
		return "", false
	}
	return strings.TrimSpace(t[3:]), true
}

func firstLine(body string) string {
	lines := trimBlankLines(strings.Split(body, "\n"))
	if len(lines) == 0 {
		return ""
	}
	return lines[0]
}

func trimBlankLines(lines []string) []string {
	for len(lines) > 0 && strings.TrimSpace(lines[0]) == "" {
		lines = lines[1:]
	}
	for len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}
