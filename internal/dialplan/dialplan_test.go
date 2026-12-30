package dialplan

import (
	"testing"
	"time"

	"capypbx/internal/store"
)

func TestClassify(t *testing.T) {
	cases := map[string]string{
		"030123456":      KindNational,
		"1234567":        KindNational,
		"01701234567":    KindMobile,
		"+491701234567":  KindMobile,
		"00491511234567": KindMobile,
		"0043123456":     KindInternational,
		"+44207123456":   KindInternational,
		"09001234567":    KindSpecial,
		"01371234":       KindSpecial,
		"11833":          KindSpecial,
		"112":            KindEmergency,
		"110":            KindEmergency,
		"0 30 / 123-456": KindNational,
	}
	for in, want := range cases {
		if got := Classify(in, "49"); got != want {
			t.Errorf("Classify(%q) = %s, want %s", in, got, want)
		}
	}
}

func TestPermissions(t *testing.T) {
	p := store.DefaultPermissions
	if !Allowed(p, KindMobile) || Allowed(p, KindInternational) || Allowed(p, KindSpecial) {
		t.Fatal("wrong default permissions")
	}
	if !Allowed(store.Permissions{}, KindEmergency) {
		t.Fatal("emergency calls must always work")
	}
	if !TrunkAllowed(p, 7) {
		t.Fatal("empty trunk list = all")
	}
	p.AllowedTrunks = []int64{1}
	if TrunkAllowed(p, 2) || !TrunkAllowed(p, 1) {
		t.Fatal("trunk list evaluated wrongly")
	}
}

func TestMatchOutbound(t *testing.T) {
	fb := int64(2)
	routes := []store.OutboundRoute{
		{ID: 1, Prefix: "0", StripPrefix: true, TrunkID: 1, FallbackTrunkID: &fb, Enabled: true},
		{ID: 2, Prefix: "81", StripPrefix: true, TrunkID: 2, Enabled: true},
		{ID: 3, Prefix: "82", StripPrefix: true, TrunkID: 3, Enabled: false},
	}
	r, rest, ok := MatchOutbound(routes, "0030123456")
	if !ok || r.ID != 1 || rest != "030123456" {
		t.Fatalf("outside line: %v %q %v", r.ID, rest, ok)
	}
	r, rest, ok = MatchOutbound(routes, "81030123456")
	if !ok || r.ID != 2 || rest != "030123456" {
		t.Fatalf("specific trunk: %v %q", r.ID, rest)
	}
	if _, _, ok := MatchOutbound(routes, "82030123"); ok {
		t.Fatal("disabled route used")
	}
	if _, _, ok := MatchOutbound(routes, "0"); ok {
		t.Fatal("prefix alone without a number must not match")
	}
}

func TestFormatForTrunk(t *testing.T) {
	tr := store.Trunk{CountryCode: "49", AreaCode: "30", NumberFormat: "e164"}
	cases := map[string]string{
		"030123456":   "+4930123456",
		"123456":      "+4930123456",
		"0043123":     "+43123",
		"+441234":     "+441234",
		"112":         "112",
		"01701234567": "+491701234567",
	}
	for in, want := range cases {
		if got := FormatForTrunk(in, tr); got != want {
			t.Errorf("e164 %q = %q, want %q", in, got, want)
		}
	}
	tr.NumberFormat = "national"
	if got := FormatForTrunk("+4930123", tr); got != "030123" {
		t.Errorf("national: %q", got)
	}
	if got := FormatForTrunk("0043123", tr); got != "0043123" {
		t.Errorf("national international: %q", got)
	}
	tr.NumberFormat = "e164_noplus"
	if got := FormatForTrunk("030123", tr); got != "4930123" {
		t.Errorf("without plus: %q", got)
	}
}

func TestInboundCaller(t *testing.T) {
	tr := store.Trunk{CountryCode: "49", CIDPrefix: "0"}
	cases := map[string]string{
		"+4930123456":   "0030123456",
		"004930123456":  "0030123456",
		"030123456":     "0030123456",
		"+44207123":     "00044207123",
		"4917012345678": "001701234567" + "8",
	}
	for in, want := range cases {
		if got := InboundCaller(in, tr); got != want {
			t.Errorf("%q = %q, want %q", in, got, want)
		}
	}
}

