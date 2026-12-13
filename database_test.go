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

	info, err := os.Stat(filepath.Join(path, "001.data"))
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

	data, err := os.ReadFile(filepath.Join(path, "001.data"))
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
