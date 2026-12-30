package events

import "testing"

func TestPublishSubscribe(t *testing.T) {
	b := New()
	all := b.Subscribe(4, nil)
	calls := b.Subscribe(4, func(t string) bool { return t == CallStarted })
	b.Publish(ExtensionStatus, "x")
	b.Publish(CallStarted, "y")
	if ev := <-all.C; ev.Type != ExtensionStatus || ev.Seq != 1 {
		t.Fatalf("first event: %+v", ev)
	}
	if ev := <-all.C; ev.Type != CallStarted {
		t.Fatalf("second event: %+v", ev)
	}
	if ev := <-calls.C; ev.Type != CallStarted {
		t.Fatalf("filter: %+v", ev)
	}
	all.Close()
	all.Close() // closing twice must not panic
	b.Publish(CallStarted, "z")
}

func TestSlowSubscriberDrops(t *testing.T) {
	b := New()
	s := b.Subscribe(1, nil)
	b.Publish("a", nil)
	b.Publish("b", nil)
	if s.Dropped() != 1 {
		t.Fatalf("dropped = %d", s.Dropped())
	}
}
