package main

import (
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestKeydirInitiallyEmpty(t *testing.T) {
	db, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	if len(db.keydir) != 0 {
		t.Fatal("expected an empty keydir")
	}
}

func TestKeydirSingleEntry(t *testing.T) {
	db, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	if err := db.Put("name", "David"); err != nil {
		t.Fatal(err)
	}

	assertKeydirEntry(t, db, "name", 18, 5)

	if len(db.keydir) != 1 {
		t.Fatalf("expected 1 entry, got %d", len(db.keydir))
	}
}

func TestKeydirMultipleEntries(t *testing.T) {
	db, err := Open(t.TempDir())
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

	assertKeydirEntry(t, db, "name", 18, 5)
	assertKeydirEntry(t, db, "age", 40, 2)

	if len(db.keydir) != 2 {
		t.Fatalf("expected 2 entries, got %d", len(db.keydir))
	}
}

func TestKeydirOverwrite(t *testing.T) {
	db, err := Open(t.TempDir())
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

	if err := db.Put("name", "John"); err != nil {
		t.Fatal(err)
	}

	assertKeydirEntry(t, db, "name", 60, 4)
	assertKeydirEntry(t, db, "age", 40, 2)

	if len(db.keydir) != 2 {
		t.Fatalf("expected 2 entries, got %d", len(db.keydir))
	}

	info, err := db.currentFile.Stat()
	if err != nil {
		t.Fatal(err)
	}

	if info.Size() != 64 {
		t.Fatalf("expected 64 bytes, got %d", info.Size())
	}
}

func TestKeydirUnicode(t *testing.T) {
	db, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	if err := db.Put("país", "España"); err != nil {
		t.Fatal(err)
	}

	assertKeydirEntry(t, db, "país", 19, 7)
}

func TestKeydirTimestamp(t *testing.T) {
	path := t.TempDir()

	db, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	if err := db.Put("name", "David"); err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(filepath.Join(path, "001.data"))
	if err != nil {
		t.Fatal(err)
	}

	if len(data) < 14 {
		t.Fatal("incomplete record header")
	}

	storedTimestamp := binary.BigEndian.Uint32(data[4:8])

	if db.keydir["name"].timestamp != storedTimestamp {
		t.Fatal("keydir timestamp differs from stored timestamp")
	}
}

func TestKeydirFailedSerialization(t *testing.T) {
	db, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	key := strings.Repeat("a", math.MaxUint16+1)

	if err := db.Put(key, "value"); err == nil {
		t.Fatal("expected serialization error")
	}

	if len(db.keydir) != 0 {
		t.Fatal("keydir was modified after failed serialization")
	}
}

func TestKeydirFailedWrite(t *testing.T) {
	path := t.TempDir()

	db, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}

	if err := db.Put("name", "David"); err != nil {
		db.Close()
		t.Fatal(err)
	}

	original := db.keydir["name"]

	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	f, err := os.Open(filepath.Join(path, "001.data"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	db.currentFile = f

	if err := db.Put("name", "John"); err == nil {
		t.Fatal("expected write error")
	}

	if db.keydir["name"] != original {
		t.Fatal("keydir was modified after failed write")
	}

	if len(db.keydir) != 1 {
		t.Fatal("unexpected keydir size")
	}
}

func assertKeydirEntry(
	t *testing.T,
	db *DB,
	key string,
	position int64,
	size uint32,
) {
	t.Helper()

	entry, exists := db.keydir[key]
	if !exists {
		t.Fatalf("key %q not found in keydir", key)
	}

	if entry.fileID != "001.data" {
		t.Errorf("unexpected file ID: %s", entry.fileID)
	}

	if entry.valuePosition != position {
		t.Errorf(
			"expected position %d, got %d",
			position,
			entry.valuePosition,
		)
	}

	if entry.valueSize != size {
		t.Errorf(
			"expected size %d, got %d",
			size,
			entry.valueSize,
		)
	}
}
