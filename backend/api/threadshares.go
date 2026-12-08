package api

// Shared tags: quick-notes threads shared by hashtag. "Share #projectx with
// Ben" makes a space marked with ThreadTag "projectx" (owner: the sharer,
// Ben an editor) holding one "Threads" vault. A thread carrying #projectx
// lives there, so everything spaces already do — roles, live events, the
// Android app's shared-space sync, offline copies — applies to it.
//
// Threads move by their tags whenever one is saved on the server
// (routeThread): a thread in someone's personal store or private space that
// gets #projectx moves into the share (if they may write there); a thread
// in the share that loses the tag moves back to the share owner's personal
// store. A thread keeps its id when it moves, so open views and links still
// find it. Threads in ordinary shared spaces never move on their own: that
// would take them away from that space's members. Deleting the share's
// space hands its threads back to the owner first (returnSharedThreads).
//
// Only the server routes; the Android engine's copies of a share are plain
// shared spaces that sync like any other.

import (
	"errors"
	"fmt"
	"log"
	"net/http"
	"regexp"
	"slices"

	"nexote/accounts"
	"nexote/notes"
)

const (
	threadType        = "thread"
	threadsFolderName = "Threads"
)

var shareTagRe = regexp.MustCompile(`^[a-z0-9][\w-]{0,49}$`)

type threadSharePayload struct {
	SpaceID string `json:"spaceId"`
	// VaultID is the share's vault, where its threads live.
	VaultID string          `json:"vaultId"`
	Tag     string          `json:"tag"`
	Role    notes.SpaceRole `json:"role"`
	Owner   string          `json:"owner"`
	Members []memberPayload `json:"members"`
	// Moved is how many of the caller's threads joined the share (create).
	Moved int `json:"moved,omitempty"`
}

// tagSpaces are the spaces that are shared tags, oldest first.
func (h *Handler) tagSpaces() []notes.Space {
	var out []notes.Space
	for _, s := range h.Spaces.List() {
		if s.ThreadTag != "" {
			out = append(out, s)
		}
	}
	return out
}

func spaceOwner(s notes.Space) string {
	for _, m := range s.Members {
		if m.Role == notes.SpaceOwner {
			return m.UserID
		}
	}
	return s.CreatedBy
}

// shareVault is the share's vault for threads (its first notes vault).
func (h *Handler) shareVault(space notes.Space) (notes.VaultMeta, *notes.Store, error) {
	vaults, err := h.Registry.ListSpace(space.ID)
	if err != nil {
		return notes.VaultMeta{}, nil, err
	}
	for _, v := range vaults {
		if v.Type == notes.VaultTypeCollections {
			continue
		}
		store, err := h.Registry.Store(v.ID)
		return v, store, err
	}
	return notes.VaultMeta{}, nil, fmt.Errorf("shared tag #%s has no vault", space.ThreadTag)
}

// threadHome says where a thread saved in vaultID lives: in a share
// (share != nil) or somewhere it may leave on its own — a personal store
// or a space with one member (movable).
func (h *Handler) threadHome(vaultID string) (share *notes.Space, movable bool) {
	if _, personal := personalVaults[vaultID]; personal {
		return nil, true
	}
	v, err := h.Registry.Get(vaultID)
	if err != nil {
		return nil, false
	}
	s, err := h.Spaces.Get(v.SpaceID)
	if err != nil {
		return nil, false
	}
	if s.ThreadTag != "" {
		return &s, true
	}
	return nil, len(s.Members) == 1
}

// publishTreeFor announces a tree change in vaultID; personal stores reach
// only their owner.
func (h *Handler) publishTreeFor(owner *accounts.User, vaultID string) {
	h.Events.publish(NoteEvent{Type: "tree-change", VaultID: vaultID}, h.vaultAudience(owner, vaultID))
}

