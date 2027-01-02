package main

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"testing"
	"time"
)

func dateDay(date string) int {
	d, err := time.Parse("2006-01-02", date)
	if err != nil {
		panic(err)
	}
	return civilDay(d)
}

func TestRoutinePeriods(t *testing.T) {
	for _, tc := range []struct{ frequency, day, start, end string }{
		{"weekly", "2027-01-03", "2026-12-28", "2027-01-04"},
		{"weekly", "2027-01-04", "2027-01-04", "2027-01-11"},
		{"monthly", "2024-02-29", "2024-02-01", "2024-03-01"},
		{"quarterly", "2027-03-31", "2027-01-01", "2027-04-01"},
		{"quarterly", "2027-04-01", "2027-04-01", "2027-07-01"},
		{"semiannual", "2027-06-30", "2027-01-01", "2027-07-01"},
		{"semiannual", "2027-07-01", "2027-07-01", "2028-01-01"},
		{"annual", "2024-12-31", "2024-01-01", "2025-01-01"},
	} {
		start, end := (routine{Frequency: tc.frequency}).period(dateDay(tc.day))
		if start != dateDay(tc.start) || end != dateDay(tc.end) {
			t.Fatalf("%+v got %d %d", tc, start, end)
		}
	}
}

func TestRoutineLifecycle(t *testing.T) {
	path := filepath.Join(t.TempDir(), "plus.sqlite")
	db := database(t, path)
	day := dateDay("2024-02-27")
	state := readState(t, db, day)
	member := identity{Actor: person{2, "Sam"}, Write: true}
	r := routine{ID: "routine-filter", Name: "Clean filter", Notes: "Dry before fitting", People: []int{2}, Room: state.Rooms[0].ID, Frequency: "monthly"}
	state.Routines = []routine{r}
	save := change{plan: state.plan, Day: day, Revision: state.Revision}
	if _, err := apply(db, day, member, "plan", save); !errors.Is(err, status(403)) {
		t.Fatal(err)
	}
	state, err := apply(db, day, editor(), "plan", save)
	if err != nil || state.RoutineStatus[r.ID].Last != nil || state.RoutineStatus[r.ID].Next != dateDay("2024-03-01") {
		t.Fatal(err, state.RoutineStatus)
	}
	c := change{Revision: state.Revision, Day: day, Task: r.ID, Complete: new(true)}
	if _, err = apply(db, day, identity{}, "completion", c); !errors.Is(err, status(403)) {
		t.Fatal(err)
	}
	state, err = apply(db, day, member, "completion", c)
	if err != nil || !state.RoutineStatus[r.ID].Done || len(state.Log) != 1 || state.Log[0].Room != "Routine · Kitchen" {
		t.Fatal(err, state.Log)
	}
	if _, err = apply(db, day, editor(), "completion", c); err != nil {
		t.Fatal(err)
	}
	undo := c
	undo.Complete = new(false)
	undo.Expected = state.Versions[r.ID]
	state, err = apply(db, day, member, "completion", undo)
	if err != nil || state.RoutineStatus[r.ID].Done || state.RoutineStatus[r.ID].Last != nil {
		t.Fatal(err)
	}
	if _, err = apply(db, day, member, "completion", c); !errors.Is(err, status(409)) {
		t.Fatal("stale retry", err)
	}
	day++
	c.Day = day
	state, err = apply(db, day, member, "completion", c)
	if err != nil || len(state.Log) != 1 {
		t.Fatal(err)
	}
	db.Close()
	db = database(t, path)
	day++
	state = readState(t, db, day)
	if !state.RoutineStatus[r.ID].Done || *state.RoutineStatus[r.ID].Last != day-1 {
		t.Fatal("lost completion")
	}
	c.Day = day
	if _, err = apply(db, day, editor(), "completion", c); !errors.Is(err, status(409)) {
		t.Fatal("second day in period", err)
	}
	state.Routines[0].Room = ""
	state.Routines[0].Name = "Renamed"
	state, err = apply(db, day, editor(), "plan", change{plan: state.plan, Day: day, Revision: state.Revision})
	if err != nil || !state.RoutineStatus[r.ID].Done || state.Log[0].Name != r.Name {
		t.Fatal(err)
	}
	day++
	c.Day, c.Revision = day, state.Revision
	if readState(t, db, day).RoutineStatus[r.ID].Done {
		t.Fatal("did not roll over")
	}
	state, err = apply(db, day, member, "completion", c)
	if err != nil || len(state.Log) != 2 || state.Log[1].Room != "Routine" {
		t.Fatal(err, state.Log)
	}
	state.Routines = nil
	if _, err = apply(db, day, editor(), "plan", change{plan: state.plan, Day: day, Revision: state.Revision}); !errors.Is(err, status(409)) {
		t.Fatal("omitted collection removed routines", err)
	}
	state.Routines = []routine{}
	state, err = apply(db, day, editor(), "plan", change{plan: state.plan, Day: day, Revision: state.Revision})
	if err != nil || len(state.Routines) != 0 || len(state.Log) != 2 {
		t.Fatal("lost history", err)
	}
}

