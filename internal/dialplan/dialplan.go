// Package dialplan holds the pure dialing logic without SIP: which route matches
// a dialed number, what kind of number it is (landline, mobile,
// international, premium), what it must look like for a provider, and
// whether a schedule is currently open.
//
// Number classification follows the German numbering plan (the PBX's
// default). Other countries come in via the trunk's country_code.
package dialplan

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"capypbx/internal/holidays"
	"capypbx/internal/store"
)

// number kinds
const (
	KindInternal      = "internal"
	KindNational      = "national" // domestic landline
	KindMobile        = "mobile"
	KindInternational = "international"
	KindSpecial       = "special"
	KindEmergency     = "emergency"
)

// Clean removes spaces, hyphens, parentheses and slashes.
func Clean(n string) string {
	var b strings.Builder
	for i, r := range strings.TrimSpace(n) {
		switch {
		case r >= '0' && r <= '9', r == '*', r == '#':
			b.WriteRune(r)
		case r == '+' && i == 0:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// IsEmergency detects emergency numbers. They are always allowed.
func IsEmergency(n string) bool {
	return n == "110" || n == "112"
}

// Classify categorizes a number in national format (0301234 / 0049... / +49...).
// countryCode is the trunk's country code without +, e.g. "49".
func Classify(n, countryCode string) string {
	n = Clean(n)
	if IsEmergency(n) {
		return KindEmergency
	}
	if cc := "+" + countryCode; countryCode != "" && strings.HasPrefix(n, cc) {
		n = "0" + n[len(cc):]
	} else if cc := "00" + countryCode; countryCode != "" && strings.HasPrefix(n, cc) {
		n = "0" + n[len(cc):]
	}
	switch {
	case strings.HasPrefix(n, "+") || strings.HasPrefix(n, "00"):
		return KindInternational
	case !strings.HasPrefix(n, "0"):
		// Without area code: local call, except directory assistance 118xx
		if strings.HasPrefix(n, "118") {
			return KindSpecial
		}
		return KindNational
	}
	if countryCode == "49" || countryCode == "" {
		switch {
		case strings.HasPrefix(n, "015"), strings.HasPrefix(n, "016"), strings.HasPrefix(n, "017"):
			return KindMobile
		case strings.HasPrefix(n, "0900"), strings.HasPrefix(n, "0137"), strings.HasPrefix(n, "0138"),
			strings.HasPrefix(n, "0180"), strings.HasPrefix(n, "0190"), strings.HasPrefix(n, "012"):
			return KindSpecial
		}
	}
	return KindNational
}

// Allowed checks an extension's permissions for a number kind.
func Allowed(p store.Permissions, kind string) bool {
	switch kind {
	case KindEmergency:
		return true
	case KindInternal:
		return p.Internal
	case KindNational:
		return p.National
	case KindMobile:
		return p.Mobile
	case KindInternational:
		return p.International
	case KindSpecial:
		return p.Special
	}
	return false
}

// TrunkAllowed checks whether an extension may use a trunk.
func TrunkAllowed(p store.Permissions, trunkID int64) bool {
	if len(p.AllowedTrunks) == 0 {
		return true
	}
	for _, id := range p.AllowedTrunks {
		if id == trunkID {
			return true
		}
	}
	return false
}

// MatchOutbound finds the route with the longest matching prefix.
// Returns the route and the number sent to the trunk.
func MatchOutbound(routes []store.OutboundRoute, dialed string) (store.OutboundRoute, string, bool) {
	var best store.OutboundRoute
	found := false
	for _, r := range routes {
		if !r.Enabled || !strings.HasPrefix(dialed, r.Prefix) || len(dialed) <= len(r.Prefix) {
			continue
		}
		if !found || len(r.Prefix) > len(best.Prefix) {
			best, found = r, true
		}
	}
	if !found {
		return best, "", false
	}
	rest := dialed
	if best.StripPrefix {
		rest = dialed[len(best.Prefix):]
	}
	return best, rest, true
}

// FormatForTrunk converts a nationally dialed number to the provider's format.
func FormatForTrunk(n string, t store.Trunk) string {
	n = Clean(n)
	cc := t.CountryCode
	// First convert to E.164 without +
	var e164 string
	switch {
	case strings.HasPrefix(n, "+"):
		e164 = n[1:]
	case strings.HasPrefix(n, "00"):
		e164 = n[2:]
	case strings.HasPrefix(n, "0"):
		e164 = cc + n[1:]
	case IsEmergency(n) || strings.HasPrefix(n, "118") || t.AreaCode == "":
		// Emergency, directory assistance and numbers without a known area code unchanged
		return n
	default:
		e164 = cc + t.AreaCode + n
	}
	switch t.NumberFormat {
	case "e164_noplus":
		return e164
	case "national":
		if strings.HasPrefix(e164, cc) {
			return "0" + e164[len(cc):]
		}
		return "00" + e164
	default:
		return "+" + e164
	}
}

// InboundCaller turns the provider's caller number into a number that
// can be called back directly from the phone (national + trunk prefix).
func InboundCaller(n string, t store.Trunk) string {
	n = Clean(n)
	if n == "" {
		return ""
	}
	cc := t.CountryCode
	switch {
	case strings.HasPrefix(n, "+"+cc):
		n = "0" + n[len(cc)+1:]
	case strings.HasPrefix(n, "00"+cc):
		n = "0" + n[len(cc)+2:]
	case strings.HasPrefix(n, "+"):
		n = "00" + n[1:]
	case cc != "" && strings.HasPrefix(n, cc) && len(n) > 10:
		// e164 without +
		n = "0" + n[len(cc):]
	}
	return t.CIDPrefix + n
}

// CalledNational turns the provider's called number into the national
// form without leading 0, as used in base_number and routes (e.g. 4930123456 -> 4930123456).
func CalledE164(n string, t store.Trunk) string {
	n = Clean(n)
	cc := t.CountryCode
	switch {
	case strings.HasPrefix(n, "+"):
		return n[1:]
	case strings.HasPrefix(n, "00"):
		return n[2:]
	case strings.HasPrefix(n, "0"):
		return cc + n[1:]
	}
	return n
}

// MatchInbound finds the inbound route for a called number.
// Order: exact number, extension suffix of the base number, then "*" (everything else).
// Routes for a specific trunk take precedence over routes for all trunks.
func MatchInbound(routes []store.InboundRoute, t store.Trunk, called string) (store.InboundRoute, bool) {
	calledE := CalledE164(called, t)
	base := CalledE164(t.BaseNumber, t)
	type cand struct {
		r     store.InboundRoute
		score int
	}
	var best *cand
	for _, r := range routes {
		if !r.Enabled {
			continue
		}
		bonus := 0
		if r.TrunkID != nil {
			if *r.TrunkID != t.ID {
				continue
			}
			bonus = 1
		}
		score := 0
		switch num := Clean(r.Number); {
		case r.Number == "*":
			score = 10
		case num != "" && (num == Clean(called) || CalledE164(num, t) == calledE):
			score = 30
		case base != "" && num != "" && calledE == base+num:
			score = 20
		}
		if score == 0 {
			continue
		}
		score += bonus
		if best == nil || score > best.score {
			best = &cand{r, score}
		}
	}
	if best == nil {
		return store.InboundRoute{}, false
	}
	return best.r, true
}

// Durchwahl returns the extension suffix of a called number relative to the base number ("" if none).
func Durchwahl(called string, t store.Trunk) string {
	calledE := CalledE164(called, t)
	base := CalledE164(t.BaseNumber, t)
	if base != "" && strings.HasPrefix(calledE, base) {
		return calledE[len(base):]
	}
	return ""
}

// --- schedules ---

// Window is a time window on certain weekdays.
type Window struct {
	Days []int  `json:"days" doc:"0 = Sunday, 1 = Monday ... 6 = Saturday"`
	From string `json:"from" example:"08:00"`
	To   string `json:"to" example:"17:00"`
}

// ParseRules reads a schedule's rules.
func ParseRules(s string) ([]Window, []string, error) {
	var w []Window
	if err := json.Unmarshal([]byte(s), &w); err != nil {
		return nil, nil, err
	}
	for _, x := range w {
		if _, err := parseHM(x.From); err != nil {
			return nil, nil, err
		}
		if _, err := parseHM(x.To); err != nil {
			return nil, nil, err
		}
	}
	return w, nil, nil
}

func parseHM(s string) (int, error) {
	t, err := time.Parse("15:04", s)
	if err != nil {
		return 0, fmt.Errorf("time %q: want HH:MM", s)
	}
	return t.Hour()*60 + t.Minute(), nil
}

// Open reports whether a schedule is "open" at time t: inside one of its
// time windows and not on a closed day (listed date, date range or public
// holiday of its region).
func Open(sc store.Schedule, t time.Time) bool {
	loc, err := time.LoadLocation(sc.Timezone)
	if err != nil {
		loc = time.Local
	}
	t = t.In(loc)
	if ClosedDay(sc, t) {
		return false
	}
	var windows []Window
	if err := json.Unmarshal([]byte(sc.Rules), &windows); err != nil {
		return true
	}
	minute := t.Hour()*60 + t.Minute()
	for _, w := range windows {
		dayOK := false
		for _, d := range w.Days {
			if d == int(t.Weekday()) {
				dayOK = true
			}
		}
		from, err1 := parseHM(w.From)
		to, err2 := parseHM(w.To)
		if !dayOK || err1 != nil || err2 != nil {
			continue
		}
		if minute >= from && minute < to {
			return true
		}
	}
	return false
}

// ClosedDay reports whether the calendar day of t (in the schedule's time
// zone) is closed: a listed date or range, or a public holiday.
func ClosedDay(sc store.Schedule, t time.Time) bool {
	if holidays.Is(sc.HolidayRegion, t) {
		return true
	}
	var list []string
	_ = json.Unmarshal([]byte(sc.Holidays), &list)
	for _, h := range list {
		if DayMatches(h, t) {
			return true
		}
	}
	return false
}

// ValidDay checks one entry of a schedule's closed days:
// YYYY-MM-DD, MM-DD (every year) or a range FROM..TO of either form.
func ValidDay(h string) bool {
	from, to, isRange := strings.Cut(h, "..")
	if !isRange {
		return validDate(h)
	}
	from, to = strings.TrimSpace(from), strings.TrimSpace(to)
	if !validDate(from) || !validDate(to) || len(from) != len(to) {
		return false
	}
	return len(from) == 5 || from <= to // MM-DD ranges may wrap around new year
}

func validDate(s string) bool {
	if _, err := time.Parse(time.DateOnly, s); err == nil {
		return true
	}
	_, err := time.Parse("01-02", s)
	return err == nil
}

// DayMatches reports whether the day of t matches an entry (see ValidDay).
func DayMatches(h string, t time.Time) bool {
	h = strings.TrimSpace(h)
	full := t.Format(time.DateOnly)
	md := full[5:]
	from, to, isRange := strings.Cut(h, "..")
	if !isRange {
		return h == full || (len(h) == 5 && h == md)
	}
	from, to = strings.TrimSpace(from), strings.TrimSpace(to)
	if len(from) == 10 {
		return full >= from && full <= to
	}
	if from <= to {
		return md >= from && md <= to
	}
	return md >= from || md <= to // e.g. 12-24..01-06
}

// BlockMatch reports whether a caller number (as InboundCaller returns it)
// matches a block list pattern: a number in any common format (+4930…,
// 004930…, 030…, also with the trunk's caller prefix) or the start of
// numbers followed by *.
func BlockMatch(pattern, caller string, t store.Trunk) bool {
	if caller == "" {
		return false
	}
	prefix := strings.HasSuffix(pattern, "*")
	p := Clean(strings.TrimSuffix(pattern, "*"))
	if p == "" {
		return prefix // "*" alone blocks every caller with a number
	}
	plain := t
	plain.CIDPrefix = ""
	canon := func(n string) []string {
		out := []string{InboundCaller(n, plain)}
		if t.CIDPrefix != "" && strings.HasPrefix(n, t.CIDPrefix) {
			out = append(out, InboundCaller(strings.TrimPrefix(n, t.CIDPrefix), plain))
		}
		return out
	}
	for _, c := range canon(caller) {
		for _, q := range canon(p) {
			if c == q || prefix && strings.HasPrefix(c, q) {
				return true
			}
		}
	}
	return false
}
