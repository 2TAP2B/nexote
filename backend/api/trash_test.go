package api

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"nexote/accounts"
	"nexote/notes"
)

func TestTrashRoutes(t *testing.T) {
	e := newTestEnv(t)
	alice, aliceTok := e.user("alice", accounts.RoleAdmin)
	bob, bobTok := e.user("bob", accounts.RoleMember)
	_, carolTok := e.user("carol", accounts.RoleMember)
	team, vault := e.space(alice, "Team")
	if _, err := e.h.Spaces.SetMember(team.ID, bob.ID, notes.SpaceViewer); err != nil {
		t.Fatal(err)
	}
	id := e.createNote(vault, aliceTok, "Plan")
	e.expect(e.do("DELETE", "/api/vaults/"+vault+"/notes/"+id, aliceTok, nil), http.StatusNoContent, "delete note")

	trash := "/api/vaults/" + vault + "/trash"
	rec := e.do("GET", trash, bobTok, nil)
	e.expect(rec, http.StatusOK, "viewer lists trash")
	var list struct {
		Notes []notes.TrashEntry `json:"notes"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &list)
	if len(list.Notes) != 1 || list.Notes[0].ID != id || list.Notes[0].Title != "Plan" {
		t.Fatalf("trash = %s", rec.Body.String())
	}
	e.expect(e.do("GET", trash, carolTok, nil), http.StatusNotFound, "non-member lists trash")
	e.expect(e.do("POST", trash+"/"+id+"/restore", bobTok, nil), http.StatusForbidden, "viewer restores")
	e.expect(e.do("DELETE", trash+"/"+id, bobTok, nil), http.StatusForbidden, "viewer purges")
	e.expect(e.do("DELETE", trash, bobTok, nil), http.StatusForbidden, "viewer empties trash")

	e.expect(e.do("POST", trash+"/"+id+"/restore", aliceTok, nil), http.StatusOK, "editor restores")
	e.expect(e.do("GET", "/api/vaults/"+vault+"/notes/"+id, aliceTok, nil), http.StatusOK, "restored note readable")
	e.expect(e.do("POST", trash+"/"+id+"/restore", aliceTok, nil), http.StatusNotFound, "restore twice")

	e.expect(e.do("DELETE", "/api/vaults/"+vault+"/notes/"+id, aliceTok, nil), http.StatusNoContent, "delete again")
	e.expect(e.do("DELETE", trash+"/"+id, aliceTok, nil), http.StatusNoContent, "purge")
	e.expect(e.do("DELETE", trash, aliceTok, nil), http.StatusNoContent, "empty trash")

	// The pseudo vaults reach the caller's own stores.
	home := e.createNote("home", bobTok, "Mine")
	e.expect(e.do("DELETE", "/api/vaults/home/notes/"+home, bobTok, nil), http.StatusNoContent, "delete home note")
	if rec := e.do("GET", "/api/vaults/home/trash", aliceTok, nil); strings.Contains(rec.Body.String(), home) {
		t.Errorf("alice sees bob's home trash: %s", rec.Body.String())
	}
	if rec := e.do("GET", "/api/vaults/home/trash", bobTok, nil); !strings.Contains(rec.Body.String(), home) {
		t.Errorf("bob's home trash: %s", rec.Body.String())
	}
}

func TestTrashSettingsAndCleanup(t *testing.T) {
	e := newTestEnv(t)
	alice, aliceTok := e.user("alice", accounts.RoleAdmin)
	bob, bobTok := e.user("bob", accounts.RoleMember)
	_, vault := e.space(alice, "Alice")

	rec := e.do("GET", "/api/trash/settings", bobTok, nil)
	e.expect(rec, http.StatusOK, "member reads settings")
	if !strings.Contains(rec.Body.String(), `"retentionDays":30`) {
		t.Errorf("default settings = %s", rec.Body.String())
	}
	e.expect(e.do("PUT", "/api/trash/settings", bobTok, TrashSettings{RetentionDays: 1}), http.StatusForbidden, "member changes settings")
	e.expect(e.do("PUT", "/api/trash/settings", aliceTok, TrashSettings{RetentionDays: -1}), http.StatusBadRequest, "negative days")
	e.expect(e.do("PUT", "/api/trash/settings", aliceTok, TrashSettings{RetentionDays: 0}), http.StatusOK, "keep forever")
	if info, err := os.Stat(filepath.Join(e.home, trashSettingsFile)); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("settings file: %v %v", info, err)
	}
	if got := LoadTrashSettings(e.home).RetentionDays; got != 0 {
		t.Errorf("stored days = %d", got)
	}

	// Trash in a vault and in a personal store, deleted 10 days ago.
	vaultNote := e.createNote(vault, aliceTok, "Old")
	homeNote := e.createNote("home", bobTok, "Old memo")
	e.expect(e.do("DELETE", "/api/vaults/"+vault+"/notes/"+vaultNote, aliceTok, nil), http.StatusNoContent, "delete vault note")
	e.expect(e.do("DELETE", "/api/vaults/home/notes/"+homeNote, bobTok, nil), http.StatusNoContent, "delete home note")
	vs, _ := e.h.Registry.Store(vault)
	hs, _ := e.h.personalStore(bob.ID, "home")
	for _, s := range []*notes.Store{vs, hs} {
		backdateTrash(t, s.Dir, 10*24*time.Hour)
	}

	if n := e.h.PurgeExpiredTrash(); n != 0 {
		t.Errorf("purged %d with keep forever", n)
	}
	if err := saveTrashSettings(e.home, TrashSettings{RetentionDays: 7}); err != nil {
		t.Fatal(err)
	}
	e.h.StartTrashCleanup(time.Hour)
	e.h.Close() // waits for the first run
	for _, s := range []*notes.Store{vs, hs} {
		if trash, _ := s.ListTrash(); len(trash) != 0 {
			t.Errorf("trash in %s after cleanup: %+v", s.Dir, trash)
		}
	}
}

// backdateTrash moves every trash entry's deletion time back by d.
func backdateTrash(t *testing.T, storeDir string, d time.Duration) {
	t.Helper()
	metas, _ := filepath.Glob(filepath.Join(storeDir, ".trash", "*", "trash.json"))
	if len(metas) == 0 {
		t.Fatalf("no trash in %s", storeDir)
	}
	for _, p := range metas {
		data, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		var m map[string]any
		_ = json.Unmarshal(data, &m)
		m["deletedAt"] = time.Now().Add(-d).UTC().Format(time.RFC3339Nano)
		data, _ = json.Marshal(m)
		if err := os.WriteFile(p, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}
