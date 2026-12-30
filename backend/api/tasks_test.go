package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"nexote/accounts"
)

func TestTaskRoutes(t *testing.T) {
	e := newTestEnv(t)
	_, tok := e.user("alice", accounts.RoleAdmin)

	rec := e.do("POST", "/api/tasks", tok, map[string]string{"date": "2027-01-04", "text": "Pay rent", "due": "2027-01-05", "repeat": "every month"})
	e.expect(rec, http.StatusOK, "create task")
	var daily Payload
	_ = json.Unmarshal(rec.Body.Bytes(), &daily)
	if daily.Title != "2027-01-04" || !strings.Contains(daily.Body, "- [ ] Pay rent [repeat:: every month] [due:: 2027-01-05]") {
		t.Fatalf("daily note = %s", rec.Body.String())
	}
	// A second task lands in the same day's note.
	e.expect(e.do("POST", "/api/tasks", tok, map[string]string{"date": "2027-01-04", "text": "Call Bob"}), http.StatusOK, "second task")
	e.expect(e.do("POST", "/api/tasks", tok, map[string]string{"date": "2027-01-04", "text": "Bad", "due": "tomorrow"}), http.StatusBadRequest, "bad due date")

	rec = e.do("GET", "/api/tasks", tok, nil)
	var list struct {
		Tasks []TaskPayload `json:"tasks"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &list)
	if len(list.Tasks) != 2 {
		t.Fatalf("tasks = %s", rec.Body.String())
	}
	rent := list.Tasks[0]
	if rent.VaultID != "journal" || rent.NoteID != daily.ID || rent.Text != "Pay rent" || rent.Due != "2027-01-05" || rent.Repeat != "every month" {
		t.Fatalf("rent = %+v", rent)
	}

	e.expect(e.do("PATCH", "/api/tasks", tok, map[string]any{"vaultId": "journal", "noteId": rent.NoteID, "line": rent.Line, "raw": rent.Raw,
		"text": "Pay rent", "due": "2027-01-05", "repeat": "every month", "priority": "high"}), http.StatusOK, "edit task")
	e.expect(e.do("PUT", "/api/tasks", tok, map[string]any{"vaultId": "journal", "noteId": rent.NoteID, "line": rent.Line, "raw": rent.Raw, "checked": true}),
		http.StatusConflict, "tick with the old text")

	rec = e.do("GET", "/api/tasks", tok, nil)
	_ = json.Unmarshal(rec.Body.Bytes(), &list)
	rent = list.Tasks[0]
	rec = e.do("PUT", "/api/tasks", tok, map[string]any{"vaultId": "journal", "noteId": rent.NoteID, "line": rent.Line, "raw": rent.Raw, "checked": true, "today": "2027-01-05"})
	e.expect(rec, http.StatusOK, "tick recurring task")
	var after Payload
	_ = json.Unmarshal(rec.Body.Bytes(), &after)
	if !strings.Contains(after.Body, "- [ ] Pay rent [priority:: high] [repeat:: every month] [due:: 2027-02-05]\n- [x] Pay rent [priority:: high] [repeat:: every month] [due:: 2027-01-05]") {
		t.Errorf("after tick = %s", after.Body)
	}
}
