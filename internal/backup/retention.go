package backup

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// Object is a backup file at a target.
type Object struct {
	Name     string    `json:"name" example:"capypbx-2026-12-09-0300.tfabak"`
	Size     int64     `json:"size"`
	Time     time.Time `json:"time"`
	Location string    `json:"location,omitempty"`
}

// Retention is a grandfather-father-son scheme: the newest backup of each of
// the last Daily days, Weekly weeks and Monthly months is kept.
type Retention struct {
	Daily   int `json:"daily" minimum:"0" maximum:"365" default:"7"`
	Weekly  int `json:"weekly" minimum:"0" maximum:"260" default:"4"`
	Monthly int `json:"monthly" minimum:"0" maximum:"240" default:"12"`
}

// FilePrefix and FileExt make up backup file names.
const (
	FilePrefix = "capypbx-"
	FileExt    = ".tfabak"
)

// legacyPrefix starts the names of backups made before the product was renamed.
// They stay listed, restorable and part of the retention scheme.
const legacyPrefix = "telefonanlage-"

// FileName returns the file name for a backup made at t.
func FileName(t time.Time) string {
	return FilePrefix + t.Format("2006-01-02-150405") + FileExt
}

// TimeOf reads the time from a backup file name.
func TimeOf(name string) (time.Time, bool) {
	s, ok := strings.CutPrefix(name, FilePrefix)
	if !ok {
		s, ok = strings.CutPrefix(name, legacyPrefix)
	}
	if !ok {
		return time.Time{}, false
	}
	s, ok = strings.CutSuffix(s, FileExt)
	if !ok {
		return time.Time{}, false
	}
	t, err := time.ParseInLocation("2006-01-02-150405", s, time.Local)
	return t, err == nil
}

// Expired returns the backups that the scheme does not keep. Files whose
// names are not backup names are never touched. The newest backup is always kept.
func (r Retention) Expired(objs []Object, now time.Time) []Object {
	type b struct {
		o Object
		t time.Time
	}
	var all []b
	for _, o := range objs {
		if t, ok := TimeOf(o.Name); ok {
			all = append(all, b{o, t})
		}
	}
	sort.Slice(all, func(i, j int) bool { return all[i].t.After(all[j].t) })
	keep := map[string]bool{}
	if len(all) > 0 {
		keep[all[0].o.Name] = true
	}
	bucket := func(n int, key func(time.Time) string, start time.Time) {
		if n <= 0 {
			return
		}
		seen := map[string]bool{}
		for _, x := range all {
			k := key(x.t)
			if seen[k] {
				continue
			}
			if len(seen) >= n || x.t.Before(start) {
				break
			}
			seen[k] = true
			keep[x.o.Name] = true
		}
	}
	day := func(t time.Time) string { return t.Format(time.DateOnly) }
	week := func(t time.Time) string { y, w := t.ISOWeek(); return fmt.Sprintf("%d-%02d", y, w) }
	month := func(t time.Time) string { return t.Format("2006-01") }
	bucket(r.Daily, day, now.AddDate(0, 0, -r.Daily))
	bucket(r.Weekly, week, now.AddDate(0, 0, -7*r.Weekly))
	bucket(r.Monthly, month, now.AddDate(0, -r.Monthly, 0))
	var out []Object
	for _, x := range all {
		if !keep[x.o.Name] {
			out = append(out, x.o)
		}
	}
	return out
}