// routeThread moves a thread just saved by user in vaultID to where its
// tags say. It returns the vault it now lives in ("" = it stayed).
func (h *Handler) routeThread(user *accounts.User, vaultID string, doc notes.Document) (string, error) {
	if h.localUserID != "" || doc.Meta.Type != threadType || user == nil {
		return "", nil
	}
	share, movable := h.threadHome(vaultID)
	if !movable {
		return "", nil
	}
	tags := map[string]bool{}
	for _, t := range doc.Meta.Tags {
		tags[t] = true
	}
	if share != nil && tags[share.ThreadTag] {
		return "", nil
	}
	src, err := h.storeFor(user, vaultID, notes.SpaceEditor)
	if err != nil {
		return "", err
	}
	// Into the first share whose tag it carries and that the user writes in.
	for _, s := range h.tagSpaces() {
		if (share != nil && s.ID == share.ID) || !tags[s.ThreadTag] {
			continue
		}
		if role, ok := s.RoleOf(user.ID); !ok || role == notes.SpaceViewer {
			continue
		}
		v, dst, err := h.shareVault(s)
		if err != nil {
			return "", err
		}
		if _, err := notes.MoveNoteKeepID(src, doc.Meta.ID, dst, v.ID, threadsFolderName); err != nil {
			return "", err
		}
		h.publishTreeFor(user, vaultID)
		h.publishTreeFor(user, v.ID)
		return v.ID, nil
	}
	if share == nil {
		return "", nil
	}
	// It left its share: back to the share owner's personal store.
	ownerID := spaceOwner(*share)
	owner, err := h.Accounts.User(ownerID)
	if err != nil {
		return "", err
	}
	dst, err := h.personalStore(ownerID, "home")
	if err != nil {
		return "", err
	}
	if _, err := notes.MoveNoteKeepID(src, doc.Meta.ID, dst, "home", threadsFolderName); err != nil {
		return "", err
	}
	h.publishTreeFor(user, vaultID)
	h.publishTreeFor(&owner, "home")
	return "home", nil
}

// sweepThreads moves the user's own threads tagged #tag (personal store
// and private spaces) into the share. Errors on single threads are logged.
func (h *Handler) sweepThreads(user *accounts.User, share notes.Space) int {
	v, dst, err := h.shareVault(share)
	if err != nil {
		log.Printf("shared tag #%s: %v", share.ThreadTag, err)
		return 0
	}
	sources := []string{"home"}
	for _, s := range h.Spaces.ForUser(user.ID) {
		if s.ThreadTag != "" || len(s.Members) != 1 {
			continue
		}
		vaults, _ := h.Registry.ListSpace(s.ID)
		for _, sv := range vaults {
			if sv.Type != notes.VaultTypeCollections {
				sources = append(sources, sv.ID)
			}
		}
	}
	moved := 0
	for _, vaultID := range sources {
		src, err := h.storeFor(user, vaultID, notes.SpaceEditor)
		if err != nil {
			continue
		}
		list, err := src.List()
		if err != nil {
			continue
		}
		n := 0
		for _, e := range list.Notes {
			if e.Type != threadType || !slices.Contains(e.Tags, share.ThreadTag) {
				continue
			}
			if _, err := notes.MoveNoteKeepID(src, e.ID, dst, v.ID, threadsFolderName); err != nil {
				log.Printf("shared tag #%s: move thread %s: %v", share.ThreadTag, e.ID, err)
				continue
			}
			n++
		}
		if n > 0 {
			h.publishTreeFor(user, vaultID)
			moved += n
		}
	}
	if moved > 0 {
		h.publishTreeFor(user, v.ID)
	}
	return moved
}

// returnSharedThreads hands a share's notes back to its owner before the
// space goes: threads to their personal store, anything else into the
// owner's oldest private space (folder "#tag"). A note that can't be moved
// stops the deletion, so nothing is lost.
func (h *Handler) returnSharedThreads(share notes.Space) error {
	ownerID := spaceOwner(share)
	owner, err := h.Accounts.User(ownerID)
	if err != nil {
		return err
	}
	home, err := h.personalStore(ownerID, "home")
	if err != nil {
		return err
	}
	vaults, err := h.Registry.ListSpace(share.ID)
	if err != nil {
		return err
	}
	var other *notes.Store
	otherID := ""
	for _, v := range vaults {
		if v.Type == notes.VaultTypeCollections {
			continue
		}
		src, err := h.Registry.Store(v.ID)
		if err != nil {
			return err
		}
		list, err := src.List()
		if err != nil {
			return err
		}
		for _, e := range list.Notes {
			if e.Type == threadType {
				if _, err := notes.MoveNoteKeepID(src, e.ID, home, "home", threadsFolderName); err != nil {
					return err
				}
				continue
			}
			if other == nil {
				if otherID, other, err = h.ownersNotesVault(ownerID, share.ID); err != nil {
					return err
				}
			}
			if _, err := notes.MoveNoteKeepID(src, e.ID, other, otherID, "#"+share.ThreadTag+"/"+e.Path); err != nil {
				return err
			}
		}
	}
	h.publishTreeFor(&owner, "home")
	if otherID != "" {
		h.publishTreeFor(&owner, otherID)
	}
	return nil
}

