package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"nexote/accounts"
)

// A paired device manages members and accounts through the remote API with
// exactly the web app's permissions, and reaches nothing else.
func TestRemoteAPIKeepsTheWebPermissions(t *testing.T) {
	e := newSharingEnv(t)
	carol, _ := e.user("carol", accounts.RoleMember)

	var hello struct {
		User syncUser `json:"user"`
	}
	rec := e.device("GET", "/api/sync/hello", nil)
	e.expect(rec, http.StatusOK, "hello")
	_ = json.Unmarshal(rec.Body.Bytes(), &hello)
	if hello.User.Role != accounts.RoleAdmin {
		t.Errorf("hello role = %q, want admin", hello.User.Role)
	}

	e.expect(e.device("GET", "/api/sync/remote/users", nil), http.StatusOK, "directory")
	// Owner of her space: adds, changes and removes members.
	e.expect(e.device("PUT", "/api/sync/remote/spaces/"+e.own.ID+"/members/"+carol.ID, map[string]string{"role": "viewer"}), http.StatusOK, "owner adds a member")
	e.expect(e.device("PUT", "/api/sync/remote/spaces/"+e.own.ID+"/members/"+carol.ID, map[string]string{"role": "editor"}), http.StatusOK, "owner changes a role")
	e.expect(e.device("GET", "/api/sync/remote/spaces/"+e.own.ID+"/members", nil), http.StatusOK, "owner lists members")
	e.expect(e.device("DELETE", "/api/sync/remote/spaces/"+e.own.ID+"/members/"+carol.ID, nil), http.StatusNoContent, "owner removes a member")
	// Only an editor of bob's space: may list, not change.
	e.expect(e.device("GET", "/api/sync/remote/spaces/"+e.edit.ID+"/members", nil), http.StatusOK, "editor lists members")
	e.expect(e.device("PUT", "/api/sync/remote/spaces/"+e.edit.ID+"/members/"+carol.ID, map[string]string{"role": "viewer"}), http.StatusForbidden, "editor adds a member")
	// Not a member at all: the space doesn't exist for her.
	e.expect(e.device("GET", "/api/sync/remote/spaces/"+e.private.ID+"/members", nil), http.StatusNotFound, "stranger lists members")
	// Admin routes for an admin.
	e.expect(e.device("GET", "/api/sync/remote/admin/users", nil), http.StatusOK, "admin users")
	e.expect(e.device("POST", "/api/sync/remote/admin/invites", map[string]string{"role": "member"}), http.StatusCreated, "admin invite")
	// Anything outside the whitelist is not there.
	e.expect(e.device("GET", "/api/sync/remote/vaults", nil), http.StatusNotFound, "vaults via remote")
	// (405: only PATCH/DELETE exist under /me/passkeys/{id}, not this POST.)
	e.expect(e.device("POST", "/api/sync/remote/me/passkeys/begin", nil), http.StatusMethodNotAllowed, "new passkey via remote")
	e.expect(e.device("GET", "/api/sync/remote/me/prefs", nil), http.StatusNotFound, "prefs via remote")
	// Her own profile: the device's account, not anyone else's.
	e.expect(e.device("PATCH", "/api/sync/remote/me", map[string]string{"displayName": "Alice Phone"}), http.StatusOK, "profile via remote")
	rec = e.device("GET", "/api/sync/remote/me", nil)
	e.expect(rec, http.StatusOK, "me via remote")
	var me struct {
		User struct {
			ID          string `json:"id"`
			DisplayName string `json:"displayName"`
		} `json:"user"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &me)
	if me.User.DisplayName != "Alice Phone" || me.User.ID != hello.User.ID {
		t.Errorf("me via remote = %+v, want the device's user renamed", me.User)
	}

	// The device token still works nowhere else, and a session can't use
	// the remote API.
	req := httptest.NewRequest("GET", "/api/users", nil)
	req.Header.Set("Authorization", "Bearer "+e.token)
	direct := httptest.NewRecorder()
	e.routes.ServeHTTP(direct, req)
	e.expect(direct, http.StatusUnauthorized, "device token on /api/users")
	e.expect(e.do("GET", "/api/sync/remote/users", e.bobSession, nil), http.StatusUnauthorized, "session on the remote API")

	// A member's device gets no admin routes.
	code, _, err := e.h.Accounts.CreatePairing(e.bob.ID, accounts.PairingTTL)
	if err != nil {
		t.Fatal(err)
	}
	bobToken, _, _, err := e.h.Accounts.RedeemPairing(code, "Bob's phone", "android")
	if err != nil {
		t.Fatal(err)
	}
	req = httptest.NewRequest("GET", "/api/sync/remote/admin/users", nil)
	req.Header.Set("Authorization", "Bearer "+bobToken)
	asBob := httptest.NewRecorder()
	e.routes.ServeHTTP(asBob, req)
	e.expect(asBob, http.StatusForbidden, "member's device on admin users")
}
