package main

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"testing"
)

func TestModuleBoundaries(t *testing.T) {
	for _, id := range []string{adminModule, cleaningModule, expenseModule} {
		raw, err := os.ReadFile("../modules/" + id + "/module.json")
		if err != nil {
			t.Fatal(err)
		}
		var m struct {
			ID   string
			Menu struct {
				Show  bool
				Label string
			}
			Settings *struct {
				Entry    string
				Sections []string
			}
			Capabilities struct {
				API     struct{ Prefix string }
				Widgets []struct{ ID string }
			}
		}
		if err = json.Unmarshal(raw, &m); err != nil {
			t.Fatal(err)
		}
		if m.ID != id || m.Capabilities.API.Prefix != "/api/extensions/"+id {
			t.Fatalf("bad manifest for %s", id)
		}
		if id == adminModule {
			if m.Menu.Show || m.Settings == nil || m.Settings.Entry != "settings.js" || len(m.Settings.Sections) != 1 || m.Settings.Sections[0] != "household" || len(m.Capabilities.Widgets) != 0 {
				t.Fatal("administration must be household settings only")
			}
		} else if id == expenseModule {
			if !m.Menu.Show || m.Menu.Label != "Expenses" || m.Settings != nil || len(m.Capabilities.Widgets) != 0 {
				t.Fatal("Expenses needs its own sidebar entry")
			}
		} else if !m.Menu.Show || m.Menu.Label != "Zone Cleaning" || m.Settings != nil || len(m.Capabilities.Widgets) != 1 || m.Capabilities.Widgets[0].ID != "today" {
			t.Fatal("Zone Cleaning owns the sidebar entry and dashboard widget")
		}
	}

	a := fixture(t)
	for _, path := range []string{adminPrefix + "state", adminPrefix + "plan", adminPrefix + "completion", cleaningPrefix + "backup", cleaningPrefix + "restore", expensePrefix + "backup", expensePrefix + "completion", expensePrefix + "plan", cleaningPrefix + "change", adminPrefix + "change"} {
		for _, method := range []string{"GET", "POST", "HEAD"} {
			w := httptest.NewRecorder()
			r := httptest.NewRequest(method, path, nil)
			r.Header.Set("Cookie", "yuvomi.sid=admin")
			a.ServeHTTP(w, r)
			if w.Code != 404 {
				t.Errorf("%s %s returned %d", method, path, w.Code)
			}
		}
	}
}