func TestMatchInbound(t *testing.T) {
	t1 := int64(1)
	tr := store.Trunk{ID: 1, CountryCode: "49", BaseNumber: "+4930123456"}
	routes := []store.InboundRoute{
		{ID: 1, Number: "*", Target: "100", Enabled: true},
		{ID: 2, Number: "25", Target: "125", Enabled: true},
		{ID: 3, Number: "0", Target: "100", Enabled: true, TrunkID: &t1},
		{ID: 4, Number: "+4940999", Target: "140", Enabled: true},
	}
	check := func(called string, want int64) {
		t.Helper()
		r, ok := MatchInbound(routes, tr, called)
		if !ok || r.ID != want {
			t.Errorf("%q: route %d (%v), want %d", called, r.ID, ok, want)
		}
	}
	check("+493012345625", 2)
	check("03012345625", 2)
	check("493012345625", 2)
	check("+49301234560", 3)
	check("+4940999", 4)
	check("+493012345699", 1)
	if d := Durchwahl("+493012345625", tr); d != "25" {
		t.Errorf("extension suffix %q", d)
	}
}

func TestScheduleOpen(t *testing.T) {
	sc := store.Schedule{Timezone: "Europe/Berlin", Rules: `[{"days":[1,2,3,4,5],"from":"08:00","to":"17:00"}]`, Holidays: `["2026-12-24","12-25"]`}
	loc, _ := time.LoadLocation("Europe/Berlin")
	at := func(s string) time.Time {
		tm, _ := time.ParseInLocation("2006-01-02 15:04", s, loc)
		return tm
	}
	if !Open(sc, at("2026-12-09 09:00")) { // Wednesday
		t.Error("wednesday 9:00 should be open")
	}
	if Open(sc, at("2026-12-09 17:00")) {
		t.Error("closed at 17:00")
	}
	if Open(sc, at("2026-12-12 10:00")) { // Saturday
		t.Error("closed on saturday")
	}
	if Open(sc, at("2026-12-24 10:00")) {
		t.Error("holiday with date")
	}
	if Open(sc, at("2027-12-24 10:00")) == false && at("2027-12-24 10:00").Weekday() == time.Friday {
		// 2027-12-24 is not a holiday in the list (only 2026), so open
		t.Error("2027-12-24 should be open")
	}
	if Open(sc, at("2027-12-25 10:00")) {
		t.Error("yearly holiday 12-25")
	}
}

func TestClosedDays(t *testing.T) {
	day := func(s string) time.Time { d, _ := time.Parse(time.DateOnly, s); return d.Add(10 * time.Hour) }
	cases := []struct {
		entry, date string
		want        bool
	}{
		{"2026-12-24", "2026-12-24", true},
		{"12-24", "2027-12-24", true},
		{"2026-07-20..2026-08-07", "2026-07-31", true},
		{"2026-07-20..2026-08-07", "2026-08-08", false},
		{"12-24..01-06", "2026-12-30", true},
		{"12-24..01-06", "2027-01-03", true},
		{"12-24..01-06", "2027-01-07", false},
		{"08-01..08-15", "2026-08-10", true},
	}
	for _, c := range cases {
		if !ValidDay(c.entry) {
			t.Errorf("%q should be valid", c.entry)
		}
		if got := DayMatches(c.entry, day(c.date)); got != c.want {
			t.Errorf("DayMatches(%q, %s) = %v", c.entry, c.date, got)
		}
	}
	for _, bad := range []string{"2026-13-01", "2026-08-07..2026-07-20", "12-24..2027-01-01", "x"} {
		if ValidDay(bad) {
			t.Errorf("%q should be invalid", bad)
		}
	}
	// Public holidays of the region close the schedule all day.
	sc := store.Schedule{Rules: `[{"days":[0,1,2,3,4,5,6],"from":"00:00","to":"23:59"}]`, Holidays: "[]", Timezone: "Europe/Berlin", HolidayRegion: "DE-BY"}
	loc, _ := time.LoadLocation("Europe/Berlin")
	if Open(sc, time.Date(2026, 1, 6, 12, 0, 0, 0, loc)) {
		t.Error("open on Epiphany in Bavaria")
	}
	if !Open(sc, time.Date(2026, 1, 7, 12, 0, 0, 0, loc)) {
		t.Error("closed on a normal day")
	}
}

func TestBlockMatch(t *testing.T) {
	tr := store.Trunk{CountryCode: "49", CIDPrefix: "0"}
	caller := InboundCaller("+4930123456", tr) // 0030123456 as shown in the call log
	for _, p := range []string{"+4930123456", "030123456", "004930123456", "0030123456", "+4930*", "030*", "*"} {
		if !BlockMatch(p, caller, tr) {
			t.Errorf("%s should match %s", p, caller)
		}
	}
	for _, p := range []string{"+4930123457", "040*", "+4930123456789"} {
		if BlockMatch(p, caller, tr) {
			t.Errorf("%s should not match %s", p, caller)
		}
	}
	if BlockMatch("*", "", tr) {
		t.Error("anonymous matched")
	}
}
