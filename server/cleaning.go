package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

const (
	cleaningModule        = "zone-cleaning"
	cleaningPrefix        = apiRoot + cleaningModule + "/"
	cleaningContract      = 1
	cleaningBackupVersion = 1
)

var cleaningFeature = feature{
	id:            cleaningModule,
	writes:        []string{"completion", "plan"},
	contract:      cleaningContract,
	maxBody:       1 << 20,
	members:       true,
	handle:        handleCleaning,
	migrations:    map[int]func(*sql.Tx, int) error{1: createCleaning},
	revision:      cleaningRevision,
	backupVersion: cleaningBackupVersion,
	export:        exportCleaning,
	parse:         parseCleaning,
}

type change struct {
	plan
	Revision int    `json:"revision"`
	Day      int    `json:"day"`
	Task     string `json:"task"`
	Complete *bool  `json:"complete"`
	Expected int64  `json:"expected"`
}
type record struct {
	Day   int    `json:"day"`
	Task  string `json:"task"`
	Name  string `json:"name"`
	Room  string `json:"room"`
	Actor int    `json:"actor"`
	By    string `json:"by"`
}
type snapshot struct {
	RoutineStatus map[string]routineState `json:"routineStatus"`
	plan
	identity
	Contract int              `json:"contract"`
	Revision int              `json:"revision"`
	Day      int              `json:"day"`
	Log      []record         `json:"log"`
	Versions map[string]int64 `json:"versions"`
	Due      map[int][]item   `json:"due"`
}

func createCleaning(tx *sql.Tx, day int) error {
	_, err := tx.Exec(`CREATE TABLE cleaning_plan(id INTEGER PRIMARY KEY CHECK(id=1),revision INTEGER NOT NULL,body BLOB NOT NULL);
   CREATE TABLE cleaning_events(seq INTEGER PRIMARY KEY,day INTEGER,task TEXT,name TEXT,room TEXT,actor INTEGER,author TEXT,completed INTEGER);
   CREATE INDEX occurrence ON cleaning_events(day,task,seq);`)
	if err != nil {
		return err
	}
	data, err := json.Marshal(starter(day / 7))
	if err != nil {
		return err
	}
	_, err = tx.Exec("INSERT INTO cleaning_plan VALUES(1,1,?)", data)
	return err
}

func handleCleaning(a *app, who identity, action string, body []byte) (any, error) {
	var c change
	if action != "state" {
		if err := decodeStrict(body, &c); err != nil {
			return nil, err
		}
	}
	s, err := apply(a.db, a.today(), who, action, c)
	s.Contract = cleaningContract
	return s, err
}

func apply(db *sql.DB, day int, who identity, action string, c change) (snapshot, error) {
	s := snapshot{Day: day, identity: who, Versions: map[string]int64{}, Log: []record{}, Due: map[int][]item{}}
	tx, err := db.Begin()
	if err != nil {
		return s, err
	}
	defer tx.Rollback()
	var raw []byte
	if err = tx.QueryRow("SELECT revision,body FROM cleaning_plan WHERE id=1").Scan(&s.Revision, &raw); err != nil {
		return s, err
	}
	if err = json.Unmarshal(raw, &s.plan); err != nil {
		return s, err
	}
	if action != "state" {
		if !who.Write || action == "plan" && !who.Admin {
			return s, status(403)
		}
		// The plan's revision guards only plan edits. A check-off depends on its
		// own task, which complete checks against the current plan and log.
		if c.Day != day || action == "plan" && c.Revision != s.Revision {
			return s, status(409)
		}
		switch action {
		case "plan":
			// An older client may omit the collection. Only an explicit empty
			// array may remove the last routine.
			if len(s.Routines) > 0 && c.Routines == nil {
				return s, status(409)
			}
			if !c.validate(s.plan, who.Members, day/7) {
				return s, status(400)
			}
			s.plan = c.plan
			s.Revision++
			raw, err = json.Marshal(s.plan)
			if err != nil {
				return s, err
			}
			if _, err = tx.Exec("UPDATE cleaning_plan SET revision=?,body=? WHERE id=1", s.Revision, raw); err != nil {
				return s, err
			}
		case "completion":
			if err = s.complete(tx, c); err != nil {
				return s, err
			}
		default:
			return s, status(404)
		}
	}
	if err = s.routineStatus(tx); err != nil {
		return s, err
	}
	if err = s.history(tx); err != nil {
		return s, err
	}
	if err = tx.Commit(); err != nil {
		return s, err
	}
	for d := day - day%7; d < day-day%7+35; d++ {
		s.Due[d] = s.schedule(d)
	}
	return s, nil
}

