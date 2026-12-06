package api

import (
	"encoding/json"
	"net/http"
	"testing"

	"nexote/accounts"
	"nexote/notes"
)

func (e *testEnv) share(vaultID, id, token string) string {
	e.t.Helper()
	rec := e.do("POST", "/api/vaults/"+vaultID+"/notes/"+id+"/share", token, map[string]bool{"enabled": true})
	e.expect(rec, http.StatusOK, "share")
	var out struct{ ShareToken string }
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return out.ShareToken
}

func (e *testEnv) shares(token, query string) []sharePayload {
	e.t.Helper()
	rec := e.do("GET", "/api/shares"+query, token, nil)
	e.expect(rec, http.StatusOK, "list shares"+query)
	var out struct{ Shares []sharePayload }
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return out.Shares
}

// The overview lists the shares of one's own spaces with who shared them;
// a viewer sees but can't end them, an outsider sees nothing, an admin
// sees and ends every share on the server.
func TestSharesOverview(t *testing.T) {
	e := newTestEnv(t)
	admin, adminSession := e.user("admin", accounts.RoleAdmin)
	alice, aliceSession := e.user("alice", accounts.RoleMember)
	bob, bobSession := e.user("bob", accounts.RoleMember)
	space, vault := e.space(alice, "Alice")
	if _, err := e.h.Spaces.SetMember(space.ID, bob.ID, notes.SpaceViewer); err != nil {
		t.Fatal(err)
	}
	_ = admin
	id := e.createNote(vault, aliceSession, "Recipe")
	token := e.share(vault, id, aliceSession)

	mine := e.shares(aliceSession, "")
	if len(mine) != 1 || mine[0].Token != token || mine[0].Title != "Recipe" || mine[0].SharedBy == "" || mine[0].SharedAt == nil || !mine[0].CanStop || !mine[0].CanOpen {
		t.Fatalf("alice's overview: %+v", mine)
	}
	if got := e.shares(bobSession, ""); len(got) != 1 || got[0].CanStop {
		t.Fatalf("viewer's overview: %+v", got)
	}
	e.expect(e.do("DELETE", "/api/shares/"+token, bobSession, nil), http.StatusNotFound, "viewer ends a share")

	carol, carolSession := e.user("carol", accounts.RoleMember)
	_ = carol
	if got := e.shares(carolSession, ""); len(got) != 0 {
		t.Fatalf("outsider sees shares: %+v", got)
	}
	e.expect(e.do("GET", "/api/shares?all=1", carolSession, nil), http.StatusForbidden, "member asks for all")

	// The admin isn't in Alice's space: only the server-wide view shows it.
	if got := e.shares(adminSession, ""); len(got) != 0 {
		t.Fatalf("admin's own view: %+v", got)
	}
	all := e.shares(adminSession, "?all=1")
	if len(all) != 1 || all[0].CanOpen || !all[0].CanStop || all[0].Space != "Alice" {
		t.Fatalf("admin's server view: %+v", all)
	}
	e.expect(e.do("DELETE", "/api/shares/"+token, adminSession, nil), http.StatusNoContent, "admin ends a share")
	e.expect(e.do("GET", "/pub/"+token, "", nil), http.StatusNotFound, "ended share")
	if got := e.shares(aliceSession, ""); len(got) != 0 {
		t.Fatalf("ended share still listed: %+v", got)
	}
	store, _ := e.h.Registry.Store(vault)
	if doc, _ := store.Get(id); doc.Meta.SharedBy != "" || doc.Meta.SharedAt != nil {
		t.Fatalf("share details left behind: %+v", doc.Meta)
	}
}
