package main

import (
	"fmt"
	"net/http/httptest"
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"
)

// List the JSON fields of a type, including embedded and nested ones.
func shape(t reflect.Type) string {
	switch t.Kind() {
	case reflect.Pointer:
		return shape(t.Elem())
	case reflect.Slice:
		return "[" + shape(t.Elem()) + "]"
	case reflect.Struct:
		return "{" + fields(t) + "}"
	}
	return t.Kind().String()
}
func fields(t reflect.Type) string {
	var list []string
	for i := range t.NumField() {
		f := t.Field(i)
		name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		if f.Anonymous && name == "" {
			list = append(list, fields(f.Type))
		} else {
			list = append(list, name+" "+shape(f.Type))
		}
	}
	return strings.Join(list, ", ")
}

// If this fails, the data a module sends or a backup holds has changed. Raise
// the contract (in Go and in the module) or the backup version named in the
// failing key, keep reading older backups, then record the new shape.
func TestRecordedShapes(t *testing.T) {
	const (
		task     = "{id string, name string, notes string, days [int], people [int], enabled bool, every int, anchor int}"
		plan1    = "zones [{id string, name string, color string, days [int], rooms [string]}], rooms [{id string, name string, tasks [" + task + "]}], routines [{id string, name string, notes string, people [int], room string, frequency string, days [int], anchor int}]"
		expense1 = "{id string, kind string, company string, cents int64, category string, period int, start string, day int}"
	)
	recorded := map[string]string{
		"zone-cleaning contract 1": "{" + plan1 + ", revision int, day int, task string, complete bool, expected int64}",
		"expenses contract 1":      "{revision int64, action string, item " + expense1 + ", id string, name string, icon string, target string}",
		"zone-cleaning backup 1":   "{plan {" + plan1 + "}, events [{day int, task string, name string, room string, actor int, by string, completed bool}]}",
		"expenses backup 1":        "{categories [{id string, name string, icon string}], items [" + expense1 + "]}",
	}
	for key, data := range map[string]any{
		fmt.Sprintf("%s contract %d", cleaningModule, cleaningContract):    change{},
		fmt.Sprintf("%s contract %d", expenseModule, expenseContract):      expenseChange{},
		fmt.Sprintf("%s backup %d", cleaningModule, cleaningBackupVersion): cleaningData{},
		fmt.Sprintf("%s backup %d", expenseModule, expenseBackupVersion):   expenseData{},
	} {
		if got := shape(reflect.TypeOf(data)); got != recorded[key] {
			t.Errorf("%s\n got %s\nwant %s", key, got, recorded[key])
		}
	}
	for path, want := range map[string]int{"zone-cleaning/client.js": cleaningContract, "expenses/index.js": expenseContract} {
		raw, err := os.ReadFile("../modules/" + path)
		if err != nil {
			t.Fatal(err)
		}
		if m := regexp.MustCompile(`(?m)^const contract = (\d+)$`).FindSubmatch(raw); m == nil || string(m[1]) != fmt.Sprint(want) {
			t.Errorf("%s must declare contract %d", path, want)
		}
	}
}

func TestContractMismatch(t *testing.T) {
	a := fixture(t)
	send := func(path, token, contract, body string) int {
		r := httptest.NewRequest("POST", path, strings.NewReader(body))
		r.Header.Set("Cookie", "yuvomi.sid=admin; "+csrfCookie+"="+token)
		r.Header.Set("Origin", a.origin)
		r.Header.Set("X-Plus-CSRF", token)
		r.Header.Set("Content-Type", "application/json")
		if contract != "" {
			r.Header.Set(contractHeader, contract)
		}
		w := httptest.NewRecorder()
		a.ServeHTTP(w, r)
		return w.Code
	}
	_, s := expenseRequest(a, "admin", "", "", nil)
	if s.Contract != expenseContract {
		t.Fatal(s.Contract)
	}
	const (
		plan    = `{"day":0,"revision":1,"zones":[],"rooms":[]}`
		expense = `{"revision":1,"action":"addCategory","name":"Gifts","icon":"tag"}`
	)
	for _, contract := range []string{"0", "2", "1.0", "x"} {
		if code := send(cleaningPrefix+"plan", s.CSRF, contract, plan); code != 412 {
			t.Errorf("plan with contract %q got %d", contract, code)
		}
		if code := send(expensePrefix+"change", s.CSRF, contract, expense); code != 412 {
			t.Errorf("expense with contract %q got %d", contract, code)
		}
	}
	// A field this version would drop is refused even if the numbers agree.
	later := `{"day":0,"revision":1,"zones":[],"rooms":[{"id":"room-kitchen","name":"Kitchen","tasks":[],"later":true}]}`
	if code := send(cleaningPrefix+"plan", s.CSRF, "1", later); code != 400 {
		t.Error("unknown field", code)
	}
	if readState(t, a.db, 0).Revision != 1 {
		t.Fatal("a refused save changed the plan")
	}
	// Access is still decided before versions are compared.
	if code := send(cleaningPrefix+"plan", "bad", "2", plan); code != 403 {
		t.Error("csrf", code)
	}
	if code := send(cleaningPrefix+"plan", s.CSRF, "1", plan); code != 200 {
		t.Error("matching save", code)
	}
	// Installed modules from before the check send no header.
	if code := send(expensePrefix+"change", s.CSRF, "", expense); code != 200 {
		t.Error("earlier module", code)
	}
}
