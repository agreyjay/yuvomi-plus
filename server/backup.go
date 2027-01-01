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
)

const backupLimit = 8 << 20

type event struct {
	record
	Completed *bool `json:"completed"`
}

type backupData struct {
	Format   string       `json:"format"`
	Origin   string       `json:"origin"`
	Plan     plan         `json:"plan"`
	Events   []event      `json:"events"`
	Expenses *expenseData `json:"expenses,omitempty"`
}

type archive struct {
	Data     backupData `json:"data"`
	Checksum string     `json:"sha256"`
}

func (d backupData) checksum() string {
	raw, _ := json.Marshal(d)
	return fmt.Sprintf("%x", sha256.Sum256(raw))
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
		var file archive
		decoder := json.NewDecoder(bytes.NewReader(raw))
		decoder.DisallowUnknownFields()
		if decoder.Decode(&file) != nil || decoder.Decode(new(any)) != io.EOF || file.Checksum != file.Data.checksum() || !file.Data.valid(a.origin, a.today()) {
			return status(400)
		}
		if err = a.replace(file.Data, r.Header.Get("X-Plus-Version")); err != nil {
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
	switch d.Format {
	case "yuvomi-plus/v1":
		if d.Expenses != nil {
			return false
		}
	case "yuvomi-plus/v2":
		if d.Expenses == nil || !d.Expenses.valid() {
			return false
		}
	default:
		return false
	}
	if d.Origin != origin || d.Events == nil || !d.Plan.validate(d.Plan, nil, day/7) {
		return false
	}
	for _, r := range d.Plan.Rooms {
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
	for _, e := range d.Events {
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
	d := backupData{Expenses: &expenses, Format: "yuvomi-plus/v2", Origin: a.origin, Events: []event{}}
	var raw []byte
	if err = tx.QueryRow("SELECT body FROM cleaning_plan WHERE id=1").Scan(&raw); err != nil {
		return nil, "", err
	}
	if err = json.Unmarshal(raw, &d.Plan); err != nil {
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
		d.Events = append(d.Events, e)
	}
	if err = rows.Err(); err != nil {
		return nil, "", err
	}
	data, err := json.Marshal(archive{d, d.checksum()})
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
	raw, err := json.Marshal(d.Plan)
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
	for _, e := range d.Events {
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
