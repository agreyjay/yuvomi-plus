package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"path/filepath"
	"testing"
)

func sampleBill() expense {
	return expense{Company: "Example Water", Kind: "bill", Cents: 12345, Category: "category-utilities", Period: 2, Start: "2026-12", Day: 31}
}

func expenseRequest(a *app, user, token, origin string, change *expenseChange) (int, expenseState) {
	method, path := "GET", "state"
	if change != nil {
		method, path = "POST", "change"
	}
	body, _ := json.Marshal(change)
	req := httptest.NewRequest(method, expensePrefix+path, bytes.NewReader(body))
	if user != "" {
		req.Header.Set("Cookie", "yuvomi.sid="+user+"; "+csrfCookie+"="+token)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", origin)
	req.Header.Set("X-Plus-CSRF", token)
	w := httptest.NewRecorder()
	a.ServeHTTP(w, req)
	var state expenseState
	json.Unmarshal(w.Body.Bytes(), &state)
	return w.Code, state
}

func TestExpenseAccessAndConcurrency(t *testing.T) {
	a := fixture(t)
	change := expenseChange{Revision: 1, Action: "save", Item: sampleBill()}
	for user, want := range map[string]int{"": 401, "reader": 403, "offline": 503, "expenses-off": 403, "expenses-only": 200, "member": 200, "expenses-reader": 200, "disabled": 200, "plus-off": 200} {
		code, s := expenseRequest(a, user, "", "", nil)
		if code != want {
			t.Fatal(user, code)
		}
		if user == "member" || user == "expenses-reader" {
			if code, _ := expenseRequest(a, user, s.CSRF, a.origin, &change); code != 403 || s.Admin {
				t.Fatal(user, code)
			}
		}
	}
	code, s := expenseRequest(a, "expenses-only", "", "", nil)
	if code != 200 || len(s.Categories) != 8 || len(s.Items) != 0 || !s.Admin || s.Today != "1970-01-05" {
		t.Fatal(code, s)
	}
	if code, _ = expenseRequest(a, "expenses-only", s.CSRF, "https://other.example.test", &change); code != 403 {
		t.Fatal(code)
	}
	if code, _ = expenseRequest(a, "expenses-only", "", a.origin, &change); code != 403 {
		t.Fatal(code)
	}
	save := func(c expenseChange) int {
		code, _ := expenseRequest(a, "expenses-only", s.CSRF, a.origin, &c)
		return code
	}
	for _, alter := range []func(*expense){
		func(e *expense) { e.Kind = "income" }, func(e *expense) { e.Company = " " }, func(e *expense) { e.Day = 32 }, func(e *expense) { e.Start = "2026-13" }, func(e *expense) { e.Period = 4 }, func(e *expense) { e.Cents = -1 }, func(e *expense) { e.Category = "unknown-id" },
	} {
		invalid := change
		alter(&invalid.Item)
		if save(invalid) != 400 {
			t.Fatal(invalid)
		}
	}
	results := make(chan int, 2)
	for range 2 {
		go func() { results <- save(change) }()
	}
	got := map[int]int{}
	for range 2 {
		got[<-results]++
	}
	if got[200] != 1 || got[409] != 1 {
		t.Fatal(got)
	}
	for _, c := range []expenseChange{
		{Action: "removeCategory", ID: "category-utilities"},
		{Action: "removeCategory", ID: "category-utilities", Target: "missing-id"},
		{Action: "addCategory", Name: "utilities"},
	} {
		c.Revision = 2
		if save(c) != 400 {
			t.Fatal(c)
		}
	}
	if save(expenseChange{Revision: 2, Action: "removeCategory", ID: "category-utilities", Target: "category-home"}) != 200 {
		t.Fatal("move failed")
	}
	_, actual := expenseRequest(a, "expenses-only", "", "", nil)
	if len(actual.Items) != 1 || actual.Items[0].Category != "category-home" || actual.Items[0].Cents != 12345 || len(actual.Categories) != 7 || actual.Revision != 3 {
		t.Fatal(actual)
	}
	if readState(t, a.db, 0).Revision != 1 {
		t.Fatal("unrelated revision changed")
	}
}

func TestExpensesMigration(t *testing.T) {
	path := filepath.Join(t.TempDir(), "plus.sqlite")
	db := database(t, path)
	before := readState(t, db, 0)
	if _, err := apply(db, 0, editor(), "completion", mark(before.Due[0][0].Task)); err != nil {
		t.Fatal(err)
	}
	// Recreate the populated schema from before the Expenses migration.
	if _, err := db.Exec("DROP TABLE expense_items; DROP TABLE expense_categories; DROP TABLE expense_revision; PRAGMA user_version=1"); err != nil {
		t.Fatal(err)
	}
	db.Close()
	db = database(t, path)
	after := readState(t, db, 0)
	if len(after.Log) != 1 || after.Rooms[0].ID != before.Rooms[0].ID {
		t.Fatal("cleaning data changed")
	}
	if _, err := db.Exec("INSERT INTO expense_items VALUES('bad-item','bill','Example',100,'missing',1,'2027-01',1)"); err == nil {
		t.Fatal("foreign key disabled")
	}
	if _, err := db.Exec("DELETE FROM expense_categories WHERE id='category-home'"); err != nil {
		t.Fatal(err)
	}
	db.Close()
	db = database(t, path)
	var n int
	if err := db.QueryRow("SELECT count(*) FROM expense_categories").Scan(&n); err != nil || n != 7 {
		t.Fatal("categories reseeded", err, n)
	}
}

func TestSharedExpenseBackup(t *testing.T) {
	a := fixture(t)
	backup := func() (archive, string) {
		t.Helper()
		raw, tag, err := a.export()
		var file archive
		if err != nil || json.Unmarshal(raw, &file) != nil || file.Checksum != file.Data.checksum() || !file.Data.valid(a.origin, 0) {
			t.Fatal("export", err)
		}
		return file, tag
	}
	empty, oldTag := backup()
	_, s := expenseRequest(a, "admin", "", "", nil)
	c := expenseChange{Revision: 1, Action: "save", Item: sampleBill()}
	if code, _ := expenseRequest(a, "admin", s.CSRF, a.origin, &c); code != 200 {
		t.Fatal(code)
	}
	if !errors.Is(a.replace(empty.Data, oldTag), status(409)) {
		t.Fatal("restore missed expense edit")
	}
	state := readState(t, a.db, 0)
	if _, err := apply(a.db, 0, editor(), "completion", mark(state.Due[0][0].Task)); err != nil {
		t.Fatal(err)
	}
	full, tag := backup()
	if len(full.Data.Expenses.Items) != 1 || len(full.Data.Events) != 1 {
		t.Fatal("incomplete archive")
	}
	legacy := empty.Data
	legacy.Format = "yuvomi-plus/v1"
	legacy.Expenses = nil
	if !legacy.valid(a.origin, 0) || a.replace(legacy, tag) != nil {
		t.Fatal("v1 restore")
	}
	preserved, tag := backup()
	if len(preserved.Data.Expenses.Items) != 1 || len(preserved.Data.Events) != 0 {
		t.Fatal("v1 affected wrong data")
	}
	if err := a.replace(empty.Data, tag); err != nil {
		t.Fatal(err)
	}
	cleared, tag := backup()
	if cleared.Checksum != empty.Checksum {
		t.Fatal("empty restore")
	}
	if _, err := a.db.Exec("CREATE TRIGGER refuse_expense BEFORE INSERT ON expense_items BEGIN SELECT RAISE(ABORT,'test'); END"); err != nil {
		t.Fatal(err)
	}
	if err := a.replace(full.Data, tag); err == nil {
		t.Fatal("expected rollback")
	}
	rolledBack, newTag := backup()
	if rolledBack.Checksum != empty.Checksum || newTag != tag {
		t.Fatal("partial restore")
	}
	if _, err := a.db.Exec("DROP TRIGGER refuse_expense"); err != nil {
		t.Fatal(err)
	}
	if err := a.replace(full.Data, tag); err != nil {
		t.Fatal(err)
	}
	restored, _ := backup()
	if restored.Checksum != full.Checksum {
		t.Fatal("round trip changed data")
	}
	full.Data.Expenses.Items[0].Category = "missing-id"
	if full.Data.valid(a.origin, 0) {
		t.Fatal("orphan accepted")
	}
	full.Data.Expenses = nil
	if full.Data.valid(a.origin, 0) {
		t.Fatal("v2 accepted without expenses")
	}
}

func TestExpenseCategoryEdit(t *testing.T) {
	a := fixture(t)
	_, s := expenseRequest(a, "admin", "", "", nil)
	save := func(c expenseChange, want int) {
		t.Helper()
		c.Revision = s.Revision
		code, next := expenseRequest(a, "admin", s.CSRF, a.origin, &c)
		if code != want {
			t.Fatal(c, code)
		}
		if code == 200 {
			s = next
		}
	}
	save(expenseChange{Action: "save", Item: sampleBill()}, 200)
	bill := s.Items[0]
	if _, err := a.db.Exec("ALTER TABLE expense_categories DROP COLUMN icon; PRAGMA user_version=2"); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := migrate(a.db, 0); err != nil {
			t.Fatal(err)
		}
	}
	backup := func() (archive, string) {
		t.Helper()
		raw, tag, err := a.export()
		var file archive
		if err != nil || json.Unmarshal(raw, &file) != nil || file.Checksum != file.Data.checksum() || !file.Data.valid(a.origin, 0) {
			t.Fatal("export", err)
		}
		if file.Data.Expenses.Categories[0].Icon == "" && bytes.Contains(raw, []byte(`"icon":`)) {
			t.Fatal("unexpected icon in old format")
		}
		return file, tag
	}
	old, _ := backup()
	edit := expenseChange{Action: "editCategory", ID: bill.Category, Name: "Internet", Icon: "water"}
	save(edit, 400)
	edit.Name = "Water"
	edit.Icon = "invalid"
	save(edit, 400)
	edit.Icon = "water"
	edit.ID = ""
	save(edit, 400)
	edit.ID = bill.Category
	save(edit, 200)
	check := func(name, icon string) {
		t.Helper()
		_, state := expenseRequest(a, "admin", "", "", nil)
		cat := state.Categories[0]
		if cat.ID != bill.Category || cat.Name != name || cat.Icon != icon || state.Items[0] != bill {
			t.Fatal(state)
		}
	}
	check("Water", "water")
	updated, tag := backup()
	if err := a.replace(old.Data, tag); err != nil {
		t.Fatal(err)
	}
	check("Utilities", "")
	_, tag = backup()
	if err := a.replace(updated.Data, tag); err != nil {
		t.Fatal(err)
	}
	check("Water", "water")
	updated.Data.Expenses.Categories[0].Icon = "invalid"
	if updated.Data.valid(a.origin, 0) {
		t.Fatal("accepted unknown icon")
	}
}
