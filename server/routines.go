package main

import (
	"database/sql"
	"slices"
	"time"
)

// Routines share the plan and event log but have their own calendar periods.
// The room link is descriptive and never restricts eligibility to zone days.
type routine struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Notes     string `json:"notes"`
	People    []int  `json:"people"`
	Room      string `json:"room"`
	Frequency string `json:"frequency"`
	Days      []int  `json:"days,omitempty"`
	Anchor    int    `json:"anchor,omitempty"` // Household week when Biweekly was selected.
}

type routineState struct {
	OffDay bool `json:"offDay"`
	Last   *int `json:"last"`
	Done   bool `json:"done"`
	DueBy  int  `json:"dueBy"`
	Next   int  `json:"next"`
}

func (r routine) allowed(day int) bool {
	return len(r.Days) == 0 || slices.Contains(r.Days, day%7)
}

var daysPerPeriod = map[string]int{"weekly": 7, "biweekly": 14}
var monthsPerPeriod = map[string]int{"monthly": 1, "quarterly": 3, "semiannual": 6, "annual": 12}

// Return the inclusive start and exclusive end as household civil days.
// UTC here is a calendar for arithmetic, independent of DST or browser zone.
func (r routine) period(day int) (int, int) {
	if days := daysPerPeriod[r.Frequency]; days != 0 {
		// The anchor counts Mondays continuously across calendar years.
		start := day - (day-7*r.Anchor)%days
		return start, start + days
	}
	n := monthsPerPeriod[r.Frequency]
	date := time.Date(1970, 1, 5+day, 0, 0, 0, 0, time.UTC)
	month := 1 + (int(date.Month())-1)/n*n
	start := time.Date(date.Year(), time.Month(month), 1, 0, 0, 0, 0, time.UTC)
	return civilDay(start), civilDay(start.AddDate(0, n, 0))
}

// Use the full event log, including completions beyond the history page limit.
// An undo supersedes only the event for the same task and household day.
const activeRoutineDays = `SELECT task,day FROM cleaning_events e
 WHERE task GLOB 'routine-*' AND completed=1
 AND seq=(SELECT max(seq) FROM cleaning_events WHERE task=e.task AND day=e.day)`

func (s *snapshot) routineStatus(tx *sql.Tx) error {
	s.RoutineStatus = make(map[string]routineState, len(s.Routines))
	if len(s.Routines) == 0 {
		return nil
	}
	rows, err := tx.Query("SELECT task,max(day) FROM ("+activeRoutineDays+") WHERE day<=? GROUP BY task", s.Day)
	if err != nil {
		return err
	}
	defer rows.Close()
	last := map[string]int{}
	for rows.Next() {
		var id string
		var day int
		if err = rows.Scan(&id, &day); err != nil {
			return err
		}
		last[id] = day
	}
	if err = rows.Err(); err != nil {
		return err
	}
	for _, r := range s.Routines {
		start, end := r.period(s.Day)
		// Every period spans at least a week. Keep the calendar boundaries
		// for completion history, but show the last and first eligible dates.
		state := routineState{DueBy: end - 1, Next: end, OffDay: !r.allowed(s.Day)}
		for state.DueBy > start && !r.allowed(state.DueBy) {
			state.DueBy--
		}
		for state.Next < end+6 && !r.allowed(state.Next) {
			state.Next++
		}
		if d, ok := last[r.ID]; ok {
			state.Last = &d
			state.Done = d >= start
		}
		s.RoutineStatus[r.ID] = state
	}
	return nil
}

// The existing per-day completion handler deals with same-day retries and
// undo. Block a second completion on another day of this same period.
func (s snapshot) routineCompletion(tx *sql.Tx, taskID string) (string, string, error) {
	for _, r := range s.Routines {
		if r.ID != taskID {
			continue
		}
		if !r.allowed(s.Day) {
			return "", "", status(409)
		}
		start, _ := r.period(s.Day)
		var done bool
		err := tx.QueryRow("SELECT EXISTS(SELECT 1 FROM ("+activeRoutineDays+") WHERE task=? AND day>=? AND day<?)", taskID, start, s.Day).Scan(&done)
		if err != nil {
			return "", "", err
		}
		if done {
			return "", "", status(409)
		}
		label := "Routine"
		for _, room := range s.Rooms {
			if room.ID == r.Room {
				label += " · " + room.Name
				break
			}
		}
		return r.Name, label, nil
	}
	return "", "", status(409)
}
