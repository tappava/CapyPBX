// Package backup creates, encrypts, stores and restores backups of the PBX.
//
// A backup is a tar.gz archive with a manifest, a consistent copy of the
// database (VACUUM INTO), the master key, the configuration file, the TLS
// certificates and the firmware files. With a password it is encrypted
// (scrypt + AES-256-GCM in chunks). Backups go to one or more targets (a local
// or network folder, SFTP, S3) and are thinned out by a grandfather-father-son
// scheme. A restore is staged and applied on the next start.
package backup

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"capypbx/internal/config"
)

// Manifest describes a backup.
type Manifest struct {
	Format    int            `json:"format"`
	Version   string         `json:"version" doc:"Version of the PBX that made the backup"`
	CreatedAt time.Time      `json:"created_at"`
	Host      string         `json:"host"`
	Counts    map[string]int `json:"counts" doc:"Number of entries per table, e.g. extensions"`
	Files     []string       `json:"files"`
}

const manifestName = "manifest.json"

// countTables are shown in the restore preview.
var countTables = []string{"extensions", "groups", "chains", "trunks", "inbound_routes", "queues", "ivrs", "mailboxes", "voicemails", "prompts", "contacts", "devices", "users"}

// files and folders of the data directory that belong in a backup.
var dataFiles = []string{"master.key", config.FileName, "sip-tls.crt", "sip-tls.key", "sip-tls-custom.crt", "sip-tls-custom.key"}

const firmwareDir = "firmware"

// dbName is the database file name in the data directory and the archive.
const dbName = config.DBName

