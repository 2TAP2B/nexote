package api

// The MCP endpoint (POST /api/mcp): Model Context Protocol over Streamable
// HTTP, so coding agents (opencode, Claude Code, …) can read and write the
// user's notes — e.g. drop the results of a session into a vault or folder.
//
// Requests carry an API token (Settings › MCP; see accounts/apitokens.go
// and authenticate) and act as its user: every tool checks the vault role
// exactly like the web routes (viewer reads, editor writes). Only the
// classic handshake (initialize → tools/list → tools/call) is spoken,
// answered as plain JSON; there are no server-initiated messages, so GET
// (the optional event stream) is 405. Server mode only: the Android
// engine has no accounts to issue tokens for.

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"

	"nexote/accounts"
	"nexote/notes"
)

// mcpVersions are the protocol revisions spoken, newest first.
var mcpVersions = []string{"2025-11-25", "2025-06-18", "2025-03-26", "2024-11-05"}

const (
	mcpMaxBody   = 4 << 20
	mcpListLimit = 300
)

type apiTokenKey struct{}

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

// mcpEndpoint handles one HTTP request: a JSON-RPC message or a batch.
func (h *Handler) mcpEndpoint(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		writeError(w, http.StatusMethodNotAllowed, errors.New("this MCP server answers POST requests only (no event stream)"))
		return
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, mcpMaxBody))
	if err != nil {
		writeError(w, http.StatusRequestEntityTooLarge, err)
		return
	}
	data = bytes.TrimSpace(data)
	var reqs []rpcRequest
	batch := len(data) > 0 && data[0] == '['
	if batch {
		err = json.Unmarshal(data, &reqs)
	} else {
		var one rpcRequest
		err = json.Unmarshal(data, &one)
		reqs = []rpcRequest{one}
	}
	if err != nil || len(reqs) == 0 {
		writeJSON(w, http.StatusOK, rpcResponse{JSONRPC: "2.0", ID: json.RawMessage("null"), Error: &rpcError{-32700, "parse error"}})
		return
	}
	var out []rpcResponse
	for _, req := range reqs {
		if res, ok := h.mcpHandle(r, req); ok {
			out = append(out, res)
		}
	}
	switch {
	case len(out) == 0: // only notifications
		w.WriteHeader(http.StatusAccepted)
	case batch:
		writeJSON(w, http.StatusOK, out)
	default:
		writeJSON(w, http.StatusOK, out[0])
	}
}

// mcpHandle answers one message; ok is false for notifications.
func (h *Handler) mcpHandle(r *http.Request, req rpcRequest) (rpcResponse, bool) {
	if len(req.ID) == 0 || string(req.ID) == "null" {
		return rpcResponse{}, false
	}
	res := rpcResponse{JSONRPC: "2.0", ID: req.ID}
	switch req.Method {
	case "initialize":
		var p struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		_ = json.Unmarshal(req.Params, &p)
		version := mcpVersions[0]
		for _, v := range mcpVersions {
			if v == p.ProtocolVersion {
				version = v
			}
		}
		res.Result = map[string]any{
			"protocolVersion": version,
			"capabilities":    map[string]any{"tools": map[string]any{"listChanged": false}},
			"serverInfo":      map[string]any{"name": "nexote", "title": "Nexote", "version": "1"},
			"instructions": "Nexote is the user's markdown notes app. Notes live in vaults (grouped in spaces) and folders; " +
				"\"journal\" is the user's personal daily notes. Call list_vaults first to see where you may write. " +
				"Prefer creating a new note in the folder the user names; update existing notes only when asked, " +
				"and read a note before replacing its text.",
		}
	case "ping":
		res.Result = map[string]any{}
	case "tools/list":
		res.Result = map[string]any{"tools": mcpTools}
	case "tools/call":
		var p struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &p); err != nil {
			res.Error = &rpcError{-32602, "invalid params"}
			break
		}
		tool, ok := mcpToolFuncs[p.Name]
		if !ok {
			res.Error = &rpcError{-32602, "unknown tool: " + p.Name}
			break
		}
		args := p.Arguments
		if len(args) == 0 || string(args) == "null" {
			args = json.RawMessage("{}")
		}
		value, err := tool(h, r, args)
		if err != nil {
			res.Result = map[string]any{"content": []map[string]any{{"type": "text", "text": err.Error()}}, "isError": true}
			break
		}
		text, _ := json.MarshalIndent(value, "", "  ")
		res.Result = map[string]any{"content": []map[string]any{{"type": "text", "text": string(text)}}}
	default:
		res.Error = &rpcError{-32601, "method not found: " + req.Method}
	}
	return res, true
}

