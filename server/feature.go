package main

import "database/sql"

// A feature is everything the companion shares with one bundled module. To add
// one, write its own file and list it below. Routing, access checks, database
// upgrades, backup, update checks and packaging follow from this list and the
// module folder.
type feature struct {
	id string
	// Writes are POST actions. Every feature also answers GET state.
	writes   []string
	contract int
	maxBody  int64
	members  bool // Look up household member names before handling a request.
	handle   func(a *app, who identity, action string, body []byte) (any, error)
	// Schema upgrades by database version. All features share one sequence, so
	// a new upgrade takes the next unused number. Never change a released one.
	migrations map[int]func(tx *sql.Tx, day int) error
	// Revision identifies the saved data. It must change with every edit.
	revision      func(q querier) (string, error)
	backupVersion int
	export        func(tx *sql.Tx) (any, error)
	// Parse checks one saved section and returns the step that restores it.
	parse func(raw []byte, day int) (func(tx *sql.Tx) error, error)
}

var features = []feature{cleaningFeature, expenseFeature}

type querier interface {
	QueryRow(string, ...any) *sql.Row
}

func findFeature(id string) (feature, bool) {
	for _, f := range features {
		if f.id == id {
			return f, true
		}
	}
	return feature{}, false
}
