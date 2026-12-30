package sip

import (
	"context"
	"io"
	"log/slog"
	"path/filepath"
	"strconv"
	"testing"

	"capypbx/internal/store"
)

func TestTimeRules(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(ctx, filepath.Join(t.TempDir(), "pbx.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	s := &Server{st: st, log: slog.New(slog.NewTextHandler(io.Discard, nil))}

	day := store.Group{Name: "Day", Number: "600", Strategy: "simultaneous", RingSeconds: 20, Members: []string{}}
	night := store.Group{Name: "Night", Number: "601", Strategy: "simultaneous", RingSeconds: 20, Members: []string{}}
	for _, g := range []*store.Group{&day, &night} {
		if err := st.SaveGroup(ctx, g); err != nil {
			t.Fatal(err)
		}
	}
	closed := store.Schedule{Name: "Never open", Timezone: "Europe/Berlin", Rules: "[]", Holidays: "[]"}
	if err := st.SaveSchedule(ctx, &closed); err != nil {
		t.Fatal(err)
	}
	gid := func(g store.Group) string { return strconv.FormatInt(g.ID, 10) }

	// without rules the group itself is the target
	if d, code := s.resolve(ctx, "600", nil, false); code != 0 || d.group == nil || d.group.ID != day.ID {
		t.Fatalf("no rule: %d %+v", code, d)
	}
	// an "open" rule never applies to a schedule that is never open
	open := store.TimeRule{OwnerType: store.RuleOwnerGroup, OwnerID: day.ID, ScheduleID: closed.ID, ActiveWhen: "open", TargetType: "group", Target: gid(night), Enabled: true}
	if err := st.SaveTimeRule(ctx, &open); err != nil {
		t.Fatal(err)
	}
	if d, _ := s.resolve(ctx, "600", nil, false); d.group.ID != day.ID {
		t.Fatalf("open rule applied while closed")
	}
	// a "closed" rule redirects, both when dialed and as a route target
	rule := store.TimeRule{OwnerType: store.RuleOwnerGroup, OwnerID: day.ID, Position: 1, ScheduleID: closed.ID, ActiveWhen: "closed", TargetType: "group", Target: gid(night), Enabled: true}
	if err := st.SaveTimeRule(ctx, &rule); err != nil {
		t.Fatal(err)
	}
	if d, _ := s.resolve(ctx, "600", nil, false); d.group.ID != night.ID {
		t.Fatalf("closed rule not applied: %+v", d.group)
	}
	if d, _ := s.resolveTarget(ctx, "group", gid(day)); d.group.ID != night.ID {
		t.Fatalf("closed rule not applied to target: %+v", d.group)
	}
	// disabled rules are ignored
	rule.Enabled = false
	if err := st.SaveTimeRule(ctx, &rule); err != nil {
		t.Fatal(err)
	}
	if d, _ := s.resolve(ctx, "600", nil, false); d.group.ID != day.ID {
		t.Fatalf("disabled rule applied")
	}
	// rules pointing at each other must not loop forever
	rule.Enabled = true
	if err := st.SaveTimeRule(ctx, &rule); err != nil {
		t.Fatal(err)
	}
	back := store.TimeRule{OwnerType: store.RuleOwnerGroup, OwnerID: night.ID, ScheduleID: closed.ID, ActiveWhen: "closed", TargetType: "group", Target: gid(day), Enabled: true}
	if err := st.SaveTimeRule(ctx, &back); err != nil {
		t.Fatal(err)
	}
	if _, code := s.resolve(ctx, "600", nil, false); code != 0 {
		t.Fatalf("loop: %d", code)
	}
	// deleting a group removes its rules
	if err := st.DeleteGroup(ctx, night.ID); err != nil {
		t.Fatal(err)
	}
	if rs, _ := st.TimeRulesFor(ctx, store.RuleOwnerGroup, night.ID); len(rs) != 0 {
		t.Fatalf("rules of deleted group remain: %v", rs)
	}
}
