package mail

import (
	"bufio"
	"net"
	"strings"
	"sync"
)

// FakeServer is a minimal SMTP server for tests. It accepts everything and
// collects the messages.
type FakeServer struct {
	Addr string
	ln   net.Listener
	mu   sync.Mutex
	msgs []string
	ch   chan string
}

// NewFakeServer starts the test server on 127.0.0.1.
func NewFakeServer() (*FakeServer, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	f := &FakeServer{Addr: ln.Addr().String(), ln: ln, ch: make(chan string, 16)}
	go f.serve()
	return f, nil
}

// Messages returns received messages (raw).
func (f *FakeServer) Messages() <-chan string { return f.ch }

// Close stops the server.
func (f *FakeServer) Close() { f.ln.Close() }

func (f *FakeServer) serve() {
	for {
		c, err := f.ln.Accept()
		if err != nil {
			return
		}
		go f.handle(c)
	}
}

func (f *FakeServer) handle(c net.Conn) {
	defer c.Close()
	r := bufio.NewReader(c)
	w := func(s string) { _, _ = c.Write([]byte(s + "\r\n")) }
	w("220 fake ESMTP")
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return
		}
		cmd := strings.ToUpper(strings.TrimSpace(line))
		switch {
		case strings.HasPrefix(cmd, "EHLO"), strings.HasPrefix(cmd, "HELO"):
			w("250-fake")
			w("250 AUTH PLAIN")
		case strings.HasPrefix(cmd, "AUTH"):
			w("235 ok")
		case strings.HasPrefix(cmd, "DATA"):
			w("354 go")
			var sb strings.Builder
			for {
				l, err := r.ReadString('\n')
				if err != nil {
					return
				}
				if l == ".\r\n" || l == ".\n" {
					break
				}
				sb.WriteString(l)
			}
			f.ch <- sb.String()
			w("250 queued")
		case strings.HasPrefix(cmd, "QUIT"):
			w("221 bye")
			return
		default:
			w("250 ok")
		}
	}
}
