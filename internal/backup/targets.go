package backup

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

// Target types.
const (
	TypeLocal = "local" // folder on this computer or a network share (\\server\share)
	TypeSFTP  = "sftp"
	TypeS3    = "s3"
)

// TargetConfig configures a target. Only the fields of its type are used.
type TargetConfig struct {
	Type string `json:"type" enum:"local,sftp,s3"`
	// local / network share
	Path string `json:"path,omitempty" example:"D:\\Backups or \\\\nas\\backup\\capypbx"`
	// SFTP
	Host       string `json:"host,omitempty" example:"nas.example.com"`
	Port       int    `json:"port,omitempty" example:"22"`
	User       string `json:"user,omitempty"`
	Password   string `json:"password,omitempty" doc:"SFTP password (write only)"`
	PrivateKey string `json:"private_key,omitempty" doc:"SFTP private key in PEM/OpenSSH format (write only)"`
	HostKey    string `json:"host_key,omitempty" doc:"SHA256 fingerprint of the server key; empty = learned on the first connection"`
	Dir        string `json:"dir,omitempty" example:"/backups/capypbx"`
	// S3 and compatible (MinIO, Wasabi, Backblaze B2, ...)
	Endpoint  string `json:"endpoint,omitempty" example:"https://s3.eu-central-1.amazonaws.com"`
	Region    string `json:"region,omitempty" example:"eu-central-1"`
	Bucket    string `json:"bucket,omitempty"`
	Prefix    string `json:"prefix,omitempty" example:"capypbx/"`
	AccessKey string `json:"access_key,omitempty"`
	SecretKey string `json:"secret_key,omitempty" doc:"Write only"`
	PathStyle bool   `json:"path_style,omitempty" doc:"bucket in the path instead of the host name (MinIO)"`
}

// Target stores backup files.
type Target interface {
	Put(ctx context.Context, name string, r io.Reader, size int64) error
	List(ctx context.Context) ([]Object, error)
	Get(ctx context.Context, name string) (io.ReadCloser, error)
	Delete(ctx context.Context, name string) error
	Close() error
}

// ErrBadName protects against path tricks.
var ErrBadName = errors.New("invalid backup file name")

