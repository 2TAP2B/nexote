package api

import (
	"net/http"
	"strings"
)

// The remote API lets a paired device (the Android app) manage accounts and
// space members on the server, as its paired user: the same handlers and
// permission checks as the web app (owner-only members, admin-only users),
// reached with the device token instead of a session.
//
//	ANY /api/sync/remote/{path...} → the REST route /api/{path...}
//
// Only the routes below are reachable; everything else is 404. The rule
// that a device token works under /api/sync/ only stays true: the request
// never enters the normal routes' authentication, it is dispatched here
// with the device's user already attached by authenticate.

// remoteRoutes builds the whitelist once.
func (h *Handler) remoteRoutes() http.Handler {
	mux := http.NewServeMux()
	// People directory (adding members) and their pictures.
	mux.HandleFunc("GET /api/users", h.listDirectory)
	mux.HandleFunc("GET /api/users/{id}/avatar", h.getUserAvatar)
	// The device's own account (Settings › Account): profile, picture and
	// passkey names. New passkeys can't be made from the app: WebAuthn binds
	// them to the server's site, so adding stays in the browser.
	mux.HandleFunc("GET /api/me", h.getMe)
	mux.HandleFunc("PATCH /api/me", h.updateMe)
	mux.HandleFunc("PUT /api/me/avatar", h.setMyAvatar)
	mux.HandleFunc("DELETE /api/me/avatar", h.removeMyAvatar)
	mux.HandleFunc("PATCH /api/me/passkeys/{id}", h.renamePasskey)
	mux.HandleFunc("DELETE /api/me/passkeys/{id}", h.removePasskey)
	// Space members (owners change them; members may list and leave).
	mux.HandleFunc("GET /api/spaces/{id}/members", h.listMembers)
	mux.HandleFunc("PUT /api/spaces/{id}/members/{userId}", h.setMember)
	mux.HandleFunc("DELETE /api/spaces/{id}/members/{userId}", h.removeMember)
	// Settings › Users (admins).
	mux.HandleFunc("GET /api/admin/users", h.adminListUsers)
	mux.HandleFunc("PATCH /api/admin/users/{id}", h.adminUpdateUser)
	mux.HandleFunc("POST /api/admin/users/{id}/recovery", h.adminCreateRecovery)
	mux.HandleFunc("GET /api/admin/invites", h.adminListInvites)
	mux.HandleFunc("POST /api/admin/invites", h.adminCreateInvite)
	mux.HandleFunc("DELETE /api/admin/invites/{id}", h.adminDeleteInvite)
	return mux
}

// syncRemoteRoute dispatches a device's request to a whitelisted route.
func syncRemoteRoute(remote http.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		path := r.PathValue("path")
		if path == "" || strings.Contains(path, "..") {
			http.NotFound(w, r)
			return
		}
		inner := r.Clone(r.Context())
		inner.URL.Path = "/api/" + path
		inner.URL.RawPath = ""
		inner.RequestURI = ""
		remote.ServeHTTP(w, inner)
	}
}