// --- Tools ---

type mcpToolFunc func(h *Handler, r *http.Request, args json.RawMessage) (any, error)

var mcpToolFuncs = map[string]mcpToolFunc{
	"list_vaults":   mcpListVaults,
	"list_notes":    mcpListNotes,
	"search_notes":  mcpSearchNotes,
	"read_note":     mcpReadNote,
	"create_note":   mcpCreateNote,
	"update_note":   mcpUpdateNote,
	"create_folder": mcpCreateFolder,
}

func schema(props map[string]any, required ...string) map[string]any {
	s := map[string]any{"type": "object", "properties": props, "additionalProperties": false}
	if len(required) > 0 {
		s["required"] = required
	}
	return s
}

func str(desc string) map[string]any { return map[string]any{"type": "string", "description": desc} }

const vaultDesc = `Vault id or name (from list_vaults), or "journal" for the user's personal daily notes.`

var mcpTools = []map[string]any{
	{
		"name":        "list_vaults",
		"title":       "List vaults",
		"description": "The vaults the user can see, with their space and whether you may write there.",
		"inputSchema": schema(map[string]any{}),
		"annotations": map[string]any{"readOnlyHint": true},
	},
	{
		"name":        "list_notes",
		"title":       "List notes and folders",
		"description": "Folders and notes of a vault, optionally only inside one folder (with its subfolders). Returns ids for read_note/update_note.",
		"inputSchema": schema(map[string]any{
			"vault":  str(vaultDesc),
			"folder": str(`Folder path like "Projects/Website"; empty = the whole vault.`),
		}, "vault"),
		"annotations": map[string]any{"readOnlyHint": true},
	},
	{
		"name":        "search_notes",
		"title":       "Search notes",
		"description": "Full-text search over note titles and content (case-insensitive substring), in one vault or all of them.",
		"inputSchema": schema(map[string]any{
			"query": str("Text to find."),
			"vault": str(vaultDesc + " Empty = every vault plus the journal."),
		}, "query"),
		"annotations": map[string]any{"readOnlyHint": true},
	},
	{
		"name":        "read_note",
		"title":       "Read a note",
		"description": "A note's markdown and metadata, by id, or by title (optionally within a folder).",
		"inputSchema": schema(map[string]any{
			"vault":  str(vaultDesc),
			"id":     str("Note id (preferred)."),
			"title":  str("Note title, when the id is unknown."),
			"folder": str("Folder of the note when looking it up by title."),
		}, "vault"),
		"annotations": map[string]any{"readOnlyHint": true},
	},
	{
		"name":  "create_note",
		"title": "Create a note",
		"description": "Creates a markdown note in a vault, in a folder (created when missing). The body is markdown; " +
			"a heading with the title is added at the top unless the body starts with a heading. Returns the note's id and link.",
		"inputSchema": schema(map[string]any{
			"vault":  str(vaultDesc),
			"title":  str("Note title (also its file name)."),
			"body":   str("Markdown content."),
			"folder": str(`Folder path like "Projects/Website"; empty = the vault's top level.`),
			"tags":   map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Tags without #."},
		}, "vault", "title", "body"),
	},
	{
		"name":  "update_note",
		"title": "Update a note",
		"description": "Changes a note: mode \"append\" adds content at the end (default), \"prepend\" right below the title heading, " +
			"\"replace\" swaps the whole body (its title heading is kept unless the new content starts with a heading). " +
			"Optionally renames it. Refused when someone changed the note since expectedUpdatedAt.",
		"inputSchema": schema(map[string]any{
			"vault":             str(vaultDesc),
			"id":                str("Note id."),
			"content":           str("Markdown to add, or the new body for replace."),
			"mode":              map[string]any{"type": "string", "enum": []string{"append", "prepend", "replace"}, "description": "Default append."},
			"title":             str("New title (optional)."),
			"expectedUpdatedAt": str("updatedAt from read_note; recommended for replace."),
		}, "vault", "id"),
	},
	{
		"name":        "create_folder",
		"title":       "Create a folder",
		"description": "Creates a folder (and missing parents) in a vault.",
		"inputSchema": schema(map[string]any{
			"vault": str(vaultDesc),
			"path":  str(`Folder path like "Projects/Website".`),
		}, "vault", "path"),
	},
}