// ownersNotesVault is the first notes vault of the user's oldest space
// they own that isn't a share (except skip).
func (h *Handler) ownersNotesVault(userID, skip string) (string, *notes.Store, error) {
	for _, s := range h.Spaces.ForUser(userID) {
		if s.ID == skip || s.ThreadTag != "" || s.Shared != nil {
			continue
		}
		if role, _ := s.RoleOf(userID); role != notes.SpaceOwner {
			continue
		}
		vaults, _ := h.Registry.ListSpace(s.ID)
		for _, v := range vaults {
			if v.Type != notes.VaultTypeCollections {
				store, err := h.Registry.Store(v.ID)
				return v.ID, store, err
			}
		}
	}
	return "", nil, errors.New("no space of your own to keep the share's notes in")
}

func (h *Handler) threadSharePayloadFor(s notes.Space, userID string) threadSharePayload {
	role, _ := s.RoleOf(userID)
	p := threadSharePayload{SpaceID: s.ID, Tag: s.ThreadTag, Role: role, Members: h.membersPayload(s)}
	if v, _, err := h.shareVault(s); err == nil {
		p.VaultID = v.ID
	}
	if u, err := h.Accounts.User(spaceOwner(s)); err == nil {
		p.Owner = u.DisplayName
	}
	return p
}

// listThreadShares answers GET /api/thread-shares: the shared tags the user
// is in.
func (h *Handler) listThreadShares(w http.ResponseWriter, r *http.Request) {
	user := currentUser(r)
	out := []threadSharePayload{}
	for _, s := range h.tagSpaces() {
		if _, ok := s.RoleOf(user.ID); ok {
			out = append(out, h.threadSharePayloadFor(s, user.ID))
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"shares": out})
}

// createThreadShare answers POST /api/thread-shares {tag, members}: shares
// #tag with the given accounts (as editors), reusing the caller's own
// share of that tag, and moves the caller's threads with the tag into it.
func (h *Handler) createThreadShare(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Tag     string   `json:"tag"`
		Members []string `json:"members"`
	}
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	tag := notes.NormalizeTag(in.Tag)
	if !shareTagRe.MatchString(tag) {
		writeError(w, http.StatusBadRequest, errors.New("a tag is letters, digits, - and _ (up to 50)"))
		return
	}
	user := currentUser(r)
	var share *notes.Space
	for _, s := range h.tagSpaces() {
		if s.ThreadTag == tag && spaceOwner(s) == user.ID {
			share = &s
			break
		}
	}
	if share == nil {
		s, err := h.Spaces.Create("#"+tag, "Hash", user.ID)
		if err != nil {
			h.writeRegistryError(w, err)
			return
		}
		if s, err = h.Spaces.SetThreadTag(s.ID, tag); err != nil {
			h.writeRegistryError(w, err)
			return
		}
		if _, err := h.Registry.Create("Threads", "MessagesSquare", s.ID); err != nil {
			h.writeRegistryError(w, err)
			return
		}
		share = &s
	}
	for _, id := range in.Members {
		if id == user.ID {
			continue
		}
		target, err := h.Accounts.User(id)
		if err != nil || target.Disabled {
			writeError(w, http.StatusBadRequest, fmt.Errorf("no active account %q", id))
			return
		}
		if role, ok := share.RoleOf(id); ok && role != notes.SpaceViewer {
			continue
		}
		s, err := h.Spaces.SetMember(share.ID, id, notes.SpaceEditor)
		if err != nil {
			h.writeSpaceError(w, err)
			return
		}
		share = &s
	}
	moved := h.sweepThreads(user, *share)
	h.publishSpaces(share.ID, memberIDs(*share))
	out := h.threadSharePayloadFor(*share, user.ID)
	out.Moved = moved
	writeJSON(w, http.StatusOK, out)
}
