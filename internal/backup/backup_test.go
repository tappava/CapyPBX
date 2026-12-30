package backup

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"archive/tar"
	"capypbx/internal/config"
	"capypbx/internal/secret"
	"capypbx/internal/store"
	"compress/gzip"
)

func TestEncryptRoundTrip(t *testing.T) {
	for _, size := range []int{0, 10, chunkSize, chunkSize*3 + 17} {
		data := make([]byte, size)
		_, _ = rand.Read(data)
		var buf bytes.Buffer
		w, err := Encrypt(&buf, "correct horse")
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write(data)
		_ = w.Close()
		enc := buf.Bytes()
		if !IsEncrypted(enc) {
			t.Fatal("no magic")
		}
		r, encrypted, err := Open(bytes.NewReader(enc), "correct horse")
		if err != nil || !encrypted {
			t.Fatal(err)
		}
		got, err := io.ReadAll(r)
		if err != nil || !bytes.Equal(got, data) {
			t.Fatalf("size %d: round trip failed: %v", size, err)
		}
		// wrong password, missing password, cut-off file
		r, _, _ = Open(bytes.NewReader(enc), "wrong")
		if _, err := io.ReadAll(r); !errors.Is(err, ErrPassword) {
			t.Fatalf("wrong password: %v", err)
		}
		if _, _, err := Open(bytes.NewReader(enc), ""); !errors.Is(err, ErrNeedPassword) {
			t.Fatalf("no password: %v", err)
		}
		if size > chunkSize {
			r, _, _ = Open(bytes.NewReader(enc[:len(enc)-200]), "correct horse")
			if _, err := io.ReadAll(r); !errors.Is(err, ErrPassword) {
				t.Fatalf("cut off: %v", err)
			}
		}
	}
}

func TestRetentionGFS(t *testing.T) {
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.Local)
	var objs []Object
	// one backup per day for 400 days, two on the newest day
	for d := 0; d < 400; d++ {
		objs = append(objs, Object{Name: FileName(now.AddDate(0, 0, -d).Add(-9 * time.Hour))})
	}
	objs = append(objs, Object{Name: FileName(now.Add(-time.Hour))}, Object{Name: "notes.txt"})
	exp := Retention{Daily: 7, Weekly: 4, Monthly: 12}.Expired(objs, now)
	kept := len(objs) - 1 - len(exp) // notes.txt is neither kept nor deleted
	// 7 daily (the newest day counts once) + up to 4 weekly + up to 12 monthly, with overlaps
	if kept < 12 || kept > 23 {
		t.Fatalf("kept %d backups", kept)
	}
	for _, o := range exp {
		if o.Name == "notes.txt" || o.Name == FileName(now.Add(-time.Hour)) {
			t.Fatalf("must not delete %s", o.Name)
		}
	}
	if len(Retention{}.Expired(objs[:1], now)) != 0 {
		t.Fatal("the only backup must be kept")
	}
}

