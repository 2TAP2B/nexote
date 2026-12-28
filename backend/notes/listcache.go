package notes

// The list cache: what List (and Tasks, TagIndex) need from each note file
// — its list entry, share token and task lines — kept per store and keyed
// by the file's path, size and modification time, so a listing re-reads
// only files that changed. Without it every listing opened and parsed every
// note: on a phone, behind Android's shared-storage layer, the first screen
// of a big vault took seconds.
//
// The cache is also saved to <store>/.cache/notes.json (debounced), so a
// freshly started process — the Android app after the system reclaimed
// it — needs only the directory walk with its stat calls, not a read of
// every file.
//
// When a cached entry may be trusted: size and mtime equal AND the file was
// already "stable" (its mtime a few seconds in the past) when it was read.
// A file read moments after a change might change again within the
// filesystem's timestamp resolution (seconds on exFAT/FAT SD cards) with
// the same size — a checkbox ticked, a typo fixed — and look unchanged;
// such entries are re-read until they are old enough (git's "racy git"
// rule). The cache never decides what exists: the walk does, so deleted or
// new files are always seen.

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	cacheDirName  = ".cache"
	cacheFileName = "notes.json"
	// cacheVersion changes whenever cachedNote or Entry change shape or
	// meaning; an older file is then ignored and rebuilt.
	cacheVersion = 4
	// stableAfter is how old a file's mtime must be for its entry to be
	// trusted on the next listing (above every common mtime granularity).
	stableAfter = 3 * time.Second
	// cacheSaveDelay batches the saves of a burst of changes.
	cacheSaveDelay = 3 * time.Second
)

// cachedNote is one note file as the listings need it.
type cachedNote struct {
	Size   int64        `json:"s"`
	Mod    int64        `json:"m"` // mtime, unix nanoseconds
	Stable bool         `json:"st,omitempty"`
	Bad    bool         `json:"b,omitempty"` // not a readable note
	ID     string       `json:"i,omitempty"` // noteIDOf: frontmatter id or file name
	Entry  Entry        `json:"e"`
	Share  string       `json:"sh,omitempty"`
	Tasks  []cachedTask `json:"t,omitempty"`
	Links  []cachedLink `json:"ln,omitempty"`
}

// cachedLink is a [[wikilink]] a note makes: the linked title (lower case)
// and the line it sits in, as plain text.
type cachedLink struct {
	Target  string `json:"t"`
	Context string `json:"x"`
}

type cachedTask struct {
	Line    int    `json:"l"`
	Checked bool   `json:"c,omitempty"`
	Text    string `json:"x"`
}

type cacheFile struct {
	Version int                   `json:"v"`
	Files   map[string]cachedNote `json:"files"`
}

// listCache is a store's cache; its zero value is ready (loaded lazily).
type listCache struct {
	mu     sync.Mutex
	loaded bool
	files  map[string]cachedNote // slash path relative to the store
	dirty  bool
	timer  *time.Timer
}

func (s *Store) cachePath() string {
	return filepath.Join(s.Dir, cacheDirName, cacheFileName)
}

// loadCacheLocked reads the saved cache once. The caller holds c.mu.
func (s *Store) loadCacheLocked() {
	c := &s.cache
	if c.loaded {
		return
	}
	c.loaded = true
	c.files = map[string]cachedNote{}
	data, err := os.ReadFile(s.cachePath())
	if err != nil {
		return
	}
	var f cacheFile
	if json.Unmarshal(data, &f) != nil || f.Version != cacheVersion || f.Files == nil {
		return
	}
	c.files = f.Files
}