// mcpVault is a vault resolved from a tool argument.
type mcpVault struct {
	ID, Name string
	Store    *notes.Store
}

// resolveVault finds the vault named by ref (id, name, or "journal") among
// those the user can see and opens its store with the needed role.
func (h *Handler) resolveVault(user *accounts.User, ref string, need notes.SpaceRole) (mcpVault, error) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return mcpVault{}, errors.New("vault is required (see list_vaults)")
	}
	if strings.EqualFold(ref, "journal") {
		s, err := h.personalStore(user.ID, "journal")
		return mcpVault{ID: "journal", Name: "Journal", Store: s}, err
	}
	vaults, _, err := h.accessibleVaults(user, "")
	if err != nil {
		return mcpVault{}, err
	}
	var match []notes.VaultMeta
	for _, v := range vaults {
		if v.ID == ref {
			match = []notes.VaultMeta{v}
			break
		}
		if strings.EqualFold(v.Name, ref) && v.Type != notes.VaultTypeCollections {
			match = append(match, v)
		}
	}
	switch len(match) {
	case 0:
		return mcpVault{}, fmt.Errorf("no vault %q (see list_vaults)", ref)
	case 1:
	default:
		ids := make([]string, len(match))
		for i, v := range match {
			ids[i] = v.ID
		}
		return mcpVault{}, fmt.Errorf("%d vaults are named %q; use one of the ids %s", len(match), ref, strings.Join(ids, ", "))
	}
	store, err := h.storeFor(user, match[0].ID, need)
	if err != nil {
		if isForbidden(err) {
			return mcpVault{}, fmt.Errorf("you can only read vault %q (viewer)", match[0].Name)
		}
		return mcpVault{}, fmt.Errorf("no vault %q (see list_vaults)", ref)
	}
	return mcpVault{ID: match[0].ID, Name: match[0].Name, Store: store}, nil
}

func decodeArgs(args json.RawMessage, dst any) error {
	dec := json.NewDecoder(bytes.NewReader(args))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return fmt.Errorf("invalid arguments: %v", err)
	}
	return nil
}

func (h *Handler) noteURL(vaultID, id string) string {
	if vaultID == "journal" {
		return h.origin.String() + "/journal/" + id
	}
	return h.origin.String() + "/note/" + vaultID + "/" + id
}

func cleanFolder(p string) string {
	return strings.Trim(strings.ReplaceAll(strings.TrimSpace(p), "\\", "/"), "/")
}

func mcpListVaults(h *Handler, r *http.Request, _ json.RawMessage) (any, error) {
	user := currentUser(r)
	vaults, roles, err := h.accessibleVaults(user, "")
	if err != nil {
		return nil, err
	}
	spaceNames := map[string]string{}
	for _, s := range h.Spaces.ForUser(user.ID) {
		spaceNames[s.ID] = s.Name
	}
	type item struct {
		ID       string `json:"id"`
		Name     string `json:"name"`
		Space    string `json:"space"`
		Role     string `json:"role"`
		CanWrite bool   `json:"canWrite"`
	}
	out := []item{}
	for _, v := range vaults {
		if v.Type == notes.VaultTypeCollections {
			continue
		}
		role := roles[v.SpaceID]
		out = append(out, item{v.ID, v.Name, spaceNames[v.SpaceID], string(role), role != notes.SpaceViewer})
	}
	out = append(out, item{"journal", "Journal", "personal", "owner", true})
	return map[string]any{"vaults": out}, nil
}

