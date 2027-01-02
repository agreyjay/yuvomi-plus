package main

import (
	"crypto/rand"
	"encoding/hex"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

type person struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}
type plan struct {
	Zones    []zone    `json:"zones"`
	Rooms    []room    `json:"rooms"`
	Routines []routine `json:"routines,omitempty"`
}
type zone struct {
	ID    string   `json:"id"`
	Name  string   `json:"name"`
	Color string   `json:"color"`
	Days  []int    `json:"days"`
	Rooms []string `json:"rooms"`
}
type room struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Tasks []task `json:"tasks"`
}
type task struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Notes   string `json:"notes"`
	Days    []int  `json:"days"`
	People  []int  `json:"people"`
	Enabled bool   `json:"enabled"`
	Every   int    `json:"every"`
	Anchor  int    `json:"anchor"`
}

// Day zero is Monday, 1970-01-05. Local civil dates survive DST changes.
func civilDay(now time.Time) int {
	y, m, d := now.Date()
	return int(time.Date(y, m, d, 0, 0, 0, 0, time.UTC).Unix()/86400) - 4
}

type item struct {
	Zone string `json:"zone"`
	Room string `json:"room"`
	Task string `json:"task"`
}

func (p plan) schedule(day int) []item {
	rooms := map[string]room{}
	for _, r := range p.Rooms {
		rooms[r.ID] = r
	}
	rows := []item{}
	for _, z := range p.Zones {
		if !slices.Contains(z.Days, day%7) {
			continue
		}
		for _, id := range z.Rooms {
			r, ok := rooms[id]
			if !ok {
				continue
			}
			delete(rooms, id) // First matching zone owns the shared room for this day.
			for _, t := range r.Tasks {
				if !t.Enabled || (len(t.Days) > 0 && !slices.Contains(t.Days, day%7)) {
					continue
				}
				if (day/7-t.Anchor)%t.Every == 0 {
					rows = append(rows, item{z.ID, id, t.ID})
				}
			}
		}
	}
	return rows
}

var idPattern = regexp.MustCompile("^[a-zA-Z0-9-]{8,64}$")
var colorPattern = regexp.MustCompile("^#[0-9a-fA-F]{6}$")

func unique[T comparable](list []T, allowed func(T) bool) bool {
	if list == nil {
		return false
	}
	seen := map[T]bool{}
	for _, v := range list {
		if seen[v] || !allowed(v) {
			return false
		}
		seen[v] = true
	}
	return true
}