func TestBackupStageApply(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	st, err := store.Open(ctx, filepath.Join(dir, dbName))
	if err != nil {
		t.Fatal(err)
	}
	box, err := secret.LoadOrCreate(dir)
	if err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(dir, "capypbx.json"), []byte(`{"sip":{"realm":"x"}}`), 0o600)
	if err := st.SaveContact(ctx, &store.Contact{Name: "Before", Phone: "123"}); err != nil {
		t.Fatal(err)
	}
	svc := New(st, box, nil, slog.New(slog.NewTextHandler(io.Discard, nil)), dir, "test")
	pw := "geheimes-passwort"
	if err := svc.SetSettings(ctx, Settings{Time: "03:00", Retention: Retention{Daily: 3}}, &pw); err != nil {
		t.Fatal(err)
	}
	run, err := svc.Run(ctx, "manual")
	if err != nil || run.Status != "ok" || !run.Encrypted {
		t.Fatalf("run: %+v %v", run, err)
	}
	files, err := svc.Files(ctx, 0)
	if err != nil || len(files) != 1 {
		t.Fatalf("files: %v %v", files, err)
	}
	// change data after the backup
	_ = st.SaveContact(ctx, &store.Contact{Name: "After", Phone: "456"})

	rc, err := svc.Fetch(ctx, 0, files[0].Name)
	if err != nil {
		t.Fatal(err)
	}
	m, enc, err := Preview(rc, pw)
	rc.Close()
	if err != nil || !enc || m.Counts["contacts"] != 1 || m.Version != "test" {
		t.Fatalf("preview: %+v %v %v", m, enc, err)
	}
	rc, _ = svc.Fetch(ctx, 0, files[0].Name)
	if _, err := svc.Stage(rc, pw); err != nil {
		t.Fatal(err)
	}
	rc.Close()
	st.Close()
	done, err := ApplyPending(dir)
	if err != nil || !done {
		t.Fatalf("apply: %v %v", done, err)
	}
	st2, err := store.Open(ctx, filepath.Join(dir, dbName))
	if err != nil {
		t.Fatal(err)
	}
	defer st2.Close()
	l, _ := st2.ListContacts(ctx, "", "")
	if len(l) != 1 || l[0].Name != "Before" {
		t.Fatalf("restored contacts: %+v", l)
	}
	if _, err := os.Stat(filepath.Join(dir, PendingDir)); !os.IsNotExist(err) {
		t.Fatal("restore folder not removed")
	}
}

func TestExtractRejectsUnknownFiles(t *testing.T) {
	for _, n := range []string{"../evil", "firmware/../../x", "firmware/", "other.txt", "firmware/.hidden"} {
		if allowedName(n) {
			t.Errorf("%q must not be allowed", n)
		}
	}
	for _, n := range []string{"capypbx.db", "master.key", "firmware/T46U-108.rom"} {
		if !allowedName(n) {
			t.Errorf("%q must be allowed", n)
		}
	}
}

// Backups made before the product was renamed carry the old file names.
func TestBackupWithLegacyNames(t *testing.T) {
	ctx := context.Background()
	old := "telefonanlage-2026-12-01-030000.tfabak"
	if _, ok := TimeOf(old); !ok {
		t.Fatal("old backups must stay listed")
	}
	now := time.Date(2026, 12, 2, 4, 0, 0, 0, time.Local)
	objs := []Object{{Name: FileName(now)}, {Name: old}, {Name: "telefonanlage-2024-01-01-030000.tfabak"}}
	if exp := (Retention{Daily: 3}).Expired(objs, now); len(exp) != 1 || exp[0].Name != objs[2].Name {
		t.Fatalf("expired: %+v", exp)
	}

	// an archive as the old version wrote it
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, f := range [][2]string{{manifestName, `{"format":1}`}, {config.LegacyDBName, "old db"}, {config.LegacyFileName, "old config"}, {"master.key", "old key"}} {
		_ = tw.WriteHeader(&tar.Header{Name: f[0], Mode: 0o600, Size: int64(len(f[1])), Typeflag: tar.TypeReg})
		_, _ = tw.Write([]byte(f[1]))
	}
	tw.Close()
	gz.Close()

	dir := t.TempDir()
	st, err := store.Open(ctx, filepath.Join(t.TempDir(), dbName))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	box, err := secret.LoadOrCreate(dir)
	if err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(dir, dbName), []byte("current db"), 0o600)
	svc := New(st, box, nil, slog.New(slog.NewTextHandler(io.Discard, nil)), dir, "test")
	if _, err := svc.Stage(&buf, ""); err != nil {
		t.Fatal(err)
	}
	if done, err := ApplyPending(dir); err != nil || !done {
		t.Fatalf("apply: %v %v", done, err)
	}
	for n, want := range map[string]string{dbName: "old db", config.FileName: "old config", "master.key": "old key"} {
		if b, _ := os.ReadFile(filepath.Join(dir, n)); string(b) != want {
			t.Errorf("%s = %q, want %q", n, b, want)
		}
	}
}
