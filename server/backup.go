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
	"slices"
	"strings"
)

const (
	backupLimit  = 8 << 20
	backupFormat = "yuvomi-plus/v3"
)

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

// Features holds only the features included in the backup. Restoring leaves
// every other feature alone.
type backupData struct {
	Format   string             `json:"format"`
	Origin   string             `json:"origin"`
	Features map[string]section `json:"features"`
}

func checksum(data []byte) string {
	return fmt.Sprintf("%x", sha256.Sum256(data))
}

func (d backupData) encode() ([]byte, error) {
	data, err := json.Marshal(d)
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
		return decodeEarlierBackup(data.Bytes())
	case backupFormat:
		if err := decodeStrict(data.Bytes(), &d); err != nil {
			return d, err
		}
		if len(d.Features) == 0 {
			return d, status(400)
		}
		return d, nil
	}
	if anyBackupFormat.MatchString(head.Format) {
		return d, status(422)
	}
	return d, status(400)
}

// Files from before v3 had fixed fields: Zone Cleaning alone in v1, joined by
// Expenses in v2. Read them as the first version of each section.
func decodeEarlierBackup(data []byte) (backupData, error) {
	var d backupData
	var old struct {
		Format, Origin         string
		Plan, Events, Expenses json.RawMessage
	}
	if err := decodeStrict(data, &old); err != nil {
		return d, err
	}
	if (old.Expenses != nil) != (old.Format == "yuvomi-plus/v2") {
		return d, status(400)
	}
	cleaning, err := json.Marshal(map[string]json.RawMessage{"plan": old.Plan, "events": old.Events})
	if err != nil {
		return d, err
	}
	d = backupData{backupFormat, old.Origin, map[string]section{cleaningModule: {1, cleaning}}}
	if old.Expenses != nil {
		d.Features[expenseModule] = section{1, old.Expenses}
	}
	return d, nil
}

// Check every section before anything is replaced, including sections that the
// caller can't restore.
func (d backupData) parse(day int) (map[string]func(*sql.Tx) error, error) {
	steps := map[string]func(*sql.Tx) error{}
	for id, saved := range d.Features {
		f, ok := findFeature(id)
		if !ok || saved.Version != f.backupVersion {
			return nil, status(422)
		}
		step, err := f.parse(saved.Data, day)
		if err != nil {
			return nil, err
		}
		steps[id] = step
	}
	return steps, nil
}

func (a *app) transfer(w http.ResponseWriter, r *http.Request) error {
	restore := r.URL.Path == adminPrefix+"restore"
	if restore && r.Method != "POST" || !restore && r.Method != "GET" && r.Method != "HEAD" {
		return status(405)
	}
	who, err := a.authenticate(r, adminModule, false)
	if err != nil {
		return err
	}
	// Transfer only the features this administrator can change right now.
	if !who.Admin || len(who.writable) == 0 {
		return status(403)
	}
	if restore {
		if err = a.restore(r, who); err == nil {
			w.WriteHeader(204)
		}
		return err
	}
	var data []byte
	var tag string
	if r.Method == "HEAD" {
		tag, err = currentVersion(a.db, who.writable)
	} else {
		data, tag, err = a.export(who.writable)
	}
	if err != nil {
		return err
	}
	w.Header().Set("X-Plus-Version", tag)
	w.Header().Set("X-Plus-Features", strings.Join(who.writable, ","))
	w.Header().Set("X-Plus-CSRF", who.CSRF)
	setCSRFCookie(w, who.CSRF)
	_, err = w.Write(data)
	return err
}

func (a *app) restore(r *http.Request, who identity) error {
	raw, err := readJSON(r, backupLimit)
	if err != nil {
		return err
	}
	data, err := decodeBackup(raw)
	if err != nil {
		return err
	}
	// A file from another address may belong to another household, where the
	// member IDs mean different people. The caller must name that address.
	if data.Origin != a.origin && (data.Origin == "" || data.Origin != r.Header.Get("X-Plus-Origin")) {
		return status(400)
	}
	steps, err := data.parse(a.today())
	if err != nil {
		return err
	}
	return a.replace(steps, who.writable, r.Header.Get("X-Plus-Version"))
}

func (a *app) export(ids []string) ([]byte, string, error) {
	tx, err := a.db.Begin()
	if err != nil {
		return nil, "", err
	}
	defer tx.Rollback()
	d := backupData{backupFormat, a.origin, map[string]section{}}
	for _, f := range features {
		if !slices.Contains(ids, f.id) {
			continue
		}
		saved, err := f.export(tx)
		if err != nil {
			return nil, "", err
		}
		raw, err := json.Marshal(saved)
		if err != nil {
			return nil, "", err
		}
		d.Features[f.id] = section{f.backupVersion, raw}
	}
	data, err := d.encode()
	if err != nil {
		return nil, "", err
	}
	if len(data) > backupLimit {
		return nil, "", status(413)
	}
	tag, err := currentVersion(tx, ids)
	return data, tag, err
}

// Restore the saved features that the caller can change, all in one transaction.
func (a *app) replace(steps map[string]func(*sql.Tx) error, ids []string, expected string) error {
	tx, err := a.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	tag, err := currentVersion(tx, ids)
	if err != nil {
		return err
	}
	if expected != tag {
		return status(409)
	}
	restored := false
	for _, f := range features {
		step := steps[f.id]
		if step == nil || !slices.Contains(ids, f.id) {
			continue
		}
		if err = step(tx); err != nil {
			return err
		}
		restored = true
	}
	if !restored {
		return status(403)
	}
	return tx.Commit()
}

// The tag names the features as well as their revisions. A restore is refused
// if either changed after the administrator confirmed it.
func currentVersion(q querier, ids []string) (string, error) {
	var parts []string
	for _, f := range features {
		if !slices.Contains(ids, f.id) {
			continue
		}
		revision, err := f.revision(q)
		if err != nil {
			return "", err
		}
		parts = append(parts, f.id+"="+revision)
	}
	return `"` + strings.Join(parts, ",") + `"`, nil
}

func readJSON(r *http.Request, limit int64) ([]byte, error) {
	media, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if media != "application/json" {
		return nil, status(415)
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, limit+1))
	if err != nil {
		return nil, status(400)
	}
	if int64(len(raw)) > limit {
		return nil, status(413)
	}
	return raw, nil
}
