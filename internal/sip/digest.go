package sip

import (
	"crypto/hmac"
	"crypto/md5"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"strings"
	"time"
)

// HA1 computes MD5(user:realm:password) for digest authentication.
func HA1(user, realm, password string) string {
	return md5hex(user + ":" + realm + ":" + password)
}

func md5hex(s string) string {
	h := md5.Sum([]byte(s))
	return hex.EncodeToString(h[:])
}

// nonces creates stateless, signed nonces with a timestamp.
type nonces struct {
	key []byte
	ttl time.Duration
	now func() time.Time
}

func newNonces(ttl time.Duration) *nonces {
	k := make([]byte, 32)
	_, _ = rand.Read(k)
	return &nonces{key: k, ttl: ttl, now: time.Now}
}

func (n *nonces) sign(ts []byte, ip string) []byte {
	m := hmac.New(sha256.New, n.key)
	m.Write(ts)
	m.Write([]byte(ip))
	return m.Sum(nil)[:16]
}

// New creates a nonce bound to the phone's IP.
func (n *nonces) New(ip string) string {
	ts := make([]byte, 8)
	binary.BigEndian.PutUint64(ts, uint64(n.now().Unix()))
	return base64.RawURLEncoding.EncodeToString(append(ts, n.sign(ts, ip)...))
}

// Check checks a nonce. stale = validly signed but expired.
func (n *nonces) Check(nonce, ip string) (ok, stale bool) {
	raw, err := base64.RawURLEncoding.DecodeString(nonce)
	if err != nil || len(raw) != 24 {
		return false, false
	}
	ts, sig := raw[:8], raw[8:]
	if !hmac.Equal(sig, n.sign(ts, ip)) {
		return false, false
	}
	age := n.now().Sub(time.Unix(int64(binary.BigEndian.Uint64(ts)), 0))
	if age < -time.Minute || age > n.ttl {
		return false, true
	}
	return true, false
}

// challenge builds the WWW-Authenticate/Proxy-Authenticate value.
func challenge(realm, nonce string, stale bool) string {
	s := fmt.Sprintf(`Digest realm="%s", nonce="%s", algorithm=MD5, qop="auth"`, realm, nonce)
	if stale {
		s += ", stale=true"
	}
	return s
}

// credentials are the fields of an Authorization header.
type credentials struct {
	Username, Realm, Nonce, URI, Response, Algorithm, QOP, NC, CNonce string
}

// parseCredentials splits `Digest username="101", realm="...", ...`.
func parseCredentials(h string) (credentials, error) {
	var c credentials
	scheme, rest, ok := strings.Cut(strings.TrimSpace(h), " ")
	if !ok || !strings.EqualFold(scheme, "Digest") {
		return c, fmt.Errorf("not digest")
	}
	for _, part := range splitParams(rest) {
		k, v, ok := strings.Cut(part, "=")
		if !ok {
			continue
		}
		k = strings.ToLower(strings.TrimSpace(k))
		v = strings.Trim(strings.TrimSpace(v), `"`)
		switch k {
		case "username":
			c.Username = v
		case "realm":
			c.Realm = v
		case "nonce":
			c.Nonce = v
		case "uri":
			c.URI = v
		case "response":
			c.Response = strings.ToLower(v)
		case "algorithm":
			c.Algorithm = v
		case "qop":
			c.QOP = v
		case "nc":
			c.NC = v
		case "cnonce":
			c.CNonce = v
		}
	}
	if c.Username == "" || c.Nonce == "" || c.Response == "" || c.URI == "" {
		return c, fmt.Errorf("incomplete credentials")
	}
	return c, nil
}

// splitParams splits at commas outside quotes.
func splitParams(s string) []string {
	var out []string
	var b strings.Builder
	inQ := false
	for _, r := range s {
		switch {
		case r == '"':
			inQ = !inQ
			b.WriteRune(r)
		case r == ',' && !inQ:
			out = append(out, b.String())
			b.Reset()
		default:
			b.WriteRune(r)
		}
	}
	if b.Len() > 0 {
		out = append(out, b.String())
	}
	return out
}

// verify checks the digest response against HA1.
func (c credentials) verify(method, ha1 string) bool {
	if c.Algorithm != "" && !strings.EqualFold(c.Algorithm, "MD5") {
		return false
	}
	ha2 := md5hex(method + ":" + c.URI)
	var want string
	if c.QOP != "" {
		want = md5hex(strings.Join([]string{ha1, c.Nonce, c.NC, c.CNonce, c.QOP, ha2}, ":"))
	} else {
		want = md5hex(ha1 + ":" + c.Nonce + ":" + ha2)
	}
	return subtle.ConstantTimeCompare([]byte(want), []byte(c.Response)) == 1
}
