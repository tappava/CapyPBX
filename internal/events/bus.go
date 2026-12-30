// Package events is the PBX's event bus. Every area reports
// status changes here (registration, ringing, call, ban, ...). The API
// forwards the events over WebSocket at /api/v1/events to the web UI and apps.
package events

import (
	"sync"
	"sync/atomic"
	"time"
)

// Event types. The web UI and apps rely on these names.
const (
	ExtensionStatus   = "extension.status"  // live status of an extension
	ExtensionChanged  = "extension.changed" // created, changed
	ExtensionDeleted  = "extension.deleted"
	CallStarted       = "call.started"
	CallRinging       = "call.ringing"
	CallAnswered      = "call.answered"
	CallEnded         = "call.ended"
	BanCreated        = "security.ban"
	BanLifted         = "security.unban"
	TrunkStatus       = "trunk.status" // registration of a trunk
	SystemHello       = "system.hello"
	VoicemailNew      = "voicemail.new"     // new voicemail message
	VoicemailChanged  = "voicemail.changed" // read, deleted
	QueueStatus       = "queue.status"      // waiting callers and agents of a queue
	PromptChanged     = "prompt.changed"
	DeviceChanged     = "device.changed"   // phone provisioned, assigned or removed
	ContactsChanged   = "contacts.changed" // phonebook changed
	BackupChanged     = "backup.changed"   // backup run started or finished
	FeatureCodes      = "feature_codes.changed"
	BlocklistChanged  = "blocklist.changed"
	BlocklistHit      = "blocklist.hit"      // a blocked caller was turned away
	CallRecording     = "call.recording"     // a recording started, paused or resumed
	ConferenceChanged = "conference.changed" // someone joined, left or was muted
	AgentChanged      = "agent.changed"      // an AI agent changed something or asks for approval
	ParkChanged       = "park.changed"       // a call was parked or taken from a slot
)

// Event is a message on the bus.
type Event struct {
	Seq  uint64    `json:"seq" doc:"Sequence number, strictly increasing"`
	Type string    `json:"type" doc:"Event type, e.g. extension.status"`
	Time time.Time `json:"time"`
	Data any       `json:"data"`
}

// Bus distributes events to all subscribers. Slow subscribers lose
// events instead of holding up the PBX.
type Bus struct {
	seq  atomic.Uint64
	mu   sync.RWMutex
	subs map[*Subscription]struct{}
}

// New creates a bus.
func New() *Bus { return &Bus{subs: map[*Subscription]struct{}{}} }

// Subscription receives events via C.
type Subscription struct {
	C       chan Event
	bus     *Bus
	filter  func(string) bool
	dropped atomic.Uint64
}

// Subscribe registers a receiver. filter may be nil.
func (b *Bus) Subscribe(buffer int, filter func(eventType string) bool) *Subscription {
	s := &Subscription{C: make(chan Event, buffer), bus: b, filter: filter}
	b.mu.Lock()
	b.subs[s] = struct{}{}
	b.mu.Unlock()
	return s
}

// Close unregisters the receiver.
func (s *Subscription) Close() {
	s.bus.mu.Lock()
	if _, ok := s.bus.subs[s]; ok {
		delete(s.bus.subs, s)
		close(s.C)
	}
	s.bus.mu.Unlock()
}

// Dropped returns how many events were lost.
func (s *Subscription) Dropped() uint64 { return s.dropped.Load() }

// Publish sends an event to all subscribers.
func (b *Bus) Publish(eventType string, data any) Event {
	ev := Event{Seq: b.seq.Add(1), Type: eventType, Time: time.Now().UTC(), Data: data}
	b.mu.RLock()
	defer b.mu.RUnlock()
	for s := range b.subs {
		if s.filter != nil && !s.filter(eventType) {
			continue
		}
		select {
		case s.C <- ev:
		default:
			s.dropped.Add(1)
		}
	}
	return ev
}
