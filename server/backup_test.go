package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func openBackup(t *testing.T, a *app, raw []byte) backupData {
	t.Helper()
	d, err := decodeBackup(raw)
	if err != nil || !d.valid(a.origin, a.today()) {
		t.Fatal("unreadable backup", err)
	}
	return d
}

func savedBackup(t *testing.T, name string) []byte {
	t.Helper()
	raw, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return bytes.TrimSpace(raw)
}

// Change the saved data and give it a matching checksum.
func reseal(t *testing.T, raw []byte, old, new string) []byte {
	t.Helper()
	var file archive
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	data := strings.Replace(string(file.Data), old, new, 1)
	if data == string(file.Data) {
		t.Fatal("nothing replaced", old)
	}
	out, err := json.Marshal(archive{json.RawMessage(data), checksum([]byte(data))})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// The fixtures were exported by the releases that introduced v1 (6988892) and
// last wrote v2 (eda10b4). Never regenerate them with current code.
func TestBackupFormats(t *testing.T) {
	a := fixture(t)
	v1 := openBackup(t, a, savedBackup(t, "backup-v1.json"))
	if v1.Expenses != nil || v1.Cleaning.Plan.Rooms[0].Name != "Kitchen & <Pantry>" || len(v1.Cleaning.Events) != 1 {
		t.Fatal(v1)
	}
	old := savedBackup(t, "backup-v2.json")
	v2 := openBackup(t, a, old)
	if r := v2.Cleaning.Plan.Routines; len(r) != 1 || r[0].Days[0] != 4 || v2.Expenses.Items[0].Cents != 12345 || v2.Expenses.Categories[0].Icon != "water" {
		t.Fatal(v2)
	}
	current, err := v2.encode()
	if err != nil {
		t.Fatal(err)
	}
	again, err := openBackup(t, a, current).encode()
	if err != nil || !bytes.Equal(current, again) {
		t.Fatal("round trip changed the file", err)
	}
	// The checksum depends on the saved data, not on how this version would
	// write it. A file without a field that was added later must still open.
	openBackup(t, a, reseal(t, current, `"notes":"",`, ``))
	openBackup(t, a, reseal(t, old, `"notes":"",`, ``))
	var readable bytes.Buffer
	if err = json.Indent(&readable, current, "", "  "); err != nil {
		t.Fatal(err)
	}
	openBackup(t, a, readable.Bytes())

	for _, c := range []struct {
		raw  []byte
		want status
	}{
		{nil, 400},
		{[]byte(`{}`), 400},
		{append(bytes.Clone(current), '!'), 400},
		{bytes.Replace(old, []byte("Example Water"), []byte("Example Mater"), 1), 400},
		{bytes.Replace(current, []byte("Example Water"), []byte("Example Mater"), 1), 400},
		{reseal(t, current, `"notes":"",`, `"notes":"","later":1,`), 400},
		{reseal(t, old, `"yuvomi-plus/v2"`, `"yuvomi-plus/v1"`), 400},
		{reseal(t, current, `"yuvomi-plus/v3"`, `"another-app/v3"`), 400},
		{reseal(t, current, `"expenses":{`, `"missing":{`), 400},
		{reseal(t, current, `"features":{`, `"features":{"later":{"version":1,"data":{}},`), 422},
		{reseal(t, current, `"expenses":{"version":1`, `"expenses":{"version":2`), 422},
		{reseal(t, current, `"zone-cleaning":{"version":1`, `"zone-cleaning":{"version":2`), 422},
		{reseal(t, current, `"yuvomi-plus/v3"`, `"yuvomi-plus/v4"`), 422},
	} {
		if _, err := decodeBackup(c.raw); !errors.Is(err, c.want) {
			t.Errorf("got %v want %d for %.120s", err, c.want, c.raw)
		}
	}
}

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
	d := openBackup(t, a, populated)
	if len(d.Cleaning.Events) != 3 {
		t.Fatal("missing event history")
	}
	restore(append(populated, '!'), 400)
	restore(bytes.Replace(populated, []byte(`"name":"Kitchen"`), []byte(`"name":"changed"`), 1), 400)
	d.Cleaning.Plan.Rooms[0].Tasks[0].Every = 0
	bad, err := d.encode()
	if err != nil {
		t.Fatal(err)
	}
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
	// Files from earlier releases restore, and an unreadable version is
	// reported separately from a damaged file.
	for _, name := range []string{"backup-v1.json", "backup-v2.json"} {
		call("admin", "HEAD", "backup", nil, 200)
		restore(savedBackup(t, name), 204)
		call("admin", "HEAD", "backup", nil, 200)
	}
	restore(reseal(t, populated, `"yuvomi-plus/v3"`, `"yuvomi-plus/v4"`), 422)
	restore(empty, 204)
	if len(readState(t, a.db, 0).Rooms) != 0 {
		t.Fatal("empty plan was lost")
	}
}