// cachedNoteAt returns the cached form of the note file at p (rel is its
// slash path), reading and caching the file when the cache can't vouch
// for it. ok is false for files that aren't readable notes.
func (s *Store) cachedNoteAt(p, rel string, d fs.DirEntry) (cachedNote, bool) {
	info, err := d.Info()
	if err != nil {
		// Gone since the walk listed it, or unreadable: no entry.
		return cachedNote{}, false
	}
	size, mod := info.Size(), info.ModTime().UnixNano()

	c := &s.cache
	c.mu.Lock()
	s.loadCacheLocked()
	hit, found := c.files[rel]
	c.mu.Unlock()
	if found && hit.Stable && hit.Size == size && hit.Mod == mod {
		return hit, !hit.Bad
	}

	// Read after the stat: the content is at least as new as the stat, so
	// a later change always shows up as a different size or mtime.
	n := cachedNote{Size: size, Mod: mod, Stable: time.Since(info.ModTime()) > stableAfter}
	doc, err := s.readAt("", p)
	if err != nil {
		n.Bad = true
	} else {
		n.ID = noteIDOf(doc, p)
		n.Entry = entryOf(doc)
		n.Share = doc.Meta.Share
		n.Tasks = tasksOf(doc.Body)
		n.Links = linksOf(doc.Body)
	}
	c.mu.Lock()
	// Unchanged (an unstable entry re-read with the same result) doesn't
	// need a save.
	if !found || hit.Size != n.Size || hit.Mod != n.Mod || hit.Stable != n.Stable || hit.Bad != n.Bad {
		c.files[rel] = n
		s.scheduleCacheSaveLocked()
	} else {
		c.files[rel] = n
	}
	c.mu.Unlock()
	return n, !n.Bad
}

// pruneCache drops entries of files the last full walk didn't see.
func (s *Store) pruneCache(seen map[string]bool) {
	c := &s.cache
	c.mu.Lock()
	defer c.mu.Unlock()
	for rel := range c.files {
		if !seen[rel] {
			delete(c.files, rel)
			s.scheduleCacheSaveLocked()
		}
	}
}

// scheduleCacheSaveLocked arms the debounced save. The caller holds c.mu.
func (s *Store) scheduleCacheSaveLocked() {
	c := &s.cache
	c.dirty = true
	if c.timer == nil {
		c.timer = time.AfterFunc(cacheSaveDelay, s.saveCache)
	}
}

// saveCache writes the cache (best effort: a read-only folder just keeps
// it in memory). Written to a temp file and renamed, so a process killed
// mid-write leaves the previous file.
func (s *Store) saveCache() {
	c := &s.cache
	c.mu.Lock()
	c.timer = nil
	if !c.dirty {
		c.mu.Unlock()
		return
	}
	c.dirty = false
	data, err := json.Marshal(cacheFile{Version: cacheVersion, Files: c.files})
	c.mu.Unlock()
	if err != nil {
		return
	}
	// Only into a store that still exists: a vault deleted or moved since
	// the change must not come back as a folder holding just the cache.
	if info, err := os.Stat(s.Dir); err != nil || !info.IsDir() {
		return
	}
	dir := filepath.Join(s.Dir, cacheDirName)
	if err := os.Mkdir(dir, 0o755); err != nil && !os.IsExist(err) {
		return
	}
	tmp, err := os.CreateTemp(dir, cacheFileName+".*")
	if err != nil {
		return
	}
	_, werr := tmp.Write(data)
	cerr := tmp.Close()
	if werr != nil || cerr != nil || os.Rename(tmp.Name(), s.cachePath()) != nil {
		_ = os.Remove(tmp.Name())
	}
}

// entryOf is a note's list entry.
func entryOf(doc Document) Entry {
	return Entry{
		ID:         doc.Meta.ID,
		Title:      doc.Meta.Title,
		Path:       doc.Meta.Path,
		CreatedAt:  doc.Meta.CreatedAt,
		UpdatedAt:  doc.Meta.UpdatedAt,
		Tags:       doc.Meta.Tags,
		Snippet:    makeSnippet(doc.Body, 150),
		Type:       doc.Meta.Type,
		Artist:     doc.Meta.Artist,
		Year:       doc.Meta.Year,
		Genre:      doc.Meta.Genre,
		Wantlist:   doc.Meta.Wantlist,
		Cover:      doc.Meta.Cover,
		Icon:       doc.Meta.Icon,
		Color:      doc.Meta.Color,
		Collection: doc.Meta.Collection,
		Fields:     doc.Meta.Fields,
		Pinned:     doc.Meta.Pinned,
		Priority:   doc.Meta.Priority,
		Status:     doc.Meta.Status,
		Share:      doc.Meta.Share,
		SharedBy:   doc.Meta.SharedBy,
		SharedAt:   doc.Meta.SharedAt,
	}
}

// tasksOf extracts a body's task list items (line = 0-based body line).
func tasksOf(body string) []cachedTask {
	if !strings.Contains(body, "[") {
		return nil
	}
	var out []cachedTask
	for i, line := range strings.Split(body, "\n") {
		m := taskLineRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		out = append(out, cachedTask{Line: i, Checked: m[2] == "x" || m[2] == "X", Text: strings.TrimSpace(m[3])})
	}
	return out
}
