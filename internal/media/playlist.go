package media

import (
	"math/rand/v2"
	"time"
)

// Playlist is hold music: tracks (optionally shuffled) and an
// interjection prompt that is played every Every.
type Playlist struct {
	Tracks    []Audio
	Shuffle   bool
	Interject Audio
	Every     time.Duration
}

// Source returns an endless source for the playlist.
func (p Playlist) Source() Source {
	ps := &playlistSource{p: p}
	ps.order()
	return ps
}

type playlistSource struct {
	p        Playlist
	queue    []int
	cur      Audio
	pos      int
	sinceInt time.Duration
	inInt    bool
}

func (s *playlistSource) order() {
	s.queue = make([]int, len(s.p.Tracks))
	for i := range s.queue {
		s.queue[i] = i
	}
	if s.p.Shuffle {
		rand.Shuffle(len(s.queue), func(i, j int) { s.queue[i], s.queue[j] = s.queue[j], s.queue[i] })
	}
}

func (s *playlistSource) Fill(f []int16) bool {
	if len(s.p.Tracks) == 0 && len(s.p.Interject) == 0 {
		clear(f)
		return true
	}
	filled := 0
	for filled < len(f) {
		if s.pos >= len(s.cur) {
			s.advance()
			if len(s.cur) == 0 {
				clear(f[filled:])
				return true
			}
		}
		n := copy(f[filled:], s.cur[s.pos:])
		s.pos += n
		filled += n
	}
	if !s.inInt {
		s.sinceInt += 20 * time.Millisecond
	}
	return true
}

func (s *playlistSource) advance() {
	s.pos = 0
	if !s.inInt && len(s.p.Interject) > 0 && s.p.Every > 0 && (s.sinceInt >= s.p.Every || len(s.p.Tracks) == 0) {
		s.inInt, s.sinceInt = true, 0
		s.cur = s.p.Interject
		return
	}
	s.inInt = false
	if len(s.p.Tracks) == 0 {
		s.cur = Silence(time.Second)
		return
	}
	if len(s.queue) == 0 {
		s.order()
	}
	s.cur = s.p.Tracks[s.queue[0]]
	s.queue = s.queue[1:]
	// With an interjection: interrupt a track after Every? No – the prompt comes
	// between tracks; very long tracks are split.
	if s.p.Every > 0 && len(s.p.Interject) > 0 {
		maxLen := int(s.p.Every * Rate / time.Second)
		if len(s.cur) > maxLen {
			// split into pieces: queue the rest as the next "track" at the front
			rest := s.cur[maxLen:]
			s.cur = s.cur[:maxLen]
			s.p.Tracks = append(s.p.Tracks, rest)
			s.queue = append([]int{len(s.p.Tracks) - 1}, s.queue...)
		}
	}
}