func mcpListNotes(h *Handler, r *http.Request, args json.RawMessage) (any, error) {
	var in struct{ Vault, Folder string }
	if err := decodeArgs(args, &in); err != nil {
		return nil, err
	}
	v, err := h.resolveVault(currentUser(r), in.Vault, notes.SpaceViewer)
	if err != nil {
		return nil, err
	}
	list, err := v.Store.List()
	if err != nil {
		return nil, err
	}
	folder := cleanFolder(in.Folder)
	inside := func(p string) bool { return folder == "" || p == folder || strings.HasPrefix(p, folder+"/") }
	folders := []string{}
	for _, f := range list.Folders {
		if f.Path != folder && inside(f.Path) {
			folders = append(folders, f.Path)
		}
	}
	sort.Strings(folders)
	type item struct {
		ID        string    `json:"id"`
		Title     string    `json:"title"`
		Folder    string    `json:"folder"`
		UpdatedAt time.Time `json:"updatedAt"`
		Tags      []string  `json:"tags,omitempty"`
	}
	items := []item{}
	for _, n := range list.Notes {
		if n.Collection == "" && inside(n.Path) {
			items = append(items, item{n.ID, n.Title, n.Path, n.UpdatedAt, n.Tags})
		}
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].Folder != items[j].Folder {
			return items[i].Folder < items[j].Folder
		}
		return strings.ToLower(items[i].Title) < strings.ToLower(items[j].Title)
	})
	res := map[string]any{"vault": v.Name, "folder": folder, "folders": folders}
	if len(items) > mcpListLimit {
		res["truncated"] = fmt.Sprintf("showing %d of %d notes; list a folder to see the rest", mcpListLimit, len(items))
		items = items[:mcpListLimit]
	}
	res["notes"] = items
	return res, nil
}

func mcpSearchNotes(h *Handler, r *http.Request, args json.RawMessage) (any, error) {
	var in struct{ Query, Vault string }
	if err := decodeArgs(args, &in); err != nil {
		return nil, err
	}
	if strings.TrimSpace(in.Query) == "" {
		return nil, errors.New("query is required")
	}
	user := currentUser(r)
	var targets []mcpVault
	if in.Vault != "" {
		v, err := h.resolveVault(user, in.Vault, notes.SpaceViewer)
		if err != nil {
			return nil, err
		}
		targets = []mcpVault{v}
	} else {
		vaults, _, err := h.accessibleVaults(user, "")
		if err != nil {
			return nil, err
		}
		for _, v := range vaults {
			if s, err := h.Registry.Store(v.ID); err == nil {
				targets = append(targets, mcpVault{ID: v.ID, Name: v.Name, Store: s})
			}
		}
		if s, err := h.personalStore(user.ID, "journal"); err == nil {
			targets = append(targets, mcpVault{ID: "journal", Name: "Journal", Store: s})
		}
	}
	type hit struct {
		notes.SearchEntry
		Vault   string `json:"vault"`
		VaultID string `json:"vaultId"`
	}
	hits := []hit{}
	for _, v := range targets {
		found, err := v.Store.Search(in.Query, 20)
		if err != nil {
			continue
		}
		for _, e := range found {
			hits = append(hits, hit{e, v.Name, v.ID})
		}
	}
	sort.SliceStable(hits, func(i, j int) bool {
		if hits[i].Match != hits[j].Match {
			return hits[i].Match == "title"
		}
		return hits[i].UpdatedAt.After(hits[j].UpdatedAt)
	})
	if len(hits) > 30 {
		hits = hits[:30]
	}
	return map[string]any{"results": hits}, nil
}

// findNote returns the note by id, or by title within an optional folder.
func findNote(v mcpVault, id, title, folder string) (notes.Document, error) {
	if id = strings.TrimSpace(id); id != "" {
		doc, err := v.Store.Get(id)
		if err != nil {
			return notes.Document{}, fmt.Errorf("no note %q in %s", id, v.Name)
		}
		return doc, nil
	}
	title = strings.TrimSpace(title)
	if title == "" {
		return notes.Document{}, errors.New("give the note's id (or its title)")
	}
	list, err := v.Store.List()
	if err != nil {
		return notes.Document{}, err
	}
	folder = cleanFolder(folder)
	var found []notes.Entry
	for _, n := range list.Notes {
		if strings.EqualFold(n.Title, title) && (folder == "" || n.Path == folder) {
			found = append(found, n)
		}
	}
	switch len(found) {
	case 0:
		return notes.Document{}, fmt.Errorf("no note titled %q in %s", title, v.Name)
	case 1:
		return v.Store.Get(found[0].ID)
	default:
		where := make([]string, len(found))
		for i, n := range found {
			where[i] = fmt.Sprintf("%s (folder %q)", n.ID, n.Path)
		}
		return notes.Document{}, fmt.Errorf("%d notes are titled %q; use an id: %s", len(found), title, strings.Join(where, ", "))
	}
}

