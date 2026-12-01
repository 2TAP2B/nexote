package api

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"nexote/accounts"
	"nexote/notes"
)

// sharingEnv is a server where alice (paired device token) owns a space,
// bob shares one space with her as viewer and one as editor, and keeps a
// third to himself.
type sharingEnv struct {
	*testEnv
	alice, bob                   accounts.User
	bobSession, token            string
	own, view, edit, private     notes.Space
	ownV, viewV, editV, privateV string
}

func newSharingEnv(t *testing.T) *sharingEnv {
	t.Helper()
	e := &sharingEnv{testEnv: newTestEnv(t)}
	e.alice, _ = e.user("alice", accounts.RoleAdmin)
	e.bob, e.bobSession = e.user("bob", accounts.RoleMember)
	e.own, e.ownV = e.space(e.alice, "Alice's")
	e.view, e.viewV = e.space(e.bob, "To view")
	e.edit, e.editV = e.space(e.bob, "To edit")
	e.private, e.privateV = e.space(e.bob, "Bob's own")
	for space, role := range map[string]notes.SpaceRole{e.view.ID: notes.SpaceViewer, e.edit.ID: notes.SpaceEditor} {
		if _, err := e.h.Spaces.SetMember(space, e.alice.ID, role); err != nil {
			t.Fatal(err)
		}
	}
	code, _, err := e.h.Accounts.CreatePairing(e.alice.ID, accounts.PairingTTL)
	if err != nil {
		t.Fatal(err)
	}
	if e.token, _, _, err = e.h.Accounts.RedeemPairing(code, "Phone", "android"); err != nil {
		t.Fatal(err)
	}
	return e
}

// device sends a sync request with alice's device token; a []byte body is
// sent as is, anything else as JSON.
func (e *sharingEnv) device(method, path string, body any) *httptest.ResponseRecorder {
	e.t.Helper()
	var r io.Reader
	switch b := body.(type) {
	case nil:
	case []byte:
		r = bytes.NewReader(b)
	default:
		data, _ := json.Marshal(b)
		r = bytes.NewReader(data)
	}
	req := httptest.NewRequest(method, path, r)
	req.Header.Set("Authorization", "Bearer "+e.token)
	rec := httptest.NewRecorder()
	e.routes.ServeHTTP(rec, req)
	return rec
}

