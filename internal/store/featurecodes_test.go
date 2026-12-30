package store

import "testing"

func TestMatchFeatureCode(t *testing.T) {
	codes := append([]FeatureCode{}, DefaultFeatureCodes...)
	for i := range codes {
		codes[i].Enabled = true
	}
	for _, c := range []struct{ dialed, feature, arg string }{
		{"*21", FeatForwardAlways, ""}, {"*21102", FeatForwardAlways, "102"}, {"*76", FeatDND, ""},
		{"**101", FeatDirectedPickup, "101"}, {"*012", FeatSpeedDial, "12"}, {"*8", FeatGroupPickup, ""},
		{"*3100301234", FeatHideNumberOnce, "00301234"}, {"*97", FeatVoicemail, ""}, {"*97800", FeatVoicemail, "800"},
	} {
		f, a, ok := MatchFeatureCode(codes, c.dialed)
		if !ok || f != c.feature || a != c.arg {
			t.Errorf("%s: %s %s %v", c.dialed, f, a, ok)
		}
	}
	for _, n := range []string{"101", "*31", "**", "*0", "*7612", "*99"} {
		if f, _, ok := MatchFeatureCode(codes, n); ok {
			t.Errorf("%s matched %s", n, f)
		}
	}
	if err := ValidateFeatureCodes(codes); err != nil {
		t.Fatalf("defaults: %v", err)
	}
	codes[0].Code = "*2"
	codes[1].Code = "*25"
	if err := ValidateFeatureCodes(codes); err == nil {
		t.Fatal("prefix not detected")
	}
	codes[0].Code = "21"
	if err := ValidateFeatureCodes(codes); err == nil {
		t.Fatal("code without * accepted")
	}
}