func (h *Handler) notePayloadFor(v mcpVault, doc notes.Document, withBody bool) map[string]any {
	out := map[string]any{
		"id":        doc.Meta.ID,
		"title":     doc.Meta.Title,
		"vault":     v.Name,
		"vaultId":   v.ID,
		"folder":    doc.Meta.Path,
		"updatedAt": doc.Meta.UpdatedAt.Format(timeRFC3339Millis),
		"url":       h.noteURL(v.ID, doc.Meta.ID),
	}
	if len(doc.Meta.Tags) > 0 {
		out["tags"] = doc.Meta.Tags
	}
	if withBody {
		out["body"] = doc.Body
	}
	return out
}

func mcpReadNote(h *Handler, r *http.Request, args json.RawMessage) (any, error) {
	var in struct{ Vault, ID, Title, Folder string }
	if err := decodeArgs(args, &in); err != nil {
		return nil, err
	}
	v, err := h.resolveVault(currentUser(r), in.Vault, notes.SpaceViewer)
	if err != nil {
		return nil, err
	}
	doc, err := findNote(v, in.ID, in.Title, in.Folder)
	if err != nil {
		return nil, err
	}
	return h.notePayloadFor(v, doc, true), nil
}

// startsWithHeading reports whether markdown begins with an ATX heading.
func startsWithHeading(body string) bool {
	first, _, _ := strings.Cut(strings.TrimLeft(body, "\n"), "\n")
	return strings.HasPrefix(strings.TrimSpace(first), "#")
}

// splitTitleHeading splits a body into its leading heading line (if any)
// and the rest.
func splitTitleHeading(body string) (heading, rest string) {
	trimmed := strings.TrimLeft(body, "\n")
	if !startsWithHeading(trimmed) {
		return "", body
	}
	heading, rest, _ = strings.Cut(trimmed, "\n")
	return heading, strings.TrimLeft(rest, "\n")
}

func mcpCreateNote(h *Handler, r *http.Request, args json.RawMessage) (any, error) {
	var in struct {
		Vault, Title, Body, Folder string
		Tags                       []string
	}
	if err := decodeArgs(args, &in); err != nil {
		return nil, err
	}
	title := strings.TrimSpace(in.Title)
	if title == "" {
		return nil, errors.New("title is required")
	}
	v, err := h.resolveVault(currentUser(r), in.Vault, notes.SpaceEditor)
	if err != nil {
		return nil, err
	}
	body := strings.TrimRight(in.Body, "\n") + "\n"
	if !startsWithHeading(body) {
		body = "## " + title + "\n\n" + strings.TrimLeft(body, "\n")
	}
	doc, err := v.Store.Create(notes.CreateInput{Title: title, Path: cleanFolder(in.Folder), Body: body})
	if err != nil {
		return nil, err
	}
	for _, t := range in.Tags {
		if t = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(t), "#")); t != "" {
			if tagged, err := v.Store.AddTag(doc.Meta.ID, t); err == nil {
				doc = tagged
			}
		}
	}
	h.publishTree(r, v.ID)
	return h.notePayloadFor(v, doc, false), nil
}

