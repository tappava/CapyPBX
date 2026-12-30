// Package mail sends emails via an SMTP server (e.g. new
// voicemail messages with the recording attached).
package mail

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/base64"
	"errors"
	"fmt"
	"mime"
	"net"
	"net/smtp"
	"strconv"
	"strings"
	"time"
)

// Settings are the SMTP settings.
type Settings struct {
	Host     string `json:"host" example:"smtp.example.com"`
	Port     int    `json:"port" example:"587"`
	Security string `json:"security" enum:"none,starttls,tls" doc:"none = unencrypted, starttls (usually port 587), tls (usually port 465)"`
	Username string `json:"username"`
	Password string `json:"-"`
	From     string `json:"from" example:"capypbx@example.com"`
}

// Configured reports whether a server is set.
func (s Settings) Configured() bool { return s.Host != "" && s.From != "" }

// Attachment is a file attachment.
type Attachment struct {
	Name        string
	ContentType string
	Data        []byte
}

// Message is an email.
type Message struct {
	To          []string
	Subject     string
	Body        string
	Attachments []Attachment
}

// ErrNotConfigured: no mail server set up.
var ErrNotConfigured = errors.New("no mail server configured")

// Send sends a message.
func Send(ctx context.Context, s Settings, m Message) error {
	if !s.Configured() {
		return ErrNotConfigured
	}
	if len(m.To) == 0 {
		return errors.New("no recipient")
	}
	for _, a := range append([]string{s.From}, m.To...) {
		if strings.ContainsAny(a, "\r\n<>") {
			return errors.New("invalid address")
		}
	}
	port := s.Port
	if port == 0 {
		port = map[string]int{"tls": 465, "starttls": 587}[s.Security]
		if port == 0 {
			port = 25
		}
	}
	addr := net.JoinHostPort(s.Host, strconv.Itoa(port))
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	d := net.Dialer{}
	var conn net.Conn
	var err error
	tlsConf := &tls.Config{ServerName: s.Host, MinVersion: tls.VersionTLS12}
	if s.Security == "tls" {
		conn, err = (&tls.Dialer{NetDialer: &d, Config: tlsConf}).DialContext(ctx, "tcp", addr)
	} else {
		conn, err = d.DialContext(ctx, "tcp", addr)
	}
	if err != nil {
		return fmt.Errorf("connect to %s: %w", addr, err)
	}
	if dl, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(dl)
	}
	c, err := smtp.NewClient(conn, s.Host)
	if err != nil {
		conn.Close()
		return err
	}
	defer c.Close()
	if err := c.Hello("capypbx"); err != nil {
		return err
	}
	if s.Security == "starttls" {
		if err := c.StartTLS(tlsConf); err != nil {
			return fmt.Errorf("starttls: %w", err)
		}
	}
	if s.Username != "" {
		auth := smtp.PlainAuth("", s.Username, s.Password, s.Host)
		if s.Security == "none" {
			auth = plainAnyway{s.Username, s.Password}
		}
		if err := c.Auth(auth); err != nil {
			return fmt.Errorf("mail server login: %w", err)
		}
	}
	if err := c.Mail(s.From); err != nil {
		return err
	}
	for _, to := range m.To {
		if err := c.Rcpt(to); err != nil {
			return fmt.Errorf("recipient %s: %w", to, err)
		}
	}
	w, err := c.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write(Build(s.From, m)); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return c.Quit()
}

// plainAnyway allows PLAIN even without TLS (only when "none" is chosen explicitly).
type plainAnyway struct{ user, pass string }

func (a plainAnyway) Start(*smtp.ServerInfo) (string, []byte, error) {
	return "PLAIN", []byte("\x00" + a.user + "\x00" + a.pass), nil
}
func (a plainAnyway) Next([]byte, bool) ([]byte, error) { return nil, nil }

// Build builds the MIME message.
func Build(from string, m Message) []byte {
	var b bytes.Buffer
	var rnd [12]byte
	_, _ = rand.Read(rnd[:])
	boundary := "tfa-" + base64.RawURLEncoding.EncodeToString(rnd[:])
	host := from[strings.LastIndex(from, "@")+1:]
	fmt.Fprintf(&b, "From: %s\r\n", from)
	fmt.Fprintf(&b, "To: %s\r\n", strings.Join(m.To, ", "))
	fmt.Fprintf(&b, "Subject: %s\r\n", mime.QEncoding.Encode("utf-8", m.Subject))
	fmt.Fprintf(&b, "Date: %s\r\n", time.Now().Format(time.RFC1123Z))
	fmt.Fprintf(&b, "Message-ID: <%s@%s>\r\n", base64.RawURLEncoding.EncodeToString(rnd[:]), host)
	b.WriteString("MIME-Version: 1.0\r\n")
	b.WriteString("X-Mailer: CapyPBX\r\n")
	fmt.Fprintf(&b, "Content-Type: multipart/mixed; boundary=%q\r\n\r\n", boundary)
	fmt.Fprintf(&b, "--%s\r\nContent-Type: text/plain; charset=utf-8\r\nContent-Transfer-Encoding: base64\r\n\r\n", boundary)
	writeBase64(&b, []byte(m.Body))
	for _, a := range m.Attachments {
		ct := a.ContentType
		if ct == "" {
			ct = "application/octet-stream"
		}
		name := mime.QEncoding.Encode("utf-8", a.Name)
		fmt.Fprintf(&b, "--%s\r\nContent-Type: %s; name=\"%s\"\r\nContent-Transfer-Encoding: base64\r\nContent-Disposition: attachment; filename=\"%s\"\r\n\r\n", boundary, ct, name, name)
		writeBase64(&b, a.Data)
	}
	fmt.Fprintf(&b, "--%s--\r\n", boundary)
	return b.Bytes()
}

func writeBase64(b *bytes.Buffer, data []byte) {
	enc := base64.StdEncoding.EncodeToString(data)
	for len(enc) > 76 {
		b.WriteString(enc[:76])
		b.WriteString("\r\n")
		enc = enc[76:]
	}
	b.WriteString(enc)
	b.WriteString("\r\n")
}
