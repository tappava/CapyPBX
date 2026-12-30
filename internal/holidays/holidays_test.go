package holidays

import (
	"testing"
	"time"
)

func TestEaster(t *testing.T) {
	for year, want := range map[int]string{2024: "2024-03-31", 2025: "2025-04-20", 2026: "2026-04-05", 2027: "2027-03-28", 2038: "2038-04-25"} {
		if got := Easter(year).Format(time.DateOnly); got != want {
			t.Errorf("Easter(%d) = %s, want %s", year, got, want)
		}
	}
}

func TestRegions(t *testing.T) {
	day := func(s string) time.Time { d, _ := time.Parse(time.DateOnly, s); return d }
	cases := []struct {
		region, date string
		want         bool
	}{
		{"DE", "2026-10-03", true},
		{"DE", "2026-01-06", false},
		{"DE-BY", "2026-01-06", true},
		{"DE-BY", "2026-06-04", true},  // Corpus Christi
		{"DE-BE", "2026-06-04", false}, // not in Berlin
		{"DE-BE", "2026-03-08", true},
		{"DE-SN", "2026-11-18", true}, // Buß- und Bettag
		{"DE-SN", "2025-11-19", true},
		{"DE-NI", "2026-10-31", true},
		{"DE-BB", "2026-04-05", true}, // Easter Sunday
		{"DE-HE", "2026-04-03", true}, // Good Friday
		{"DE-TH", "2026-09-20", true},
		{"AT", "2026-12-08", true},
		{"CH", "2026-08-01", true},
		{"", "2026-12-25", false},
		{"DE", "2026-12-24", false},
	}
	for _, c := range cases {
		if got := Is(c.region, day(c.date)); got != c.want {
			t.Errorf("Is(%q, %s) = %v, want %v", c.region, c.date, got, c.want)
		}
	}
	if n := len(For("DE", 2026)); n != 9 {
		t.Errorf("DE has %d holidays, want 9", n)
	}
}
