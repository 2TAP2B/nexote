package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"nexote/accounts"
	"nexote/notes"
)

// mcpCall posts one JSON-RPC request with a bearer token and returns the
// decoded response.
func (e *testEnv) mcpCall(token, method string, params any) (*httptest.ResponseRecorder, rpcResponse) {
	e.t.Helper()
	body, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params})
	req := httptest.NewRequest("POST", "/api/mcp", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	e.routes.ServeHTTP(rec, req)
	var res rpcResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &res)
	return rec, res
}

// tool calls an MCP tool and returns its text and whether it was an error.
func (e *testEnv) tool(token, name string, args map[string]any) (string, bool) {
	e.t.Helper()
	rec, res := e.mcpCall(token, "tools/call", map[string]any{"name": name, "arguments": args})
	if rec.Code != http.StatusOK || res.Error != nil {
		e.t.Fatalf("%s: status %d, error %+v, body %s", name, rec.Code, res.Error, rec.Body.String())
	}
	var out struct {
		Content []struct{ Text string } `json:"content"`
		IsError bool                    `json:"isError"`
	}
	data, _ := json.Marshal(res.Result)
	_ = json.Unmarshal(data, &out)
	if len(out.Content) == 0 {
		e.t.Fatalf("%s: no content in %s", name, data)
	}
	return out.Content[0].Text, out.IsError
}

func (e *testEnv) apiToken(u accounts.User) string {
	e.t.Helper()
	token, _, err := e.h.Accounts.CreateAPIToken(u.ID, "test")
	if err != nil {
		e.t.Fatal(err)
	}
	return token
}

func mustJSON(v any) string {
	data, _ := json.Marshal(v)
	return string(data)
}

// An agent with a token creates, reads, finds and extends notes in the
// vault and folder it is told, through the MCP handshake opencode uses.
func TestMCPWritesNotesIntoAVaultFolder(t *testing.T) {
	e := newTestEnv(t)
	alice, _ := e.user("alice", accounts.RoleAdmin)
	e.space(alice, "Work")
	token := e.apiToken(alice)

	rec, res := e.mcpCall(token, "initialize", map[string]any{"protocolVersion": "2025-06-18", "capabilities": map[string]any{}, "clientInfo": map[string]any{"name": "test"}})
	if rec.Code != http.StatusOK || res.Error != nil || !strings.Contains(rec.Body.String(), `"protocolVersion":"2025-06-18"`) {
		t.Fatalf("initialize: %d %s", rec.Code, rec.Body.String())
	}
	// The initialized notification gets 202 and no body.
	req := httptest.NewRequest("POST", "/api/mcp", strings.NewReader(`{"jsonrpc":"2.0","method":"notifications/initialized"}`))
	req.Header.Set("Authorization", "Bearer "+token)
	nrec := httptest.NewRecorder()
	e.routes.ServeHTTP(nrec, req)
	if nrec.Code != http.StatusAccepted || nrec.Body.Len() != 0 {
		t.Fatalf("notification: %d %q", nrec.Code, nrec.Body.String())
	}
	if _, res := e.mcpCall(token, "tools/list", nil); !strings.Contains(mustJSON(res.Result), `"create_note"`) {
		t.Fatalf("tools/list: %s", mustJSON(res.Result))
	}
	// A newer client probing a newer revision gets "method not found" and
	// falls back to initialize.
	if _, res := e.mcpCall(token, "server/discover", nil); res.Error == nil || res.Error.Code != -32601 {
		t.Fatalf("server/discover: %+v", res)
	}

	text, isErr := e.tool(token, "create_note", map[string]any{
		"vault": "notes", "folder": "Sessions/Refactor", "title": "Result of the refactor",
		"body": "- moved the cache\n- added tests", "tags": []string{"#agent", "work"},
	})
	if isErr {
		t.Fatalf("create_note: %s", text)
	}
	var created struct{ ID, VaultID, Folder, URL string }
	_ = json.Unmarshal([]byte(text), &created)
	if created.ID == "" || created.Folder != "Sessions/Refactor" || !strings.Contains(created.URL, "/note/"+created.VaultID+"/"+created.ID) {
		t.Fatalf("created: %s", text)
	}

	text, _ = e.tool(token, "read_note", map[string]any{"vault": created.VaultID, "title": "result of the refactor"})
	if !strings.Contains(text, "## Result of the refactor\\n\\n- moved the cache") || !strings.Contains(text, `"agent"`) {
		t.Fatalf("read_note: %s", text)
	}

	if text, _ := e.tool(token, "list_notes", map[string]any{"vault": "Notes", "folder": "Sessions"}); !strings.Contains(text, created.ID) || !strings.Contains(text, "Sessions/Refactor") {
		t.Fatalf("list_notes: %s", text)
	}
	if text, _ := e.tool(token, "search_notes", map[string]any{"query": "moved the cache"}); !strings.Contains(text, created.ID) {
		t.Fatalf("search_notes: %s", text)
	}

	if text, isErr := e.tool(token, "update_note", map[string]any{"vault": created.VaultID, "id": created.ID, "content": "## Follow-up\nship it"}); isErr {
		t.Fatalf("update_note: %s", text)
	}
	store, _ := e.h.Registry.Store(created.VaultID)
	doc, _ := store.Get(created.ID)
	if !strings.HasSuffix(doc.Body, "- added tests\n\n## Follow-up\nship it\n") {
		t.Fatalf("appended body: %q", doc.Body)
	}

	// A stale expectedUpdatedAt is refused instead of overwriting.
	text, isErr = e.tool(token, "update_note", map[string]any{
		"vault": created.VaultID, "id": created.ID, "mode": "replace", "content": "x", "expectedUpdatedAt": "2001-01-01T00:00:00.000Z",
	})
	if !isErr || !strings.Contains(text, "changed since") {
		t.Fatalf("stale replace: %v %s", isErr, text)
	}
}

