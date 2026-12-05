package notes

// Per-vault folder decorations keyed by folder path: Finder-style color
// labels in folders.json and icons (lucide names) in folder-icons.json, both
// in the vault root. The frontend draws them next to the folder name; the
// files live outside the note stores (never treated as notes or
// attachments), and Rename/DeleteFolder keep the keys in sync with the
// folder tree. Two files, not one with richer values, so older apps and
// servers keep reading folders.json as path → color.

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// folderMap is one of the decoration files: folder path → value.
type folderMap string

const (
	folderLabelsFile folderMap = "folders.json"
	folderIconsFile  folderMap = "folder-icons.json"
)

// folderMaps are every decoration file renames and deletes must rekey.
var folderMaps = []folderMap{folderLabelsFile, folderIconsFile}

// folderLabelsMu serializes the decoration files' read-modify-write cycles.
var folderLabelsMu sync.Mutex

func (s *Store) readFolderMap(f folderMap) map[string]string {
	data, err := os.ReadFile(filepath.Join(s.Dir, string(f)))
	if err != nil {
		return map[string]string{}
	}
	var m map[string]string
	if json.Unmarshal(data, &m) != nil || m == nil {
		return map[string]string{}
	}
	return m
}

func (s *Store) writeFolderMap(f folderMap, m map[string]string) error {
	if m == nil {
		m = map[string]string{}
	}
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(s.Dir, string(f)), data, 0o644)
}

// readFolderLabels is the label colors (folders.json).
func (s *Store) readFolderLabels() map[string]string { return s.readFolderMap(folderLabelsFile) }

// readFolderIcons is the folder icons (folder-icons.json).
func (s *Store) readFolderIcons() map[string]string { return s.readFolderMap(folderIconsFile) }

// setFolderValue stores (or clears, with an empty value) one folder's entry
// in a decoration file, keying the real on-disk path.
func (s *Store) setFolderValue(f folderMap, p, value string) error {
	folderLabelsMu.Lock()
	defer folderLabelsMu.Unlock()
	s.writeMu.Lock()
	defer s.writeMu.Unlock()

	p = sanitizePath(p)
	if p == "" {
		return fmt.Errorf("folder path cannot be empty")
	}
	m := s.readFolderMap(f)
	if value == "" {
		if _, ok := m[p]; !ok {
			return nil
		}
		delete(m, p)
	} else {
		m[p] = value
	}
	return s.writeFolderMap(f, m)
}

// LabelFolder stores (or clears, with an empty color) the Finder-style
// label color of a folder.
func (s *Store) LabelFolder(p, color string) error {
	return s.setFolderValue(folderLabelsFile, p, color)
}

// IconFolder stores (or clears, with an empty name) the icon of a folder.
func (s *Store) IconFolder(p, icon string) error {
	return s.setFolderValue(folderIconsFile, p, icon)
}

// renameFolderLabels rekeys every decoration from oldRel to newRel
// (including everything below the renamed folder).
func (s *Store) renameFolderLabels(oldRel, newRel string) {
	folderLabelsMu.Lock()
	defer folderLabelsMu.Unlock()

	for _, f := range folderMaps {
		m := s.readFolderMap(f)
		if len(m) == 0 {
			continue
		}
		next := map[string]string{}
		for path, v := range m {
			switch {
			case path == oldRel:
				next[newRel] = v
			case strings.HasPrefix(path, oldRel+"/"):
				next[newRel+path[len(oldRel):]] = v
			default:
				next[path] = v
			}
		}
		_ = s.writeFolderMap(f, next)
	}
}

// deleteFolderLabels drops every decoration of the folder (and its
// children).
func (s *Store) deleteFolderLabels(prefix string) {
	folderLabelsMu.Lock()
	defer folderLabelsMu.Unlock()

	for _, f := range folderMaps {
		m := s.readFolderMap(f)
		if len(m) == 0 {
			continue
		}
		next := map[string]string{}
		for path, v := range m {
			if path == prefix || strings.HasPrefix(path, prefix+"/") {
				continue
			}
			next[path] = v
		}
		_ = s.writeFolderMap(f, next)
	}
}