func TestRoutineBackupAndHistoryLimit(t *testing.T) {
	a := fixture(t)
	day := dateDay("2027-01-02")
	a.today = func() int { return day }
	old, _, err := a.export()
	if err != nil {
		t.Fatal(err)
	}
	var initial archive
	if err = json.Unmarshal(old, &initial); err != nil {
		t.Fatal(err)
	}
	s := readState(t, a.db, day)
	r := routine{ID: "routine-annual", Name: "Wash curtains", Days: []int{day % 7}, Frequency: "annual", People: []int{}}
	s.Routines = []routine{r}
	s, err = apply(a.db, day, editor(), "plan", change{plan: s.plan, Day: day, Revision: s.Revision})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = apply(a.db, day, editor(), "completion", change{Revision: s.Revision, Day: day, Task: r.ID, Complete: new(true)}); err != nil {
		t.Fatal(err)
	}
	_, err = a.db.Exec(`WITH RECURSIVE n(i) AS (VALUES(1) UNION ALL SELECT i+1 FROM n WHERE i<501)
 INSERT INTO cleaning_events(day,task,name,room,actor,author,completed)
 SELECT ?, 'cleaning-'||i,'Task','Room',1,'Alex',1 FROM n`, day+1)
	if err != nil {
		t.Fatal(err)
	}
	day += 2
	raw, tag, err := a.export()
	if err != nil {
		t.Fatal(err)
	}
	var file archive
	if err = json.Unmarshal(raw, &file); err != nil || file.Checksum != file.Data.checksum() || !file.Data.valid(a.origin, day) {
		t.Fatal("invalid routine backup", err)
	}
	if err = a.replace(initial.Data, tag); err != nil {
		t.Fatal(err)
	}
	tag, err = currentVersion(a.db)
	if err != nil {
		t.Fatal(err)
	}
	if err = a.replace(file.Data, tag); err != nil {
		t.Fatal(err)
	}
	s = readState(t, a.db, day)
	if len(s.Routines[0].Days) != 1 || s.Routines[0].Days[0] != (day-2)%7 || len(s.Log) != 500 || !s.RoutineStatus[r.ID].Done || *s.RoutineStatus[r.ID].Last != day-2 {
		t.Fatal(s.RoutineStatus)
	}
	for _, alter := range []func(*routine){
		func(r *routine) { r.Days = []int{1, 1} },
		func(r *routine) { r.Days = []int{7} },
		func(r *routine) { r.Frequency = "daily" },
		func(r *routine) { r.Room = "missing-room" },
		func(r *routine) { r.People = []int{-2} },
		func(r *routine) { r.ID = "invalid-task" },
		func(r *routine) { r.Name = " " },
	} {
		bad := r
		alter(&bad)
		file.Data.Plan.Routines = []routine{bad}
		if file.Data.valid(a.origin, day) {
			t.Fatal("accepted invalid backup", bad)
		}
	}
}

func TestRoutinePlanValidation(t *testing.T) {
	s := starter(0)
	r := routine{ID: "routine-check", Name: "Check filter", Frequency: "weekly", People: []int{2}}
	s.Routines = []routine{r}
	if s.validate(plan{}, editor().Members[:1], 0) {
		t.Fatal("unknown assignee accepted")
	}
	if !s.validate(plan{}, editor().Members, 0) {
		t.Fatal("known member rejected")
	}
	if !s.validate(s, editor().Members[:1], 0) {
		t.Fatal("existing assignment lost on roster change")
	}
	s.Routines = append(s.Routines, r)
	if s.validate(plan{}, editor().Members, 0) {
		t.Fatal("duplicate routine")
	}
}

func TestRoutineConcurrentMembers(t *testing.T) {
	db := database(t, ":memory:")
	s := readState(t, db, 0)
	s.Routines = []routine{{ID: "routine-wash", Name: "Wash bedding", Frequency: "weekly", People: []int{}}}
	s, err := apply(db, 0, editor(), "plan", change{plan: s.plan, Revision: s.Revision})
	if err != nil {
		t.Fatal(err)
	}
	results := make(chan error, 2)
	for _, user := range editor().Members {
		go func() {
			_, err := apply(db, 0, identity{Actor: user, Write: true}, "completion", change{Revision: s.Revision, Task: "routine-wash", Complete: new(true)})
			results <- err
		}()
	}
	for range 2 {
		if err := <-results; err != nil {
			t.Fatal(err)
		}
	}
	state := readState(t, db, 0)
	if len(state.Log) != 1 || !state.RoutineStatus["routine-wash"].Done {
		t.Fatal("concurrent completion duplicated or missing")
	}
	other := identity{Actor: person{3, "Other"}, Write: true}
	_, err = apply(db, 0, other, "completion", change{Revision: s.Revision, Task: "routine-wash", Complete: new(false), Expected: state.Versions["routine-wash"]})
	if !errors.Is(err, status(403)) {
		t.Fatal("another member undid the routine", err)
	}
}

