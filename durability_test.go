package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestDurabilityOptions(t *testing.T) {
	tests := []struct {
		name     string
		options  []Option
		expected bool
	}{
		{
			"default disabled",
			nil,
			false,
		},
		{
			"explicitly enabled",
			[]Option{WithSyncOnPut(true)},
			true,
		},
		{
			"explicitly disabled",
			[]Option{WithSyncOnPut(false)},
			false,
		},
		{
			"last option disables",
			[]Option{
				WithSyncOnPut(true),
				WithSyncOnPut(false),
			},
			false,
		},
		{
			"last option enables",
			[]Option{
				WithSyncOnPut(false),
				WithSyncOnPut(true),
			},
			true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db := openDurabilityDB(t, t.TempDir(), tt.options...)

			if db.options.SyncOnPut != tt.expected {
				t.Fatalf("expected SyncOnPut=%t, got %t",
					tt.expected, db.options.SyncOnPut)
			}
		})
	}
}

func TestDurabilitySyncEmptyDatabase(t *testing.T) {
	db := openDurabilityDB(t, t.TempDir())

	if err := db.Sync(); err != nil {
		t.Fatal(err)
	}
}

func TestDurabilityManualSync(t *testing.T) {
	db := openDurabilityDB(t, t.TempDir())

	putDurabilityRecord(t, db, "name", "David")
	putDurabilityRecord(t, db, "age", "24")

	if err := db.Sync(); err != nil {
		t.Fatal(err)
	}

	assertDurabilityValue(t, db, "name", "David")
	assertDurabilityValue(t, db, "age", "24")
}

func TestDurabilityRepeatedSync(t *testing.T) {
	db := openDurabilityDB(t, t.TempDir())

	putDurabilityRecord(t, db, "name", "David")

	for i := 0; i < 3; i++ {
		if err := db.Sync(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestDurabilitySyncAfterClose(t *testing.T) {
	db := openDurabilityDB(t, t.TempDir())

	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	if err := db.Sync(); !errors.Is(err, os.ErrClosed) {
		t.Fatalf("expected closed file error, got %v", err)
	}
}

func TestDurabilityClose(t *testing.T) {
	db := openDurabilityDB(t, t.TempDir())

	putDurabilityRecord(t, db, "name", "David")

	if err := db.Close(); err != nil {
		t.Fatalf("failed to close database: %v", err)
	}

	if _, err := db.currentFile.Stat(); !errors.Is(err, os.ErrClosed) {
		t.Fatalf("expected file to be closed, got %v", err)
	}
}

func TestDurabilityCloseAndReopen(t *testing.T) {
	path := t.TempDir()
	db := openDurabilityDB(t, path)

	putDurabilityRecord(t, db, "name", "David")
	putDurabilityRecord(t, db, "age", "24")
	putDurabilityRecord(t, db, "name", "John")

	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	db = openDurabilityDB(t, path)

	assertDurabilityValue(t, db, "name", "John")
	assertDurabilityValue(t, db, "age", "24")
}

func TestDurabilityPut(t *testing.T) {
	tests := []struct {
		name      string
		syncOnPut bool
	}{
		{"sync disabled", false},
		{"sync enabled", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := t.TempDir()

			db := openDurabilityDB(
				t,
				path,
				WithSyncOnPut(tt.syncOnPut),
			)

			putDurabilityRecord(t, db, "name", "David")
			putDurabilityRecord(t, db, "age", "24")
			putDurabilityRecord(t, db, "name", "John")

			assertDurabilityValue(t, db, "name", "John")
			assertDurabilityValue(t, db, "age", "24")

			if err := db.Close(); err != nil {
				t.Fatal(err)
			}

			db = openDurabilityDB(t, path)

			assertDurabilityValue(t, db, "name", "John")
			assertDurabilityValue(t, db, "age", "24")
		})
	}
}

func TestDurabilityDelete(t *testing.T) {
	tests := []struct {
		name      string
		syncOnPut bool
	}{
		{"sync disabled", false},
		{"sync enabled", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := t.TempDir()

			db := openDurabilityDB(
				t,
				path,
				WithSyncOnPut(tt.syncOnPut),
			)

			putDurabilityRecord(t, db, "name", "David")
			putDurabilityRecord(t, db, "age", "24")

			if err := db.Delete("name"); err != nil {
				t.Fatal(err)
			}

			assertDurabilityMissingKey(t, db, "name")
			assertDurabilityValue(t, db, "age", "24")

			if err := db.Close(); err != nil {
				t.Fatal(err)
			}

			db = openDurabilityDB(t, path)

			assertDurabilityMissingKey(t, db, "name")
			assertDurabilityValue(t, db, "age", "24")
		})
	}
}

func TestDurabilityFailedPut(t *testing.T) {
	tests := []struct {
		name      string
		syncOnPut bool
	}{
		{"sync disabled", false},
		{"sync enabled", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := t.TempDir()

			db := openDurabilityDB(
				t,
				path,
				WithSyncOnPut(tt.syncOnPut),
			)

			putDurabilityRecord(t, db, "name", "David")

			before := db.keydir["name"]
			dataBefore := readDurabilityFile(t, path)

			makeDurabilityFileReadOnly(t, db, path)

			if err := db.Put("name", "John"); err == nil {
				t.Fatal("expected write to fail")
			}

			if err := db.Put("new", "value"); err == nil {
				t.Fatal("expected write to fail")
			}

			after, exists := db.keydir["name"]

			if !exists || before != after {
				t.Fatal("keydir changed after failed write")
			}

			assertDurabilityValue(t, db, "name", "David")
			assertDurabilityMissingKey(t, db, "new")

			dataAfter := readDurabilityFile(t, path)

			if !bytes.Equal(dataBefore, dataAfter) {
				t.Fatal("failed write modified data file")
			}
		})
	}
}

