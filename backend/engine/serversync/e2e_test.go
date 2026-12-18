package serversync

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"nexote/accounts"
	"nexote/api"
	"nexote/notes"
	"nexote/server"
)

// The end-to-end tests run two real handlers: a server account (served
// over HTTP to the sync client with a real device token) and a phone (a
// local-mode handler, as in the engine), synced by the real sync code.

// peer is one side, driven through its REST routes like a user would.
type peer struct {
	t       *testing.T
	h       *api.Handler
	routes  http.Handler
	user    string
	session string
}

func (p *peer) do(method, path string, body any) (int, []byte) {
	p.t.Helper()
	var r io.Reader
	if body != nil {
		data, _ := json.Marshal(body)
		r = bytes.NewReader(data)
	}
	req := httptest.NewRequest(method, path, r)
	if p.session != "" {
		req.AddCookie(&http.Cookie{Name: "nexote_session", Value: p.session})
	}
	rec := httptest.NewRecorder()
	p.routes.ServeHTTP(rec, req)
	return rec.Code, rec.Body.Bytes()
}

// call expects a 2xx answer and decodes it into out (nil: ignored).
func (p *peer) call(method, path string, body, out any) {
	p.t.Helper()
	status, data := p.do(method, path, body)
	if status < 200 || status > 299 {
		p.t.Fatalf("%s %s: %d %s", method, path, status, data)
	}
	if out != nil {
		if err := json.Unmarshal(data, out); err != nil {
			p.t.Fatalf("%s %s: %v", method, path, err)
		}
	}
}

func (p *peer) createNote(vault, title, folder, body string) string {
	p.t.Helper()
	var out struct {
		ID string `json:"id"`
	}
	p.call("POST", "/api/vaults/"+vault+"/notes", map[string]string{"title": title, "path": folder, "body": body}, &out)
	return out.ID
}

func (p *peer) updateNote(vault, id, title, body string) {
	p.t.Helper()
	p.call("PUT", "/api/vaults/"+vault+"/notes/"+id, map[string]string{"title": title, "body": body}, nil)
}

func (p *peer) deleteNote(vault, id string) {
	p.t.Helper()
	p.call("DELETE", "/api/vaults/"+vault+"/notes/"+id, nil, nil)
}

func (p *peer) manifest(scope string) api.SyncManifest {
	p.t.Helper()
	m, err := p.h.SyncManifest(p.user, scope)
	if err != nil {
		p.t.Fatalf("manifest %s: %v", scope, err)
	}
	return m
}

func (p *peer) note(scope, id string) (api.SyncNote, bool) {
	p.t.Helper()
	n, err := p.h.SyncGetNote(p.user, scope, id)
	if errors.Is(err, notes.ErrNotFound) {
		return api.SyncNote{}, false
	}
	if err != nil {
		p.t.Fatalf("note %s/%s: %v", scope, id, err)
	}
	return n, true
}

func (p *peer) structure() api.SyncStructure {
	p.t.Helper()
	s, err := p.h.SyncStructure(p.user)
	if err != nil {
		p.t.Fatal(err)
	}
	return s
}

// vault returns the first vault of the given type in the oldest space.
func (p *peer) vault(vaultType string) string {
	p.t.Helper()
	s := p.structure()
	for _, v := range s.Vaults {
		if v.SpaceID == s.Spaces[0].ID && v.Type == vaultType {
			return v.ID
		}
	}
	p.t.Fatalf("no vault of type %q", vaultType)
	return ""
}

// notesTitled returns the ids of the notes with the title in a scope.
func (p *peer) notesTitled(scope, title string) []string {
	var ids []string
	for id, info := range p.manifest(scope).Notes {
		if info.Title == title {
			ids = append(ids, id)
		}
	}
	return ids
}

type world struct {
	t          *testing.T
	server     *peer
	phone      *peer
	srv        *httptest.Server
	front      *front
	svc        *Service
	host       *MemoryHost
	serverHome string
	phoneHome  string
}

// front serves the server's routes to the phone; a test may put a filter
// in front of them (an older server, an outage).
type front struct {
	next   http.Handler
	mu     sync.Mutex
	filter func(w http.ResponseWriter, r *http.Request) bool // true: answered
}

func (f *front) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	filter := f.filter
	f.mu.Unlock()
	if filter != nil && filter(w, r) {
		return
	}
	f.next.ServeHTTP(w, r)
}

func (f *front) set(filter func(w http.ResponseWriter, r *http.Request) bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.filter = filter
}

