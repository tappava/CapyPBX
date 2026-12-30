// Package phonebook contains the format logic of the system-wide phonebook:
// import and export as CSV and vCard, matching caller numbers to contacts and
// turning stored numbers into something a phone can dial.
package phonebook

import (
	"bufio"
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode"

	"capypbx/internal/store"
)

// CSVHeader is the column order of the CSV format.
var CSVHeader = []string{"name", "company", "phone", "mobile", "other", "email", "category", "speed_dial"}

// ExportCSV writes contacts as CSV (UTF-8, comma, header line).
func ExportCSV(w io.Writer, contacts []store.Contact) error {
	cw := csv.NewWriter(w)
	if err := cw.Write(CSVHeader); err != nil {
		return err
	}
	for _, c := range contacts {
		if err := cw.Write([]string{c.Name, c.Company, c.Phone, c.Mobile, c.Other, c.Email, c.Category, c.SpeedDial}); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}

// ErrNoHeader: the CSV file has no recognizable header line.
var ErrNoHeader = errors.New("csv without a name column")

// headerAliases maps common column names (also from other systems) to fields.
var headerAliases = map[string]string{
	"name": "name", "display name": "name", "full name": "name", "anzeigename": "name",
	"company": "company", "organization": "company", "firma": "company", "unternehmen": "company",
	"phone": "phone", "telephone": "phone", "business phone": "phone", "work phone": "phone", "telefon": "phone", "telefon geschäftlich": "phone",
	"mobile": "mobile", "mobile phone": "mobile", "cell": "mobile", "mobil": "mobile", "handy": "mobile", "mobiltelefon": "mobile",
	"other": "other", "home phone": "other", "telefon privat": "other", "andere": "other",
	"email": "email", "e-mail": "email", "e-mail address": "email", "e-mail-adresse": "email",
	"category": "category", "categories": "category", "group": "category", "kategorie": "category", "gruppe": "category",
	"speed_dial": "speed_dial", "speed dial": "speed_dial", "kurzwahl": "speed_dial",
	"first name": "first", "vorname": "first", "last name": "last", "nachname": "last",
}

// ImportCSV reads contacts from CSV. The separator (comma or semicolon) is
// detected, columns are matched by their header.
func ImportCSV(r io.Reader) ([]store.Contact, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	first, _, _ := bytes.Cut(data, []byte("\n"))
	cr := csv.NewReader(bytes.NewReader(data))
	if bytes.Count(first, []byte(";")) > bytes.Count(first, []byte(",")) {
		cr.Comma = ';'
	}
	cr.FieldsPerRecord = -1
	rows, err := cr.ReadAll()
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	cols := map[string]int{}
	for i, h := range rows[0] {
		if f, ok := headerAliases[strings.ToLower(strings.TrimSpace(h))]; ok {
			if _, dup := cols[f]; !dup {
				cols[f] = i
			}
		}
	}
	_, hasName := cols["name"]
	_, hasFirst := cols["first"]
	_, hasLast := cols["last"]
	if !hasName && !hasFirst && !hasLast {
		return nil, ErrNoHeader
	}
	get := func(row []string, f string) string {
		if i, ok := cols[f]; ok && i < len(row) {
			return strings.TrimSpace(row[i])
		}
		return ""
	}
	var out []store.Contact
	for _, row := range rows[1:] {
		c := store.Contact{Name: get(row, "name"), Company: get(row, "company"), Phone: get(row, "phone"), Mobile: get(row, "mobile"),
			Other: get(row, "other"), Email: get(row, "email"), Category: get(row, "category"), SpeedDial: get(row, "speed_dial")}
		if c.Name == "" {
			c.Name = strings.TrimSpace(get(row, "first") + " " + get(row, "last"))
		}
		if c.Name == "" {
			c.Name = c.Company
		}
		if c.Name == "" && c.Phone == "" && c.Mobile == "" && c.Other == "" {
			continue // empty line
		}
		out = append(out, c) // entries without a name are counted as skipped by the caller

	}
	return out, nil
}

// --- vCard (3.0 and 4.0) ---

func vEscape(s string) string {
	r := strings.NewReplacer(`\`, `\\`, ",", `\,`, ";", `\;`, "\n", `\n`)
	return r.Replace(s)
}

func vUnescape(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) {
			i++
			switch s[i] {
			case 'n', 'N':
				b.WriteByte('\n')
			default:
				b.WriteByte(s[i])
			}
			continue
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

// ExportVCard writes contacts as vCard 3.0.
func ExportVCard(w io.Writer, contacts []store.Contact) error {
	bw := bufio.NewWriter(w)
	for _, c := range contacts {
		fmt.Fprintf(bw, "BEGIN:VCARD\r\nVERSION:3.0\r\nFN:%s\r\nN:%s;;;;\r\n", vEscape(c.Name), vEscape(c.Name))
		if c.Company != "" {
			fmt.Fprintf(bw, "ORG:%s\r\n", vEscape(c.Company))
		}
		for _, t := range []struct{ typ, v string }{{"WORK,VOICE", c.Phone}, {"CELL", c.Mobile}, {"OTHER", c.Other}} {
			if t.v != "" {
				fmt.Fprintf(bw, "TEL;TYPE=%s:%s\r\n", t.typ, vEscape(t.v))
			}
		}
		if c.Email != "" {
			fmt.Fprintf(bw, "EMAIL;TYPE=INTERNET:%s\r\n", vEscape(c.Email))
		}
		if c.Category != "" {
			fmt.Fprintf(bw, "CATEGORIES:%s\r\n", vEscape(c.Category))
		}
		if c.SpeedDial != "" {
			fmt.Fprintf(bw, "X-SPEEDDIAL:%s\r\n", vEscape(c.SpeedDial))
		}
		bw.WriteString("END:VCARD\r\n")
	}
	return bw.Flush()
}

// ImportVCard reads contacts from one or more vCards.
func ImportVCard(r io.Reader) ([]store.Contact, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	// unfold continuation lines (start with a space or tab)
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	text = strings.NewReplacer("\n ", "", "\n\t", "").Replace(text)
	var out []store.Contact
	var cur *store.Contact
	var n string
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimRightFunc(line, unicode.IsSpace)
		name, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		params := strings.Split(name, ";")
		prop := strings.ToUpper(params[0])
		if i := strings.LastIndex(prop, "."); i >= 0 { // item1.TEL
			prop = prop[i+1:]
		}
		ptext := strings.ToUpper(strings.Join(params[1:], ";"))
		switch {
		case prop == "BEGIN" && strings.EqualFold(value, "VCARD"):
			cur, n = &store.Contact{}, ""
		case cur == nil:
		case prop == "END":
			if cur.Name == "" {
				cur.Name = n
			}
			if cur.Name == "" {
				cur.Name = cur.Company
			}
			if cur.Name != "" {
				out = append(out, *cur)
			}
			cur = nil
		case prop == "FN":
			cur.Name = vUnescape(value)
		case prop == "N":
			parts := strings.Split(value, ";")
			if len(parts) > 1 {
				n = strings.TrimSpace(vUnescape(parts[1]) + " " + vUnescape(parts[0]))
			} else {
				n = vUnescape(parts[0])
			}
		case prop == "ORG":
			cur.Company = strings.TrimSpace(vUnescape(strings.Split(value, ";")[0]))
		case prop == "TEL":
			v := strings.TrimPrefix(vUnescape(value), "tel:")
			switch {
			case strings.Contains(ptext, "CELL") && cur.Mobile == "":
				cur.Mobile = v
			case (strings.Contains(ptext, "WORK") || !strings.Contains(ptext, "HOME")) && cur.Phone == "":
				cur.Phone = v
			case cur.Other == "":
				cur.Other = v
			}
		case prop == "EMAIL" && cur.Email == "":
			cur.Email = vUnescape(value)
		case prop == "CATEGORIES":
			cur.Category = strings.TrimSpace(strings.Split(vUnescape(value), ",")[0])
		case prop == "X-SPEEDDIAL":
			cur.SpeedDial = vUnescape(value)
		}
	}
	return out, nil
}

// --- numbers ---

// Digits normalizes a number for comparison: only digits, an international
// prefix (+ or 00) followed by countryCode becomes the national 0.
func Digits(number, countryCode string) string {
	var b strings.Builder
	plus := false
	for i, r := range strings.TrimSpace(number) {
		switch {
		case r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == '+' && i == 0:
			plus = true
		}
	}
	d := b.String()
	if plus {
		d = "00" + d
	}
	if countryCode != "" && strings.HasPrefix(d, "00"+countryCode) {
		d = "0" + d[2+len(countryCode):]
	}
	return d
}

// Match finds the contact for a caller number. Short numbers must match
// exactly; longer ones also match when one ends with the other (the caller
// number may carry a trunk prefix such as an extra 0).
func Match(contacts []store.Contact, number, countryCode string) (store.Contact, bool) {
	want := Digits(number, countryCode)
	if want == "" {
		return store.Contact{}, false
	}
	best, bestLen := store.Contact{}, 0
	for _, c := range contacts {
		for _, n := range []string{c.Phone, c.Mobile, c.Other} {
			have := Digits(n, countryCode)
			if have == "" {
				continue
			}
			ok := have == want
			if !ok && len(have) >= 6 && len(want) >= 6 {
				h, w := strings.TrimLeft(have, "0"), strings.TrimLeft(want, "0")
				ok = strings.HasSuffix(w, h) || strings.HasSuffix(h, w)
			}
			if ok && len(have) > bestLen {
				best, bestLen = c, len(have)
			}
		}
	}
	return best, bestLen > 0
}

// IsInternal reports whether a stored number is an internal number (2 to 6
// digits, not starting with 0).
func IsInternal(number string) bool {
	if len(number) < 2 || len(number) > 6 || number[0] == '0' {
		return false
	}
	for _, r := range number {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// DialString turns a stored number into what a phone dials: internal numbers
// and feature codes stay as they are, external ones get the outside line
// prefix (a leading + becomes 00).
func DialString(number, prefix string) string {
	var b strings.Builder
	for i, r := range strings.TrimSpace(number) {
		switch {
		case (r >= '0' && r <= '9') || r == '*' || r == '#':
			b.WriteRune(r)
		case r == '+' && i == 0:
			b.WriteString("00")
		}
	}
	d := b.String()
	if d == "" || IsInternal(d) || d[0] == '*' || d[0] == '#' {
		return d
	}
	return prefix + d
}