func TestDurabilityFailedDelete(t *testing.T) {
	tests := []struct {
		name      string
		syncOnPut bool
	}{
		{"sync disabled", false},
		{"sync enabled", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := t.TempDir()

			db := openDurabilityDB(
				t,
				path,
				WithSyncOnPut(tt.syncOnPut),
			)

			putDurabilityRecord(t, db, "name", "David")

			before := db.keydir["name"]
			dataBefore := readDurabilityFile(t, path)

			makeDurabilityFileReadOnly(t, db, path)

			if err := db.Delete("name"); err == nil {
				t.Fatal("expected deletion to fail")
			}

			after, exists := db.keydir["name"]

			if !exists || before != after {
				t.Fatal("keydir changed after failed deletion")
			}

			assertDurabilityValue(t, db, "name", "David")

			dataAfter := readDurabilityFile(t, path)

			if !bytes.Equal(dataBefore, dataAfter) {
				t.Fatal("failed deletion modified data file")
			}
		})
	}
}

func openDurabilityDB(t *testing.T, path string, opts ...Option) *DB {
	t.Helper()

	db, err := Open(path, opts...)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		if _, err := db.currentFile.Stat(); errors.Is(err, os.ErrClosed) {
			return
		}

		if err := db.Close(); err != nil {
			t.Error(err)
		}
	})

	return db
}

func putDurabilityRecord(t *testing.T, db *DB, key, value string) {
	t.Helper()

	if err := db.Put(key, value); err != nil {
		t.Fatalf("failed to put key %q: %v", key, err)
	}
}

func assertDurabilityValue(t *testing.T, db *DB, key, expected string) {
	t.Helper()

	value, err := db.Get(key)
	if err != nil {
		t.Fatal(err)
	}

	if value != expected {
		t.Fatalf("key %q: expected %q, got %q", key, expected, value)
	}
}

func assertDurabilityMissingKey(t *testing.T, db *DB, key string) {
	t.Helper()

	if _, exists := db.keydir[key]; exists {
		t.Fatalf("key %q still exists in keydir", key)
	}

	if _, err := db.Get(key); err == nil {
		t.Fatalf("expected Get to fail for key %q", key)
	}
}

func readDurabilityFile(t *testing.T, path string) []byte {
	t.Helper()

	data, err := os.ReadFile(filepath.Join(path, mainFile))
	if err != nil {
		t.Fatal(err)
	}

	return data
}

func makeDurabilityFileReadOnly(t *testing.T, db *DB, path string) {
	t.Helper()

	readOnly, err := os.Open(filepath.Join(path, mainFile))
	if err != nil {
		t.Fatal(err)
	}

	original := db.currentFile
	db.currentFile = readOnly

	t.Cleanup(func() {
		db.currentFile = original

		if err := readOnly.Close(); err != nil {
			t.Error(err)
		}
	})
}
