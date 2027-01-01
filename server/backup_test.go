package main

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"testing"
)

func TestBackup(t *testing.T) {
	a := fixture(t)
	var csrf, version string

	call := func(user, method, action string, body []byte, want int) []byte {
		t.Helper()
		r := httptest.NewRequest(method, adminPrefix+action, bytes.NewReader(body))
		if user != "" {
			r.Header.Set("Cookie", "yuvomi.sid="+user+"; "+csrfCookie+"="+csrf)
		}
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", a.origin)
		r.Header.Set("X-Plus-CSRF", csrf)
		r.Header.Set("X-Plus-Version", version)
		w := httptest.NewRecorder()
		a.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s got %d want %d", user, action, w.Code, want)
		}
		if w.Code == 200 {
			csrf = w.Header().Get("X-Plus-CSRF")
			version = w.Header().Get("X-Plus-Version")
		}
		return w.Body.Bytes()
	}
	for user, code := range map[string]int{
		"": 401, "offline": 503, "reader": 403, "member": 403,
		"no-expenses": 403, "expenses-off": 403, "expenses-reader": 403, "disabled": 403, "plus-off": 403, "cleaning-only": 403,
		"plus-only": 403, "plus-reader": 403, "cleaning-reader": 403,
	} {
		call(user, "HEAD", "backup", nil, code)
		call(user, "GET", "backup", nil, code)
	}
	get := func() []byte { return call("admin", "GET", "backup", nil, 200) }
	restore := func(b []byte, code int) { call("admin", "POST", "restore", b, code) }
	restore(nil, 403)
	original := get()
	// A valid session and CSRF token from the cleaning page must not
	// authorize a restore without full access to all modules.
	for _, user := range []string{"member", "expenses-off", "expenses-reader", "plus-off", "cleaning-only", "plus-reader", "cleaning-reader"} {
		r := httptest.NewRequest("GET", cleaningPrefix+"state", nil)
		r.Header.Set("Cookie", "yuvomi.sid="+user)
		w := httptest.NewRecorder()
		a.ServeHTTP(w, r)
		if w.Code != 200 {
			t.Fatal(user, w.Code)
		}
		csrf = w.Result().Cookies()[0].Value
		call(user, "POST", "restore", original, 403)
	}
	original = get()
	if bytes.Contains(original, []byte(csrf)) || bytes.Contains(original, []byte("private@example")) {
		t.Fatal("unexpected credentials or roster")
	}
	s := readState(t, a.db, 0)
	task := s.Due[0][0].Task
	for _, done := range []bool{true, false, true} {
		var err error
		s, err = apply(a.db, 0, editor(), "completion", change{Task: task, Revision: s.Revision, Complete: &done, Expected: s.Versions[task]})
		if err != nil {
			t.Fatal(err)
		}
	}
	restore(original, 409)
	populated := get()
	var f archive
	if json.Unmarshal(populated, &f) != nil || len(f.Data.Events) != 3 {
		t.Fatal("missing event history")
	}
	restore(append(populated, '!'), 400)
	f.Data.Plan.Rooms[0].Name = "changed"
	bad, _ := json.Marshal(f)
	restore(bad, 400)
	f.Data.Plan.Rooms[0].Tasks[0].Every = 0
	f.Checksum = f.Data.checksum()
	bad, _ = json.Marshal(f)
	restore(bad, 400)
	if !bytes.Equal(populated, get()) {
		t.Fatal("failed restore changed data")
	}
	call("admin", "HEAD", "backup", nil, 200)
	if _, err := apply(a.db, 0, editor(), "plan", change{Revision: 1, plan: plan{Rooms: []room{}, Zones: []zone{}}}); err != nil {
		t.Fatal(err)
	}
	empty := get()
	restore(original, 204)
	if !bytes.Equal(original, get()) {
		t.Fatal("initial plan mismatch")
	}
	if _, err := a.db.Exec("CREATE TRIGGER fail BEFORE INSERT ON cleaning_events BEGIN SELECT RAISE(ABORT,'test'); END"); err != nil {
		t.Fatal(err)
	}
	restore(populated, 503)
	if !bytes.Equal(original, get()) {
		t.Fatal("rollback failed")
	}
	if _, err := a.db.Exec("DROP TRIGGER fail"); err != nil {
		t.Fatal(err)
	}
	restore(populated, 204)
	if !bytes.Equal(populated, get()) || readState(t, a.db, 0).Revision != 4 {
		t.Fatal("restore mismatch")
	}
	restore(empty, 204)
	if len(readState(t, a.db, 0).Rooms) != 0 {
		t.Fatal("empty plan was lost")
	}
}