func newWorld(t *testing.T) *world {
	t.Helper()
	serverOrigin, _ := url.Parse("http://127.0.0.1")
	serverHome := t.TempDir()
	sh, err := server.Open(serverHome, serverOrigin, server.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(sh.Close)
	u, err := accounts.NewUser("alice", "Alice", accounts.RoleAdmin)
	if err != nil {
		t.Fatal(err)
	}
	if u, err = sh.Accounts.CreateUser(u); err != nil {
		t.Fatal(err)
	}
	// As at a server's first-admin setup: the legacy Default and
	// Collections vaults become the admin's "Personal" space.
	if err := sh.AdoptLegacyData(); err != nil {
		t.Fatal(err)
	}
	session, _, err := sh.Accounts.CreateSession(u.ID, "test")
	if err != nil {
		t.Fatal(err)
	}
	fr := &front{next: sh.Routes()}
	srv := httptest.NewServer(fr)
	t.Cleanup(srv.Close)

	phoneHome := t.TempDir()
	phoneOrigin, _ := url.Parse("http://127.0.0.1:1")
	ph, err := server.Open(phoneHome, phoneOrigin, server.Options{Local: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(ph.Close)

	host := NewMemoryHost("Test phone")
	host.SetStateDir(t.TempDir())
	svc := New(host, "")
	code, _, err := sh.Accounts.CreatePairing(u.ID, accounts.PairingTTL)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.pair(context.Background(), pairInput{Server: srv.URL, Code: code}); err != nil {
		t.Fatal(err)
	}
	// The scheduler's goroutine isn't started: the tests run each sync
	// themselves.
	svc.sched.local, svc.sched.localUser, svc.sched.folder, svc.sched.home = ph, ph.LocalUserID(), "folder-id", phoneHome
	return &world{
		t:          t,
		server:     &peer{t: t, h: sh, routes: sh.Routes(), user: u.ID, session: session},
		phone:      &peer{t: t, h: ph, routes: ph.Routes(), user: ph.LocalUserID()},
		srv:        srv,
		front:      fr,
		svc:        svc,
		host:       host,
		serverHome: serverHome,
		phoneHome:  phoneHome,
	}
}

// sync runs one sync that must go through cleanly and returns the offline
// copies it made.
func (w *world) sync() int {
	w.t.Helper()
	r := w.syncRun()
	if r.skipped != 0 {
		w.t.Errorf("sync left %d items for the next run", r.skipped)
	}
	if len(r.problems) != 0 {
		w.t.Errorf("sync problems: %v", r.problems)
	}
	return r.conflicts
}

// syncRun runs one sync and returns it for inspection.
func (w *world) syncRun() *run {
	w.t.Helper()
	c, err := w.svc.current()
	if err != nil || c == nil {
		w.t.Fatalf("not paired: %v", err)
	}
	r, err := w.svc.syncOnce(context.Background(), c)
	if err != nil {
		w.t.Fatalf("sync: %v", err)
	}
	return r
}

// expectInSync checks both sides hold the same notes (ids and content),
// attachments and folders in every scope, and the same structure.
func (w *world) expectInSync() {
	w.t.Helper()
	ls, rs := w.phone.structure(), w.server.structure()
	if !sameJSON(spaceSet(ls), spaceSet(rs)) || !sameJSON(vaultSet(ls), vaultSet(rs)) {
		w.t.Fatalf("structures differ:\nphone  %s %s\nserver %s %s", js(spaceSet(ls)), js(vaultSet(ls)), js(spaceSet(rs)), js(vaultSet(rs)))
	}
	scopes := []string{"journal", "home"}
	for _, v := range rs.Vaults {
		scopes = append(scopes, v.ID)
	}
	for _, scope := range scopes {
		lm, rm := w.phone.manifest(scope), w.server.manifest(scope)
		if !sameJSON(lm.Notes, rm.Notes) {
			w.t.Errorf("scope %s: notes differ:\nphone  %s\nserver %s", scope, js(lm.Notes), js(rm.Notes))
		}
		if !sameJSON(lm.Attachments, rm.Attachments) {
			w.t.Errorf("scope %s: attachments differ: phone %v server %v", scope, lm.Attachments, rm.Attachments)
		}
		if !sameJSON(lm.Folders, rm.Folders) {
			w.t.Errorf("scope %s: folders differ: phone %v server %v", scope, lm.Folders, rm.Folders)
		}
	}
}

func js(v any) string {
	data, _ := json.Marshal(v)
	return string(data)
}

func sameJSON(a, b any) bool { return js(a) == js(b) }

// spaceSet and vaultSet are what must agree (creation times and the order
// in each registry are each side's own).
func spaceSet(s api.SyncStructure) map[string]string {
	m := map[string]string{}
	for _, sp := range s.Spaces {
		m[sp.ID] = sp.Name + "|" + sp.Icon
	}
	return m
}

func vaultSet(s api.SyncStructure) map[string]api.SyncVault {
	m := map[string]api.SyncVault{}
	for _, v := range s.Vaults {
		m[v.ID] = v
	}
	return m
}

// syncWrites counts the changes a sync publishes on both sides.
func (w *world) syncWrites(run func()) int {
	w.t.Helper()
	count := 0
	for _, p := range []*peer{w.phone, w.server} {
		events, cancel := p.h.SubscribeEvents(p.user)
		defer cancel()
		defer func() {
			for {
				select {
				case ev := <-events:
					if ev.FromSync {
						count++
					}
				default:
					return
				}
			}
		}()
	}
	run()
	return count
}

var pngBytes = []byte("\x89PNG\r\n\x1a\nfake image data")

func TestFirstSyncFillsAnEmptyPhone(t *testing.T) {
	w := newWorld(t)
	sv := w.server.vault("")
	id := w.server.createNote(sv, "Groceries", "Lists", "## Groceries\n\n- milk #shopping\n")
	store, err := w.server.h.Registry.Store(sv)
	if err != nil {
		t.Fatal(err)
	}
	img, err := store.SaveImage(id, "png", sv, pngBytes)
	if err != nil {
		t.Fatal(err)
	}
	w.server.updateNote(sv, id, "Groceries", "## Groceries\n\n- milk #shopping\n\n![]("+img.URL+")\n")
	memo := w.server.createNote("home", "Ideas", "", "an idea\n")
	before, _ := w.server.note(sv, id)

	w.sync()

	if got := w.phone.vault(""); got != sv {
		t.Fatalf("phone's first vault is %s, want the server's %s", got, sv)
	}
	if w.phone.structure().Spaces[0].ID != w.server.structure().Spaces[0].ID {
		t.Fatal("phone's space wasn't aligned to the server's")
	}
	got, ok := w.phone.note(sv, id)
	if !ok || got.Body != before.Body || !got.Meta.UpdatedAt.Equal(before.Meta.UpdatedAt) || !got.Meta.CreatedAt.Equal(before.Meta.CreatedAt) || got.Meta.Path != "Lists" {
		t.Fatalf("phone's copy %+v, want the server's %+v", got, before)
	}
	if _, ok := w.phone.note("home", memo); !ok {
		t.Error("the home store's note didn't arrive")
	}
	w.expectInSync()
}

func TestFirstSyncMovesPhoneDataToTheAccount(t *testing.T) {
	w := newWorld(t)
	pv := w.phone.vault("")
	sv := w.server.vault("")
	id := w.phone.createNote(pv, "Trip", "", "## Trip\n")
	store, err := w.phone.h.Registry.Store(pv)
	if err != nil {
		t.Fatal(err)
	}
	img, err := store.SaveImage(id, "png", pv, pngBytes)
	if err != nil {
		t.Fatal(err)
	}
	w.phone.updateNote(pv, id, "Trip", "## Trip\n\n![]("+img.URL+")\n")
	if !strings.Contains(img.URL, "/api/vaults/"+pv+"/") {
		t.Fatalf("image URL %s", img.URL)
	}

	w.sync()

	if got := w.phone.vault(""); got != sv {
		t.Fatalf("phone vault %s, want re-keyed to %s", got, sv)
	}
	want := "/api/vaults/" + sv + "/images/" + img.Name
	for name, p := range map[string]*peer{"phone": w.phone, "server": w.server} {
		n, ok := p.note(sv, id)
		if !ok {
			t.Fatalf("%s: note missing", name)
		}
		if !strings.Contains(n.Body, want) || strings.Contains(n.Body, pv) {
			t.Errorf("%s: body %q, want the image URL rewritten to %s", name, n.Body, want)
		}
	}
	if data, err := w.server.h.SyncReadAttachment(w.server.user, sv, img.Name); err != nil || !bytes.Equal(data, pngBytes) {
		t.Errorf("image on the server: %q, %v", data, err)
	}
	if code, _ := w.server.do("GET", "/api/vaults/"+sv+"/images/"+img.Name, nil); code != http.StatusOK {
		t.Errorf("the rewritten image URL answers %d on the server", code)
	}
	devices, _ := w.server.h.Accounts.Devices(w.server.user)
	if len(devices) != 1 || devices[0].LastSyncAt.IsZero() {
		t.Errorf("device lastSyncAt not recorded: %+v", devices)
	}
	w.expectInSync()
}

func TestEditsAndDeletesTravelBothWays(t *testing.T) {
	w := newWorld(t)
	w.sync()
	v := w.server.vault("")
	a := w.phone.createNote(v, "From phone", "", "phone text\n")
	b := w.server.createNote(v, "From server", "", "server text\n")
	c := w.server.createNote(v, "Doomed on phone", "", "x\n")
	d := w.phone.createNote(v, "Doomed on server", "", "y\n")
	w.sync()
	w.expectInSync()

	w.phone.updateNote(v, b, "From server", "edited on the phone\n")
	w.server.updateNote(v, a, "From phone", "edited on the server\n")
	w.phone.deleteNote(v, c)
	w.server.deleteNote(v, d)
	if conflicts := w.sync(); conflicts != 0 {
		t.Errorf("%d offline copies, want none", conflicts)
	}
	if n, _ := w.server.note(v, b); n.Body != "edited on the phone\n" {
		t.Errorf("server's b: %q", n.Body)
	}
	if n, _ := w.phone.note(v, a); n.Body != "edited on the server\n" {
		t.Errorf("phone's a: %q", n.Body)
	}
	if _, ok := w.server.note(v, c); ok {
		t.Error("c still on the server")
	}
	if _, ok := w.phone.note(v, d); ok {
		t.Error("d still on the phone")
	}
	w.expectInSync()
}

func TestDeleteVersusEditKeepsTheEdit(t *testing.T) {
	w := newWorld(t)
	v := w.server.vault("")
	x := w.server.createNote(v, "X", "", "x\n")
	y := w.server.createNote(v, "Y", "", "y\n")
	w.sync()
	w.phone.deleteNote(v, x)
	w.server.updateNote(v, x, "X", "x edited on the server\n")
	w.server.deleteNote(v, y)
	w.phone.updateNote(v, y, "Y", "y edited on the phone\n")
	w.sync()
	if n, ok := w.phone.note(v, x); !ok || n.Body != "x edited on the server\n" {
		t.Errorf("x on the phone: %v %q", ok, n.Body)
	}
	if n, ok := w.server.note(v, y); !ok || n.Body != "y edited on the phone\n" {
		t.Errorf("y on the server: %v %q", ok, n.Body)
	}
	w.expectInSync()
}

func TestEditVersusEditMakesAnOfflineCopy(t *testing.T) {
	w := newWorld(t)
	v := w.server.vault("")
	id := w.server.createNote(v, "Plan", "Work", "v1\n")
	w.sync()
	w.server.updateNote(v, id, "Plan", "server's v2\n")
	w.phone.updateNote(v, id, "Plan", "phone's v2\n")
	if conflicts := w.sync(); conflicts != 1 {
		t.Errorf("%d offline copies, want 1", conflicts)
	}
	for name, p := range map[string]*peer{"phone": w.phone, "server": w.server} {
		if n, _ := p.note(v, id); n.Body != "server's v2\n" {
			t.Errorf("%s keeps %q, want the server's version", name, n.Body)
		}
		copies := p.notesTitled(v, "Plan (offline copy)")
		if len(copies) != 1 {
			t.Fatalf("%s: %d offline copies", name, len(copies))
		}
		if n, _ := p.note(v, copies[0]); n.Body != "phone's v2\n" || n.Meta.Path != "Work" {
			t.Errorf("%s: offline copy %q in %q", name, n.Body, n.Meta.Path)
		}
	}
	w.expectInSync()
}

func TestNotepadsMergeIntoTheServersNote(t *testing.T) {
	w := newWorld(t)
	srvPad := w.server.createNote("home", "Notepad", "", "### 2026-11-20\n- 09:00 server memo\n")
	phonePad := w.phone.createNote("home", "Notepad", "", "### 2026-11-20\n- 08:00 phone memo\n\n### 2026-11-21\n- 10:00 later\n")
	w.sync()
	for name, p := range map[string]*peer{"phone": w.phone, "server": w.server} {
		ids := p.notesTitled("home", "Notepad")
		if len(ids) != 1 || ids[0] != srvPad {
			t.Fatalf("%s: Notepads %v, want only the server's %s", name, ids, srvPad)
		}
		n, _ := p.note("home", srvPad)
		want := "### 2026-11-20\n- 08:00 phone memo\n- 09:00 server memo\n\n### 2026-11-21\n- 10:00 later\n"
		if n.Body != want {
			t.Errorf("%s: Notepad\n%q\nwant\n%q", name, n.Body, want)
		}
	}
	if _, ok := w.phone.note("home", phonePad); ok {
		t.Error("the phone's own Notepad id survived")
	}
	w.expectInSync()
}

func TestDailyNotesOfOneDateMerge(t *testing.T) {
	w := newWorld(t)
	var srvDay, phoneDay struct {
		ID string `json:"id"`
	}
	w.server.call("GET", "/api/journal/daily?date=2026-11-20", nil, &srvDay)
	w.phone.call("GET", "/api/journal/daily?date=2026-11-20", nil, &phoneDay)
	if srvDay.ID == phoneDay.ID {
		t.Fatal("both sides made the same id")
	}
	w.server.call("PUT", "/api/journal/notes/"+srvDay.ID, map[string]string{"title": "2026-11-20", "body": "## 2026-11-20\n\nmorning on the laptop\n"}, nil)
	w.phone.call("PUT", "/api/journal/notes/"+phoneDay.ID, map[string]string{"title": "2026-11-20", "body": "## 2026-11-20\n\nevening on the phone\n"}, nil)
	w.sync()
	for name, p := range map[string]*peer{"phone": w.phone, "server": w.server} {
		ids := p.notesTitled("journal", "2026-11-20")
		if len(ids) != 1 || ids[0] != srvDay.ID {
			t.Fatalf("%s: daily notes %v, want only %s", name, ids, srvDay.ID)
		}
		n, _ := p.note("journal", srvDay.ID)
		if want := "## 2026-11-20\n\nmorning on the laptop\n\nevening on the phone\n"; n.Body != want {
			t.Errorf("%s: %q, want %q", name, n.Body, want)
		}
	}
	w.expectInSync()
}

// Two daily notes of one date that both sides already hold (an old race)
// are merged at each side's start — the same way, so the next sync finds
// the two copies equal: one note left everywhere, no offline copies. A side
// that hasn't merged yet just takes the other's result.
func TestDuplicateDailiesMergedOnBothSidesStayInStep(t *testing.T) {
	for _, both := range []bool{true, false} {
		w := newWorld(t)
		srv, err := w.server.h.PersonalStore(w.server.user, "journal")
		if err != nil {
			t.Fatal(err)
		}
		t0 := time.Date(2026, 12, 17, 7, 0, 0, 0, time.UTC)
		for i, id := range []string{"dailyAAAAAAAAAAA", "dailyBBBBBBBBBBB"} {
			created := t0.Add(time.Duration(i) * time.Hour)
			doc := notes.Document{
				Meta: notes.Meta{ID: id, Title: "2026-12-17", Path: notes.JournalFolder, CreatedAt: created, UpdatedAt: created},
				Body: "## 2026-12-17\n\nentry " + string(rune('0'+i)) + "\n",
			}
			if err := srv.Import(doc, nil); err != nil {
				t.Fatal(err)
			}
		}
		w.sync()
		if ids := w.phone.notesTitled("journal", "2026-12-17"); len(ids) != 2 {
			t.Fatalf("phone holds %v before the merge", ids)
		}
		sides := []*peer{w.server}
		if both {
			sides = append(sides, w.phone)
		}
		for _, p := range sides {
			s, err := p.h.PersonalStore(p.user, "journal")
			if err != nil {
				t.Fatal(err)
			}
			if n, err := s.MergeDuplicateDailies(); err != nil || n != 1 {
				t.Fatalf("merge: %d (%v)", n, err)
			}
		}
		if copies := w.sync(); copies != 0 {
			t.Errorf("both=%v: the sync made %d offline copies", both, copies)
		}
		for name, p := range map[string]*peer{"phone": w.phone, "server": w.server} {
			ids := p.notesTitled("journal", "2026-12-17")
			if len(ids) != 1 || ids[0] != "dailyAAAAAAAAAAA" {
				t.Fatalf("both=%v %s: daily notes %v", both, name, ids)
			}
			n, _ := p.note("journal", ids[0])
			if want := "## 2026-12-17\n\nentry 0\n\nentry 1\n"; n.Body != want {
				t.Errorf("both=%v %s: %q", both, name, n.Body)
			}
		}
		w.expectInSync()
	}
}

func TestVaultsAndSpacesTravelBothWays(t *testing.T) {
	w := newWorld(t)
	w.sync()
	space := w.server.structure().Spaces[0].ID
	var pv, sp struct {
		ID string `json:"id"`
	}
	w.phone.call("POST", "/api/vaults", map[string]string{"name": "Recipes", "spaceId": space}, &pv)
	w.server.call("POST", "/api/spaces", map[string]string{"name": "Work"}, &sp)
	w.sync()
	w.expectInSync()
	if _, err := w.server.h.Registry.Get(pv.ID); err != nil {
		t.Errorf("phone's vault not on the server with its id: %v", err)
	}
	found := false
	for _, s := range w.phone.structure().Spaces {
		found = found || (s.ID == sp.ID && s.Name == "Work")
	}
	if !found {
		t.Error("server's space not on the phone")
	}
	note := w.server.createNote(pv.ID, "Soup", "", "hot\n")

	w.phone.call("PUT", "/api/vaults/"+pv.ID, map[string]string{"name": "Cooking"}, nil)
	w.sync()
	if v, _ := w.server.h.Registry.Get(pv.ID); v.Name != "Cooking" {
		t.Errorf("rename didn't reach the server: %q", v.Name)
	}
	if _, ok := w.phone.note(pv.ID, note); !ok {
		t.Error("note in the new vault didn't reach the phone")
	}
	w.expectInSync()

	// A vault deleted on the phone goes on the server (nothing changed in
	// it there).
	w.phone.call("DELETE", "/api/vaults/"+pv.ID, nil, nil)
	w.sync()
	if _, err := w.server.h.Registry.Get(pv.ID); err == nil {
		t.Error("vault deleted on the phone is still on the server")
	}
	w.expectInSync()

	// One deleted on the server while the phone wrote in it comes back
	// there, with the phone's note.
	var kept struct {
		ID string `json:"id"`
	}
	w.server.call("POST", "/api/vaults", map[string]string{"name": "Drafts", "spaceId": space}, &kept)
	w.sync()
	draft := w.phone.createNote(kept.ID, "Draft", "", "written offline\n")
	w.server.call("DELETE", "/api/vaults/"+kept.ID, nil, nil)
	w.sync()
	if n, ok := w.server.note(kept.ID, draft); !ok || n.Body != "written offline\n" {
		t.Errorf("vault with the phone's changes wasn't recreated on the server: %v %q", ok, n.Body)
	}
	w.expectInSync()

	// A space made on the phone reaches the server with its id.
	var ps struct {
		ID string `json:"id"`
	}
	w.phone.call("POST", "/api/spaces", map[string]string{"name": "Family"}, &ps)
	w.sync()
	if s, err := w.server.h.Spaces.Get(ps.ID); err != nil || s.Name != "Family" {
		t.Errorf("phone's space on the server: %+v %v", s, err)
	}
	w.expectInSync()
}

// --- spaces shared with the account ---

// addUser adds another server account with a session, driven through the
// server's routes like the paired user.
func (w *world) addUser(name, display string) *peer {
	w.t.Helper()
	u, err := accounts.NewUser(name, display, accounts.RoleMember)
	if err != nil {
		w.t.Fatal(err)
	}
	if u, err = w.server.h.Accounts.CreateUser(u); err != nil {
		w.t.Fatal(err)
	}
	session, _, err := w.server.h.Accounts.CreateSession(u.ID, "test")
	if err != nil {
		w.t.Fatal(err)
	}
	return &peer{t: w.t, h: w.server.h, routes: w.server.routes, user: u.ID, session: session}
}

// share has owner create a space and share it with the paired user in
// role; it returns the space and its notes vault.
func (w *world) share(owner *peer, name string, role notes.SpaceRole) (string, string) {
	w.t.Helper()
	var sp struct {
		ID string `json:"id"`
	}
	owner.call("POST", "/api/spaces", map[string]string{"name": name}, &sp)
	w.setRole(owner, sp.ID, role)
	vaults, err := w.server.h.Registry.ListSpace(sp.ID)
	if err != nil {
		w.t.Fatal(err)
	}
	for _, v := range vaults {
		if v.Type == "" {
			return sp.ID, v.ID
		}
	}
	w.t.Fatal("the shared space has no notes vault")
	return "", ""
}

func (w *world) setRole(owner *peer, space string, role notes.SpaceRole) {
	w.t.Helper()
	owner.call("PUT", "/api/spaces/"+space+"/members/"+w.server.user, map[string]string{"role": string(role)}, nil)
}

// remote is the server's sync API with the phone's token.
func (w *world) remote() remoteSide {
	w.t.Helper()
	c, err := w.svc.current()
	if err != nil || c == nil {
		w.t.Fatalf("not paired: %v", err)
	}
	server, err := ParseServer(c.Server)
	if err != nil {
		w.t.Fatal(err)
	}
	return remoteSide{s: w.svc, server: server, token: c.Token}
}

// phoneRoles returns the role the phone's own API reports for a space and
// a vault ("" when it doesn't list them) and the space's member count.
func (w *world) phoneRoles(space, vault string) (spaceRole, vaultRole string, members int) {
	w.t.Helper()
	var spaces struct {
		Spaces []struct {
			ID          string `json:"id"`
			Role        string `json:"role"`
			MemberCount int    `json:"memberCount"`
		} `json:"spaces"`
	}
	w.phone.call("GET", "/api/spaces", nil, &spaces)
	for _, s := range spaces.Spaces {
		if s.ID == space {
			spaceRole, members = s.Role, s.MemberCount
		}
	}
	var vaults struct {
		Vaults []struct {
			ID   string `json:"id"`
			Role string `json:"role"`
		} `json:"vaults"`
	}
	w.phone.call("GET", "/api/vaults", nil, &vaults)
	for _, v := range vaults.Vaults {
		if v.ID == vault {
			vaultRole = v.Role
		}
	}
	return spaceRole, vaultRole, members
}

// keptCopies returns the notes in the user's own first vault titled
// "<title> (offline copy)", checking they sit in the shared space's folder.
func (w *world) keptCopies(p *peer, spaceName, title string) []api.SyncNote {
	w.t.Helper()
	own := w.server.vault("")
	var out []api.SyncNote
	for _, id := range p.notesTitled(own, title+" (offline copy)") {
		n, _ := p.note(own, id)
		if !strings.HasPrefix(n.Meta.Path, spaceName+" (offline copies)") {
			w.t.Errorf("offline copy %q in folder %q", n.Meta.Title, n.Meta.Path)
		}
		out = append(out, n)
	}
	return out
}

func TestSpacesOutsideTheAccountStayOnTheServer(t *testing.T) {
	w := newWorld(t)
	bob := w.addUser("bob", "Bob")
	var sp struct {
		ID string `json:"id"`
	}
	bob.call("POST", "/api/spaces", map[string]string{"name": "Bob's private"}, &sp)
	vaults, _ := w.server.h.Registry.ListSpace(sp.ID)
	if _, err := w.remote().Manifest(context.Background(), vaults[0].ID); !errors.Is(err, notes.ErrNotFound) {
		t.Errorf("manifest of a vault in someone else's space: %v, want not found", err)
	}
	s, err := w.remote().Structure(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(js(s), sp.ID) {
		t.Error("the structure lists a space the user isn't a member of")
	}
	w.sync()
	if _, err := w.phone.h.Spaces.Get(sp.ID); err == nil {
		t.Error("someone else's space reached the phone")
	}
	w.expectInSync()
}

func TestSharedSpaceAsEditorSyncsBothWays(t *testing.T) {
	w := newWorld(t)
	bob := w.addUser("bob", "Bob")
	space, sv := w.share(bob, "Bob's", notes.SpaceEditor)
	plan := bob.createNote(sv, "Plan", "Work", "v1\n")
	w.sync()

	if n, ok := w.phone.note(sv, plan); !ok || n.Body != "v1\n" || n.Meta.Path != "Work" {
		t.Fatalf("the shared note on the phone: %v %+v", ok, n)
	}
	if sr, vr, members := w.phoneRoles(space, sv); sr != "editor" || vr != "editor" || members != 2 {
		t.Errorf("phone reports space role %q, vault role %q, %d members; want editor, editor, 2", sr, vr, members)
	}
	var shared api.SyncSpace
	for _, s := range w.phone.structure().Spaces {
		if s.ID == space {
			shared = s
		}
	}
	if shared.Owner != "Bob" || shared.Name != "Bob's" {
		t.Errorf("the phone's copy: %+v", shared)
	}
	if got := w.phone.vault(""); got != w.server.vault("") {
		t.Errorf("the phone's own first vault is %s, want %s", got, w.server.vault(""))
	}
	w.expectInSync()

	// Notes travel both ways.
	w.phone.updateNote(sv, plan, "Plan", "v2 from the phone\n")
	idea := w.phone.createNote(sv, "Idea", "", "written on the phone\n")
	w.sync()
	if n, _ := w.server.note(sv, plan); n.Body != "v2 from the phone\n" {
		t.Errorf("the phone's edit on the server: %q", n.Body)
	}
	if _, ok := bob.note(sv, idea); !ok {
		t.Error("the phone's new note didn't reach the shared space")
	}
	bob.updateNote(sv, plan, "Plan", "v3 from Bob\n")
	w.sync()
	if n, _ := w.phone.note(sv, plan); n.Body != "v3 from Bob\n" {
		t.Errorf("Bob's edit on the phone: %q", n.Body)
	}
	w.expectInSync()

	// Both changed: the server's version stays, the phone's becomes an
	// offline copy in the shared space, like in the user's own.
	bob.updateNote(sv, plan, "Plan", "Bob's v4\n")
	w.phone.updateNote(sv, plan, "Plan", "phone's v4\n")
	if conflicts := w.sync(); conflicts != 1 {
		t.Errorf("%d offline copies, want 1", conflicts)
	}
	for name, p := range map[string]*peer{"phone": w.phone, "server": w.server} {
		if n, _ := p.note(sv, plan); n.Body != "Bob's v4\n" {
			t.Errorf("%s keeps %q, want Bob's version", name, n.Body)
		}
		if copies := p.notesTitled(sv, "Plan (offline copy)"); len(copies) != 1 {
			t.Errorf("%s: %d offline copies in the shared space", name, len(copies))
		}
	}
	w.expectInSync()

	// The space's vaults are its owner's business: the phone refuses to
	// make or rename one there (sync couldn't carry it).
	if code, body := w.phone.do("POST", "/api/vaults", map[string]string{"name": "Mine", "spaceId": space}); code != http.StatusForbidden {
		t.Errorf("creating a vault in the shared space on the phone: %d %s", code, body)
	}
	if code, body := w.phone.do("PUT", "/api/vaults/"+sv, map[string]string{"name": "Renamed"}); code != http.StatusForbidden {
		t.Errorf("renaming the shared vault on the phone: %d %s", code, body)
	}
	// The owner's structure changes reach the phone.
	bob.call("PUT", "/api/vaults/"+sv, map[string]string{"name": "Bob's notes"}, nil)
	bob.call("PATCH", "/api/spaces/"+space, map[string]string{"name": "Bob & co"}, nil)
	w.sync()
	if v, _ := w.phone.h.Registry.Get(sv); v.Name != "Bob's notes" {
		t.Errorf("the vault's new name on the phone: %q", v.Name)
	}
	if s, _ := w.phone.h.Spaces.Get(space); s.Name != "Bob & co" {
		t.Errorf("the space's new name on the phone: %q", s.Name)
	}
	w.expectInSync()
	if writes := w.syncWrites(func() { w.sync() }); writes != 0 {
		t.Errorf("a sync without changes wrote %d times", writes)
	}

	// A vault the owner deletes goes from the phone too, after what the
	// phone changed there is kept in the user's own space.
	var extra struct {
		ID string `json:"id"`
	}
	bob.call("POST", "/api/vaults", map[string]string{"name": "Extra", "spaceId": space}, &extra)
	draft := bob.createNote(extra.ID, "Draft", "", "d\n")
	w.sync()
	if _, ok := w.phone.note(extra.ID, draft); !ok {
		t.Fatal("the owner's new vault didn't reach the phone")
	}
	w.phone.updateNote(extra.ID, draft, "Draft", "d, edited on the phone\n")
	bob.call("DELETE", "/api/vaults/"+extra.ID, nil, nil)
	if conflicts := w.sync(); conflicts != 1 {
		t.Errorf("%d offline copies, want 1", conflicts)
	}
	if _, err := w.phone.h.Registry.Get(extra.ID); err == nil {
		t.Error("the deleted vault is still on the phone")
	}
	for name, p := range map[string]*peer{"phone": w.phone, "server": w.server} {
		if copies := w.keptCopies(p, "Bob & co", "Draft"); len(copies) != 1 || copies[0].Body != "d, edited on the phone\n" {
			t.Errorf("%s: kept copies %+v", name, copies)
		}
	}
	w.expectInSync()
}

func TestSharedSpaceAsViewerIsReadOnly(t *testing.T) {
	w := newWorld(t)
	bob := w.addUser("bob", "Bob")
	space, sv := w.share(bob, "Bob's", notes.SpaceViewer)
	id := bob.createNote(sv, "Recipe", "", "flour\n")
	w.sync()

	if n, ok := w.phone.note(sv, id); !ok || n.Body != "flour\n" {
		t.Fatalf("the shared note on the phone: %v %q", ok, n.Body)
	}
	if sr, vr, _ := w.phoneRoles(space, sv); sr != "viewer" || vr != "viewer" {
		t.Errorf("phone reports space role %q, vault role %q; want viewer", sr, vr)
	}
	// The phone's own API refuses changes there.
	if code, _ := w.phone.do("PUT", "/api/vaults/"+sv+"/notes/"+id, map[string]string{"title": "Recipe", "body": "sugar\n"}); code != http.StatusForbidden {
		t.Errorf("editing a viewer's note on the phone: %d, want 403", code)
	}
	if code, _ := w.phone.do("POST", "/api/vaults/"+sv+"/notes", map[string]string{"title": "Sneaky"}); code != http.StatusForbidden {
		t.Errorf("creating a note in a viewer's vault on the phone: %d, want 403", code)
	}
	if code, _ := w.phone.do("DELETE", "/api/vaults/"+sv+"/notes/"+id, nil); code != http.StatusForbidden {
		t.Errorf("deleting a viewer's note on the phone: %d, want 403", code)
	}
	// And so does the server, even for a forced sync write.
	n, _ := w.server.note(sv, id)
	forced := n
	forced.Body = "forced\n"
	if _, err := w.remote().PutNote(context.Background(), sv, forced, notes.ContentHash(n.Document())); !errors.Is(err, api.ErrSyncRefused) {
		t.Errorf("a viewer's forced put: %v, want refused", err)
	}
	if err := w.remote().DeleteNote(context.Background(), sv, id, notes.ContentHash(n.Document())); !errors.Is(err, api.ErrSyncRefused) {
		t.Errorf("a viewer's forced delete: %v, want refused", err)
	}
	if got, _ := w.server.note(sv, id); got.Body != "flour\n" {
		t.Errorf("the server's note became %q", got.Body)
	}

	bob.updateNote(sv, id, "Recipe", "flour, eggs\n")
	w.sync()
	if got, _ := w.phone.note(sv, id); got.Body != "flour, eggs\n" {
		t.Errorf("Bob's edit on the phone: %q", got.Body)
	}
	// Bookmarks are the viewer's own and still sync.
	w.phone.call("POST", "/api/vaults/"+sv+"/bookmarks", map[string]string{"id": id}, nil)
	w.sync()
	if m := w.server.manifest(sv); !slicesContain(m.Bookmarks, id) {
		t.Errorf("the viewer's bookmark didn't reach the server: %v", m.Bookmarks)
	}
	w.expectInSync()
}

func TestSharedRoleChangesApplyOnTheNextSync(t *testing.T) {
	w := newWorld(t)
	bob := w.addUser("bob", "Bob")
	space, sv := w.share(bob, "Bob's", notes.SpaceViewer)
	id := bob.createNote(sv, "Plan", "", "v1\n")
	w.sync()
	if code, _ := w.phone.do("PUT", "/api/vaults/"+sv+"/notes/"+id, map[string]string{"title": "Plan", "body": "x\n"}); code != http.StatusForbidden {
		t.Fatalf("a viewer's edit on the phone: %d, want 403", code)
	}

	// Viewer → editor.
	w.setRole(bob, space, notes.SpaceEditor)
	w.sync()
	if sr, vr, _ := w.phoneRoles(space, sv); sr != "editor" || vr != "editor" {
		t.Fatalf("after the promotion the phone reports %q / %q", sr, vr)
	}
	w.phone.updateNote(sv, id, "Plan", "v2 from the phone\n")
	w.sync()
	if n, _ := bob.note(sv, id); n.Body != "v2 from the phone\n" {
		t.Errorf("the new editor's change on the server: %q", n.Body)
	}
	w.expectInSync()

	// Editor → viewer while the phone holds an unsynced edit: the server's
	// version stays everywhere, the phone's edit becomes an offline copy in
	// the user's own space (and reaches their account).
	w.phone.updateNote(sv, id, "Plan", "v3 written offline\n")
	w.setRole(bob, space, notes.SpaceViewer)
	if conflicts := w.sync(); conflicts != 1 {
		t.Errorf("%d offline copies, want 1", conflicts)
	}
	if sr, _, _ := w.phoneRoles(space, sv); sr != "viewer" {
		t.Errorf("after the demotion the phone reports %q", sr)
	}
	for name, p := range map[string]*peer{"phone": w.phone, "server": w.server} {
		if n, _ := p.note(sv, id); n.Body != "v2 from the phone\n" {
			t.Errorf("%s: the shared note is %q, want the server's", name, n.Body)
		}
		copies := w.keptCopies(p, "Bob's", "Plan")
		if len(copies) != 1 || copies[0].Body != "v3 written offline\n" {
			t.Errorf("%s: offline copies %+v", name, copies)
		}
	}
	w.expectInSync()

	// Made an owner: the space becomes one of the user's own on the phone.
	w.setRole(bob, space, notes.SpaceOwner)
	w.sync()
	if s, _ := w.phone.h.Spaces.Get(space); s.Shared != nil {
		t.Errorf("the phone still keeps the space as a shared copy: %+v", s.Shared)
	}
	w.phone.call("PUT", "/api/vaults/"+sv, map[string]string{"name": "Ours"}, nil)
	w.sync()
	if v, _ := w.server.h.Registry.Get(sv); v.Name != "Ours" {
		t.Errorf("the new owner's rename on the server: %q", v.Name)
	}
	w.expectInSync()
}

func TestRevokedShareKeepsPhoneEditsAndTheServer(t *testing.T) {
	w := newWorld(t)
	bob := w.addUser("bob", "Bob")
	space, sv := w.share(bob, "Bob's", notes.SpaceEditor)
	a := bob.createNote(sv, "A", "", "a\n")
	b := bob.createNote(sv, "B", "Sub", "b\n")
	w.sync()
	before := w.server.manifest(sv)

	// Offline on the phone: an edit, a new note with an image, and a
	// deletion.
	w.phone.updateNote(sv, a, "A", "a edited offline\n")
	c := w.phone.createNote(sv, "C", "Sub", "new\n")
	store, err := w.phone.h.Registry.Store(sv)
	if err != nil {
		t.Fatal(err)
	}
	img, err := store.SaveImage(c, "png", sv, pngBytes)
	if err != nil {
		t.Fatal(err)
	}
	w.phone.updateNote(sv, c, "C", "new\n\n![]("+img.URL+")\n")
	w.phone.deleteNote(sv, b)

	// Bob removes the user from the space.
	bob.call("DELETE", "/api/spaces/"+space+"/members/"+w.server.user, nil, nil)
	if conflicts := w.sync(); conflicts != 2 {
		t.Errorf("%d offline copies, want 2 (the edit and the new note)", conflicts)
	}

	// The phone let go of its copy...
	if _, err := w.phone.h.Spaces.Get(space); err == nil {
		t.Error("the phone still has the revoked space")
	}
	if _, err := w.phone.h.Registry.Get(sv); err == nil {
		t.Error("the phone still has the revoked space's vault")
	}
	// ...without touching the server.
	if after := bob.manifest(sv); !sameJSON(after.Notes, before.Notes) {
		t.Errorf("the server's shared vault changed:\nbefore %s\nafter  %s", js(before.Notes), js(after.Notes))
	}
	if n, _ := bob.note(sv, a); n.Body != "a\n" {
		t.Errorf("Bob's note became %q", n.Body)
	}
	// The phone's unsynced work is safe in the user's own space, on both
	// sides; the unchanged note isn't copied.
	own := w.server.vault("")
	for name, p := range map[string]*peer{"phone": w.phone, "server": w.server} {
		if copies := w.keptCopies(p, "Bob's", "A"); len(copies) != 1 || copies[0].Body != "a edited offline\n" {
			t.Errorf("%s: copies of A %+v", name, copies)
		}
		copies := w.keptCopies(p, "Bob's", "C")
		if len(copies) != 1 {
			t.Fatalf("%s: %d copies of C", name, len(copies))
		}
		if copies[0].Meta.Path != "Bob's (offline copies)/Sub" {
			t.Errorf("%s: C's copy is in %q", name, copies[0].Meta.Path)
		}
		want := "/api/vaults/" + own + "/images/"
		if !strings.Contains(copies[0].Body, want) || strings.Contains(copies[0].Body, sv) {
			t.Errorf("%s: C's copy %q should show its image from %s", name, copies[0].Body, want)
		}
		if len(w.keptCopies(p, "Bob's", "B")) != 0 {
			t.Errorf("%s: the unchanged (deleted) note was copied", name)
		}
		if data, err := p.h.SyncReadAttachment(p.user, own, img.Path+"/"+img.Name); err != nil || !bytes.Equal(data, pngBytes) {
			t.Errorf("%s: C's image in the user's own vault: %v", name, err)
		}
	}
	w.expectInSync()

	// Shared again later: the space comes back from the server.
	w.setRole(bob, space, notes.SpaceViewer)
	w.sync()
	if n, ok := w.phone.note(sv, a); !ok || n.Body != "a\n" {
		t.Errorf("the re-shared note on the phone: %v %q", ok, n.Body)
	}
	w.expectInSync()
}

// Only the server's word ends a share: an older server (no Shared in its
// structure) or a failed structure fetch leaves the copies alone.
func TestSharedCopiesNeedTheServersWord(t *testing.T) {
	w := newWorld(t)
	bob := w.addUser("bob", "Bob")
	space, sv := w.share(bob, "Bob's", notes.SpaceEditor)
	id := bob.createNote(sv, "A", "", "a\n")
	w.sync()
	w.phone.updateNote(sv, id, "A", "edited on the phone\n")

	// An older server lists only the user's own spaces.
	w.front.set(func(rw http.ResponseWriter, r *http.Request) bool {
		if r.URL.Path == "/api/sync/structure" {
			r.URL.RawQuery = ""
		}
		return false
	})
	w.sync()
	if _, err := w.phone.h.Spaces.Get(space); err != nil {
		t.Fatal("an older server's structure removed the shared copy")
	}
	if n, _ := w.phone.note(sv, id); n.Body != "edited on the phone\n" {
		t.Errorf("the phone's edit became %q", n.Body)
	}

	// A failed structure fetch ends the run before anything happens.
	w.front.set(func(rw http.ResponseWriter, r *http.Request) bool {
		if r.URL.Path != "/api/sync/structure" {
			return false
		}
		http.Error(rw, `{"error":"down"}`, http.StatusServiceUnavailable)
		return true
	})
	c, _ := w.svc.current()
	if _, err := w.svc.syncOnce(context.Background(), c); err == nil {
		t.Error("a sync without the server's structure succeeded")
	}
	if _, err := w.phone.h.Spaces.Get(space); err != nil {
		t.Fatal("a failed structure fetch removed the shared copy")
	}

	// The server back as it is: the phone's edit goes up.
	w.front.set(nil)
	w.sync()
	if n, _ := bob.note(sv, id); n.Body != "edited on the phone\n" {
		t.Errorf("the phone's edit on the server: %q", n.Body)
	}
	w.expectInSync()
}

func TestSharedSpaceChangesReachTheDeviceStream(t *testing.T) {
	w := newWorld(t)
	bob := w.addUser("bob", "Bob")
	_, sv := w.share(bob, "Bob's", notes.SpaceViewer)
	c, _ := w.svc.current()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", w.srv.URL+"/api/sync/events", nil)
	req.Header.Set("Authorization", "Bearer "+c.Token)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	lines := bufio.NewReader(res.Body)
	if l, _ := lines.ReadString('\n'); l != ": connected\n" {
		t.Fatalf("greeting %q", l)
	}
	bob.createNote(sv, "News", "", "hello\n")
	for {
		l, err := lines.ReadString('\n')
		if err != nil {
			t.Fatalf("no event for Bob's note: %v", err)
		}
		if strings.HasPrefix(l, "data:") && strings.Contains(l, sv) {
			return
		}
	}
}

func TestSchedulerSyncsOnDemand(t *testing.T) {
	w := newWorld(t)
	// The world set the scheduler's fields by hand; start it for real.
	ph, user, folder, home := w.svc.sched.local, w.svc.sched.localUser, w.svc.sched.folder, w.svc.sched.home
	w.svc.sched.local = nil
	w.svc.Attach(ph, user, folder, home)
	t.Cleanup(w.svc.Close)
	id := w.phone.createNote(w.phone.vault(""), "Hello", "", "hi\n")
	if err := w.svc.SyncNowWait(30 * time.Second); err != nil {
		t.Fatal(err)
	}
	if _, ok := w.server.note(w.server.vault(""), id); !ok {
		t.Error("the note didn't reach the server")
	}
	rec := httptest.NewRecorder()
	w.svc.Handler().ServeHTTP(rec, httptest.NewRequest("GET", "/api/local/sync", nil))
	var st struct {
		Connected     bool    `json:"connected"`
		Syncing       *bool   `json:"syncing"`
		LastSyncAt    *string `json:"lastSyncAt"`
		LastConflicts *int    `json:"lastConflicts"`
		Pending       *int    `json:"pending"`
		LastError     *string `json:"lastError"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &st); err != nil {
		t.Fatal(err)
	}
	if !st.Connected || st.Syncing == nil || st.LastSyncAt == nil || st.LastConflicts == nil || st.Pending == nil || st.LastError != nil {
		t.Errorf("status %s", rec.Body)
	}
	rec = httptest.NewRecorder()
	w.svc.Handler().ServeHTTP(rec, httptest.NewRequest("POST", "/api/local/sync/now", nil))
	if rec.Code != http.StatusAccepted || strings.TrimSpace(rec.Body.String()) != "{}" {
		t.Errorf("sync now: %d %s", rec.Code, rec.Body)
	}
}

func TestCollectionsPrefsFoldersLabelsAndBookmarks(t *testing.T) {
	w := newWorld(t)
	w.sync()
	space := w.server.structure().Spaces[0].ID
	v := w.server.vault("")
	w.server.call("POST", "/api/collections?space="+space, map[string]any{"name": "Wines", "icon": "Wine"}, nil)
	w.phone.call("PATCH", "/api/me/prefs", map[string]any{"prefs": map[string]string{"notepadFolder": "Inbox"}}, nil)
	w.phone.call("POST", "/api/vaults/"+v+"/folders", map[string]string{"path": "Empty/Inner"}, nil)
	w.server.call("POST", "/api/vaults/"+v+"/folders", map[string]string{"path": "Archive"}, nil)
	w.server.call("PUT", "/api/vaults/"+v+"/folders/label", map[string]string{"path": "Archive", "color": "red"}, nil)
	w.server.call("PUT", "/api/vaults/"+v+"/folders/label", map[string]string{"path": "Archive", "icon": "Book"}, nil)
	id := w.phone.createNote(v, "Keep", "", "k\n")
	w.phone.call("POST", "/api/vaults/"+v+"/bookmarks", map[string]string{"id": id}, nil)
	w.sync()

	cols := w.phone.structure().Collections[space]
	if !strings.Contains(js(cols), `"id":"wines"`) {
		t.Errorf("collection didn't reach the phone: %s", js(cols))
	}
	if p := w.server.structure().Prefs["notepadFolder"]; p != "Inbox" {
		t.Errorf("server's notepadFolder %q", p)
	}
	if m := w.server.manifest(v); !strings.Contains(js(m.Folders), "Empty/Inner") || !slicesContain(m.Bookmarks, id) {
		t.Errorf("server's folders %v / bookmarks %v", m.Folders, m.Bookmarks)
	}
	if m := w.phone.manifest(v); m.Labels["Archive"] != "red" || m.Icons["Archive"] != "Book" || !slicesContain(m.Folders, "Archive") {
		t.Errorf("phone's labels %v / icons %v / folders %v", m.Labels, m.Icons, m.Folders)
	}
	w.expectInSync()

	// An icon changed on the phone reaches the server; the label stays.
	w.phone.call("PUT", "/api/vaults/"+v+"/folders/label", map[string]string{"path": "Archive", "icon": "Star"}, nil)
	w.sync()
	if m := w.server.manifest(v); m.Icons["Archive"] != "Star" || m.Labels["Archive"] != "red" {
		t.Errorf("server's icons %v / labels %v", m.Icons, m.Labels)
	}
	w.expectInSync()

	// An empty folder removed on one side goes on the other.
	w.phone.call("DELETE", "/api/vaults/"+v+"/folders/Empty", nil, nil)
	w.sync()
	if slicesContain(w.server.manifest(v).Folders, "Empty") {
		t.Error("folder removed on the phone is still on the server")
	}
	w.expectInSync()
}

// A collection item's cover lives only in the note's frontmatter (never in
// the body), so nothing but the refs protects it: it must sync, survive
// repeated runs (an older bug ping-ponged it away), and come back when a
// side loses it while the note still points at it.
func TestCollectionCoverSurvivesRepeatedSyncs(t *testing.T) {
	w := newWorld(t)
	cv := w.server.vault("collections")
	id := w.server.createNote(cv, "Abbey Road", "Vinyls", "The Beatles, 1969.\n")
	store, err := w.server.h.Registry.Store(cv)
	if err != nil {
		t.Fatal(err)
	}
	img, err := store.SaveImage(id, "png", cv, pngBytes)
	if err != nil {
		t.Fatal(err)
	}
	w.server.call("PUT", "/api/vaults/"+cv+"/notes/"+id, map[string]any{
		"title": "Abbey Road", "body": "The Beatles, 1969.\n", "cover": img.URL,
	}, nil)

	w.sync()
	if _, ok := w.phone.note(cv, id); !ok {
		t.Fatal("the item didn't reach the phone")
	}
	if n := len(w.phone.manifest(cv).Attachments); n != 1 {
		t.Fatalf("the phone holds %d attachments, want the cover", n)
	}

	// Repeated runs: the cover is still there on both sides and the note
	// still points at it.
	for i := 0; i < 3; i++ {
		w.sync()
	}
	w.expectInSync()
	n, _ := w.phone.note(cv, id)
	if n.Meta.Cover != img.URL {
		t.Errorf("the phone's cover reference is %q, want %q", n.Meta.Cover, img.URL)
	}
	if len(w.phone.manifest(cv).Attachments) != 1 || len(w.server.manifest(cv).Attachments) != 1 {
		t.Errorf("cover lost: phone %v server %v", w.phone.manifest(cv).Attachments, w.server.manifest(cv).Attachments)
	}

	// A side that loses the cover file gets it back from the other.
	w.phone.call("DELETE", "/api/vaults/"+cv+"/images/"+img.Path+"/"+img.Name, nil, nil)
	w.sync()
	if n := len(w.phone.manifest(cv).Attachments); n != 1 {
		t.Errorf("the phone holds %d attachments after the restore, want the cover back", n)
	}
	w.expectInSync()
}

func slicesContain(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func TestSecondSyncChangesNothing(t *testing.T) {
	w := newWorld(t)
	v := w.server.vault("")
	w.server.createNote(v, "A", "F", "a\n")
	w.phone.createNote("home", "B", "", "b\n")
	w.phone.call("GET", "/api/journal/daily?date=2026-11-02", nil, nil)
	w.sync()
	if writes := w.syncWrites(func() { w.sync() }); writes != 0 {
		t.Errorf("the second sync wrote %d times, want a no-op", writes)
	}
	w.expectInSync()
}

func TestLostStateMakesNoDuplicates(t *testing.T) {
	w := newWorld(t)
	v := w.server.vault("")
	w.server.createNote(v, "A", "", "a\n")
	w.phone.createNote(w.phone.vault(""), "B", "", "b\n")
	w.sync()
	before := len(w.server.manifest(v).Notes)
	files, _ := filepath.Glob(filepath.Join(w.host.StateDir(), "sync-state-*.json"))
	if len(files) == 0 {
		t.Fatal("no state file written")
	}
	for _, f := range files {
		os.Remove(f)
	}
	if conflicts := w.sync(); conflicts != 0 {
		t.Errorf("%d offline copies after losing the state", conflicts)
	}
	if after := len(w.server.manifest(v).Notes); after != before {
		t.Errorf("%d notes after losing the state, want %d", after, before)
	}
	w.expectInSync()
}

func TestRevokedTokenStopsSyncing(t *testing.T) {
	w := newWorld(t)
	w.sync()
	c, _ := w.svc.current()
	if err := w.server.h.Accounts.DeleteDevice(w.server.user, c.Device.ID); err != nil {
		t.Fatal(err)
	}
	w.svc.runOnce()
	c, _ = w.svc.current()
	if c == nil || !c.Revoked {
		t.Fatalf("connection %+v, want kept and revoked", c)
	}
	if st := w.svc.syncStatus(); st.LastError == "" {
		t.Error("no error in the status")
	}
	// No more syncing: a wait returns at once.
	if err := w.svc.SyncNowWait(0); err != nil {
		t.Errorf("SyncNowWait after revocation: %v", err)
	}
}

// Ben shares #projectx with the paired user. A thread the phone writes
// with that tag in its personal store reaches the server, which moves it
// into Ben's share; the next sync takes it out of the phone's personal
// store and into its copy of the share — same id, nothing lost, both sides
// in step.
func TestThreadTaggedOnThePhoneMovesIntoItsShare(t *testing.T) {
	w := newWorld(t)
	w.sync()
	ben := w.addUser("ben", "Ben")
	var share struct {
		SpaceID string `json:"spaceId"`
	}
	ben.call("POST", "/api/thread-shares", map[string]any{"tag": "projectx", "members": []string{w.server.user}}, &share)
	vaults, err := w.server.h.Registry.ListSpace(share.SpaceID)
	if err != nil || len(vaults) == 0 {
		t.Fatalf("share vaults: %v %v", vaults, err)
	}
	shareVault := vaults[0].ID
	w.sync()

	var out struct {
		ID string `json:"id"`
	}
	w.phone.call("POST", "/api/vaults/home/notes", map[string]string{
		"title": "Phone idea", "path": "Threads", "type": "thread",
		"body": "## Phone idea\n\n### 2026-12-08 10:00\n\nDraft #projectx\n",
	}, &out)
	w.sync()
	if _, ok := w.server.note(shareVault, out.ID); !ok {
		t.Fatal("the server didn't move the tagged thread into the share")
	}
	if _, ok := w.server.note("home", out.ID); ok {
		t.Fatal("the thread is still in the server's personal store")
	}
	w.sync()
	if _, ok := w.phone.note("home", out.ID); ok {
		t.Error("the thread is still in the phone's personal store")
	}
	if _, ok := w.phone.note(shareVault, out.ID); !ok {
		t.Error("the thread didn't reach the phone's copy of the share")
	}
	// The phone dropped the emptied "Threads" folder with the note; folders
	// follow in the next run.
	w.sync()
	w.expectInSync()
}
