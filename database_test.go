package main

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"os"
	"path/filepath"
	"testing"
)

func TestOpen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "database")

	db, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	info, err := os.Stat(filepath.Join(path, mainFile))
	if err != nil {
		t.Fatal(err)
	}

	if info.Size() != 0 {
		t.Fatal("expected an empty data file")
	}
}

func TestPut(t *testing.T) {
	path := t.TempDir()

	db, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	if err := db.Put("name", "David"); err != nil {
		t.Fatal(err)
	}

	data := readDataFile(t, path)

	assertRecord(t, data, "name", "David")
}

func TestPutMultipleRecords(t *testing.T) {
	path := t.TempDir()

	db, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	if err := db.Put("name", "David"); err != nil {
		t.Fatal(err)
	}

	if err := db.Put("age", "24"); err != nil {
		t.Fatal(err)
	}

	data := readDataFile(t, path)

	if len(data) != 42 {
		t.Fatalf("expected 42 bytes, got %d", len(data))
	}

	assertRecord(t, data[:23], "name", "David")
	assertRecord(t, data[23:], "age", "24")
}

func TestPutDuplicateKey(t *testing.T) {
	path := t.TempDir()

	db, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	if err := db.Put("name", "David"); err != nil {
		t.Fatal(err)
	}

	if err := db.Put("name", "John"); err != nil {
		t.Fatal(err)
	}

	data := readDataFile(t, path)

	if len(data) != 45 {
		t.Fatalf("expected 45 bytes, got %d", len(data))
	}

	assertRecord(t, data[:23], "name", "David")
	assertRecord(t, data[23:], "name", "John")
}

func TestCloseAndReopen(t *testing.T) {
	path := t.TempDir()

	db, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}

	if err := db.Put("name", "David"); err != nil {
		db.Close()
		t.Fatal(err)
	}

	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	before := readDataFile(t, path)

	db, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	if err := db.Put("age", "24"); err != nil {
		t.Fatal(err)
	}

	after := readDataFile(t, path)

	if !bytes.HasPrefix(after, before) {
		t.Fatal("existing data was modified")
	}

	assertRecord(t, after[len(before):], "age", "24")
}

func TestPutAfterClose(t *testing.T) {
	db, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	if err := db.Put("name", "David"); err == nil {
		t.Fatal("expected an error after closing database")
	}
}

func TestOpenInvalidPath(t *testing.T) {
	path := filepath.Join(t.TempDir(), "file")

	if err := os.WriteFile(path, []byte("data"), 0600); err != nil {
		t.Fatal(err)
	}

	db, err := Open(path)
	if err == nil {
		db.Close()
		t.Fatal("expected an error when opening a file as a directory")
	}
}

func readDataFile(t *testing.T, path string) []byte {
	t.Helper()

	data, err := os.ReadFile(filepath.Join(path, mainFile))
	if err != nil {
		t.Fatal(err)
	}

	return data
}

func assertRecord(t *testing.T, data []byte, key, value string) {
	t.Helper()

	expectedSize := 14 + len(key) + len(value)

	if len(data) != expectedSize {
		t.Fatalf("expected %d bytes, got %d", expectedSize, len(data))
	}

	if binary.BigEndian.Uint16(data[8:10]) != uint16(len(key)) {
		t.Fatal("incorrect key size")
	}

	if binary.BigEndian.Uint32(data[10:14]) != uint32(len(value)) {
		t.Fatal("incorrect value size")
	}

	if string(data[14:14+len(key)]) != key {
		t.Fatal("incorrect key")
	}

	if string(data[14+len(key):]) != value {
		t.Fatal("incorrect value")
	}

	storedCRC := binary.BigEndian.Uint32(data[:4])
	calculatedCRC := crc32.ChecksumIEEE(data[4:])

	if storedCRC != calculatedCRC {
		t.Fatal("CRC mismatch")
	}
}

