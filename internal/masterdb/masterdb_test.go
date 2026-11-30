package masterdb

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/sha512"
	"database/sql"
	"encoding/binary"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"

	"github.com/cockroachdb/errors"
)

var (
	testCodec     *codec
	testCodecOnce sync.Once
	testSalt      = bytes.Repeat([]byte{0x5a}, saltSize)
)

func codecForTest(t *testing.T) *codec {
	t.Helper()
	testCodecOnce.Do(func() {
		var err error
		if testCodec, err = newCodec(Key, testSalt); err != nil {
			panic(err)
		}
	})
	return testCodec
}

func encrypt(c *codec, plain []byte, pgno uint32) []byte {
	out := bytes.Clone(plain)
	off := 0
	if pgno == 1 {
		off = saltSize
		copy(out, testSalt)
	}
	end := pageSize - reserve
	iv := bytes.Repeat([]byte{byte(pgno)}, aes.BlockSize)
	cipher.NewCBCEncrypter(c.block, iv).CryptBlocks(out[off:end], plain[off:end])
	copy(out[end:], iv)
	m := hmac.New(sha512.New, c.hmacKey)
	m.Write(out[off : end+aes.BlockSize])
	m.Write(binary.LittleEndian.AppendUint32(nil, pgno))
	copy(out[end+aes.BlockSize:], m.Sum(nil))
	return out
}

func page(fill byte, first bool) []byte {
	p := make([]byte, pageSize)
	for i := range pageSize - reserve {
		p[i] = fill + byte(i)
	}
	if first {
		copy(p, "SQLite format 3\x00")
	}
	return p
}

func frame(pgno, commit uint32, salt, data []byte) []byte {
	f := binary.BigEndian.AppendUint32(nil, pgno)
	f = binary.BigEndian.AppendUint32(f, commit)
	f = append(f, salt...)
	f = append(f, make([]byte, 8)...)
	return append(f, data...)
}

func TestDecrypt(t *testing.T) {
	if testing.Short() {
		t.Skip("derives the SQLCipher keys (PBKDF2, 256000 rounds)")
	}
	c := codecForTest(t)
	p1, p2, p2new, p3 := page(1, true), page(2, false), page(7, false), page(3, false)
	db := slices.Concat(encrypt(c, p1, 1), encrypt(c, p2, 2))
	salt := []byte("saltsalt")
	walHeader := make([]byte, 32)
	binary.BigEndian.PutUint32(walHeader[8:], pageSize)
	copy(walHeader[16:], salt)
	t.Run("pages", func(t *testing.T) {
		for name, tc := range map[string]struct {
			wal  []byte
			want []byte
		}{
			"committed":   {slices.Concat(walHeader, frame(2, 0, salt, encrypt(c, p2new, 2)), frame(3, 3, salt, encrypt(c, p3, 3))), slices.Concat(p1, p2new, p3)},
			"no-wal":      {nil, slices.Concat(p1, p2)},
			"old-salt":    {slices.Concat(walHeader, frame(2, 2, []byte("oldsalt!"), encrypt(c, p2new, 2))), slices.Concat(p1, p2)},
			"uncommitted": {slices.Concat(walHeader, frame(2, 0, salt, encrypt(c, p2new, 2))), slices.Concat(p1, p2)},
		} {
			t.Run(name, func(t *testing.T) {
				got, err := decryptFile(db, tc.wal, Key)
				if err != nil {
					t.Fatal(err)
				}
				if !bytes.Equal(got, tc.want) {
					t.Error("decrypted pages differ")
				}
			})
		}
	})
	t.Run("reject", func(t *testing.T) {
		for name, tc := range map[string]struct {
			db   []byte
			key  string
			want error
		}{
			"key":      {db, "secret", ErrKey},
			"tampered": {slices.Concat(db[:pageSize+100], []byte{db[pageSize+100] ^ 1}, db[pageSize+101:]), Key, ErrKey},
		} {
			t.Run(name, func(t *testing.T) {
				if _, err := decryptFile(tc.db, nil, tc.key); !errors.Is(err, tc.want) {
					t.Errorf("error %v, want %v", err, tc.want)
				}
			})
		}
	})
}

