package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
)

// Contact is an entry of the system-wide phonebook.
type Contact struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name" example:"Example Ltd. reception"`
	Company   string    `json:"company" example:"Example Ltd."`
	Phone     string    `json:"phone" example:"+49 30 1234567"`
	Mobile    string    `json:"mobile" example:"+49 171 1234567"`
	Other     string    `json:"other"`
	Email     string    `json:"email"`
	Category  string    `json:"category" example:"Customers"`
	SpeedDial string    `json:"speed_dial" example:"12" doc:"Dialed as *0 followed by this number"`
	VIPType   string    `json:"vip_type" enum:",extension,group,chain,queue,ivr,voicemail,external" doc:"Calls from this contact go to this target instead of the normal route; empty = normal routing"`
	VIPTarget string    `json:"vip_target"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

const contactCols = `id, name, company, phone, mobile, other, email, category, COALESCE(speed_dial, ''), vip_type, vip_target, created_at, updated_at`

func scanContact(sc interface{ Scan(...any) error }) (Contact, error) {
	var c Contact
	err := sc.Scan(&c.ID, &c.Name, &c.Company, &c.Phone, &c.Mobile, &c.Other, &c.Email, &c.Category, &c.SpeedDial, &c.VIPType, &c.VIPTarget, &c.CreatedAt, &c.UpdatedAt)
	return c, err
}

// ListContacts returns contacts, optionally filtered by a search text and a category.
func (s *Store) ListContacts(ctx context.Context, q, category string) ([]Contact, error) {
	where, args := []string{"1=1"}, []any{}
	if q = strings.TrimSpace(q); q != "" {
		like := "%" + strings.ToLower(q) + "%"
		where = append(where, `(lower(name) LIKE ? OR lower(company) LIKE ? OR phone LIKE ? OR mobile LIKE ? OR other LIKE ?)`)
		args = append(args, like, like, like, like, like)
	}
	if category != "" {
		where = append(where, `category = ?`)
		args = append(args, category)
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT `+contactCols+` FROM contacts WHERE `+strings.Join(where, " AND ")+` ORDER BY lower(name), id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Contact{}
	for rows.Next() {
		c, err := scanContact(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// ContactCategories returns all categories in use.
func (s *Store) ContactCategories(ctx context.Context) ([]string, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT DISTINCT category FROM contacts WHERE category <> '' ORDER BY lower(category)`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var c string
		if err := rows.Scan(&c); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// GetContact returns a contact.
func (s *Store) GetContact(ctx context.Context, id int64) (Contact, error) {
	c, err := scanContact(s.DB.QueryRowContext(ctx, `SELECT `+contactCols+` FROM contacts WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return c, ErrNotFound
	}
	return c, err
}

// GetContactBySpeedDial returns the contact with this speed dial number.
func (s *Store) GetContactBySpeedDial(ctx context.Context, code string) (Contact, error) {
	c, err := scanContact(s.DB.QueryRowContext(ctx, `SELECT `+contactCols+` FROM contacts WHERE speed_dial = ?`, code))
	if errors.Is(err, sql.ErrNoRows) {
		return c, ErrNotFound
	}
	return c, err
}

// SaveContact creates (ID 0) or updates a contact.
func (s *Store) SaveContact(ctx context.Context, c *Contact) error {
	now := s.now()
	var err error
	if c.ID == 0 {
		var res sql.Result
		res, err = s.DB.ExecContext(ctx, `INSERT INTO contacts(name, company, phone, mobile, other, email, category, speed_dial, vip_type, vip_target, created_at, updated_at)
			VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, c.Name, c.Company, c.Phone, c.Mobile, c.Other, c.Email, c.Category, nullStr(c.SpeedDial), c.VIPType, c.VIPTarget, now, now)
		if err == nil {
			c.ID, _ = res.LastInsertId()
		}
	} else {
		var res sql.Result
		res, err = s.DB.ExecContext(ctx, `UPDATE contacts SET name = ?, company = ?, phone = ?, mobile = ?, other = ?, email = ?, category = ?, speed_dial = ?, vip_type = ?, vip_target = ?, updated_at = ? WHERE id = ?`,
			c.Name, c.Company, c.Phone, c.Mobile, c.Other, c.Email, c.Category, nullStr(c.SpeedDial), c.VIPType, c.VIPTarget, now, c.ID)
		if err == nil {
			if n, _ := res.RowsAffected(); n == 0 {
				return ErrNotFound
			}
		}
	}
	if err != nil {
		if isUnique(err) {
			return ErrConflict
		}
		return err
	}
	return nil
}

// DeleteContact deletes a contact.
func (s *Store) DeleteContact(ctx context.Context, id int64) error {
	res, err := s.DB.ExecContext(ctx, `DELETE FROM contacts WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// DeleteAllContacts empties the phonebook (before an import that replaces everything).
func (s *Store) DeleteAllContacts(ctx context.Context) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM contacts`)
	return err
}
