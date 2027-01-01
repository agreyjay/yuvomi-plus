package main

import (
	"database/sql"
	"errors"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func database(t *testing.T, path string) *sql.DB {
	t.Helper()
	db, err := openDB(path, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}
func editor() identity {
	return identity{Actor: person{1, "Editor"}, Admin: true, Write: true, Members: []person{{1, "Editor"}, {2, "Member"}}}
}
func readState(t *testing.T, db *sql.DB, day int) snapshot {
	t.Helper()
	s, err := apply(db, day, editor(), "state", change{})
	if err != nil {
		t.Fatal(err)
	}
	return s
}
func mark(taskID string) change { return change{Revision: 1, Task: taskID, Complete: new(true)} }

func TestHouseholdDay(t *testing.T) {
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	day := func(s string) int {
		now, err := time.Parse(time.RFC3339, s)
		if err != nil {
			t.Fatal(err)
		}
		return civilDay(now.In(loc))
	}
	if day("2026-03-09T03:59:00Z")%7 != 6 || day("2026-03-09T04:00:00Z")%7 != 0 {
		t.Fatal("wrong Monday boundary")
	}
	if day("2026-11-01T05:30:00Z") != day("2026-11-01T06:30:00Z") {
		t.Fatal("repeated hour")
	}
	if day("2024-03-01T12:00:00Z")-day("2024-02-28T12:00:00Z") != 2 {
		t.Fatal("leap day")
	}
	if day("2027-01-01T12:00:00Z")-day("2026-12-31T12:00:00Z") != 1 {
		t.Fatal("year boundary")
	}
}

func TestSharedRooms(t *testing.T) {
	p := starter(0)
	if len(p.Rooms) != 22 || len(p.Zones) != 7 {
		t.Fatal("starter plan")
	}
	p.Zones[1].Rooms = append(p.Zones[1].Rooms, p.Rooms[0].ID)
	p.Zones[1].Days = []int{0, 1}
	target := &p.Rooms[0].Tasks[0]
	count := func(day int) int {
		n := 0
		for _, r := range p.schedule(day) {
			if r.Task == target.ID {
				n++
			}
		}
		return n
	}
	if count(0) != 1 || count(1) != 1 || count(2) != 0 {
		t.Fatal("inheritance or double count")
	}
	target.Days = []int{1, 2}
	if count(0) != 0 || count(2) != 0 {
		t.Fatal("weekday restriction")
	}
	for every := 1; every <= 4; every++ {
		target.Every = every
		for week := 0; week < 13; week++ {
			if (count(week*7+1) == 1) != (week%every == 0) {
				t.Fatal("interval", every, week)
			}
		}
	}
	target.Enabled = false
	if count(1) != 0 {
		t.Fatal("disabled task")
	}
}

func TestConcurrentCompletions(t *testing.T) {
	db := database(t, ":memory:")
	s := readState(t, db, 0)
	first, second := mark(s.Due[0][0].Task), mark(s.Due[0][1].Task)
	member := identity{Actor: person{2, "Member"}, Write: true}
	var wg sync.WaitGroup
	for _, c := range []change{first, second, first} {
		wg.Go(func() {
			if _, err := apply(db, 0, member, "completion", c); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	s = readState(t, db, 0)
	if len(s.Log) != 2 {
		t.Fatal(s.Log)
	}
	if _, err := apply(db, 0, editor(), "completion", first); err != nil {
		t.Fatal(err)
	}
	if readState(t, db, 0).Log[0].Actor != 2 {
		t.Fatal("retry changed attribution")
	}
	undo := first
	undo.Complete = new(false)
	undo.Expected = s.Versions[first.Task]
	if _, err := apply(db, 0, identity{Actor: person{3, "Other"}, Write: true}, "completion", undo); !errors.Is(err, status(403)) {
		t.Fatal(err)
	}
	if _, err := apply(db, 0, member, "completion", undo); err != nil {
		t.Fatal(err)
	}
	if _, err := apply(db, 0, member, "completion", first); !errors.Is(err, status(409)) {
		t.Fatal("stale retry", err)
	}
	if _, err := apply(db, 1, member, "completion", second); !errors.Is(err, status(409)) {
		t.Fatal("stale day", err)
	}
	if _, err := apply(db, 0, member, "completion", mark(s.Due[1][0].Task)); !errors.Is(err, status(409)) {
		t.Fatal("wrong day", err)
	}
}

func TestPersistenceAndValidation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "plus.sqlite")
	db := database(t, path)
	s := readState(t, db, 0)
	if _, err := apply(db, 0, editor(), "completion", mark(s.Due[0][0].Task)); err != nil {
		t.Fatal(err)
	}
	db.Close()
	db = database(t, path)
	s = readState(t, db, 7)
	if len(s.Log) != 1 || len(s.Versions) != 0 {
		t.Fatal("next occurrence")
	}
	c := change{plan: s.plan, Day: 7, Revision: 1}
	target := &c.Rooms[0].Tasks[0]
	target.People = []int{999}
	if _, err := apply(db, 7, editor(), "plan", c); !errors.Is(err, status(400)) {
		t.Fatal("unknown assignee", err)
	}
	target.People = []int{2}
	target.Every = 3
	target.Anchor = 999
	c.Rooms[0].Name = "New room name"
	saved, err := apply(db, 7, editor(), "plan", c)
	if err != nil || saved.Rooms[0].Tasks[0].Anchor != 1 || saved.Log[0].Room != "Kitchen" {
		t.Fatal("history or anchor", err)
	}
	if _, err := apply(db, 7, editor(), "plan", c); !errors.Is(err, status(409)) {
		t.Fatal("stale plan", err)
	}
	c = change{plan: plan{Rooms: []room{}, Zones: []zone{}}, Day: 7, Revision: 2}
	if _, err := apply(db, 7, editor(), "plan", c); err != nil {
		t.Fatal(err)
	}
	db.Close()
	db = database(t, path)
	if len(readState(t, db, 7).Rooms) != 0 {
		t.Fatal("reseeded deleted plan")
	}
}
