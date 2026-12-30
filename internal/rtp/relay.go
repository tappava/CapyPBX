// Package rtp relays the voice data (RTP and RTCP) between two
// call parties through the PBX.
//
// The PBX works as a B2BUA: both phones send their audio to the
// PBX, not directly to each other. This also works when a phone
// is behind NAT. The remote address is first taken from the SDP and
// then adjusted to the actual source address of the first packets
// ("symmetric RTP"/latching). If it differs from the SDP, NAT is detected.
package rtp

import (
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/netip"
	"sync"
	"sync/atomic"
	"time"

	pionrtp "github.com/pion/rtp"
)

// Allocator hands out RTP port pairs (even for RTP, odd for RTCP)
// from the configured range.
type Allocator struct {
	min, max int
	mu       sync.Mutex
	next     int
	used     map[int]bool
}

// NewAllocator creates an allocator for [min, max].
func NewAllocator(min, max int) *Allocator {
	if min%2 != 0 {
		min++
	}
	return &Allocator{min: min, max: max, next: min, used: map[int]bool{}}
}

// ErrNoPorts: the port range is exhausted.
var ErrNoPorts = errors.New("no free rtp ports")

// Socket is a bound RTP/RTCP pair.
type Socket struct {
	Port int
	rtp  *net.UDPConn
	rtcp *net.UDPConn
	a    *Allocator
}

// Allocate binds a free port pair on ip ("" = all addresses).
func (a *Allocator) Allocate(ip string) (*Socket, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	span := (a.max - a.min + 1) / 2
	for i := 0; i < span; i++ {
		p := a.next
		a.next += 2
		if a.next+1 > a.max {
			a.next = a.min
		}
		if a.used[p] {
			continue
		}
		c1, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.ParseIP(ip), Port: p})
		if err != nil {
			continue // port used by another program
		}
		c2, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.ParseIP(ip), Port: p + 1})
		if err != nil {
			c1.Close()
			continue
		}
		a.used[p] = true
		return &Socket{Port: p, rtp: c1, rtcp: c2, a: a}, nil
	}
	return nil, ErrNoPorts
}

// InUse returns the number of port pairs in use.
func (a *Allocator) InUse() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return len(a.used)
}

// Close releases the port pair.
func (s *Socket) Close() {
	s.rtp.Close()
	s.rtcp.Close()
	s.a.mu.Lock()
	delete(s.a.used, s.Port)
	s.a.mu.Unlock()
}

// endpoint is a phone's remote address.
type endpoint struct {
	mu       sync.Mutex
	sdp      netip.AddrPort // according to SDP
	rtp      netip.AddrPort // actual (latched)
	rtcp     netip.AddrPort
	latched  bool
	natFound bool
}

func (e *endpoint) setSDP(ap netip.AddrPort) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.sdp != ap {
		// new remote party (e.g. after a transfer): latch again
		e.latched = false
	}
	e.sdp = ap
	if !e.latched {
		e.rtp = ap
		e.rtcp = netip.AddrPortFrom(ap.Addr(), ap.Port()+1)
	}
}

// learn takes over the source address of incoming packets.
func (e *endpoint) learn(src netip.AddrPort, isRTCP bool) (natDetected bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	src = netip.AddrPortFrom(src.Addr().Unmap(), src.Port())
	if isRTCP {
		e.rtcp = src
		return false
	}
	if e.rtp == src && e.latched {
		return false
	}
	e.rtp = src
	e.latched = true
	if e.sdp.IsValid() && src != e.sdp && !e.natFound {
		e.natFound = true
		return true
	}
	return false
}

func (e *endpoint) target(isRTCP bool) netip.AddrPort {
	e.mu.Lock()
	defer e.mu.Unlock()
	if isRTCP {
		return e.rtcp
	}
	return e.rtp
}

// Stats counts packets per direction.
type Stats struct {
	PacketsAtoB  uint64 `json:"packets_a_to_b"`
	PacketsBtoA  uint64 `json:"packets_b_to_a"`
	BytesAtoB    uint64 `json:"bytes_a_to_b"`
	BytesBtoA    uint64 `json:"bytes_b_to_a"`
	PayloadType  int    `json:"payload_type"`
	NATDetectedA bool   `json:"nat_detected_a"`
	NATDetectedB bool   `json:"nat_detected_b"`
}

// Relay connects side A (caller) and side B (callee).
// SockA faces the caller, SockB the callee.
type Relay struct {
	SockA, SockB *Socket
	epA, epB     endpoint
	log          *slog.Logger

	pAB, pBA, bAB, bBA atomic.Uint64
	pt                 atomic.Int32
	lastPacket         atomic.Int64
	natA, natB         atomic.Bool

	// local replaces one side's remote party with the PBX itself
	// (prompts, hold music, recording).
	localA, localB atomic.Pointer[LocalFunc]

	// tap sees every relayed RTP packet (call recording).
	tap atomic.Pointer[TapFunc]

	once sync.Once
	done chan struct{}
	wg   sync.WaitGroup
}

// NewRelay allocates two port pairs. bindIP "" binds to all addresses.
func NewRelay(a *Allocator, bindIP string, log *slog.Logger) (*Relay, error) {
	sa, err := a.Allocate(bindIP)
	if err != nil {
		return nil, err
	}
	sb, err := a.Allocate(bindIP)
	if err != nil {
		sa.Close()
		return nil, err
	}
	r := &Relay{SockA: sa, SockB: sb, log: log, done: make(chan struct{})}
	r.pt.Store(-1)
	return r, nil
}

// SetRemoteA sets the caller's SDP address.
func (r *Relay) SetRemoteA(ip string, port int) error {
	ap, err := parseAP(ip, port)
	if err == nil {
		r.epA.setSDP(ap)
	}
	return err
}

