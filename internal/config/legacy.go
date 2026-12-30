package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// DBName is the name of the database file in the data directory.
const DBName = "capypbx.db"

// LogName is the base name of the log files in data/logs.
const LogName = "capypbx"

// legacyName is the base name of all files before the product was renamed.
// Data directories, backups and log files with it must keep working.
const legacyName = "telefonanlage"

// Old names of the database and the configuration file.
const (
	LegacyDBName   = legacyName + ".db"
	LegacyFileName = legacyName + ".json"
)

// AdoptLegacyFiles gives files with the old product name in dir their current
// names. A file that already exists under its current name always wins; the old
// one is then left alone. Reports whether anything was renamed.
func AdoptLegacyFiles(dir string) (bool, error) {
	renamed := false
	adopt := func(from, to string) error {
		from, to = filepath.Join(dir, from), filepath.Join(dir, to)
		if _, err := os.Lstat(from); errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if _, err := os.Lstat(to); err == nil {
			return nil
		}
		if err := os.Rename(from, to); err != nil {
			return fmt.Errorf("take over %s (is the old version still running?): %w", from, err)
		}
		renamed = true
		return nil
	}
	if _, err := os.Stat(filepath.Join(dir, DBName)); errors.Is(err, fs.ErrNotExist) {
		// The journal holds the latest changes and must move with the database.
		// The database goes last, so an interrupted run is finished next time.
		for _, suffix := range []string{"-wal", "-shm", ""} {
			if err := adopt(LegacyDBName+suffix, DBName+suffix); err != nil {
				return renamed, err
			}
		}
	}
	if err := adopt(LegacyFileName, FileName); err != nil {
		return renamed, err
	}
	// Old logs keep showing up in the UI and expire as before.
	logs, _ := os.ReadDir(filepath.Join(dir, "logs"))
	for _, e := range logs {
		rest, ok := strings.CutPrefix(e.Name(), legacyName)
		if !ok || !e.Type().IsRegular() {
			continue
		}
		if err := adopt(filepath.Join("logs", e.Name()), filepath.Join("logs", LogName+rest)); err != nil {
			return renamed, err
		}
	}
	return renamed, nil
}
