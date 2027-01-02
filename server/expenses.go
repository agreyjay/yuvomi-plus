package main

import (
	"database/sql"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	expenseModule        = "expenses"
	expensePrefix        = apiRoot + expenseModule + "/"
	expenseContract      = 1
	expenseBackupVersion = 1
	maxCategories        = 250
	maxExpenses          = 5000
)

var expenseFeature = feature{
	id:            expenseModule,
	writes:        []string{"change"},
	contract:      expenseContract,
	maxBody:       8 << 10,
	handle:        handleExpenses,
	migrations:    map[int]func(*sql.Tx, int) error{2: createExpenses, 3: addCategoryIcons},
	revision:      expenseRevision,
	backupVersion: expenseBackupVersion,
	export:        func(tx *sql.Tx) (any, error) { return readExpenses(tx) },
	parse:         parseExpenses,
}

// These are schedules, not transactions. Future per-occurrence data can
// reference the stable item ID and occurrence month without duplicating a plan.
type expense struct {
	ID       string `json:"id"`
	Kind     string `json:"kind"`
	Company  string `json:"company"`
	Cents    int64  `json:"cents"`
	Category string `json:"category"`
	Period   int    `json:"period"` // months
	Start    string `json:"start"`  // YYYY-MM in the household calendar
	Day      int    `json:"day"`
}
type expenseCategory struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Icon string `json:"icon,omitempty"`
}
type expenseData struct {
	Categories []expenseCategory `json:"categories"`
	Items      []expense         `json:"items"`
}
type expenseState struct {
	expenseData
	Contract int    `json:"contract"`
	Revision int64  `json:"revision"`
	Today    string `json:"today"`
	Admin    bool   `json:"admin"`
	CSRF     string `json:"csrf"`
}
type expenseChange struct {
	Revision int64   `json:"revision"`
	Action   string  `json:"action"`
	Item     expense `json:"item"`
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	Icon     string  `json:"icon"`
	Target   string  `json:"target"`
}

func createExpenses(tx *sql.Tx, _ int) error {
	_, err := tx.Exec(`CREATE TABLE expense_revision (
  id INTEGER PRIMARY KEY CHECK(id=1), revision INTEGER NOT NULL CHECK(revision>0)
 ) STRICT;
 INSERT INTO expense_revision VALUES(1,1);
 CREATE TABLE expense_categories (
  id TEXT PRIMARY KEY NOT NULL, name TEXT NOT NULL COLLATE NOCASE UNIQUE CHECK(length(name) BETWEEN 1 AND 40)
 ) STRICT;
 CREATE TABLE expense_items (
  id TEXT PRIMARY KEY NOT NULL,
  kind TEXT NOT NULL CHECK(kind IN ('bill','subscription')),
  company TEXT NOT NULL CHECK(length(company) BETWEEN 1 AND 120),
  amount_cents INTEGER NOT NULL CHECK(amount_cents BETWEEN 1 AND 99999999),
  category_id TEXT NOT NULL REFERENCES expense_categories(id) ON DELETE RESTRICT,
  period_months INTEGER NOT NULL CHECK(period_months IN (1,2,3,12)),
  start_month TEXT NOT NULL CHECK(
   start_month GLOB '[1-9][0-9][0-9][0-9]-[01][0-9]' AND substr(start_month,6) BETWEEN '01' AND '12'),
  due_day INTEGER NOT NULL CHECK(due_day BETWEEN 1 AND 31)
 ) STRICT;
 CREATE INDEX expense_by_category ON expense_items(category_id);`)
	if err != nil {
		return err
	}
	for _, name := range []string{"Utilities", "Internet", "Insurance", "Entertainment", "Software", "Fitness", "Home", "Other"} {
		if _, err = tx.Exec("INSERT INTO expense_categories(id,name) VALUES(?,?)", "category-"+strings.ToLower(name), name); err != nil {
			return err
		}
	}
	return nil
}

// An empty icon retains the original category's default artwork.
func addCategoryIcons(tx *sql.Tx, _ int) error {
	_, err := tx.Exec("ALTER TABLE expense_categories ADD COLUMN icon TEXT NOT NULL DEFAULT ''")
	return err
}

func validExpenseText(s string, n int) bool {
	return s != "" && strings.TrimSpace(s) == s && !strings.ContainsAny(s, "\x00\r\n") && utf8.RuneCountInString(s) <= n
}

var expenseMonth = regexp.MustCompile(`^[1-9][0-9]{3}-(0[1-9]|1[0-2])$`)

