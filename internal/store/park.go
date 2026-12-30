package store

import (
	"context"
	"strconv"
)

// ParkSettings configure call parking: a transfer to Number parks the call
// on the first free slot, a transfer to a slot parks it there, and dialing
// a slot takes the call back.
type ParkSettings struct {
	Enabled        bool   `json:"enabled"`
	Number         string `json:"number" example:"70" doc:"Transfer here to park on the first free slot"`
	FirstSlot      int    `json:"first_slot" minimum:"1" example:"71" doc:"Number of the first slot"`
	Slots          int    `json:"slots" minimum:"1" maximum:"50" example:"9"`
	TimeoutSeconds int    `json:"timeout_seconds" minimum:"10" maximum:"3600" doc:"After this, the call rings back at the person who parked it"`
	FallbackType   string `json:"fallback_type,omitempty" required:"false" enum:",extension,group,chain,queue,ivr,voicemail,external" doc:"Where the call goes when the person who parked it does not answer"`
	Fallback       string `json:"fallback,omitempty" required:"false"`
}

// DefaultParkSettings: transfer to 70, slots 71 to 79, two minutes.
var DefaultParkSettings = ParkSettings{Enabled: true, Number: "70", FirstSlot: 71, Slots: 9, TimeoutSeconds: 120}

// GetParkSettings reads the parking settings.
func (s *Store) GetParkSettings(ctx context.Context) (ParkSettings, error) {
	p := DefaultParkSettings
	raw, err := s.GetSetting(ctx, "park", "")
	if err != nil || raw == "" {
		return p, err
	}
	err = jsonUnmarshal(raw, &p)
	return p, err
}

// SetParkSettings stores the parking settings.
func (s *Store) SetParkSettings(ctx context.Context, p ParkSettings) error {
	return s.SetSetting(ctx, "park", jsonString(p))
}

// SlotNumbers returns the slot numbers.
func (p ParkSettings) SlotNumbers() []string {
	out := make([]string, 0, p.Slots)
	for i := 0; i < p.Slots; i++ {
		out = append(out, strconv.Itoa(p.FirstSlot+i))
	}
	return out
}

// Owns reports whether a number belongs to call parking.
func (p ParkSettings) Owns(number string) bool {
	if !p.Enabled {
		return false
	}
	if number == p.Number {
		return true
	}
	n, err := strconv.Atoi(number)
	return err == nil && strconv.Itoa(n) == number && n >= p.FirstSlot && n < p.FirstSlot+p.Slots
}
