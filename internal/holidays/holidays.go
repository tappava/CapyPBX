// Package holidays computes public holidays, so a schedule can close on them
// without typing every date by hand.
//
// Regions are ISO 3166 codes: "DE" for the holidays all German states share,
// "DE-BY" for Bavaria and so on (only holidays that apply to the whole state),
// "AT" for Austria and "CH" for the holidays common to all Swiss cantons.
package holidays

import (
	"sort"
	"time"
)

// Holiday is one public holiday. Key is a stable name for translations.
type Holiday struct {
	Date time.Time
	Key  string
}

// Region is a selectable holiday region.
type Region struct {
	Code string `json:"code" example:"DE-BY"`
	Key  string `json:"key" doc:"Translation key of the region name"`
}

type rule struct {
	key     string
	month   int // fixed date (month/day), or
	day     int
	easter  int // days relative to Easter Sunday (used when month == 0)
	special func(year int) time.Time
	regions []string // codes it applies to
}

var de = []string{"DE", "DE-BW", "DE-BY", "DE-BE", "DE-BB", "DE-HB", "DE-HH", "DE-HE", "DE-MV", "DE-NI", "DE-NW", "DE-RP", "DE-SL", "DE-SN", "DE-ST", "DE-SH", "DE-TH"}

var rules = []rule{
	{key: "new_year", month: 1, day: 1, regions: append(append([]string{}, de...), "AT", "CH")},
	{key: "epiphany", month: 1, day: 6, regions: []string{"DE-BW", "DE-BY", "DE-ST", "AT"}},
	{key: "womens_day", month: 3, day: 8, regions: []string{"DE-BE", "DE-MV"}},
	{key: "good_friday", easter: -2, regions: append(append([]string{}, de...), "CH")},
	{key: "easter_sunday", easter: 0, regions: []string{"DE-BB"}},
	{key: "easter_monday", easter: 1, regions: append(append([]string{}, de...), "AT", "CH")},
	{key: "labour_day", month: 5, day: 1, regions: append(append([]string{}, de...), "AT")},
	{key: "ascension", easter: 39, regions: append(append([]string{}, de...), "AT", "CH")},
	{key: "whit_sunday", easter: 49, regions: []string{"DE-BB"}},
	{key: "whit_monday", easter: 50, regions: append(append([]string{}, de...), "AT", "CH")},
	{key: "corpus_christi", easter: 60, regions: []string{"DE-BW", "DE-BY", "DE-HE", "DE-NW", "DE-RP", "DE-SL", "AT"}},
	{key: "swiss_national_day", month: 8, day: 1, regions: []string{"CH"}},
	{key: "assumption", month: 8, day: 15, regions: []string{"DE-SL", "AT"}},
	{key: "childrens_day", month: 9, day: 20, regions: []string{"DE-TH"}},
	{key: "german_unity", month: 10, day: 3, regions: de},
	{key: "austrian_national_day", month: 10, day: 26, regions: []string{"AT"}},
	{key: "reformation_day", month: 10, day: 31, regions: []string{"DE-BB", "DE-HB", "DE-HH", "DE-MV", "DE-NI", "DE-SN", "DE-ST", "DE-SH", "DE-TH"}},
	{key: "all_saints", month: 11, day: 1, regions: []string{"DE-BW", "DE-BY", "DE-NW", "DE-RP", "DE-SL", "AT"}},
	{key: "repentance_day", special: repentanceDay, regions: []string{"DE-SN"}},
	{key: "immaculate_conception", month: 12, day: 8, regions: []string{"AT"}},
	{key: "christmas_day", month: 12, day: 25, regions: append(append([]string{}, de...), "AT", "CH")},
	{key: "st_stephens_day", month: 12, day: 26, regions: append(append([]string{}, de...), "AT", "CH")},
}

// Regions lists the supported regions.
func Regions() []Region {
	out := make([]Region, 0, len(de)+2)
	for _, c := range append(append([]string{}, de...), "AT", "CH") {
		out = append(out, Region{Code: c, Key: "region." + c})
	}
	return out
}

// Valid reports whether code is a supported region ("" counts as valid: none).
func Valid(code string) bool {
	if code == "" {
		return true
	}
	for _, r := range Regions() {
		if r.Code == code {
			return true
		}
	}
	return false
}

// For returns the holidays of a region in a year, sorted by date.
// A state region (DE-BY) includes the nationwide holidays.
func For(region string, year int) []Holiday {
	var out []Holiday
	easter := Easter(year)
	for _, r := range rules {
		if !contains(r.regions, region) {
			continue
		}
		var d time.Time
		switch {
		case r.special != nil:
			d = r.special(year)
		case r.month != 0:
			d = time.Date(year, time.Month(r.month), r.day, 0, 0, 0, 0, time.UTC)
		default:
			d = easter.AddDate(0, 0, r.easter)
		}
		out = append(out, Holiday{Date: d, Key: "holiday." + r.key})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Date.Before(out[j].Date) })
	return out
}

// Is reports whether the calendar date of t is a holiday in region.
func Is(region string, t time.Time) bool {
	if region == "" {
		return false
	}
	y, m, d := t.Date()
	for _, h := range For(region, y) {
		if h.Date.Month() == m && h.Date.Day() == d {
			return true
		}
	}
	return false
}

// Easter returns Easter Sunday (Gregorian calendar, anonymous algorithm).
func Easter(year int) time.Time {
	a := year % 19
	b := year / 100
	c := year % 100
	d := b / 4
	e := b % 4
	f := (b + 8) / 25
	g := (b - f + 1) / 3
	h := (19*a + b - d - g + 15) % 30
	i := c / 4
	k := c % 4
	l := (32 + 2*e + 2*i - h - k) % 7
	m := (a + 11*h + 22*l) / 451
	month := (h + l - 7*m + 114) / 31
	day := (h+l-7*m+114)%31 + 1
	return time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.UTC)
}

// repentanceDay is the Wednesday before November 23.
func repentanceDay(year int) time.Time {
	d := time.Date(year, 11, 22, 0, 0, 0, 0, time.UTC)
	for d.Weekday() != time.Wednesday {
		d = d.AddDate(0, 0, -1)
	}
	return d
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}