// Preserve anchors across moves and renames. Only the server chooses a new cycle.
func (p plan) validate(previous plan, members []person, week int) bool {
	if p.Rooms == nil || p.Zones == nil || len(p.Zones) > 200 || len(p.Rooms) > 500 {
		return false
	}
	ids := map[string]bool{}
	valid := func(id, name string) bool {
		if ids[id] || !idPattern.MatchString(id) || strings.TrimSpace(name) == "" || utf8.RuneCountInString(name) > 160 {
			return false
		}
		ids[id] = true
		return true
	}
	known := map[int]bool{}
	for _, m := range members {
		known[m.ID] = true
	}
	old := map[string]task{}
	for _, r := range previous.Rooms {
		for _, t := range r.Tasks {
			old[t.ID] = t
		}
	}
	rooms := map[string]bool{}
	weekday := func(d int) bool { return d >= 0 && d < 7 }
	count := len(p.Routines)
	if count > 2000 {
		return false
	}
	for _, r := range p.Rooms {
		count += len(r.Tasks)
		if !valid(r.ID, r.Name) || r.Tasks == nil || count > 2000 {
			return false
		}
		rooms[r.ID] = true
		for i := range r.Tasks {
			t := &r.Tasks[i]
			prior := old[t.ID]
			if strings.HasPrefix(t.ID, "routine-") || !valid(t.ID, t.Name) || t.Every < 1 || t.Every > 4 || !unique(t.Days, weekday) || utf8.RuneCountInString(t.Notes) > 2000 {
				return false
			}
			if !unique(t.People, func(id int) bool { return known[id] || slices.Contains(prior.People, id) }) {
				return false
			}
			t.Anchor = week
			if t.Every == prior.Every {
				t.Anchor = prior.Anchor
			}
		}
	}
	oldRoutines := map[string]routine{}
	for _, r := range previous.Routines {
		oldRoutines[r.ID] = r
	}
	for i := range p.Routines {
		r := &p.Routines[i]
		prior := oldRoutines[r.ID]
		if !strings.HasPrefix(r.ID, "routine-") || !valid(r.ID, r.Name) || utf8.RuneCountInString(r.Notes) > 2000 ||
			(r.Room != "" && !rooms[r.Room]) || (daysPerPeriod[r.Frequency] == 0 && monthsPerPeriod[r.Frequency] == 0) {
			return false
		}
		if (r.Days != nil && !unique(r.Days, weekday)) || !unique(r.People, func(id int) bool { return id > 0 && (known[id] || slices.Contains(prior.People, id)) }) {
			return false
		}
		r.Anchor = 0
		if r.Frequency == "biweekly" {
			r.Anchor = week
			if prior.Frequency == "biweekly" {
				r.Anchor = prior.Anchor
			}
		}
		if r.Anchor < 0 || r.Anchor > week {
			return false
		}
	}
	for _, z := range p.Zones {
		if !valid(z.ID, z.Name) || !colorPattern.MatchString(z.Color) || !unique(z.Days, weekday) || !unique(z.Rooms, func(id string) bool { return rooms[id] }) {
			return false
		}
	}
	return true
}

func newID() string {
	var b [16]byte
	rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

func starter(week int) plan {
	groups := [][]string{
		{"Kitchen|Wipe countertops|Clean the microwave|Scrub the sink|Mop the floor", "Pantry|Check expiration dates|Wipe one shelf"},
		{"Entryway and stairs|Sweep the steps|Wipe the handrail", "Hallway|Dust trim|Vacuum the runner", "Living room|Vacuum sofa cushions|Dust shelves"},
		{"Main bathroom|Scrub the shower|Polish the mirror", "Hall bathroom|Clean the sink|Replace hand towels", "Laundry room|Wipe the washer seal", "Back entryway|Shake out the mat"},
		{"Home office|Clear the desk|Wipe the keyboard|Vacuum the floor", "Study|Dust the monitors|Clear the desk|Empty the wastebasket"},
		{"Main bedroom|Change the sheets|Dust nightstands|Vacuum under the bed", "Spare bedroom|Air out bedding|Wipe windowsills"},
		{"Garage|Sweep the floor|Put tools away", "Car|Vacuum floor mats", "Workshop|Dust surfaces", "Houseplants|Check soil moisture"},
		{"Pet area|Wash bowls", "Cat area|Clean litter mats", "Porch|Sweep the steps", "Garden|Weed one bed", "Yard|Collect fallen branches"},
	}
	colors := []string{"#cd4463", "#cd6623", "#a47710", "#21875e", "#3977cc", "#7254c8", "#b34296"}
	var p plan
	for i, group := range groups {
		z := zone{ID: newID(), Name: "Zone " + string(rune('1'+i)), Days: []int{i}, Color: colors[i]}
		for _, line := range group {
			fields := strings.Split(line, "|")
			r := room{ID: newID(), Name: fields[0]}
			for j, name := range fields[1:] {
				every := 1
				if j == 2 {
					every = 2
				}
				r.Tasks = append(r.Tasks, task{ID: newID(), Name: name, People: []int{}, Days: []int{}, Every: every, Anchor: week, Enabled: true})
			}
			z.Rooms = append(z.Rooms, r.ID)
			p.Rooms = append(p.Rooms, r)
		}
		p.Zones = append(p.Zones, z)
	}
	return p
}
