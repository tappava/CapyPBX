package sip

import (
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/pion/sdp/v3"
)

// Supported codecs. For calls between phones the PBX only relays audio (no transcoding),
// so there must be a codec that both phones support.
const (
	CodecG722 = "g722"
	CodecPCMA = "pcma" // G.711 a-law (Europa)
	CodecPCMU = "pcmu" // G.711 µ-law
	CodecOpus = "opus"
)

// KnownCodecs in the default order for new extensions.
var KnownCodecs = []string{CodecG722, CodecPCMA, CodecPCMU, CodecOpus}

// staticPT are the fixed RTP payload types (RFC 3551).
var staticPT = map[string]string{"0": CodecPCMU, "8": CodecPCMA, "9": CodecG722}

// errNoAudio: the SDP contains no audio stream.
var errNoAudio = errors.New("no audio in sdp")

// errNoCodec: there is no common codec.
var errNoCodec = errors.New("no common codec")

// parseSDP parses an SDP.
func parseSDP(body []byte) (*sdp.SessionDescription, error) {
	sd := &sdp.SessionDescription{}
	if err := sd.Unmarshal(body); err != nil {
		return nil, err
	}
	return sd, nil
}

func audioMedia(sd *sdp.SessionDescription) *sdp.MediaDescription {
	for _, m := range sd.MediaDescriptions {
		if m.MediaName.Media == "audio" && m.MediaName.Port.Value != 0 {
			return m
		}
	}
	return nil
}

// codecOf determines the codec name of a payload type.
func codecOf(m *sdp.MediaDescription, pt string) string {
	for _, a := range m.Attributes {
		if a.Key != "rtpmap" {
			continue
		}
		num, rest, ok := strings.Cut(a.Value, " ")
		if !ok || num != pt {
			continue
		}
		name, _, _ := strings.Cut(rest, "/")
		return strings.ToLower(name)
	}
	return staticPT[pt]
}

// remoteMedia returns the IP and port where a phone wants its audio.
func remoteMedia(sd *sdp.SessionDescription) (string, int, error) {
	m := audioMedia(sd)
	if m == nil {
		return "", 0, errNoAudio
	}
	ci := m.ConnectionInformation
	if ci == nil || ci.Address == nil {
		ci = sd.ConnectionInformation
	}
	if ci == nil || ci.Address == nil {
		return "", 0, errors.New("no connection address in sdp")
	}
	return ci.Address.Address, m.MediaName.Port.Value, nil
}

// filterCodecs keeps only codecs from allowed (in that order) and
// DTMF (telephone-event) in the audio stream. Returns the preferred codec.
func filterCodecs(sd *sdp.SessionDescription, allowed []string) (string, error) {
	m := audioMedia(sd)
	if m == nil {
		return "", errNoAudio
	}
	type f struct {
		pt, codec string
		rank      int
	}
	var keep []f
	for _, pt := range m.MediaName.Formats {
		c := codecOf(m, pt)
		if c == "telephone-event" {
			keep = append(keep, f{pt, c, 1000})
			continue
		}
		if r := slices.Index(allowed, c); r >= 0 {
			keep = append(keep, f{pt, c, r})
		}
	}
	slices.SortStableFunc(keep, func(a, b f) int { return a.rank - b.rank })
	if len(keep) == 0 || keep[0].codec == "telephone-event" {
		return "", errNoCodec
	}
	formats := make([]string, 0, len(keep))
	kept := map[string]bool{}
	for _, k := range keep {
		formats = append(formats, k.pt)
		kept[k.pt] = true
	}
	m.MediaName.Formats = formats
	// delete rtpmap/fmtp/rtcp-fb of removed payload types
	attrs := m.Attributes[:0]
	for _, a := range m.Attributes {
		switch a.Key {
		case "rtpmap", "fmtp", "rtcp-fb":
			pt, _, _ := strings.Cut(a.Value, " ")
			if !kept[pt] {
				continue
			}
		}
		attrs = append(attrs, a)
	}
	m.Attributes = attrs
	return keep[0].codec, nil
}

