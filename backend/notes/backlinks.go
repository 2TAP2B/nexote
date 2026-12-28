package notes

import (
	"strings"
	"unicode/utf8"
)

// Backlinks: which notes link to a title with [[Title]] (also
// [[Title|label]] and [[Title#Heading]]). Links are matched by title, case
// insensitively, as the app resolves them. Each note's links come from the
// list cache, so only changed files are read.

// Backlink is a note linking to a title, with the line of its first link.
type Backlink struct {
	NoteID  string `json:"noteId"`
	Title   string `json:"title"`
	Path    string `json:"path"`
	Context string `json:"context"`
}

// maxLinkContext caps the context line kept per link (runes).
const maxLinkContext = 200

// Backlinks lists the store's notes that link to title, in listing order.
func (s *Store) Backlinks(title string) ([]Backlink, error) {
	key := linkKey(title)
	if key == "" {
		return nil, nil
	}
	list, details, err := s.scan()
	if err != nil {
		return nil, err
	}
	var out []Backlink
	for _, e := range list.Notes {
		for _, l := range details[e.ID].Links {
			if l.Target == key {
				out = append(out, Backlink{NoteID: e.ID, Title: e.Title, Path: e.Path, Context: l.Context})
				break
			}
		}
	}
	return out, nil
}

// linkKey is how a link target is compared: without a "#heading", trimmed,
// lower case.
func linkKey(target string) string {
	if i := strings.IndexByte(target, '#'); i >= 0 {
		target = target[:i]
	}
	return strings.ToLower(strings.TrimSpace(target))
}

// linksOf lists the distinct link targets of a body (outside fenced code),
// each with the line of its first occurrence.
func linksOf(body string) []cachedLink {
	if !strings.Contains(body, "[[") {
		return nil
	}
	var out []cachedLink
	seen := map[string]bool{}
	fence := ""
	for _, line := range strings.Split(body, "\n") {
		trimmed := strings.TrimSpace(line)
		if fence != "" {
			if strings.HasPrefix(trimmed, fence) {
				fence = ""
			}
			continue
		}
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			fence = trimmed[:3]
			continue
		}
		matches := reWikiLink.FindAllStringSubmatch(line, -1)
		if matches == nil {
			continue
		}
		context := ""
		for _, m := range matches {
			key := linkKey(m[1])
			if key == "" || seen[key] {
				continue
			}
			seen[key] = true
			if context == "" {
				context = linkContext(trimmed)
			}
			out = append(out, cachedLink{Target: key, Context: context})
		}
	}
	return out
}

// linkContext is a line as plain text: links by their label (or title),
// list and heading markers dropped, cut to maxLinkContext runes.
func linkContext(line string) string {
	text := reWikiLink.ReplaceAllStringFunc(line, func(m string) string {
		sub := reWikiLink.FindStringSubmatch(m)
		if sub[2] != "" {
			return strings.TrimSpace(sub[2])
		}
		return strings.TrimSpace(sub[1])
	})
	text = strings.TrimLeft(text, "#>-*+ ")
	text = strings.TrimPrefix(text, "[ ] ")
	text = strings.TrimPrefix(text, "[x] ")
	text = strings.TrimSpace(text)
	if utf8.RuneCountInString(text) > maxLinkContext {
		text = string([]rune(text)[:maxLinkContext]) + "…"
	}
	return text
}
