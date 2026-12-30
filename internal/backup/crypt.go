package backup

import (
	"bufio"
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"io"

	"golang.org/x/crypto/scrypt"
)

// Encrypted backups start with this magic, followed by a 16 byte salt and an
// 8 byte nonce prefix. The data follows in chunks of up to chunkSize bytes,
// each one as: 4 byte length of the sealed chunk, sealed chunk. The nonce is
// prefix + 4 byte chunk counter; the last chunk carries "last" as additional
// data so a cut-off file is detected.
var magic = []byte("TFABAK1\n")

const chunkSize = 64 << 10

// ErrPassword is returned for a wrong password or a damaged file.
var ErrPassword = errors.New("wrong password or damaged backup")

// ErrNeedPassword is returned when an encrypted backup is read without a password.
var ErrNeedPassword = errors.New("backup is encrypted")

func deriveKey(password string, salt []byte) ([]byte, error) {
	return scrypt.Key([]byte(password), salt, 1<<15, 8, 1, 32)
}

type encWriter struct {
	w      io.Writer
	aead   cipher.AEAD
	prefix []byte
	n      uint32
	buf    []byte
	closed bool
}

// Encrypt returns a writer that encrypts into w. Close must be called.
func Encrypt(w io.Writer, password string) (io.WriteCloser, error) {
	salt := make([]byte, 16)
	prefix := make([]byte, 8)
	if _, err := rand.Read(salt); err != nil {
		return nil, err
	}
	if _, err := rand.Read(prefix); err != nil {
		return nil, err
	}
	key, err := deriveKey(password, salt)
	if err != nil {
		return nil, err
	}
	block, _ := aes.NewCipher(key)
	aead, _ := cipher.NewGCM(block)
	if _, err := w.Write(append(append(append([]byte{}, magic...), salt...), prefix...)); err != nil {
		return nil, err
	}
	return &encWriter{w: w, aead: aead, prefix: prefix}, nil
}

func (e *encWriter) nonce() []byte {
	n := make([]byte, 12)
	copy(n, e.prefix)
	binary.BigEndian.PutUint32(n[8:], e.n)
	e.n++
	return n
}

func (e *encWriter) flush(last bool) error {
	var ad []byte
	if last {
		ad = []byte("last")
	}
	sealed := e.aead.Seal(nil, e.nonce(), e.buf, ad)
	var l [4]byte
	binary.BigEndian.PutUint32(l[:], uint32(len(sealed)))
	if _, err := e.w.Write(l[:]); err != nil {
		return err
	}
	_, err := e.w.Write(sealed)
	e.buf = e.buf[:0]
	return err
}

func (e *encWriter) Write(p []byte) (int, error) {
	n := 0
	for len(p) > 0 {
		k := min(chunkSize-len(e.buf), len(p))
		e.buf = append(e.buf, p[:k]...)
		p = p[k:]
		n += k
		if len(e.buf) == chunkSize {
			if err := e.flush(false); err != nil {
				return n, err
			}
		}
	}
	return n, nil
}

func (e *encWriter) Close() error {
	if e.closed {
		return nil
	}
	e.closed = true
	return e.flush(true)
}

type decReader struct {
	r      *bufio.Reader
	aead   cipher.AEAD
	prefix []byte
	n      uint32
	buf    []byte
	done   bool
}

// Open returns a reader for a backup: plain backups are passed through,
// encrypted ones are decrypted with password.
func Open(r io.Reader, password string) (io.Reader, bool, error) {
	br := bufio.NewReaderSize(r, 64<<10)
	head, err := br.Peek(len(magic))
	if err != nil || !bytes.Equal(head, magic) {
		return br, false, nil
	}
	if password == "" {
		return nil, true, ErrNeedPassword
	}
	hdr := make([]byte, len(magic)+24)
	if _, err := io.ReadFull(br, hdr); err != nil {
		return nil, true, ErrPassword
	}
	key, err := deriveKey(password, hdr[len(magic):len(magic)+16])
	if err != nil {
		return nil, true, err
	}
	block, _ := aes.NewCipher(key)
	aead, _ := cipher.NewGCM(block)
	return &decReader{r: br, aead: aead, prefix: hdr[len(magic)+16:]}, true, nil
}

// IsEncrypted reports whether data starts like an encrypted backup.
func IsEncrypted(head []byte) bool { return bytes.HasPrefix(head, magic) }

func (d *decReader) Read(p []byte) (int, error) {
	for len(d.buf) == 0 {
		if d.done {
			return 0, io.EOF
		}
		var l [4]byte
		if _, err := io.ReadFull(d.r, l[:]); err != nil {
			return 0, ErrPassword // cut off before the last chunk
		}
		size := binary.BigEndian.Uint32(l[:])
		if size > chunkSize+64 {
			return 0, ErrPassword
		}
		sealed := make([]byte, size)
		if _, err := io.ReadFull(d.r, sealed); err != nil {
			return 0, ErrPassword
		}
		nonce := make([]byte, 12)
		copy(nonce, d.prefix)
		binary.BigEndian.PutUint32(nonce[8:], d.n)
		d.n++
		plain, err := d.aead.Open(nil, nonce, sealed, nil)
		if err != nil {
			plain, err = d.aead.Open(nil, nonce, sealed, []byte("last"))
			if err != nil {
				return 0, ErrPassword
			}
			d.done = true
		}
		d.buf = plain
	}
	n := copy(p, d.buf)
	d.buf = d.buf[n:]
	return n, nil
}
