package rtp

import (
	"io"
	"log/slog"
	"net"
	"testing"
	"time"

	pionrtp "github.com/pion/rtp"
)

func packet(seq uint16) []byte {
	p := pionrtp.Packet{Header: pionrtp.Header{Version: 2, PayloadType: 9, SequenceNumber: seq, SSRC: 1}, Payload: make([]byte, 160)}
	b, _ := p.Marshal()
	return b
}

func TestRelayForwardsAndLatches(t *testing.T) {
	alloc := NewAllocator(42000, 42099)
	r, err := NewRelay(alloc, "127.0.0.1", slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()

	phoneA, _ := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	phoneB, _ := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	defer phoneA.Close()
	defer phoneB.Close()

	// A announces a wrong port in the SDP (as behind NAT), B the right one.
	r.SetRemoteA("127.0.0.1", 1)
	r.SetRemoteB("127.0.0.1", phoneB.LocalAddr().(*net.UDPAddr).Port)
	r.Start()

	relayA := &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: r.SockA.Port}
	relayB := &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: r.SockB.Port}

	// A -> PBX -> B
	phoneA.WriteToUDP(packet(1), relayA)
	buf := make([]byte, 1500)
	phoneB.SetReadDeadline(time.Now().Add(2 * time.Second))
	n, _, err := phoneB.ReadFromUDP(buf)
	if err != nil || n != 172 {
		t.Fatalf("B got nothing: %v", err)
	}
	// B -> PBX -> A (to the latched address, not to port 1)
	phoneB.WriteToUDP(packet(1), relayB)
	phoneA.SetReadDeadline(time.Now().Add(2 * time.Second))
	if _, _, err := phoneA.ReadFromUDP(buf); err != nil {
		t.Fatalf("A got nothing: %v", err)
	}
	st := r.Stats()
	if st.PacketsAtoB != 1 || st.PacketsBtoA != 1 || st.PayloadType != 9 {
		t.Fatalf("stats: %+v", st)
	}
	if !st.NATDetectedA || st.NATDetectedB {
		t.Fatalf("nat detection: %+v", st)
	}
}

func TestAllocatorReleasesPorts(t *testing.T) {
	a := NewAllocator(42100, 42103) // exactly two pairs
	s1, err := a.Allocate("127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	s2, err := a.Allocate("127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.Allocate("127.0.0.1"); err != ErrNoPorts {
		t.Fatalf("want ErrNoPorts, got %v", err)
	}
	s1.Close()
	s3, err := a.Allocate("127.0.0.1")
	if err != nil || s3.Port != s1.Port {
		t.Fatalf("port not reused: %v", err)
	}
	s2.Close()
	s3.Close()
	if a.InUse() != 0 {
		t.Fatal("ports not released")
	}
}

func TestRelayLocalSide(t *testing.T) {
	alloc := NewAllocator(42200, 42299)
	r, err := NewRelay(alloc, "127.0.0.1", slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	phoneA, _ := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	defer phoneA.Close()
	r.SetRemoteA("127.0.0.1", phoneA.LocalAddr().(*net.UDPAddr).Port)
	got := make(chan int, 4)
	r.AttachLocal("b", func(p []byte) { got <- len(p) })
	r.Start()
	phoneA.WriteToUDP(packet(1), &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: r.SockA.Port})
	select {
	case n := <-got:
		if n != 172 {
			t.Fatalf("length %d", n)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("pbx got nothing")
	}
	r.WriteLocal("b", packet(2))
	buf := make([]byte, 1500)
	phoneA.SetReadDeadline(time.Now().Add(2 * time.Second))
	if _, _, err := phoneA.ReadFromUDP(buf); err != nil {
		t.Fatalf("A did not get the prompt: %v", err)
	}
	r.DetachLocal("b")
}