func mcpUpdateNote(h *Handler, r *http.Request, args json.RawMessage) (any, error) {
	var in struct {
		Vault, ID, Content, Mode, Title, ExpectedUpdatedAt string
	}
	if err := decodeArgs(args, &in); err != nil {
		return nil, err
	}
	v, err := h.resolveVault(currentUser(r), in.Vault, notes.SpaceEditor)
	if err != nil {
		return nil, err
	}
	doc, err := findNote(v, in.ID, "", "")
	if err != nil {
		return nil, err
	}
	content := strings.TrimRight(in.Content, "\n")
	newTitle := strings.TrimSpace(in.Title)
	body := doc.Body
	switch in.Mode {
	case "", "append":
		if strings.TrimSpace(content) != "" {
			body = strings.TrimRight(body, "\n") + "\n\n" + content + "\n"
		}
	case "prepend":
		if strings.TrimSpace(content) != "" {
			heading, rest := splitTitleHeading(body)
			if heading != "" {
				body = heading + "\n\n" + content + "\n\n" + rest
			} else {
				body = content + "\n\n" + strings.TrimLeft(body, "\n")
			}
		}
	case "replace":
		if strings.TrimSpace(content) == "" {
			return nil, errors.New("replace needs content (to empty a note, use the app)")
		}
		if heading, _ := splitTitleHeading(body); heading != "" && !startsWithHeading(content) {
			body = heading + "\n\n" + strings.TrimLeft(content, "\n") + "\n"
		} else {
			body = content + "\n"
		}
	default:
		return nil, fmt.Errorf("mode must be append, prepend or replace, not %q", in.Mode)
	}
	// A renamed note's own title heading follows the new title.
	if newTitle != "" && newTitle != doc.Meta.Title {
		if heading, rest := splitTitleHeading(body); heading != "" &&
			strings.TrimSpace(strings.TrimLeft(heading, "#")) == doc.Meta.Title {
			level := heading[:len(heading)-len(strings.TrimLeft(heading, "#"))]
			body = level + " " + newTitle + "\n\n" + rest
		}
	}
	if body == doc.Body && newTitle == "" {
		return h.notePayloadFor(v, doc, false), nil
	}
	// Guard against an edit between our read and the write (or since the
	// caller's read): the note's version must still be the one seen.
	expected := in.ExpectedUpdatedAt
	if expected == "" {
		expected = doc.Meta.UpdatedAt.Format(timeRFC3339Millis)
	}
	updated, err := v.Store.Update(doc.Meta.ID, notes.UpdateInput{Title: newTitle, Body: body, ExpectedUpdatedAt: &expected})
	if errors.Is(err, notes.ErrConflict) {
		return nil, errors.New("the note was changed since you read it; read it again and retry")
	}
	if err != nil {
		return nil, err
	}
	h.publishNote(r, v.ID, doc.Meta.ID, updated.Meta.UpdatedAt)
	if listVisibleChange(doc.Meta, updated.Meta) {
		h.publishTree(r, v.ID)
	}
	return h.notePayloadFor(v, updated, false), nil
}

func mcpCreateFolder(h *Handler, r *http.Request, args json.RawMessage) (any, error) {
	var in struct{ Vault, Path string }
	if err := decodeArgs(args, &in); err != nil {
		return nil, err
	}
	path := cleanFolder(in.Path)
	if path == "" {
		return nil, errors.New("path is required")
	}
	v, err := h.resolveVault(currentUser(r), in.Vault, notes.SpaceEditor)
	if err != nil {
		return nil, err
	}
	if err := v.Store.CreateFolder(path); err != nil {
		return nil, err
	}
	h.publishTree(r, v.ID)
	return map[string]any{"vault": v.Name, "folder": path}, nil
}

// --- Token management (Settings › MCP; session only) ---

type apiTokenPayload struct {
	ID         string    `json:"id"`
	Name       string    `json:"name"`
	CreatedAt  time.Time `json:"createdAt"`
	LastUsedAt time.Time `json:"lastUsedAt,omitzero"`
}

func (h *Handler) listAPITokens(w http.ResponseWriter, r *http.Request) {
	tokens, err := h.Accounts.APITokens(currentUser(r).ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	out := make([]apiTokenPayload, 0, len(tokens))
	for _, t := range tokens {
		out = append(out, apiTokenPayload{t.ID, t.Name, t.CreatedAt, t.LastUsedAt})
	}
	writeJSON(w, http.StatusOK, map[string]any{"tokens": out})
}

// createAPIToken returns the new token, shown only this once.
func (h *Handler) createAPIToken(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name string `json:"name"`
	}
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	token, t, err := h.Accounts.CreateAPIToken(currentUser(r).ID, in.Name)
	if errors.Is(err, accounts.ErrTooManyTokens) {
		writeError(w, http.StatusConflict, err)
		return
	}
	if err != nil {
		writeAccountError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"token":  token,
		"record": apiTokenPayload{t.ID, t.Name, t.CreatedAt, t.LastUsedAt},
	})
}

func (h *Handler) deleteAPIToken(w http.ResponseWriter, r *http.Request) {
	if err := h.Accounts.DeleteAPIToken(currentUser(r).ID, r.PathValue("id")); err != nil {
		writeAccountError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
