package api

import (
	"net/http"
	"testing"

	"nexote/accounts"
	"nexote/notes"
)

// "X is editing" reaches the space's other members, never the sender, and
// only writers may send it.
func TestPresenceGoesToTheOtherMembers(t *testing.T) {
	e := newTestEnv(t)
	alice, aliceToken := e.user("alice", accounts.RoleAdmin)
	bob, bobToken := e.user("bob", accounts.RoleMember)
	carol, carolToken := e.user("carol", accounts.RoleMember)
	team, vault := e.space(alice, "Team")
	if _, err := e.h.Spaces.SetMember(team.ID, bob.ID, notes.SpaceEditor); err != nil {
		t.Fatal(err)
	}
	if _, err := e.h.Spaces.SetMember(team.ID, carol.ID, notes.SpaceViewer); err != nil {
		t.Fatal(err)
	}
	id := e.createNote(vault, aliceToken, "Plan")
	aliceSub := e.h.Events.subscribe(alice.ID)
	bobSub := e.h.Events.subscribe(bob.ID)
	carolSub := e.h.Events.subscribe(carol.ID)

	e.expect(e.do("POST", "/api/vaults/"+vault+"/notes/"+id+"/presence", bobToken, nil), http.StatusNoContent, "editor sends presence")
	e.expect(e.do("POST", "/api/vaults/"+vault+"/notes/"+id+"/presence", carolToken, nil), http.StatusForbidden, "viewer sends presence")
	e.expect(e.do("POST", "/api/vaults/"+vault+"/notes/missing/presence", bobToken, nil), http.StatusNotFound, "presence for a missing note")

	presence := func(s *subscriber) []NoteEvent {
		var got []NoteEvent
		for {
			select {
			case ev := <-s.ch:
				if ev.Type == "presence" {
					got = append(got, ev)
				}
			default:
				return got
			}
		}
	}
	for name, sub := range map[string]*subscriber{"alice": aliceSub, "carol": carolSub} {
		got := presence(sub)
		if len(got) != 1 || got[0].ID != id || got[0].UserID != bob.ID || got[0].UserName != bob.DisplayName {
			t.Errorf("%s received %+v, want one presence of bob on %s", name, got, id)
		}
	}
	if got := presence(bobSub); len(got) != 0 {
		t.Errorf("bob received his own presence: %+v", got)
	}
}