// Tokens reach only the MCP endpoint, sessions don't reach it, viewers
// can't write through it, and a revoked token stops at once.
func TestMCPTokensAreScoped(t *testing.T) {
	e := newTestEnv(t)
	alice, aliceSession := e.user("alice", accounts.RoleAdmin)
	bob, _ := e.user("bob", accounts.RoleMember)
	space, vault := e.space(alice, "Alice")
	if _, err := e.h.Spaces.SetMember(space.ID, bob.ID, notes.SpaceViewer); err != nil {
		t.Fatal(err)
	}
	bobToken := e.apiToken(bob)

	// The token is no session for the rest of the API…
	req := httptest.NewRequest("GET", "/api/vaults", nil)
	req.Header.Set("Authorization", "Bearer "+bobToken)
	rec := httptest.NewRecorder()
	e.routes.ServeHTTP(rec, req)
	e.expect(rec, http.StatusUnauthorized, "token on /api/vaults")
	// …and a session is no token for MCP.
	e.expect(e.do("POST", "/api/mcp", aliceSession, map[string]any{"jsonrpc": "2.0", "id": 1, "method": "ping"}), http.StatusUnauthorized, "session on /api/mcp")
	if rec, _ := e.mcpCall("nxt_wrong", "ping", nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("bad token: %d", rec.Code)
	}

	// A viewer reads but can't write.
	if text, isErr := e.tool(bobToken, "list_notes", map[string]any{"vault": vault}); isErr {
		t.Fatalf("viewer list: %s", text)
	}
	text, isErr := e.tool(bobToken, "create_note", map[string]any{"vault": vault, "title": "Nope", "body": "x"})
	if !isErr || !strings.Contains(text, "only read") {
		t.Fatalf("viewer create: %v %s", isErr, text)
	}
	// Vaults of spaces one isn't in don't exist.
	carol, _ := e.user("carol", accounts.RoleMember)
	if text, isErr := e.tool(e.apiToken(carol), "read_note", map[string]any{"vault": vault, "id": "x"}); !isErr || !strings.Contains(text, "no vault") {
		t.Fatalf("outsider: %v %s", isErr, text)
	}

	// Revoking works at once.
	tokens, _ := e.h.Accounts.APITokens(bob.ID)
	if err := e.h.Accounts.DeleteAPIToken(bob.ID, tokens[0].ID); err != nil {
		t.Fatal(err)
	}
	if rec, _ := e.mcpCall(bobToken, "ping", nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("revoked token: %d", rec.Code)
	}
}