func checkName(name string) error {
	if _, ok := TimeOf(name); !ok || strings.ContainsAny(name, `/\`) {
		return ErrBadName
	}
	return nil
}

// Connect opens a target. learnedKey receives the host key fingerprint of an
// SFTP server that had none configured yet.
func Connect(ctx context.Context, c TargetConfig, learnedKey func(string)) (Target, error) {
	switch c.Type {
	case TypeLocal:
		if strings.TrimSpace(c.Path) == "" {
			return nil, errors.New("path is empty")
		}
		if err := os.MkdirAll(c.Path, 0o750); err != nil {
			return nil, err
		}
		return localTarget{dir: c.Path}, nil
	case TypeSFTP:
		return dialSFTP(ctx, c, learnedKey)
	case TypeS3:
		if c.Endpoint == "" || c.Bucket == "" || c.AccessKey == "" || c.SecretKey == "" {
			return nil, errors.New("endpoint, bucket and keys are required")
		}
		if c.Region == "" {
			c.Region = "us-east-1"
		}
		return &s3Target{c: c, http: &http.Client{Timeout: 30 * time.Minute}}, nil
	}
	return nil, fmt.Errorf("unknown target type %q", c.Type)
}

// --- local folder / network share ---

type localTarget struct{ dir string }

func (l localTarget) Put(_ context.Context, name string, r io.Reader, _ int64) error {
	if err := checkName(name); err != nil {
		return err
	}
	tmp := filepath.Join(l.dir, "."+name+".part")
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	_, err = io.Copy(f, r)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, filepath.Join(l.dir, name))
}

func (l localTarget) List(context.Context) ([]Object, error) {
	entries, err := os.ReadDir(l.dir)
	if err != nil {
		return nil, err
	}
	var out []Object
	for _, e := range entries {
		if _, ok := TimeOf(e.Name()); !ok {
			continue
		}
		if fi, err := e.Info(); err == nil {
			out = append(out, Object{Name: e.Name(), Size: fi.Size(), Time: fi.ModTime()})
		}
	}
	return out, nil
}

func (l localTarget) Get(_ context.Context, name string) (io.ReadCloser, error) {
	if err := checkName(name); err != nil {
		return nil, err
	}
	return os.Open(filepath.Join(l.dir, name))
}

func (l localTarget) Delete(_ context.Context, name string) error {
	if err := checkName(name); err != nil {
		return err
	}
	return os.Remove(filepath.Join(l.dir, name))
}

func (localTarget) Close() error { return nil }

// --- SFTP ---

type sftpTarget struct {
	conn *ssh.Client
	cli  *sftp.Client
	dir  string
}

func dialSFTP(ctx context.Context, c TargetConfig, learned func(string)) (Target, error) {
	var auths []ssh.AuthMethod
	if c.PrivateKey != "" {
		signer, err := ssh.ParsePrivateKey([]byte(c.PrivateKey))
		if err != nil {
			return nil, fmt.Errorf("private key: %w", err)
		}
		auths = append(auths, ssh.PublicKeys(signer))
	}
	if c.Password != "" {
		auths = append(auths, ssh.Password(c.Password))
	}
	if len(auths) == 0 || c.Host == "" || c.User == "" {
		return nil, errors.New("host, user and a password or key are required")
	}
	port := c.Port
	if port == 0 {
		port = 22
	}
	cfg := &ssh.ClientConfig{User: c.User, Auth: auths, Timeout: 15 * time.Second,
		HostKeyCallback: func(_ string, _ net.Addr, key ssh.PublicKey) error {
			fp := ssh.FingerprintSHA256(key)
			if c.HostKey == "" {
				if learned != nil {
					learned(fp)
				}
				return nil
			}
			if fp != c.HostKey {
				return fmt.Errorf("host key %s does not match the stored %s", fp, c.HostKey)
			}
			return nil
		}}
	d := net.Dialer{Timeout: 15 * time.Second}
	raw, err := d.DialContext(ctx, "tcp", net.JoinHostPort(c.Host, fmt.Sprint(port)))
	if err != nil {
		return nil, err
	}
	sc, chans, reqs, err := ssh.NewClientConn(raw, c.Host, cfg)
	if err != nil {
		raw.Close()
		return nil, err
	}
	conn := ssh.NewClient(sc, chans, reqs)
	cli, err := sftp.NewClient(conn)
	if err != nil {
		conn.Close()
		return nil, err
	}
	dir := c.Dir
	if dir == "" {
		dir = "."
	}
	if err := cli.MkdirAll(dir); err != nil {
		cli.Close()
		conn.Close()
		return nil, err
	}
	return &sftpTarget{conn: conn, cli: cli, dir: dir}, nil
}

func (s *sftpTarget) Put(_ context.Context, name string, r io.Reader, _ int64) error {
	if err := checkName(name); err != nil {
		return err
	}
	tmp := path.Join(s.dir, "."+name+".part")
	f, err := s.cli.Create(tmp)
	if err != nil {
		return err
	}
	_, err = f.ReadFrom(r)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		_ = s.cli.Remove(tmp)
		return err
	}
	_ = s.cli.Remove(path.Join(s.dir, name))
	return s.cli.Rename(tmp, path.Join(s.dir, name))
}

func (s *sftpTarget) List(context.Context) ([]Object, error) {
	fis, err := s.cli.ReadDir(s.dir)
	if err != nil {
		return nil, err
	}
	var out []Object
	for _, fi := range fis {
		if _, ok := TimeOf(fi.Name()); ok {
			out = append(out, Object{Name: fi.Name(), Size: fi.Size(), Time: fi.ModTime()})
		}
	}
	return out, nil
}

func (s *sftpTarget) Get(_ context.Context, name string) (io.ReadCloser, error) {
	if err := checkName(name); err != nil {
		return nil, err
	}
	return s.cli.Open(path.Join(s.dir, name))
}

func (s *sftpTarget) Delete(_ context.Context, name string) error {
	if err := checkName(name); err != nil {
		return err
	}
	return s.cli.Remove(path.Join(s.dir, name))
}

func (s *sftpTarget) Close() error {
	s.cli.Close()
	return s.conn.Close()
}

// --- S3 (signature version 4) ---

type s3Target struct {
	c    TargetConfig
	http *http.Client
}

func (s *s3Target) url(key string, q url.Values) (*url.URL, error) {
	u, err := url.Parse(strings.TrimRight(s.c.Endpoint, "/"))
	if err != nil || u.Host == "" {
		return nil, fmt.Errorf("invalid endpoint %q", s.c.Endpoint)
	}
	p := "/"
	if s.c.PathStyle {
		p += s.c.Bucket + "/"
	} else {
		u.Host = s.c.Bucket + "." + u.Host
	}
	p += key
	u.Path = p
	u.RawPath = escapePath(p)
	u.RawQuery = q.Encode()
	return u, nil
}

func escapePath(p string) string {
	parts := strings.Split(p, "/")
	for i, x := range parts {
		parts[i] = strings.ReplaceAll(url.PathEscape(x), "+", "%2B")
	}
	return strings.Join(parts, "/")
}

func hmacSHA(key []byte, s string) []byte {
	h := hmac.New(sha256.New, key)
	h.Write([]byte(s))
	return h.Sum(nil)
}

func (s *s3Target) do(ctx context.Context, method, key string, q url.Values, body io.Reader, size int64, payloadHash string) (*http.Response, error) {
	u, err := s.url(key, q)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, method, u.String(), body)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.ContentLength = size
	}
	now := time.Now().UTC()
	amz := now.Format("20060102T150405Z")
	date := now.Format("20060102")
	req.Header.Set("x-amz-date", amz)
	req.Header.Set("x-amz-content-sha256", payloadHash)
	// canonical query: sorted, RFC 3986 encoded
	keys := make([]string, 0, len(q))
	for k := range q {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var cq []string
	for _, k := range keys {
		cq = append(cq, awsEscape(k)+"="+awsEscape(q.Get(k)))
	}
	canonical := strings.Join([]string{method, u.EscapedPath(), strings.Join(cq, "&"),
		"host:" + u.Host + "\nx-amz-content-sha256:" + payloadHash + "\nx-amz-date:" + amz + "\n",
		"host;x-amz-content-sha256;x-amz-date", payloadHash}, "\n")
	scope := date + "/" + s.c.Region + "/s3/aws4_request"
	sum := sha256.Sum256([]byte(canonical))
	toSign := "AWS4-HMAC-SHA256\n" + amz + "\n" + scope + "\n" + hex.EncodeToString(sum[:])
	k := hmacSHA([]byte("AWS4"+s.c.SecretKey), date)
	k = hmacSHA(k, s.c.Region)
	k = hmacSHA(k, "s3")
	k = hmacSHA(k, "aws4_request")
	sig := hex.EncodeToString(hmacSHA(k, toSign))
	req.Header.Set("Authorization", "AWS4-HMAC-SHA256 Credential="+s.c.AccessKey+"/"+scope+", SignedHeaders=host;x-amz-content-sha256;x-amz-date, Signature="+sig)
	res, err := s.http.Do(req)
	if err != nil {
		return nil, err
	}
	if res.StatusCode >= 300 {
		b, _ := io.ReadAll(io.LimitReader(res.Body, 2048))
		res.Body.Close()
		var e struct {
			Code    string `xml:"Code"`
			Message string `xml:"Message"`
		}
		if xml.Unmarshal(b, &e) == nil && e.Code != "" {
			return nil, fmt.Errorf("s3 %s: %s %s", res.Status, e.Code, e.Message)
		}
		return nil, fmt.Errorf("s3 %s", res.Status)
	}
	return res, nil
}

func awsEscape(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(url.QueryEscape(s), "+", "%20"), "%7E", "~")
}

const unsignedPayload = "UNSIGNED-PAYLOAD"

func (s *s3Target) key(name string) string { return strings.TrimLeft(s.c.Prefix, "/") + name }

func (s *s3Target) Put(ctx context.Context, name string, r io.Reader, size int64) error {
	if err := checkName(name); err != nil {
		return err
	}
	if size < 0 {
		return errors.New("s3 upload needs the size")
	}
	res, err := s.do(ctx, http.MethodPut, s.key(name), url.Values{}, r, size, unsignedPayload)
	if err != nil {
		return err
	}
	return res.Body.Close()
}

func (s *s3Target) List(ctx context.Context) ([]Object, error) {
	var out []Object
	token := ""
	for {
		q := url.Values{"list-type": {"2"}, "prefix": {strings.TrimLeft(s.c.Prefix, "/")}}
		if token != "" {
			q.Set("continuation-token", token)
		}
		empty := sha256.Sum256(nil)
		res, err := s.do(ctx, http.MethodGet, "", q, nil, 0, hex.EncodeToString(empty[:]))
		if err != nil {
			return nil, err
		}
		var lr struct {
			Contents []struct {
				Key          string    `xml:"Key"`
				Size         int64     `xml:"Size"`
				LastModified time.Time `xml:"LastModified"`
			} `xml:"Contents"`
			IsTruncated bool   `xml:"IsTruncated"`
			NextToken   string `xml:"NextContinuationToken"`
		}
		err = xml.NewDecoder(res.Body).Decode(&lr)
		res.Body.Close()
		if err != nil {
			return nil, err
		}
		for _, c := range lr.Contents {
			name := path.Base(c.Key)
			if _, ok := TimeOf(name); ok {
				out = append(out, Object{Name: name, Size: c.Size, Time: c.LastModified})
			}
		}
		if !lr.IsTruncated || lr.NextToken == "" {
			return out, nil
		}
		token = lr.NextToken
	}
}

func (s *s3Target) Get(ctx context.Context, name string) (io.ReadCloser, error) {
	if err := checkName(name); err != nil {
		return nil, err
	}
	empty := sha256.Sum256(nil)
	res, err := s.do(ctx, http.MethodGet, s.key(name), url.Values{}, nil, 0, hex.EncodeToString(empty[:]))
	if err != nil {
		return nil, err
	}
	return res.Body, nil
}

func (s *s3Target) Delete(ctx context.Context, name string) error {
	if err := checkName(name); err != nil {
		return err
	}
	empty := sha256.Sum256(nil)
	res, err := s.do(ctx, http.MethodDelete, s.key(name), url.Values{}, nil, 0, hex.EncodeToString(empty[:]))
	if err != nil {
		return err
	}
	return res.Body.Close()
}

func (s *s3Target) Close() error { return nil }
