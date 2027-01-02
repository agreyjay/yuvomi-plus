package main

import (
	"bytes"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"regexp"
)

const backupLimit = 8 << 20

type event struct {
	record
	Completed *bool `json:"completed"`
}

// Raise a feature's backup version when its saved data changes, and keep
// decodeBackup able to read the earlier ones.
const (
	backupFormat          = "yuvomi-plus/v3"
	cleaningBackupVersion = 1
	expenseBackupVersion  = 1
)

type cleaningData struct {
	Plan   plan    `json:"plan"`
	Events []event `json:"events"`
}

// A nil Expenses means the file predates that feature and leaves it alone.
type backupData struct {
	Origin   string
	Cleaning cleaningData
	Expenses *expenseData
}

// The checksum covers the data exactly as saved, never a re-encoding of it, so
// later changes to these types can't invalidate existing files.
type archive struct {
	Data     json.RawMessage `json:"data"`
	Checksum string          `json:"sha256"`
}
type section struct {
	Version int             `json:"version"`
	Data    json.RawMessage `json:"data"`
}
type sectionedData struct {
	Format   string             `json:"format"`
	Origin   string             `json:"origin"`
	Features map[string]section `json:"features"`
}

func checksum(data []byte) string {
	return fmt.Sprintf("%x", sha256.Sum256(data))
}

func (d backupData) encode() ([]byte, error) {
	cleaning, err := json.Marshal(d.Cleaning)
	if err != nil {
		return nil, err
	}
	expenses, err := json.Marshal(d.Expenses)
	if err != nil {
		return nil, err
	}
	data, err := json.Marshal(sectionedData{backupFormat, d.Origin, map[string]section{
		cleaningModule: {cleaningBackupVersion, cleaning},
		expenseModule:  {expenseBackupVersion, expenses},
	}})
	if err != nil {
		return nil, err
	}
	return json.Marshal(archive{data, checksum(data)})
}

var anyBackupFormat = regexp.MustCompile(`^yuvomi-plus/v[1-9][0-9]*$`)

// Return 400 for a damaged or unrelated file and 422 for an intact one that
// this version can't read, which is usually from a newer companion.
func decodeBackup(raw []byte) (backupData, error) {
	var d backupData
	var file archive
	if err := decodeStrict(raw, &file); err != nil {
		return d, err
	}
	// Ignore whitespace, such as from a file that was reformatted for reading.
	var data bytes.Buffer
	if json.Compact(&data, file.Data) != nil || file.Checksum != checksum(data.Bytes()) {
		return d, status(400)
	}
	var head struct{ Format string }
	if json.Unmarshal(data.Bytes(), &head) != nil {
		return d, status(400)
	}
	switch head.Format {
	case "yuvomi-plus/v1", "yuvomi-plus/v2":
		var old struct {
			Format, Origin string
			cleaningData
			Expenses *expenseData
		}
		if err := decodeStrict(data.Bytes(), &old); err != nil {
			return d, err
		}
		if (old.Expenses != nil) != (head.Format == "yuvomi-plus/v2") {
			return d, status(400)
		}
		return backupData{old.Origin, old.cleaningData, old.Expenses}, nil
	case backupFormat:
		var saved sectionedData
		if err := decodeStrict(data.Bytes(), &saved); err != nil {
			return d, err
		}
		cleaning, hasCleaning := saved.Features[cleaningModule]
		expenses, hasExpenses := saved.Features[expenseModule]
		if !hasCleaning || !hasExpenses {
			return d, status(400)
		}
		if len(saved.Features) != 2 || cleaning.Version != cleaningBackupVersion || expenses.Version != expenseBackupVersion {
			return d, status(422)
		}
		d.Origin, d.Expenses = saved.Origin, new(expenseData)
		if err := decodeStrict(cleaning.Data, &d.Cleaning); err != nil {
			return d, err
		}
		return d, decodeStrict(expenses.Data, d.Expenses)
	}
	if anyBackupFormat.MatchString(head.Format) {
		return d, status(422)
	}
	return d, status(400)
}

func (a *app) transfer(w http.ResponseWriter, r *http.Request) error {
	restore := r.URL.Path == adminPrefix+"restore"
	if restore && r.Method != "POST" || !restore && r.Method != "GET" && r.Method != "HEAD" {
		return status(405)
	}
	who, err := a.authenticate(r, adminModule)
	if err != nil {
		return err
	}
	if !who.Admin || !who.Write {
		return status(403)
	}
	if restore {
		media, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if media != "application/json" {
			return status(415)
		}
		raw, err := io.ReadAll(io.LimitReader(r.Body, backupLimit+1))
		if err != nil {
			return status(400)
		}
		if len(raw) > backupLimit {
			return status(413)
		}
		data, err := decodeBackup(raw)
		if err != nil {
			return err
		}
		if !data.valid(a.origin, a.today()) {
			return status(400)
		}
		if err = a.replace(data, r.Header.Get("X-Plus-Version")); err != nil {
			return err
		}
		w.WriteHeader(204)
		return nil
	}
	var data []byte
	var tag string
	if r.Method == "HEAD" {
		tag, err = currentVersion(a.db)
	} else {
		data, tag, err = a.export()
	}
	if err != nil {
		return err
	}
	w.Header().Set("X-Plus-Version", tag)
	w.Header().Set("X-Plus-CSRF", who.CSRF)
	setCSRFCookie(w, who.CSRF)
	_, err = w.Write(data)
	return err
}