// expectCode checks a sync answer's status and error code.
func (e *sharingEnv) expectCode(rec *httptest.ResponseRecorder, status int, code, what string) {
	e.t.Helper()
	var answer struct {
		Code string `json:"code"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &answer)
	if rec.Code != status || answer.Code != code {
		e.t.Errorf("%s: %d %q, want %d %q (body %s)", what, rec.Code, answer.Code, status, code, strings.TrimSpace(rec.Body.String()))
	}
}

func TestSyncStructureListsSharedSpacesOnRequest(t *testing.T) {
	e := newSharingEnv(t)
	var owned SyncStructure
	rec := e.device("GET", "/api/sync/structure", nil)
	e.expect(rec, http.StatusOK, "structure")
	_ = json.Unmarshal(rec.Body.Bytes(), &owned)
	if owned.Shared || len(owned.Spaces) != 1 || owned.Spaces[0].ID != e.own.ID {
		t.Errorf("without ?shared=1: shared %v, spaces %+v; want only the own space", owned.Shared, owned.Spaces)
	}
	for _, v := range owned.Vaults {
		if v.SpaceID != e.own.ID {
			t.Errorf("without ?shared=1 the structure lists vault %s of space %s", v.ID, v.SpaceID)
		}
	}

	var all SyncStructure
	rec = e.device("GET", "/api/sync/structure?shared=1", nil)
	e.expect(rec, http.StatusOK, "structure with shared spaces")
	_ = json.Unmarshal(rec.Body.Bytes(), &all)
	if !all.Shared {
		t.Error("the structure doesn't say it lists shared spaces")
	}
	got := map[string]SyncSpace{}
	for i, s := range all.Spaces {
		got[s.ID] = s
		if i == 0 && s.ID != e.own.ID {
			t.Errorf("first space %q, want the own space first", s.Name)
		}
	}
	if s := got[e.own.ID]; s.Role != notes.SpaceOwner || s.Owner != "" {
		t.Errorf("own space %+v", s)
	}
	if s := got[e.view.ID]; s.Role != notes.SpaceViewer || s.Owner != "bob" || strings.Join(s.Members, ",") != "bob,alice" {
		t.Errorf("viewer space %+v", s)
	}
	if s := got[e.edit.ID]; s.Role != notes.SpaceEditor || s.Owner != "bob" {
		t.Errorf("editor space %+v", s)
	}
	if _, ok := got[e.private.ID]; ok {
		t.Error("the structure lists a space the user isn't a member of")
	}
	vaults := map[string]bool{}
	for _, v := range all.Vaults {
		vaults[v.ID] = true
	}
	if !vaults[e.viewV] || !vaults[e.editV] || vaults[e.privateV] {
		t.Errorf("vaults %v: want the shared ones, not bob's own", vaults)
	}
	if _, ok := all.Collections[e.view.ID]; !ok {
		t.Error("no collection definitions for the viewer space")
	}
}

func TestSyncRoutesFollowTheSpaceRoles(t *testing.T) {
	e := newSharingEnv(t)
	note := func(title string) map[string]any {
		return map[string]any{"note": SyncNote{Meta: notes.Meta{Title: title}, Body: "text\n"}, "expect": ""}
	}
	scope := func(vault string) string { return "/api/sync/scopes/" + vault }

	// Viewer: reads, and keeps their own lists; every change is refused.
	id := e.createNote(e.viewV, e.bobSession, "Bob's note")
	e.expect(e.device("GET", scope(e.viewV), nil), http.StatusOK, "viewer manifest")
	e.expect(e.device("GET", scope(e.viewV)+"/notes/"+id, nil), http.StatusOK, "viewer note")
	e.expectCode(e.device("PUT", scope(e.viewV)+"/notes/"+notes.NewID(), note("Sneaky")), http.StatusConflict, "refused", "viewer put")
	e.expectCode(e.device("DELETE", scope(e.viewV)+"/notes/"+id+"?expect=x", nil), http.StatusConflict, "refused", "viewer delete")
	e.expectCode(e.device("PUT", scope(e.viewV)+"/attachments/pic.png", []byte("png")), http.StatusConflict, "refused", "viewer attachment")
	e.expectCode(e.device("DELETE", scope(e.viewV)+"/attachments/pic.png", nil), http.StatusConflict, "refused", "viewer attachment delete")
	e.expectCode(e.device("POST", scope(e.viewV)+"/folders", SyncFolderChange{Create: []string{"F"}}), http.StatusConflict, "refused", "viewer folders")
	e.expectCode(e.device("PUT", "/api/sync/spaces/"+e.view.ID+"/collections/wines", notes.CollectionMeta{Name: "Wines"}), http.StatusConflict, "refused", "viewer collection")
	e.expect(e.device("PUT", scope(e.viewV)+"/lists", SyncLists{Bookmarks: []string{id}}), http.StatusNoContent, "viewer bookmarks")
	if doc, err := e.h.Registry.Store(e.viewV); err != nil {
		t.Fatal(err)
	} else if list, _ := doc.List(); len(list.Notes) != 1 {
		t.Errorf("the viewer space holds %d notes, want only Bob's", len(list.Notes))
	}

	// Editor: changes notes, attachments, folders and collections.
	nid := notes.NewID()
	e.expect(e.device("PUT", scope(e.editV)+"/notes/"+nid, note("From the phone")), http.StatusOK, "editor put")
	e.expect(e.device("PUT", scope(e.editV)+"/attachments/pic.png", []byte("\x89PNG\r\n\x1a\nimg")), http.StatusNoContent, "editor attachment")
	e.expect(e.device("POST", scope(e.editV)+"/folders", SyncFolderChange{Create: []string{"F"}}), http.StatusNoContent, "editor folders")
	e.expect(e.device("PUT", "/api/sync/spaces/"+e.edit.ID+"/collections/wines", notes.CollectionMeta{Name: "Wines"}), http.StatusNoContent, "editor collection")
	m, err := e.h.SyncManifest(e.bob.ID, e.editV)
	if err != nil {
		t.Fatal(err)
	}
	e.expect(e.device("DELETE", scope(e.editV)+"/notes/"+nid+"?expect="+m.Notes[nid].Hash, nil), http.StatusNoContent, "editor delete")

	// The space and its vaults stay with the owner.
	e.expectCode(e.device("PUT", "/api/sync/spaces/"+e.edit.ID, SyncSpace{Name: "Renamed"}), http.StatusConflict, "refused", "editor renames the space")
	e.expectCode(e.device("DELETE", "/api/sync/spaces/"+e.edit.ID, nil), http.StatusConflict, "refused", "editor deletes the space")
	e.expectCode(e.device("PUT", "/api/sync/vaults/"+notes.NewID(), SyncVault{SpaceID: e.edit.ID, Name: "New"}), http.StatusConflict, "refused", "editor creates a vault")
	e.expectCode(e.device("PUT", "/api/sync/vaults/"+e.editV, SyncVault{SpaceID: e.edit.ID, Name: "Renamed"}), http.StatusConflict, "refused", "editor renames a vault")
	e.expectCode(e.device("DELETE", "/api/sync/vaults/"+e.editV, nil), http.StatusConflict, "refused", "editor deletes a vault")
	if s, _ := e.h.Spaces.Get(e.edit.ID); s.Name != "To edit" {
		t.Errorf("the space became %q", s.Name)
	}
	if v, err := e.h.Registry.Get(e.editV); err != nil || v.Name != "Notes" {
		t.Errorf("the vault became %+v (%v)", v, err)
	}

	// Someone else's space doesn't exist for the device.
	e.expectCode(e.device("GET", scope(e.privateV), nil), http.StatusNotFound, "not-found", "manifest of bob's own vault")
	e.expectCode(e.device("PUT", scope(e.privateV)+"/notes/"+notes.NewID(), note("Sneaky")), http.StatusNotFound, "not-found", "put into bob's own vault")

	// The engine's primitives for its copies don't run on a server.
	if err := e.h.SyncMirrorSpace(e.alice.ID, SyncSpace{ID: e.view.ID, Name: "x", Role: notes.SpaceViewer}); !errors.Is(err, ErrSyncRefused) {
		t.Errorf("SyncMirrorSpace on a server: %v", err)
	}
	if err := e.h.SyncDropSpace(e.alice.ID, e.view.ID); !errors.Is(err, ErrSyncRefused) {
		t.Errorf("SyncDropSpace on a server: %v", err)
	}
	if _, err := e.h.Spaces.Get(e.view.ID); err != nil {
		t.Error("the shared space is gone")
	}
}

func TestSyncEventStreamCarriesSharedSpacesButNotPresence(t *testing.T) {
	e := newSharingEnv(t)
	srv := httptest.NewServer(e.routes)
	t.Cleanup(srv.Close)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", srv.URL+"/api/sync/events", nil)
	req.Header.Set("Authorization", "Bearer "+e.token)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	lines := bufio.NewReader(res.Body)
	if l, _ := lines.ReadString('\n'); l != ": connected\n" {
		t.Fatalf("greeting %q", l)
	}
	e.h.Events.publish(NoteEvent{Type: "presence", VaultID: e.viewV}, e.h.vaultAudience(&e.bob, e.viewV))
	e.createNote(e.viewV, e.bobSession, "News")
	for {
		l, err := lines.ReadString('\n')
		if err != nil {
			t.Fatalf("no event for bob's note: %v", err)
		}
		if strings.HasPrefix(l, "event:") {
			if got := strings.TrimSpace(strings.TrimPrefix(l, "event:")); got == "presence" {
				t.Fatal("the device stream forwarded a presence event")
			}
			return
		}
	}
}