func (e expense) valid() bool {
	return idPattern.MatchString(e.ID) && (e.Kind == "bill" || e.Kind == "subscription") &&
		validExpenseText(e.Company, 120) && e.Cents > 0 && e.Cents <= 99999999 &&
		(e.Period == 1 || e.Period == 2 || e.Period == 3 || e.Period == 12) &&
		expenseMonth.MatchString(e.Start) && e.Day >= 1 && e.Day <= 31
}

// Empty preserves category defaults from before icons were editable.
func validCategoryIcon(icon string) bool {
	switch icon {
	case "", "bolt", "wifi", "shield", "play", "software", "fitness", "home", "other", "tag", "car", "phone", "water", "heart", "music", "pet", "food", "education", "cloud", "repair", "travel":
		return true
	}
	return false
}
func (d expenseData) valid() bool {
	if len(d.Categories) < 1 || len(d.Categories) > maxCategories || d.Items == nil || len(d.Items) > maxExpenses {
		return false
	}
	cats, names, ids := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, c := range d.Categories {
		name := strings.ToLower(c.Name)
		if !idPattern.MatchString(c.ID) || cats[c.ID] || names[name] || !validExpenseText(c.Name, 40) || !validCategoryIcon(c.Icon) {
			return false
		}
		cats[c.ID], names[name] = true, true
	}
	for _, e := range d.Items {
		if !e.valid() || ids[e.ID] || !cats[e.Category] {
			return false
		}
		ids[e.ID] = true
	}
	return true
}

func readExpenses(tx *sql.Tx) (expenseData, error) {
	d := expenseData{Categories: []expenseCategory{}, Items: []expense{}}
	rows, err := tx.Query("SELECT id,name,icon FROM expense_categories ORDER BY rowid")
	if err != nil {
		return d, err
	}
	defer rows.Close()
	for rows.Next() {
		var c expenseCategory
		if err = rows.Scan(&c.ID, &c.Name, &c.Icon); err != nil {
			return d, err
		}
		d.Categories = append(d.Categories, c)
	}
	if err = rows.Err(); err != nil {
		return d, err
	}
	rows, err = tx.Query("SELECT id,kind,company,amount_cents,category_id,period_months,start_month,due_day FROM expense_items ORDER BY rowid")
	if err != nil {
		return d, err
	}
	defer rows.Close()
	for rows.Next() {
		var e expense
		if err = rows.Scan(&e.ID, &e.Kind, &e.Company, &e.Cents, &e.Category, &e.Period, &e.Start, &e.Day); err != nil {
			return d, err
		}
		d.Items = append(d.Items, e)
	}
	return d, rows.Err()
}

func insertExpense(tx *sql.Tx, e expense) error {
	_, err := tx.Exec(`INSERT INTO expense_items(id,kind,company,amount_cents,category_id,period_months,start_month,due_day)
 VALUES(?,?,?,?,?,?,?,?)`, e.ID, e.Kind, e.Company, e.Cents, e.Category, e.Period, e.Start, e.Day)
	return err
}

func replaceExpenses(tx *sql.Tx, d expenseData) error {
	if _, err := tx.Exec("DELETE FROM expense_items; DELETE FROM expense_categories; UPDATE expense_revision SET revision=revision+1 WHERE id=1"); err != nil {
		return err
	}
	for _, c := range d.Categories {
		if _, err := tx.Exec("INSERT INTO expense_categories(id,name,icon) VALUES(?,?,?)", c.ID, c.Name, c.Icon); err != nil {
			return err
		}
	}
	for _, e := range d.Items {
		if err := insertExpense(tx, e); err != nil {
			return err
		}
	}
	return nil
}