func (d backupData) valid(origin string, day int) bool {
	// Validate references within the saved plan while retaining cycle anchors
	// and assignments to people who have since left this household.
	if d.Expenses != nil && !d.Expenses.valid() {
		return false
	}
	saved := d.Cleaning
	if d.Origin != origin || saved.Events == nil || !saved.Plan.validate(saved.Plan, nil, day/7) {
		return false
	}
	for _, r := range saved.Plan.Rooms {
		for _, t := range r.Tasks {
			if t.Anchor < 0 || t.Anchor > day/7 {
				return false
			}
			for _, id := range t.People {
				if id <= 0 {
					return false
				}
			}
		}
	}
	for _, e := range saved.Events {
		if e.Completed == nil || e.Actor <= 0 || e.Day < 0 || e.Day > day || !idPattern.MatchString(e.Task) || e.Name == "" || e.Room == "" {
			return false
		}
	}
	return true
}

func (a *app) export() ([]byte, string, error) {
	tx, err := a.db.Begin()
	if err != nil {
		return nil, "", err
	}
	defer tx.Rollback()
	expenses, err := readExpenses(tx)
	if err != nil {
		return nil, "", err
	}
	d := backupData{Expenses: &expenses, Origin: a.origin, Cleaning: cleaningData{Events: []event{}}}
	var raw []byte
	if err = tx.QueryRow("SELECT body FROM cleaning_plan WHERE id=1").Scan(&raw); err != nil {
		return nil, "", err
	}
	if err = json.Unmarshal(raw, &d.Cleaning.Plan); err != nil {
		return nil, "", err
	}
	rows, err := tx.Query("SELECT day,task,name,room,actor,author,completed FROM cleaning_events ORDER BY seq")
	if err != nil {
		return nil, "", err
	}
	defer rows.Close()
	size := len(raw)
	for rows.Next() {
		var e event
		if err = rows.Scan(&e.Day, &e.Task, &e.Name, &e.Room, &e.Actor, &e.By, &e.Completed); err != nil {
			return nil, "", err
		}
		size += len(e.Task) + len(e.Name) + len(e.Room) + len(e.By) + 64
		if size > backupLimit {
			return nil, "", status(413)
		}
		d.Cleaning.Events = append(d.Cleaning.Events, e)
	}
	if err = rows.Err(); err != nil {
		return nil, "", err
	}
	data, err := d.encode()
	if err != nil {
		return nil, "", err
	}
	if len(data) > backupLimit {
		return nil, "", status(413)
	}
	tag, err := currentVersion(tx)
	return data, tag, err
}

func (a *app) replace(d backupData, expected string) error {
	tx, err := a.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	tag, err := currentVersion(tx)
	if err != nil {
		return err
	}
	if expected != tag {
		return status(409)
	}
	raw, err := json.Marshal(d.Cleaning.Plan)
	if err != nil {
		return err
	}
	if _, err = tx.Exec("UPDATE cleaning_plan SET body=?,revision=revision+1 WHERE id=1", raw); err != nil {
		return err
	}
	if _, err = tx.Exec("DELETE FROM cleaning_events"); err != nil {
		return err
	}
	stmt, err := tx.Prepare("INSERT INTO cleaning_events(day,task,name,room,actor,author,completed) VALUES(?,?,?,?,?,?,?)")
	if err != nil {
		return err
	}
	defer stmt.Close()
	for _, e := range d.Cleaning.Events {
		if _, err = stmt.Exec(e.Day, e.Task, e.Name, e.Room, e.Actor, e.By, *e.Completed); err != nil {
			return err
		}
	}
	// Version 1 archives predate Expenses and must never erase that feature.
	if d.Expenses != nil {
		if err = replaceExpenses(tx, *d.Expenses); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func currentVersion(q interface{ QueryRow(string, ...any) *sql.Row }) (string, error) {
	var rev, seq, expenseRev int64
	err := q.QueryRow("SELECT revision,(SELECT coalesce(max(seq),0) FROM cleaning_events),(SELECT revision FROM expense_revision WHERE id=1) FROM cleaning_plan WHERE id=1").Scan(&rev, &seq, &expenseRev)
	return fmt.Sprintf(`"%d-%d-%d"`, rev, seq, expenseRev), err
}
