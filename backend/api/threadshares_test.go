package api

import (
	"encoding/json"
	"net/http"
	"testing"

	"nexote/accounts"
	"nexote/notes"
)

// thread creates a quick-notes thread with one post and returns its id and
// where it ended up (movedTo).
func (e *testEnv) thread(vaultID, session, title, post string) (string, string) {
	e.t.Helper()
	rec := e.do("POST", "/api/vaults/"+vaultID+"/notes", session, map[string]string{
		"title": title, "path": "Threads", "type": "thread",
		"body": "## " + title + "\n\n### 2026-12-08 10:00\n\n" + post + "\n",
	})
	e.expect(rec, http.StatusCreated, "create thread "+title)
	var p Payload
	_ = json.Unmarshal(rec.Body.Bytes(), &p)
	return p.ID, p.MovedTo
}

func (e *testEnv) noteIn(vaultID, session, id string) bool {
	e.t.Helper()
	return e.do("GET", "/api/vaults/"+vaultID+"/notes/"+id, session, nil).Code == http.StatusOK
}

// Sharing #projectx moves the sharer's tagged threads into a space the
// invitee writes in; the invitee's own threads join by getting the tag;
// losing the tag returns a thread to the share's owner; deleting the share
// hands everything back. Ordinary shared spaces and outsiders are left
// alone.
func TestThreadsShareByTag(t *testing.T) {
	e := newTestEnv(t)
	anna, annaS := e.user("anna", accounts.RoleAdmin)
	ben, benS := e.user("ben", accounts.RoleMember)
	_, carolS := e.user("carol", accounts.RoleMember)
	e.space(anna, "Anna")
	e.space(ben, "Ben")
	team, teamVault := e.space(anna, "Team")
	if _, err := e.h.Spaces.SetMember(team.ID, ben.ID, notes.SpaceEditor); err != nil {
		t.Fatal(err)
	}

	planID, moved := e.thread("home", annaS, "Launch plan", "Kickoff on Monday #projectx")
	if moved != "" {
		t.Fatalf("a thread moved before any share existed: %q", moved)
	}
	teamID, _ := e.thread(teamVault, annaS, "Team chat", "Also about #projectx")

	rec := e.do("POST", "/api/thread-shares", annaS, map[string]any{"tag": "#ProjectX", "members": []string{ben.ID}})
	e.expect(rec, http.StatusOK, "share #projectx")
	var share threadSharePayload
	_ = json.Unmarshal(rec.Body.Bytes(), &share)
	if share.Tag != "projectx" || share.Moved != 1 || len(share.Members) != 2 {
		t.Fatalf("share: %+v", share)
	}
	space, _ := e.h.Spaces.Get(share.SpaceID)
	v, _, err := e.h.shareVault(space)
	if err != nil {
		t.Fatal(err)
	}
	if !e.noteIn(v.ID, benS, planID) || e.noteIn("home", annaS, planID) {
		t.Fatal("Anna's tagged thread isn't in the share (for Ben) or still in her personal store")
	}
	if !e.noteIn(teamVault, benS, teamID) {
		t.Fatal("a thread in an ordinary shared space moved")
	}
	rec = e.do("GET", "/api/thread-shares", benS, nil)
	var listed struct{ Shares []threadSharePayload }
	_ = json.Unmarshal(rec.Body.Bytes(), &listed)
	if len(listed.Shares) != 1 || listed.Shares[0].Role != notes.SpaceEditor || listed.Shares[0].Owner == "" {
		t.Fatalf("Ben's shared tags: %+v", listed.Shares)
	}

	// Ben's own thread joins by its tag; Carol's doesn't (not invited).
	benID, moved := e.thread("home", benS, "Ben's idea", "Logo draft #projectx")
	if moved != v.ID || !e.noteIn(v.ID, annaS, benID) {
		t.Fatalf("Ben's tagged thread didn't join the share (moved %q)", moved)
	}
	carolID, moved := e.thread("home", carolS, "Carol", "Mine #projectx")
	if moved != "" || !e.noteIn("home", carolS, carolID) {
		t.Fatal("an outsider's thread moved")
	}

	// Ben takes the tag off Anna's thread: it goes back to Anna, keeping its id.
	rec = e.do("PUT", "/api/vaults/"+v.ID+"/notes/"+planID, benS, map[string]string{
		"title": "Launch plan", "body": "## Launch plan\n\n### 2026-12-08 10:00\n\nKickoff on Monday\n",
	})
	e.expect(rec, http.StatusOK, "untag")
	var p Payload
	_ = json.Unmarshal(rec.Body.Bytes(), &p)
	if p.MovedTo != "home" || !e.noteIn("home", annaS, planID) || e.noteIn(v.ID, benS, planID) || e.noteIn("home", benS, planID) {
		t.Fatalf("untagged thread: moved %q", p.MovedTo)
	}

	// Deleting the share hands its threads (Ben's too) to Anna.
	e.expect(e.do("DELETE", "/api/spaces/"+share.SpaceID, annaS, nil), http.StatusNoContent, "delete share")
	if !e.noteIn("home", annaS, benID) {
		t.Fatal("the share's thread was lost with the space")
	}
	if _, err := e.h.Spaces.Get(share.SpaceID); err == nil {
		t.Fatal("the share's space is still there")
	}
}