func (s snapshot) complete(tx *sql.Tx, c change) error {
	if c.Complete == nil || !idPattern.MatchString(c.Task) {
		return status(400)
	}
	var seq int64
	var actor int
	var done bool
	var name, roomName string
	err := tx.QueryRow("SELECT seq,actor,completed,name,room FROM cleaning_events WHERE day=? AND task=? ORDER BY seq DESC LIMIT 1", s.Day, c.Task).Scan(&seq, &actor, &done, &name, &roomName)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if !*c.Complete && !s.Admin && actor != s.Actor.ID {
		return status(403)
	}
	if done == *c.Complete {
		return nil
	} // A duplicate must not change attribution.
	if seq != c.Expected {
		return status(409)
	}
	if *c.Complete && strings.HasPrefix(c.Task, "routine-") {
		name, roomName, err = s.routineCompletion(tx, c.Task)
		if err != nil {
			return err
		}
	} else if *c.Complete {
		eligible := false
		for _, row := range s.schedule(s.Day) {
			if row.Task == c.Task {
				eligible = true
				break
			}
		}
		if !eligible {
			return status(409)
		}
		for _, r := range s.Rooms {
			for _, t := range r.Tasks {
				if t.ID == c.Task {
					name = t.Name
					roomName = r.Name
				}
			}
		}
	}
	_, err = tx.Exec("INSERT INTO cleaning_events(day,task,name,room,actor,author,completed) VALUES(?,?,?,?,?,?,?)", s.Day, c.Task, name, roomName, s.Actor.ID, s.Actor.Name, *c.Complete)
	return err
}

func (s *snapshot) history(tx *sql.Tx) error {
	rows, err := tx.Query(`SELECT seq,day,task,name,room,actor,author,completed FROM cleaning_events e
 WHERE seq=(SELECT max(seq) FROM cleaning_events WHERE day=e.day AND task=e.task)
 AND (day=? OR completed=1) ORDER BY day DESC,seq DESC`, s.Day)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var r record
		var seq int64
		var done bool
		if err = rows.Scan(&seq, &r.Day, &r.Task, &r.Name, &r.Room, &r.Actor, &r.By, &done); err != nil {
			return err
		}
		if r.Day == s.Day {
			s.Versions[r.Task] = seq
		} else if len(s.Log) >= 500 {
			break
		}
		if done {
			s.Log = append(s.Log, r)
		}
	}
	for i, j := 0, len(s.Log)-1; i < j; i, j = i+1, j-1 {
		s.Log[i], s.Log[j] = s.Log[j], s.Log[i]
	}
	return rows.Err()
}

type event struct {
	record
	Completed *bool `json:"completed"`
}
type cleaningData struct {
	Plan   plan    `json:"plan"`
	Events []event `json:"events"`
}

func cleaningRevision(q querier) (string, error) {
	var rev, seq int64
	err := q.QueryRow("SELECT revision,(SELECT coalesce(max(seq),0) FROM cleaning_events) FROM cleaning_plan WHERE id=1").Scan(&rev, &seq)
	return fmt.Sprintf("%d-%d", rev, seq), err
}

func exportCleaning(tx *sql.Tx) (any, error) {
	d := cleaningData{Events: []event{}}
	var raw []byte
	if err := tx.QueryRow("SELECT body FROM cleaning_plan WHERE id=1").Scan(&raw); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(raw, &d.Plan); err != nil {
		return nil, err
	}
	rows, err := tx.Query("SELECT day,task,name,room,actor,author,completed FROM cleaning_events ORDER BY seq")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	size := len(raw)
	for rows.Next() {
		var e event
		if err = rows.Scan(&e.Day, &e.Task, &e.Name, &e.Room, &e.Actor, &e.By, &e.Completed); err != nil {
			return nil, err
		}
		size += len(e.Task) + len(e.Name) + len(e.Room) + len(e.By) + 64
		if size > backupLimit {
			return nil, status(413)
		}
		d.Events = append(d.Events, e)
	}
	return d, rows.Err()
}

func parseCleaning(raw []byte, day int) (func(*sql.Tx) error, error) {
	var d cleaningData
	if err := decodeStrict(raw, &d); err != nil {
		return nil, err
	}
	if !d.valid(day) {
		return nil, status(400)
	}
	return d.replace, nil
}

func (d cleaningData) valid(day int) bool {
	// Validate references within the saved plan while retaining cycle anchors
	// and assignments to people who have since left this household.
	if d.Events == nil || !d.Plan.validate(d.Plan, nil, day/7) {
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

func (d cleaningData) replace(tx *sql.Tx) error {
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
	return nil
}
