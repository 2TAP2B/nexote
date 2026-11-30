package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"nexote/notes"
)

// The trash routes (per vault, pseudo vaults journal/home included) and the
// server-wide retention setting with its background cleanup. The trash
// itself lives in each store (notes/trash.go).

// --- Retention setting ---

const (
	// DefaultTrashRetentionDays applies until an admin changes it.
	DefaultTrashRetentionDays = 30
	maxTrashRetentionDays     = 3650
	trashSettingsFile         = "trash.json"
)

// TrashSettings is $NEXOTE_HOME/trash.json. RetentionDays 0 keeps trashed
// notes until someone deletes them.
type TrashSettings struct {
	RetentionDays int `json:"retentionDays"`
}

// Retention is how long a trashed note is kept; 0 = forever.
func (s TrashSettings) Retention() time.Duration {
	return time.Duration(s.RetentionDays) * 24 * time.Hour
}

// LoadTrashSettings reads the retention setting; a missing or unreadable
// file means the default.
func LoadTrashSettings(home string) TrashSettings {
	data, err := os.ReadFile(filepath.Join(home, trashSettingsFile))
	if err != nil {
		return TrashSettings{RetentionDays: DefaultTrashRetentionDays}
	}
	var s TrashSettings
	if err := json.Unmarshal(data, &s); err != nil || s.RetentionDays < 0 || s.RetentionDays > maxTrashRetentionDays {
		return TrashSettings{RetentionDays: DefaultTrashRetentionDays}
	}
	return s
}

func saveTrashSettings(home string, s TrashSettings) error {
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(home, ".trash-settings-*")
	if err != nil {
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmp.Name())
		return err
	}
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmp.Name())
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmp.Name())
		return err
	}
	if err := os.Rename(tmp.Name(), filepath.Join(home, trashSettingsFile)); err != nil {
		_ = os.Remove(tmp.Name())
		return err
	}
	return nil
}

func (h *Handler) getTrashSettings(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, LoadTrashSettings(h.home))
}

func (h *Handler) setTrashSettings(w http.ResponseWriter, r *http.Request) {
	if !requireAdmin(w, r) {
		return
	}
	var in TrashSettings
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if in.RetentionDays < 0 || in.RetentionDays > maxTrashRetentionDays {
		writeError(w, http.StatusBadRequest, fmt.Errorf("days must be between 0 and %d", maxTrashRetentionDays))
		return
	}
	if err := saveTrashSettings(h.home, in); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	// A shorter retention applies right away.
	go h.PurgeExpiredTrash()
	writeJSON(w, http.StatusOK, in)
}

// --- Background cleanup ---

// trashCleanup is the state of the periodic purge started by
// StartTrashCleanup.
type trashCleanup struct {
	mu   sync.Mutex
	stop chan struct{}
	done chan struct{}
}

// trashStores returns every store that can hold trash: each vault's and
// each user's journal and home store.
func (h *Handler) trashStores() []*notes.Store {
	var stores []*notes.Store
	if vaults, err := h.Registry.List(); err == nil {
		for _, v := range vaults {
			if s, err := h.Registry.Store(v.ID); err == nil {
				stores = append(stores, s)
			}
		}
	}
	for kind := range personalVaults {
		dirs, _ := filepath.Glob(filepath.Join(h.home, "users", "*", kind))
		for _, dir := range dirs {
			if info, err := os.Stat(dir); err != nil || !info.IsDir() {
				continue
			}
			if s, err := h.personalStore(filepath.Base(filepath.Dir(dir)), kind); err == nil {
				stores = append(stores, s)
			}
		}
	}
	return stores
}

// PurgeExpiredTrash deletes for good every note trashed longer ago than
// the retention setting, in every store. Returns how many.
func (h *Handler) PurgeExpiredTrash() int {
	retention := LoadTrashSettings(h.home).Retention()
	if retention <= 0 {
		return 0
	}
	total := 0
	for _, s := range h.trashStores() {
		n, err := s.PurgeTrashOlderThan(retention)
		total += n
		if err != nil {
			log.Printf("trash cleanup in %s: %v", s.Dir, err)
		}
	}
	if total > 0 {
		log.Printf("trash cleanup: deleted %d notes for good", total)
	}
	return total
}

// StartTrashCleanup runs PurgeExpiredTrash in the background now and then
// every interval, until Close. Calling it again restarts the loop.
func (h *Handler) StartTrashCleanup(interval time.Duration) {
	h.stopTrashCleanup()
	stop, done := make(chan struct{}), make(chan struct{})
	h.trashGC.mu.Lock()
	h.trashGC.stop, h.trashGC.done = stop, done
	h.trashGC.mu.Unlock()
	go func() {
		defer close(done)
		t := time.NewTicker(interval)
		defer t.Stop()
		for {
			h.PurgeExpiredTrash()
			select {
			case <-stop:
				return
			case <-t.C:
			}
		}
	}()
}

// stopTrashCleanup ends the loop started by StartTrashCleanup and waits for
// a running purge to finish.
func (h *Handler) stopTrashCleanup() {
	h.trashGC.mu.Lock()
	stop, done := h.trashGC.stop, h.trashGC.done
	h.trashGC.stop, h.trashGC.done = nil, nil
	h.trashGC.mu.Unlock()
	if stop != nil {
		close(stop)
		<-done
	}
}

// --- Routes ---

func (h *Handler) listTrash(w http.ResponseWriter, r *http.Request) {
	store, _, err := h.resolveStore(r)
	if err != nil {
		h.writeRegistryError(w, err)
		return
	}
	entries, err := store.ListTrash()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"notes": entries})
}

func (h *Handler) restoreTrash(w http.ResponseWriter, r *http.Request) {
	store, _, err := h.resolveStore(r)
	if err != nil {
		h.writeRegistryError(w, err)
		return
	}
	doc, err := store.RestoreTrash(r.PathValue("id"))
	if errors.Is(err, notes.ErrRestoreConflict) {
		writeError(w, http.StatusConflict, err)
		return
	}
	if err != nil {
		h.writeStoreError(w, err)
		return
	}
	h.publishTree(r, r.PathValue("vaultId"))
	writeJSON(w, http.StatusOK, toPayload(doc))
}

func (h *Handler) purgeTrash(w http.ResponseWriter, r *http.Request) {
	store, _, err := h.resolveStore(r)
	if err != nil {
		h.writeRegistryError(w, err)
		return
	}
	if err := store.PurgeTrash(r.PathValue("id")); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) emptyTrash(w http.ResponseWriter, r *http.Request) {
	store, _, err := h.resolveStore(r)
	if err != nil {
		h.writeRegistryError(w, err)
		return
	}
	if _, err := store.EmptyTrash(); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