func TestGetValue(t *testing.T) {
	tests := []struct {
		name  string
		key   string
		value string
	}{
		{"simple", "name", "David"},
		{"empty value", "name", ""},
		{"unicode", "país", "España"},
		{"emoji", "language", "🚀"},
		{"binary data", "key", "\x00\xFF\x01"},
		{"large value", "large", string(make([]byte, 65536))},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db := openGetTestDB(t)

			if err := db.Put(tt.key, tt.value); err != nil {
				t.Fatal(err)
			}

			assertValue(t, db, tt.key, tt.value)
		})
	}
}

func TestGetNonexistentKey(t *testing.T) {
	db := openGetTestDB(t)

	if err := db.Put("name", "David"); err != nil {
		t.Fatal(err)
	}

	_, err := db.Get("nonexistent")
	if err == nil {
		t.Fatal("expected an error for nonexistent key")
	}
}

func TestGetEmptyDatabase(t *testing.T) {
	db := openGetTestDB(t)

	_, err := db.Get("name")
	if err == nil {
		t.Fatal("expected an error for empty database")
	}
}

func TestGetOverwrittenKey(t *testing.T) {
	db := openGetTestDB(t)

	if err := db.Put("name", "David"); err != nil {
		t.Fatal(err)
	}

	assertValue(t, db, "name", "David")

	if err := db.Put("name", "John"); err != nil {
		t.Fatal(err)
	}

	assertValue(t, db, "name", "John")

	if err := db.Put("name", "Alexander"); err != nil {
		t.Fatal(err)
	}

	assertValue(t, db, "name", "Alexander")
}

func TestGetMultipleKeys(t *testing.T) {
	db := openGetTestDB(t)

	if err := db.Put("name", "David"); err != nil {
		t.Fatal(err)
	}

	if err := db.Put("age", "24"); err != nil {
		t.Fatal(err)
	}

	if err := db.Put("city", "Barcelona"); err != nil {
		t.Fatal(err)
	}

	assertValue(t, db, "city", "Barcelona")
	assertValue(t, db, "name", "David")
	assertValue(t, db, "age", "24")
	assertValue(t, db, "name", "David")
	assertValue(t, db, "city", "Barcelona")
}

func TestGetOverwriteWithEmptyValue(t *testing.T) {
	db := openGetTestDB(t)

	if err := db.Put("name", "David"); err != nil {
		t.Fatal(err)
	}

	if err := db.Put("name", ""); err != nil {
		t.Fatal(err)
	}

	assertValue(t, db, "name", "")
}

func TestGetInterleavedReadsAndWrites(t *testing.T) {
	db := openGetTestDB(t)

	if err := db.Put("name", "David"); err != nil {
		t.Fatal(err)
	}

	assertValue(t, db, "name", "David")

	if err := db.Put("age", "24"); err != nil {
		t.Fatal(err)
	}

	assertValue(t, db, "age", "24")

	if err := db.Put("name", "John"); err != nil {
		t.Fatal(err)
	}

	assertValue(t, db, "name", "John")
	assertValue(t, db, "age", "24")
}

func TestGetAfterClose(t *testing.T) {
	db, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	if err := db.Put("name", "David"); err != nil {
		db.Close()
		t.Fatal(err)
	}

	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	_, err = db.Get("name")
	if err == nil {
		t.Fatal("expected an error after closing database")
	}
}

func TestGetTruncatedFile(t *testing.T) {
	db := openGetTestDB(t)

	if err := db.Put("name", "David"); err != nil {
		t.Fatal(err)
	}

	if err := db.currentFile.Truncate(21); err != nil {
		t.Fatal(err)
	}

	_, err := db.Get("name")
	if err == nil {
		t.Fatal("expected an error when reading incomplete value")
	}
}

func openGetTestDB(t *testing.T) *DB {
	t.Helper()

	db, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	})

	return db
}

func assertValue(t *testing.T, db *DB, key, expected string) {
	t.Helper()

	value, err := db.Get(key)
	if err != nil {
		t.Fatal(err)
	}

	if value != expected {
		t.Fatalf("unexpected value for key %q: expected %q, got %q", key, expected, value)
	}
}
