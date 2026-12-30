package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// ConferenceRoom is a number that callers dial to talk with each other.
type ConferenceRoom struct {
	ID            int64     `json:"id"`
	Number        string    `json:"number" example:"850"`
	Name          string    `json:"name" example:"Team meeting"`
	PIN           string    `json:"pin" doc:"PIN for participants, empty = none or not visible to the caller (needs admin)"`
	HostPIN       string    `json:"host_pin" doc:"PIN for hosts, empty = no hosts or not visible to the caller (needs admin)"`
	MaxMembers    int       `json:"max_members" doc:"Maximum number of participants"`
	WaitForHost   bool      `json:"wait_for_host" doc:"Participants hear music until a host joins"`
	EndWithHost   bool      `json:"end_with_host" doc:"The conference ends for everyone when the last host leaves"`
	AnnounceCount bool      `json:"announce_count" doc:"Say how many participants are in the room when someone joins"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

const confCols = `id, number, name, pin, host_pin, max_members, wait_for_host, end_with_host, announce_count, created_at, updated_at`

func scanConference(sc interface{ Scan(...any) error }) (ConferenceRoom, error) {
	var c ConferenceRoom
	err := sc.Scan(&c.ID, &c.Number, &c.Name, &c.PIN, &c.HostPIN, &c.MaxMembers, &c.WaitForHost, &c.EndWithHost, &c.AnnounceCount, &c.CreatedAt, &c.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return c, ErrNotFound
	}
	return c, err
}

// ListConferenceRooms returns all rooms by number.
func (s *Store) ListConferenceRooms(ctx context.Context) ([]ConferenceRoom, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+confCols+` FROM conference_rooms ORDER BY number`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ConferenceRoom{}
	for rows.Next() {
		c, err := scanConference(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// GetConferenceRoom returns a room by ID.
func (s *Store) GetConferenceRoom(ctx context.Context, id int64) (ConferenceRoom, error) {
	return scanConference(s.DB.QueryRowContext(ctx, `SELECT `+confCols+` FROM conference_rooms WHERE id = ?`, id))
}

// GetConferenceRoomByNumber returns a room by number.
func (s *Store) GetConferenceRoomByNumber(ctx context.Context, number string) (ConferenceRoom, error) {
	return scanConference(s.DB.QueryRowContext(ctx, `SELECT `+confCols+` FROM conference_rooms WHERE number = ?`, number))
}

// SaveConferenceRoom creates (ID 0) or updates a room.
func (s *Store) SaveConferenceRoom(ctx context.Context, c *ConferenceRoom) error {
	now := s.now()
	if c.MaxMembers <= 0 {
		c.MaxMembers = 10
	}
	var err error
	if c.ID == 0 {
		var res sql.Result
		res, err = s.DB.ExecContext(ctx, `INSERT INTO conference_rooms(number, name, pin, host_pin, max_members, wait_for_host, end_with_host, announce_count, created_at, updated_at)
			VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, c.Number, c.Name, c.PIN, c.HostPIN, c.MaxMembers, c.WaitForHost, c.EndWithHost, c.AnnounceCount, now, now)
		if err == nil {
			c.ID, _ = res.LastInsertId()
			c.CreatedAt = now
		}
	} else {
		var res sql.Result
		res, err = s.DB.ExecContext(ctx, `UPDATE conference_rooms SET number = ?, name = ?, pin = ?, host_pin = ?, max_members = ?, wait_for_host = ?, end_with_host = ?, announce_count = ?, updated_at = ? WHERE id = ?`,
			c.Number, c.Name, c.PIN, c.HostPIN, c.MaxMembers, c.WaitForHost, c.EndWithHost, c.AnnounceCount, now, c.ID)
		if err == nil {
			if n, _ := res.RowsAffected(); n == 0 {
				return ErrNotFound
			}
		}
	}
	if isUnique(err) {
		return ErrConflict
	}
	if err == nil {
		c.UpdatedAt = now
	}
	return err
}

// DeleteConferenceRoom deletes a room.
func (s *Store) DeleteConferenceRoom(ctx context.Context, id int64) error {
	res, err := s.DB.ExecContext(ctx, `DELETE FROM conference_rooms WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}
