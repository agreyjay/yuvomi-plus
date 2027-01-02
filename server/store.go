package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	_ "modernc.org/sqlite"
)

type status int

func (s status) Error() string { return fmt.Sprintf("request refused (%d)", s) }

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

func openDB(path string, day int) (*sql.DB, error) {
	db, err := sql.Open("sqlite", path+"?_pragma=foreign_keys(1)")
	if err != nil {
		return nil, err
	}
	// One connection serializes short transactions. Network calls happen outside them.
	db.SetMaxOpenConns(1)
	if err = migrate(db, day); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

func migrate(db *sql.DB, day int) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var version int
	if err = tx.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	switch version {
	case 0:
		_, err = tx.Exec(`CREATE TABLE cleaning_plan(id INTEGER PRIMARY KEY CHECK(id=1),revision INTEGER NOT NULL,body BLOB NOT NULL);
   CREATE TABLE cleaning_events(seq INTEGER PRIMARY KEY,day INTEGER,task TEXT,name TEXT,room TEXT,actor INTEGER,author TEXT,completed INTEGER);
   CREATE INDEX occurrence ON cleaning_events(day,task,seq);
   PRAGMA user_version=1;`)
		if err != nil {
			return err
		}
		data, err := json.Marshal(starter(day / 7))
		if err != nil {
			return err
		}
		if _, err = tx.Exec("INSERT INTO cleaning_plan VALUES(1,1,?)", data); err != nil {
			return err
		}
		fallthrough
	case 1:
		if err = migrateExpenses(tx); err != nil {
			return err
		}
		fallthrough
	case 2:
		// An empty icon retains the original category's default artwork.
		if _, err = tx.Exec("ALTER TABLE expense_categories ADD COLUMN icon TEXT NOT NULL DEFAULT ''; PRAGMA user_version=3;"); err != nil {
			return err
		}
	case 3:
	default:
		return errors.New("unsupported database schema")
	}
	return tx.Commit()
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
		if c.Revision != s.Revision || c.Day != day {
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
