package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// Recording modes (which calls are recorded automatically).
const (
	RecordModeOff      = "off"
	RecordModeExternal = "external"
	RecordModeAll      = "all"
)

// RecordingSettings control call recording.
type RecordingSettings struct {
	Mode          string `json:"mode" enum:"off,external,all" doc:"Record automatically: off, calls with outside parties, or all calls. Extensions can override this (always/never)."`
	OnDemand      bool   `json:"on_demand" doc:"Extensions may start, pause and resume a recording during a call with the in-call feature code"`
	Notice        bool   `json:"notice" doc:"Play \"This call is being recorded\" to both parties when a recording starts"`
	RetentionDays int    `json:"retention_days" minimum:"0" maximum:"3650" doc:"Delete recordings after this many days, 0 = keep"`
}

// DefaultRecordingSettings are the factory settings.
var DefaultRecordingSettings = RecordingSettings{Mode: RecordModeOff, Notice: true, RetentionDays: 30}

const recordingKey = "recording"

// RecordingSettings returns the current settings.
func (s *Store) RecordingSettings(ctx context.Context) (RecordingSettings, error) {
	out := DefaultRecordingSettings
	raw, err := s.GetSetting(ctx, recordingKey, "")
	if err != nil || raw == "" {
		return out, err
	}
	_ = jsonUnmarshal(raw, &out)
	return out, nil
}

// SetRecordingSettings stores the settings.
func (s *Store) SetRecordingSettings(ctx context.Context, r RecordingSettings) error {
	return s.SetSetting(ctx, recordingKey, jsonString(r))
}

// CallRecording is the recording of a logged call.
type CallRecording struct {
	CallRecordID int64
	Path         string // relative to the recordings directory
	StartedAt    time.Time
	FromNumber   string
	ToNumber     string
}

// GetCallRecording returns the recording of a call record.
func (s *Store) GetCallRecording(ctx context.Context, id int64) (CallRecording, error) {
	var r CallRecording
	err := s.DB.QueryRowContext(ctx, `SELECT id, recording, started_at, from_number, to_number FROM call_records WHERE id = ?`, id).
		Scan(&r.CallRecordID, &r.Path, &r.StartedAt, &r.FromNumber, &r.ToNumber)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && r.Path == "") {
		return r, ErrNotFound
	}
	return r, err
}

// ClearCallRecording removes the reference to a recording.
func (s *Store) ClearCallRecording(ctx context.Context, id int64) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE call_records SET recording = '', updated_at = ? WHERE id = ?`, s.now(), id)
	return err
}

// ExpiredRecordings returns recordings of calls that started before t.
func (s *Store) ExpiredRecordings(ctx context.Context, before time.Time) ([]CallRecording, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, recording, started_at, from_number, to_number FROM call_records WHERE recording <> '' AND started_at < ?`, before)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []CallRecording
	for rows.Next() {
		var r CallRecording
		if err := rows.Scan(&r.CallRecordID, &r.Path, &r.StartedAt, &r.FromNumber, &r.ToNumber); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
