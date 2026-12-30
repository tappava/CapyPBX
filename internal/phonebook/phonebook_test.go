package phonebook

import (
	"bytes"
	"strings"
	"testing"

	"capypbx/internal/store"
)

func TestCSVRoundTripAndAliases(t *testing.T) {
	in := []store.Contact{{Name: "Example Ltd.", Company: "Example", Phone: "+49 30 1234567", Mobile: "0171 555", Category: "Customers", SpeedDial: "12"}}
	var b bytes.Buffer
	if err := ExportCSV(&b, in); err != nil {
		t.Fatal(err)
	}
	out, err := ImportCSV(&b)
	if err != nil || len(out) != 1 || out[0].Phone != in[0].Phone || out[0].SpeedDial != "12" || out[0].Category != "Customers" {
		t.Fatalf("round trip: %+v %v", out, err)
	}
	// semicolon separated with German headers and first/last name
	de := "\xef\xbb\xbfVorname;Nachname;Firma;Telefon;Handy\nAnna;Schmidt;ACME;030 999;\n"
	out, err = ImportCSV(strings.NewReader(de))
	if err != nil || len(out) != 1 || out[0].Name != "Anna Schmidt" || out[0].Company != "ACME" || out[0].Phone != "030 999" {
		t.Fatalf("german csv: %+v %v", out, err)
	}
}

func TestVCardRoundTrip(t *testing.T) {
	in := []store.Contact{{Name: "Bob, Jr.", Company: "Bob Inc", Phone: "+4930111", Mobile: "+49171222", Email: "bob@example.com", Category: "VIP", SpeedDial: "7"}}
	var b bytes.Buffer
	if err := ExportVCard(&b, in); err != nil {
		t.Fatal(err)
	}
	out, err := ImportVCard(&b)
	if err != nil || len(out) != 1 {
		t.Fatalf("vcard: %+v %v", out, err)
	}
	c := out[0]
	if c.Name != in[0].Name || c.Phone != in[0].Phone || c.Mobile != in[0].Mobile || c.Email != in[0].Email || c.SpeedDial != "7" {
		t.Fatalf("vcard fields: %+v", c)
	}
}

func TestMatch(t *testing.T) {
	cs := []store.Contact{{Name: "Office", Phone: "+49 30 1234567"}, {Name: "Short", Phone: "110"}, {Name: "Mobile", Mobile: "0171 7654321"}}
	cases := map[string]string{
		"030 1234567":    "Office",
		"004930 1234567": "Office",
		"+49301234567":   "Office",
		"0301234567":     "Office",
		"00301234567":    "Office", // trunk with an extra 0: suffix match
		"110":            "Short",
		"491717654321":   "Mobile",
		"1234":           "",
	}
	for num, want := range cases {
		c, ok := Match(cs, num, "49")
		if (want == "") == ok || c.Name != want {
			t.Errorf("Match(%q) = %q %v, want %q", num, c.Name, ok, want)
		}
	}
}

func TestDialString(t *testing.T) {
	for in, want := range map[string]string{"101": "101", "+49 30 123": "0004930123", "030/123-4": "00301234", "*97": "*97"} {
		if got := DialString(in, "0"); got != want {
			t.Errorf("DialString(%q) = %q, want %q", in, got, want)
		}
	}
}