// rewriteMedia points the audio stream's address and port to the PBX.
func rewriteMedia(sd *sdp.SessionDescription, ip string, port int) {
	addrType := "IP4"
	if strings.Contains(ip, ":") {
		addrType = "IP6"
	}
	ci := &sdp.ConnectionInformation{NetworkType: "IN", AddressType: addrType, Address: &sdp.Address{Address: ip}}
	sd.ConnectionInformation = ci
	sd.Origin.UnicastAddress = ip
	sd.Origin.AddressType = addrType
	sd.Origin.Username = "capypbx"
	for _, m := range sd.MediaDescriptions {
		if m.MediaName.Media == "audio" && m.MediaName.Port.Value != 0 {
			m.MediaName.Port.Value = port
			m.ConnectionInformation = nil
			// otherwise the rtcp attribute points to the phone
			attrs := m.Attributes[:0]
			for _, a := range m.Attributes {
				if a.Key == "rtcp" {
					continue
				}
				attrs = append(attrs, a)
			}
			m.Attributes = attrs
		} else {
			// the PBX does not relay video etc. (yet): reject.
			m.MediaName.Port.Value = 0
		}
	}
}

// sessionVersions remembers the o= version per side so that later offers count up.
type sdpState struct {
	sessionID uint64
	version   uint64
}

func (s *sdpState) stamp(sd *sdp.SessionDescription) {
	if s.sessionID == 0 {
		s.sessionID = sd.Origin.SessionID
		if s.sessionID == 0 {
			s.sessionID = 1
		}
	}
	s.version++
	sd.Origin.SessionID = s.sessionID
	sd.Origin.SessionVersion = s.version
}

// direction returns sendrecv/sendonly/recvonly/inactive of the audio stream.
func direction(sd *sdp.SessionDescription) string {
	if m := audioMedia(sd); m != nil {
		for _, a := range m.Attributes {
			switch a.Key {
			case "sendrecv", "sendonly", "recvonly", "inactive":
				return a.Key
			}
		}
	}
	for _, a := range sd.Attributes {
		switch a.Key {
		case "sendrecv", "sendonly", "recvonly", "inactive":
			return a.Key
		}
	}
	return "sendrecv"
}

// setDirection replaces the direction attribute of the audio stream.
func setDirection(sd *sdp.SessionDescription, dir string) {
	m := audioMedia(sd)
	if m == nil {
		return
	}
	attrs := m.Attributes[:0]
	for _, a := range m.Attributes {
		switch a.Key {
		case "sendrecv", "sendonly", "recvonly", "inactive":
			continue
		}
		attrs = append(attrs, a)
	}
	m.Attributes = append(attrs, sdp.Attribute{Key: dir})
	sattrs := sd.Attributes[:0]
	for _, a := range sd.Attributes {
		switch a.Key {
		case "sendrecv", "sendonly", "recvonly", "inactive":
			continue
		}
		sattrs = append(sattrs, a)
	}
	sd.Attributes = sattrs
}

// mirrorDirection returns the matching answer direction for an offer.
func mirrorDirection(offer string) string {
	switch offer {
	case "sendonly":
		return "recvonly"
	case "recvonly":
		return "sendonly"
	case "inactive":
		return "inactive"
	}
	return "sendrecv"
}

// NormalizeCodecs checks a codec list and removes duplicates.
func NormalizeCodecs(in []string) ([]string, error) {
	out := []string{}
	for _, c := range in {
		c = strings.ToLower(strings.TrimSpace(c))
		if !slices.Contains(KnownCodecs, c) {
			return nil, errors.New("unknown codec " + strconv.Quote(c))
		}
		if !slices.Contains(out, c) {
			out = append(out, c)
		}
	}
	if len(out) == 0 {
		return nil, errors.New("at least one codec required")
	}
	return out, nil
}

// intersect returns the codecs from a that are also in b, in a's order.
func intersect(a, b []string) []string {
	var out []string
	for _, c := range a {
		if slices.Contains(b, c) {
			out = append(out, c)
		}
	}
	return out
}