func (c expenseChange) apply(tx *sql.Tx) error {
	// Claim the revision first. Any error rolls this increment back too.
	result, err := tx.Exec("UPDATE expense_revision SET revision=revision+1 WHERE id=1 AND revision=?", c.Revision)
	if err != nil {
		return err
	}
	if n, _ := result.RowsAffected(); n != 1 {
		return status(409)
	}
	var ok bool
	switch c.Action {
	case "save":
		e := c.Item
		create := e.ID == ""
		if create {
			e.ID = newID()
		}
		if !e.valid() {
			return status(400)
		}
		if err = tx.QueryRow("SELECT EXISTS(SELECT 1 FROM expense_categories WHERE id=?)", e.Category).Scan(&ok); err != nil {
			return err
		}
		if !ok {
			return status(400)
		}
		if create {
			if err = tx.QueryRow("SELECT count(*) < ? FROM expense_items", maxExpenses).Scan(&ok); err != nil {
				return err
			}
			if !ok {
				return status(400)
			}
			return insertExpense(tx, e)
		}
		result, err = tx.Exec(`UPDATE expense_items SET kind=?,company=?,amount_cents=?,category_id=?,period_months=?,start_month=?,due_day=? WHERE id=?`, e.Kind, e.Company, e.Cents, e.Category, e.Period, e.Start, e.Day, e.ID)
	case "delete":
		result, err = tx.Exec("DELETE FROM expense_items WHERE id=?", c.ID)
	case "addCategory", "editCategory":
		if !validExpenseText(c.Name, 40) || !validCategoryIcon(c.Icon) {
			return status(400)
		}
		editing := c.Action == "editCategory"
		if editing && (!idPattern.MatchString(c.ID) || c.Icon == "") {
			return status(400)
		}
		if !editing && c.ID != "" {
			return status(400)
		}
		rows, queryErr := tx.Query("SELECT name FROM expense_categories WHERE id<>?", c.ID)
		if queryErr != nil {
			return queryErr
		}
		defer rows.Close()
		count := 0
		for rows.Next() {
			var name string
			if err = rows.Scan(&name); err != nil {
				return err
			}
			count++
			if strings.ToLower(name) == strings.ToLower(c.Name) || count >= maxCategories {
				return status(400)
			}
		}
		if err = rows.Err(); err != nil {
			return err
		}
		if editing {
			result, err = tx.Exec("UPDATE expense_categories SET name=?,icon=? WHERE id=?", c.Name, c.Icon, c.ID)
		} else {
			result, err = tx.Exec("INSERT INTO expense_categories(id,name,icon) VALUES(?,?,?)", newID(), c.Name, c.Icon)
		}
	case "removeCategory":
		if err = tx.QueryRow("SELECT count(*)>1 FROM expense_categories").Scan(&ok); err != nil {
			return err
		}
		if !ok || c.ID == c.Target {
			return status(400)
		}
		if c.Target != "" {
			if err = tx.QueryRow("SELECT EXISTS(SELECT 1 FROM expense_categories WHERE id=?)", c.Target).Scan(&ok); err != nil {
				return err
			}
			if !ok {
				return status(400)
			}
			if _, err = tx.Exec("UPDATE expense_items SET category_id=? WHERE category_id=?", c.Target, c.ID); err != nil {
				return err
			}
		}
		result, err = tx.Exec("DELETE FROM expense_categories WHERE id=? AND NOT EXISTS(SELECT 1 FROM expense_items WHERE category_id=?)", c.ID, c.ID)
	default:
		return status(400)
	}
	if err != nil {
		return err
	}
	if n, _ := result.RowsAffected(); n != 1 {
		return status(400)
	}
	return nil
}

func handleExpenses(a *app, who identity, action string, body []byte) (any, error) {
	s := expenseState{Contract: expenseContract, Admin: who.Admin, CSRF: who.CSRF}
	var c expenseChange
	if action == "change" {
		if !who.Admin {
			return s, status(403)
		}
		if err := decodeStrict(body, &c); err != nil {
			return s, err
		}
	}
	tx, err := a.db.Begin()
	if err != nil {
		return s, err
	}
	defer tx.Rollback()
	if action == "change" {
		if err = c.apply(tx); err != nil {
			return s, err
		}
	}
	if s.expenseData, err = readExpenses(tx); err != nil {
		return s, err
	}
	if err = tx.QueryRow("SELECT revision FROM expense_revision WHERE id=1").Scan(&s.Revision); err != nil {
		return s, err
	}
	s.Today = time.Date(1970, 1, 5+a.today(), 0, 0, 0, 0, time.UTC).Format("2006-01-02")
	return s, tx.Commit()
}

func expenseRevision(q querier) (revision string, err error) {
	err = q.QueryRow("SELECT revision FROM expense_revision WHERE id=1").Scan(&revision)
	return revision, err
}

func parseExpenses(raw []byte, _ int) (func(*sql.Tx) error, error) {
	var d expenseData
	if err := decodeStrict(raw, &d); err != nil {
		return nil, err
	}
	if !d.valid() {
		return nil, status(400)
	}
	return func(tx *sql.Tx) error { return replaceExpenses(tx, d) }, nil
}
