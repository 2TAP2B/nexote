package api

// The public-shares overview (Settings › Sharing): every note with a public
// link that the user can see, and for admins (?all=1) every share on the
// server — a quick check of what is visible to the outside. A share ends
// here by its token (DELETE /api/shares/{token}): the note's editors may,
// and admins may for any note, also in spaces they aren't a member of.

import (
	"net/http"
	"sort"
	"time"

	"nexote/accounts"
	"nexote/notes"
)

type sharePayload struct {
	Token     string     `json:"token"`
	URL       string     `json:"url"`
	NoteID    string     `json:"noteId"`
	Title     string     `json:"title"`
	VaultID   string     `json:"vaultId"`
	Vault     string     `json:"vault"`
	Space     string     `json:"space"`
	Folder    string     `json:"folder"`
	UpdatedAt time.Time  `json:"updatedAt"`
	SharedAt  *time.Time `json:"sharedAt,omitempty"`
	// SharedBy is the display name of who turned the share on ("" when
	// the share predates that being recorded or the account is gone).
	SharedBy string `json:"sharedBy,omitempty"`
	// CanStop: the caller may end the share; CanOpen: they can open the note.
	CanStop bool `json:"canStop"`
	CanOpen bool `json:"canOpen"`
}

// listShares answers GET /api/shares (?all=1: every share, admins only).
func (h *Handler) listShares(w http.ResponseWriter, r *http.Request) {
	user := currentUser(r)
	all := r.URL.Query().Get("all") == "1"
	if all && !requireAdmin(w, r) {
		return
	}
	roles := map[string]notes.SpaceRole{}
	spaceNames := map[string]string{}
	for _, s := range h.Spaces.List() {
		spaceNames[s.ID] = s.Name
		if role, ok := s.RoleOf(user.ID); ok {
			roles[s.ID] = role
		}
	}
	vaults, err := h.Registry.List()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	names := map[string]string{}
	if users, err := h.Accounts.Users(); err == nil {
		for _, u := range users {
			names[u.ID] = u.DisplayName
		}
	}
	out := []sharePayload{}
	for _, v := range vaults {
		role, member := roles[v.SpaceID]
		if !member && !all {
			continue
		}
		store, err := h.Registry.Store(v.ID)
		if err != nil {
			continue
		}
		list, err := store.List()
		if err != nil {
			continue
		}
		for _, n := range list.Notes {
			if n.Share == "" {
				continue
			}
			out = append(out, sharePayload{
				Token:     n.Share,
				URL:       h.shareBase() + "/pub/" + n.Share,
				NoteID:    n.ID,
				Title:     n.Title,
				VaultID:   v.ID,
				Vault:     v.Name,
				Space:     spaceNames[v.SpaceID],
				Folder:    n.Path,
				UpdatedAt: n.UpdatedAt,
				SharedAt:  n.SharedAt,
				SharedBy:  names[n.SharedBy],
				CanStop:   user.Role == accounts.RoleAdmin || (member && role != notes.SpaceViewer),
				CanOpen:   member,
			})
		}
	}
	// Newest share first; older shares without a date by last change.
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i].UpdatedAt, out[j].UpdatedAt
		if out[i].SharedAt != nil {
			a = *out[i].SharedAt
		}
		if out[j].SharedAt != nil {
			b = *out[j].SharedAt
		}
		return a.After(b)
	})
	writeJSON(w, http.StatusOK, map[string]any{"shares": out})
}

// stopShare ends a public share by its token. Unknown tokens and notes the
// caller may not change answer 404, so tokens can't be probed.
func (h *Handler) stopShare(w http.ResponseWriter, r *http.Request) {
	user := currentUser(r)
	token := r.PathValue("token")
	store, doc, ok := h.publicShare(token)
	if !ok {
		writeError(w, http.StatusNotFound, notes.ErrNotFound)
		return
	}
	h.sharesMu.Lock()
	vaultID := h.shares[token].vaultID
	h.sharesMu.Unlock()
	if user.Role != accounts.RoleAdmin {
		if _, err := h.vaultAccess(user, vaultID, notes.SpaceEditor); err != nil {
			writeError(w, http.StatusNotFound, notes.ErrNotFound)
			return
		}
	}
	off := ""
	updated, err := store.Update(doc.Meta.ID, notes.UpdateInput{Share: &off})
	if err != nil {
		h.writeStoreError(w, err)
		return
	}
	h.publishNote(r, vaultID, doc.Meta.ID, updated.Meta.UpdatedAt)
	h.publishTree(r, vaultID)
	w.WriteHeader(http.StatusNoContent)
}