func TestTracks(t *testing.T) {
	file := filepath.Join(t.TempDir(), "plain.db")
	db, err := sql.Open("sqlite", file)
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`CREATE TABLE djmdKey (ID TEXT, ScaleName TEXT, rb_local_deleted INTEGER)`,
		`CREATE TABLE djmdContent (ID TEXT, FolderPath TEXT, BPM INTEGER, AnalysisDataPath TEXT, KeyID TEXT, rb_local_deleted INTEGER)`,
		`CREATE TABLE djmdCue (ContentID TEXT, Kind INTEGER, InMsec INTEGER, InFrame INTEGER, InMpegFrame INTEGER, InMpegAbs INTEGER,
			Comment TEXT, created_at TEXT, rb_local_deleted INTEGER)`,
		`INSERT INTO djmdKey VALUES ('k1', 'Em', 0)`,
		`INSERT INTO djmdContent VALUES ('1', '/m/a.mp3', 9200, '/PIONEER/USBANLZ/a/ANLZ0000.DAT', 'k1', 0), ('2', '/m/b.flac', 12800, '', NULL, 0),
			('3', '/m/gone.mp3', 1, '', NULL, 1)`,
		`INSERT INTO djmdCue VALUES
			('1', 1, 100, 15, 7, 300, 'CUE(Auto)', '2026-07-29 22:48:19.340 +00:00', 0),
			('1', 2, 200, 30, 15, 600, 'CUE(Auto)', '2026-07-29 22:48:19.349 +00:00', 0),
			('1', 6, 110, 16, 8, 310, 'CUE(Auto)', '2026-07-30 18:48:43.586 +00:00', 0),
			('1', 7, 210, 31, 15, 610, 'CUE(Auto)', '2026-07-30 18:48:43.590 +00:00', 0),
			('1', 0, 999, 149, 0, 0, 'memory', '2026-07-30 18:50:00.000 +00:00', 0),
			('2', 1, 50, 7, 0, 0, 'CUE(Auto)', '2026-07-30 18:48:43.586 +00:00', 1)`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	db.Close()
	l, err := openPlain(file)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	tracks, err := l.Tracks()
	if err != nil {
		t.Fatal(err)
	}
	want := []Track{
		{AnalysisPath: "/PIONEER/USBANLZ/a/ANLZ0000.DAT", BPM: 9200, Cues: []Cue{{16, 310, 8, 110, 6}, {31, 610, 15, 210, 7}}, ID: "1", Key: "Em", Path: "/m/a.mp3"},
		{BPM: 12800, ID: "2", Path: "/m/b.flac"},
	}
	t.Run("rows", func(t *testing.T) {
		for i, name := range []string{"newest-generation", "no-cues"} {
			t.Run(name, func(t *testing.T) {
				if len(tracks) != len(want) {
					t.Fatalf("%d tracks, want %d", len(tracks), len(want))
				}
				if g, w := tracks[i], want[i]; g.AnalysisPath != w.AnalysisPath || g.BPM != w.BPM || g.ID != w.ID || g.Key != w.Key ||
					g.Path != w.Path || !slices.Equal(g.Cues, w.Cues) {
					t.Errorf("%+v, want %+v", g, w)
				}
			})
		}
	})
}

func TestLocal(t *testing.T) {
	if testing.Short() {
		t.Skip("decrypts the local rekordbox library")
	}
	home, _ := os.UserHomeDir()
	path := filepath.Join(home, DefaultPath)
	if _, err := os.Stat(path); err != nil {
		t.Skipf("no rekordbox library: %v", err)
	}
	t.Run("open", func(t *testing.T) {
		l, err := Open(path)
		if err != nil {
			t.Fatal(err)
		}
		defer l.Close()
		tracks, err := l.Tracks()
		if err != nil {
			t.Fatal(err)
		}
		if len(tracks) == 0 {
			t.Error("no tracks")
		}
		t.Logf("%d tracks", len(tracks))
	})
}