// SetRemoteB sets the callee's SDP address.
func (r *Relay) SetRemoteB(ip string, port int) error {
	ap, err := parseAP(ip, port)
	if err == nil {
		r.epB.setSDP(ap)
	}
	return err
}

func parseAP(ip string, port int) (netip.AddrPort, error) {
	a, err := netip.ParseAddr(ip)
	if err != nil {
		return netip.AddrPort{}, fmt.Errorf("invalid ip in sdp: %q", ip)
	}
	return netip.AddrPortFrom(a.Unmap(), uint16(port)), nil
}

// Start begins relaying.
func (r *Relay) Start() {
	r.lastPacket.Store(time.Now().UnixNano())
	r.wg.Add(4)
	go r.pump(r.SockA.rtp, r.SockB.rtp, &r.epA, &r.epB, false, true)
	go r.pump(r.SockB.rtp, r.SockA.rtp, &r.epB, &r.epA, false, false)
	go r.pump(r.SockA.rtcp, r.SockB.rtcp, &r.epA, &r.epB, true, true)
	go r.pump(r.SockB.rtcp, r.SockA.rtcp, &r.epB, &r.epA, true, false)
}

// pump reads from in (packets from src) and writes via out to dst.
func (r *Relay) pump(in, out *net.UDPConn, src, dst *endpoint, isRTCP, aToB bool) {
	defer r.wg.Done()
	buf := make([]byte, 1500)
	var hdr pionrtp.Header
	for {
		n, from, err := in.ReadFromUDPAddrPort(buf)
		if err != nil {
			return // socket closed
		}
		if n < 12 {
			continue
		}
		if src.learn(from, isRTCP) {
			if aToB {
				r.natA.Store(true)
			} else {
				r.natB.Store(true)
			}
			r.log.Info("nat detected", "side", map[bool]string{true: "a", false: "b"}[aToB], "from", from.String())
		}
		if !isRTCP {
			r.lastPacket.Store(time.Now().UnixNano())
		}
		// Side replaced by the PBX? Then packets go to the PBX
		// instead of onward; packets from the replaced side are dropped.
		if l := r.local(!aToB); l != nil {
			if !isRTCP {
				(*l)(buf[:n])
			}
			continue
		}
		if r.local(aToB) != nil {
			continue
		}
		target := dst.target(isRTCP)
		if !target.IsValid() || target.Port() == 0 {
			continue
		}
		if !isRTCP {
			if _, err := hdr.Unmarshal(buf[:n]); err == nil {
				r.pt.Store(int32(hdr.PayloadType))
			}
			if aToB {
				r.pAB.Add(1)
				r.bAB.Add(uint64(n))
			} else {
				r.pBA.Add(1)
				r.bBA.Add(uint64(n))
			}
		}
		if !isRTCP {
			if t := r.tap.Load(); t != nil {
				(*t)(aToB, buf[:n])
			}
		}
		_, _ = out.WriteToUDPAddrPort(buf[:n], target)
	}
}

// TapFunc observes relayed RTP packets; aToB is the direction. The
// buffer is only valid during the call.
type TapFunc func(aToB bool, pkt []byte)

// SetTap installs (or with nil removes) the packet observer.
func (r *Relay) SetTap(f TapFunc) {
	if f == nil {
		r.tap.Store(nil)
		return
	}
	r.tap.Store(&f)
}

// LocalFunc receives RTP packets for the PBX. The buffer is only valid during the call.
type LocalFunc func(pkt []byte)

// local returns the receiver that replaces side a (sideA=true) or b.
func (r *Relay) local(sideA bool) *LocalFunc {
	if sideA {
		return r.localA.Load()
	}
	return r.localB.Load()
}

// AttachLocal replaces the remote party on side ("a" or "b") with
// the PBX: packets from the other side go to recv, and WriteLocal sends
// packets to the other side. This is how the PBX plays prompts and music.
func (r *Relay) AttachLocal(side string, recv LocalFunc) {
	if side == "a" {
		r.localA.Store(&recv)
	} else {
		r.localB.Store(&recv)
	}
}

// DetachLocal returns the side to the real remote party.
func (r *Relay) DetachLocal(side string) {
	if side == "a" {
		r.localA.Store(nil)
	} else {
		r.localB.Store(nil)
	}
}

// WriteLocal sends an RTP packet from the PBX to the remote party opposite
// the local side.
func (r *Relay) WriteLocal(side string, pkt []byte) {
	if r.local(side == "a") == nil {
		return // the side belongs to the real remote party again
	}
	sock, ep := r.SockA, &r.epA
	if side == "a" {
		sock, ep = r.SockB, &r.epB
	}
	target := ep.target(false)
	if !target.IsValid() || target.Port() == 0 {
		return
	}
	_, _ = sock.rtp.WriteToUDPAddrPort(pkt, target)
}

// Idle returns how long no RTP has flowed.
func (r *Relay) Idle() time.Duration {
	return time.Since(time.Unix(0, r.lastPacket.Load()))
}

// Stats returns the counters.
func (r *Relay) Stats() Stats {
	return Stats{
		PacketsAtoB: r.pAB.Load(), PacketsBtoA: r.pBA.Load(),
		BytesAtoB: r.bAB.Load(), BytesBtoA: r.bBA.Load(),
		PayloadType: int(r.pt.Load()), NATDetectedA: r.natA.Load(), NATDetectedB: r.natB.Load(),
	}
}

// Close stops relaying and releases the ports.
func (r *Relay) Close() {
	r.once.Do(func() {
		close(r.done)
		r.SockA.Close()
		r.SockB.Close()
		r.wg.Wait()
	})
}