func TestBiweeklyRoutine(t *testing.T) {
	a := fixture(t)
	day := dateDay("2026-12-31")
	a.today = func() int { return day }
	s := readState(t, a.db, day)
	const id = "routine-bedding"
	s.Routines = []routine{{ID: id, Name: "Wash bedding", Frequency: "biweekly", People: []int{}, Anchor: 1}}
	save := func() {
		t.Helper()
		var err error
		s, err = apply(a.db, day, editor(), "plan", change{Day: day, Revision: s.Revision, plan: s.plan})
		if err != nil {
			t.Fatal(err)
		}
	}
	save()
	if s.Routines[0].Anchor != day/7 || s.RoutineStatus[id].DueBy != dateDay("2027-01-10") {
		t.Fatal("first deadline", s.Routines, s.RoutineStatus)
	}
	complete := func() error {
		updated, err := apply(a.db, day, editor(), "completion", change{Day: day, Revision: s.Revision, Task: id, Complete: new(true)})
		if err == nil {
			s = updated
		}
		return err
	}
	if err := complete(); err != nil {
		t.Fatal(err)
	}
	day = dateDay("2027-01-04")
	s = readState(t, a.db, day)
	s.Routines[0].Name = "Change sheets"
	s.Routines[0].Anchor = day / 7
	save()
	if !s.RoutineStatus[id].Done || s.RoutineStatus[id].Next != dateDay("2027-01-11") {
		t.Fatal("edit shifted period", s.RoutineStatus)
	}
	if err := complete(); !errors.Is(err, status(409)) {
		t.Fatal("second completion in same period", err)
	}

	raw, tag, err := a.export()
	if err != nil {
		t.Fatal(err)
	}
	var file archive
	if err = json.Unmarshal(raw, &file); err != nil || file.Checksum != file.Data.checksum() || !file.Data.valid(a.origin, day) {
		t.Fatal("biweekly backup", err)
	}
	if err = a.replace(file.Data, tag); err != nil {
		t.Fatal(err)
	}
	day = dateDay("2027-01-10")
	s = readState(t, a.db, day)
	if !s.RoutineStatus[id].Done || s.RoutineStatus[id].Next != day+1 {
		t.Fatal("restore shifted period", s.RoutineStatus)
	}
	file.Data.Plan.Routines[0].Anchor = day/7 + 1
	if file.Data.valid(a.origin, day) {
		t.Fatal("accepted future anchor")
	}
	day++
	s = readState(t, a.db, day)
	if s.RoutineStatus[id].Done || s.RoutineStatus[id].DueBy != day+13 {
		t.Fatal("Monday rollover", s.RoutineStatus)
	}
	if err := complete(); err != nil {
		t.Fatal(err)
	}
	day += 7
	s = readState(t, a.db, day)
	s.Routines[0].Frequency = "weekly"
	save()
	if s.Routines[0].Anchor != 0 || s.RoutineStatus[id].Done {
		t.Fatal("weekly switch", s.RoutineStatus)
	}
	s.Routines[0].Frequency = "biweekly"
	save()
	if s.RoutineStatus[id].DueBy != day+13 || s.RoutineStatus[id].Done {
		t.Fatal("new biweekly cycle", s.RoutineStatus)
	}
}

func TestRoutineWeekdays(t *testing.T) {
	db := database(t, filepath.Join(t.TempDir(), "plus.sqlite"))
	day := dateDay("2024-02-26") // Monday before leap day
	s := readState(t, db, day)
	const id = "routine-filter"
	s.Routines = []routine{{ID: id, Name: "Filter", Frequency: "monthly", Room: s.Rooms[0].ID, People: []int{}, Days: []int{1, 3}}}
	s, err := apply(db, day, editor(), "plan", change{plan: s.plan, Day: day, Revision: s.Revision})
	if err != nil {
		t.Fatal(err)
	}
	st := s.RoutineStatus[id]
	if !st.OffDay || st.DueBy != dateDay("2024-02-29") || st.Next != dateDay("2024-03-05") {
		t.Fatal(st)
	}
	complete := func(d int) error {
		_, err := apply(db, d, editor(), "completion", change{Day: d, Revision: s.Revision, Task: id, Complete: new(true)})
		return err
	}
	if err := complete(day); !errors.Is(err, status(409)) {
		t.Fatal("off day", err)
	}
	if err := complete(day + 1); err != nil {
		t.Fatal(err)
	}
	if err := complete(day + 3); !errors.Is(err, status(409)) {
		t.Fatal("second completion", err)
	}
	st = readState(t, db, dateDay("2024-03-31")).RoutineStatus[id]
	if st.Done || !st.OffDay || st.DueBy != dateDay("2024-03-28") || st.Next != dateDay("2024-04-02") || st.Last == nil || *st.Last != day+1 {
		t.Fatal(st)
	}
}
