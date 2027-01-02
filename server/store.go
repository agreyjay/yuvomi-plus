package main

import (
	"database/sql"
	"errors"
	"fmt"
	"log"
	"os"

	_ "modernc.org/sqlite"
)

func openDB(path string, day int) (*sql.DB, error) {
	db, err := sql.Open("sqlite", path+"?_pragma=foreign_keys(1)")
	if err != nil {
		return nil, err
	}
	// One connection serializes short transactions. Network calls happen outside them.
	db.SetMaxOpenConns(1)
	if err = copyBeforeUpgrade(db, path); err == nil {
		err = migrate(db, day)
	}
	if err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

func schemaVersion() int {
	n := 0
	for _, f := range features {
		n += len(f.migrations)
	}
	return n
}

// Keep the database as it was before its schema changes. The name depends only
// on the old version, so a container that keeps restarting can't fill the disk.
func copyBeforeUpgrade(db *sql.DB, path string) error {
	var version int
	if err := db.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	if version == 0 || version >= schemaVersion() {
		return nil
	}
	target := fmt.Sprintf("%s.schema-%d.bak", path, version)
	partial := target + ".partial"
	if err := os.Remove(partial); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if _, err := db.Exec("VACUUM INTO ?", partial); err != nil {
		return fmt.Errorf("copy the database before upgrading: %w", err)
	}
	// SQLite leaves flushing this file to the caller.
	f, err := os.OpenFile(partial, os.O_RDWR, 0)
	if err != nil {
		return err
	}
	err = f.Sync()
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	if err = os.Rename(partial, target); err != nil {
		return err
	}
	log.Print("Saved the database before upgrading it: ", target)
	return nil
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
	latest := schemaVersion()
	if version < 0 || version > latest {
		return errors.New("unsupported database schema")
	}
	for version++; version <= latest; version++ {
		var upgrade func(*sql.Tx, int) error
		for _, f := range features {
			if step := f.migrations[version]; step != nil {
				upgrade = step
			}
		}
		if upgrade == nil {
			return fmt.Errorf("no upgrade to database schema %d", version)
		}
		if err = upgrade(tx, day); err != nil {
			return err
		}
	}
	if _, err = tx.Exec(fmt.Sprintf("PRAGMA user_version=%d", latest)); err != nil {
		return err
	}
	return tx.Commit()
}