// Write writes a backup of dataDir as tar.gz to w. db is the open database.
func Write(ctx context.Context, w io.Writer, db *sql.DB, dataDir, version string, withFirmware bool) (Manifest, error) {
	tmp, err := os.MkdirTemp(dataDir, ".backup-")
	if err != nil {
		return Manifest{}, err
	}
	defer os.RemoveAll(tmp)
	snap := filepath.Join(tmp, dbName)
	if _, err := db.ExecContext(ctx, `VACUUM INTO ?`, snap); err != nil {
		return Manifest{}, fmt.Errorf("database snapshot: %w", err)
	}
	host, _ := os.Hostname()
	m := Manifest{Format: 1, Version: version, CreatedAt: time.Now().UTC(), Host: host, Counts: map[string]int{}}
	for _, t := range countTables {
		var n int
		if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM `+t).Scan(&n); err == nil {
			m.Counts[t] = n
		}
	}
	type item struct{ src, name string }
	items := []item{{snap, dbName}}
	for _, f := range dataFiles {
		p := filepath.Join(dataDir, f)
		if _, err := os.Stat(p); err == nil {
			items = append(items, item{p, f})
		}
	}
	if withFirmware {
		entries, _ := os.ReadDir(filepath.Join(dataDir, firmwareDir))
		for _, e := range entries {
			if e.Type().IsRegular() {
				items = append(items, item{filepath.Join(dataDir, firmwareDir, e.Name()), firmwareDir + "/" + e.Name()})
			}
		}
	}
	for _, it := range items {
		m.Files = append(m.Files, it.name)
	}

	gz := gzip.NewWriter(w)
	tw := tar.NewWriter(gz)
	mb, _ := json.MarshalIndent(m, "", "  ")
	if err := tw.WriteHeader(&tar.Header{Name: manifestName, Mode: 0o600, Size: int64(len(mb)), ModTime: m.CreatedAt}); err != nil {
		return m, err
	}
	if _, err := tw.Write(mb); err != nil {
		return m, err
	}
	for _, it := range items {
		if err := ctx.Err(); err != nil {
			return m, err
		}
		if err := addFile(tw, it.src, it.name); err != nil {
			return m, err
		}
	}
	if err := tw.Close(); err != nil {
		return m, err
	}
	return m, gz.Close()
}

func addFile(tw *tar.Writer, src, name string) error {
	f, err := os.Open(src)
	if err != nil {
		return err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return err
	}
	if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o600, Size: fi.Size(), ModTime: fi.ModTime()}); err != nil {
		return err
	}
	_, err = io.Copy(tw, f)
	return err
}

// ErrNotBackup means the file is not a backup of this PBX.
var ErrNotBackup = errors.New("not a backup of CapyPBX")

// ReadManifest reads only the manifest of a (decrypted) backup.
func ReadManifest(r io.Reader) (Manifest, error) {
	var m Manifest
	gz, err := gzip.NewReader(r)
	if err != nil {
		return m, ErrNotBackup
	}
	tr := tar.NewReader(gz)
	h, err := tr.Next()
	if err != nil || h.Name != manifestName {
		return m, ErrNotBackup
	}
	if err := json.NewDecoder(io.LimitReader(tr, 1<<20)).Decode(&m); err != nil || m.Format == 0 {
		return m, ErrNotBackup
	}
	return m, nil
}

// Extract unpacks a (decrypted) backup into dir and returns its manifest.
// Only the known file names are accepted.
func Extract(r io.Reader, dir string) (Manifest, error) {
	var m Manifest
	gz, err := gzip.NewReader(r)
	if err != nil {
		return m, ErrNotBackup
	}
	tr := tar.NewReader(gz)
	first := true
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return m, err
		}
		if first {
			first = false
			if h.Name != manifestName {
				return m, ErrNotBackup
			}
			if err := json.NewDecoder(io.LimitReader(tr, 1<<20)).Decode(&m); err != nil {
				return m, ErrNotBackup
			}
			continue
		}
		if !allowedName(h.Name) || h.Typeflag != tar.TypeReg {
			return m, fmt.Errorf("unexpected file in backup: %q", h.Name)
		}
		dst := filepath.Join(dir, filepath.FromSlash(h.Name))
		if err := os.MkdirAll(filepath.Dir(dst), 0o750); err != nil {
			return m, err
		}
		f, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
		if err != nil {
			return m, err
		}
		_, err = io.Copy(f, tr)
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			return m, err
		}
	}
	if first {
		return m, ErrNotBackup
	}
	if _, err := config.AdoptLegacyFiles(dir); err != nil {
		return m, err
	}
	return m, nil
}

func allowedName(n string) bool {
	switch n {
	case dbName, config.LegacyDBName, config.LegacyFileName: // backups made before the renaming
		return true
	}
	for _, f := range dataFiles {
		if n == f {
			return true
		}
	}
	if rest, ok := strings.CutPrefix(n, firmwareDir+"/"); ok {
		return rest != "" && !strings.ContainsAny(rest, `/\`) && rest != ".." && !strings.HasPrefix(rest, ".")
	}
	return false
}

// --- staged restore ---

// PendingDir is the folder in the data directory that holds a restore
// waiting for the next start.
const PendingDir = "restore-pending"

// ApplyPending moves a staged restore into place before the database is
// opened. The replaced files are kept in before-restore-<time>. Returns
// whether a restore was applied.
func ApplyPending(dataDir string) (bool, error) {
	src := filepath.Join(dataDir, PendingDir)
	// The restore may have been staged by a version with the old product name.
	if _, err := config.AdoptLegacyFiles(src); err != nil {
		return false, err
	}
	if _, err := os.Stat(filepath.Join(src, dbName)); err != nil {
		return false, nil
	}
	keep := filepath.Join(dataDir, "before-restore-"+time.Now().Format("2006-01-02-150405"))
	if err := os.MkdirAll(keep, 0o750); err != nil {
		return false, err
	}
	move := func(name string) error {
		from := filepath.Join(src, name)
		if _, err := os.Stat(from); err != nil {
			return nil
		}
		to := filepath.Join(dataDir, name)
		if _, err := os.Stat(to); err == nil {
			if err := os.MkdirAll(filepath.Dir(filepath.Join(keep, name)), 0o750); err != nil {
				return err
			}
			if err := os.Rename(to, filepath.Join(keep, name)); err != nil {
				return err
			}
		}
		if err := os.MkdirAll(filepath.Dir(to), 0o750); err != nil {
			return err
		}
		return os.Rename(from, to)
	}
	// the database's journal files belong to the old database
	for _, suffix := range []string{"-wal", "-shm"} {
		if _, err := os.Stat(filepath.Join(dataDir, dbName+suffix)); err == nil {
			_ = os.Rename(filepath.Join(dataDir, dbName+suffix), filepath.Join(keep, dbName+suffix))
		}
	}
	names := append([]string{dbName}, dataFiles...)
	fw, _ := os.ReadDir(filepath.Join(src, firmwareDir))
	for _, e := range fw {
		names = append(names, firmwareDir+"/"+e.Name())
	}
	for _, n := range names {
		if err := move(filepath.FromSlash(n)); err != nil {
			return false, err
		}
	}
	return true, os.RemoveAll(src)
}
