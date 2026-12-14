package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestDeleteExistingKey(t *testing.T) {
	db := openDeleteDB(t, t.TempDir())

	putDeleteRecord(t, db, "name", "David")

	if err := db.Delete("name"); err != nil {
		t.Fatal(err)
	}

	assertDeletedKey(t, db, "name")
}

func TestDeleteNonexistentKey(t *testing.T) {
	path := t.TempDir()
	db := openDeleteDB(t, path)

	before := readDeleteDataFile(t, path)

	if err := db.Delete("nonexistent"); err == nil {
		t.Fatal("expected an error for nonexistent key")
	}

	after := readDeleteDataFile(t, path)

	if !bytes.Equal(before, after) {
		t.Fatal("deleting nonexistent key modified the data file")
	}
}

func TestDeleteDoesNotAffectOtherKeys(t *testing.T) {
	db := openDeleteDB(t, t.TempDir())

	putDeleteRecord(t, db, "name", "David")
	putDeleteRecord(t, db, "age", "24")
	putDeleteRecord(t, db, "city", "Barcelona")

	if err := db.Delete("name"); err != nil {
		t.Fatal(err)
	}

	assertDeletedKey(t, db, "name")
	assertDeleteValue(t, db, "age", "24")
	assertDeleteValue(t, db, "city", "Barcelona")

	if len(db.keydir) != 2 {
		t.Fatalf("expected 2 entries, got %d", len(db.keydir))
	}
}

func TestDeletePersistsAfterRestart(t *testing.T) {
	path := t.TempDir()
	db := openDeleteDB(t, path)

	putDeleteRecord(t, db, "name", "David")
	putDeleteRecord(t, db, "age", "24")

	if err := db.Delete("name"); err != nil {
		t.Fatal(err)
	}

	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	db = openDeleteDB(t, path)

	assertDeletedKey(t, db, "name")
	assertDeleteValue(t, db, "age", "24")
}

func TestDeleteThenReinsert(t *testing.T) {
	path := t.TempDir()
	db := openDeleteDB(t, path)

	putDeleteRecord(t, db, "name", "David")

	if err := db.Delete("name"); err != nil {
		t.Fatal(err)
	}

	assertDeletedKey(t, db, "name")

	putDeleteRecord(t, db, "name", "John")

	assertDeleteValue(t, db, "name", "John")

	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	db = openDeleteDB(t, path)

	assertDeleteValue(t, db, "name", "John")
}

func TestDeleteOverwrittenKey(t *testing.T) {
	path := t.TempDir()
	db := openDeleteDB(t, path)

	putDeleteRecord(t, db, "name", "David")
	putDeleteRecord(t, db, "name", "John")
	putDeleteRecord(t, db, "name", "Alexander")

	if err := db.Delete("name"); err != nil {
		t.Fatal(err)
	}

	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	db = openDeleteDB(t, path)

	assertDeletedKey(t, db, "name")
}

func TestDeleteEmptyValue(t *testing.T) {
	path := t.TempDir()
	db := openDeleteDB(t, path)

	putDeleteRecord(t, db, "empty", "")
	assertDeleteValue(t, db, "empty", "")

	if err := db.Delete("empty"); err != nil {
		t.Fatal(err)
	}

	assertDeletedKey(t, db, "empty")

	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	db = openDeleteDB(t, path)

	assertDeletedKey(t, db, "empty")
}

func TestDeleteTwice(t *testing.T) {
	db := openDeleteDB(t, t.TempDir())

	putDeleteRecord(t, db, "name", "David")

	if err := db.Delete("name"); err != nil {
		t.Fatal(err)
	}

	if err := db.Delete("name"); err == nil {
		t.Fatal("expected an error when deleting an already deleted key")
	}

	assertDeletedKey(t, db, "name")
}

func TestDeleteAppendsTombstone(t *testing.T) {
	path := t.TempDir()
	db := openDeleteDB(t, path)

	putDeleteRecord(t, db, "name", "David")

	before := readDeleteDataFile(t, path)

	if err := db.Delete("name"); err != nil {
		t.Fatal(err)
	}

	after := readDeleteDataFile(t, path)

	if len(after) <= len(before) {
		t.Fatal("deletion did not append a record")
	}

	if !bytes.Equal(before, after[:len(before)]) {
		t.Fatal("deletion modified existing records")
	}

	tombstone := after[len(before):]

	record, err := DeserializeRecord(tombstone)
	if err != nil {
		t.Fatal(err)
	}

	if string(record.Key) != "name" {
		t.Fatalf("unexpected tombstone key: %q", record.Key)
	}

	if string(record.Value) != tombstoneValue {
		t.Fatal("expected tombstone value")
	}
}

func TestDeleteFailedWritePreservesKeydir(t *testing.T) {
	path := t.TempDir()
	db := openDeleteDB(t, path)

	putDeleteRecord(t, db, "name", "David")

	before := db.keydir["name"]
	dataBefore := readDeleteDataFile(t, path)

	readOnly, err := os.Open(filepath.Join(path, mainFile))
	if err != nil {
		t.Fatal(err)
	}

	originalFile := db.currentFile
	db.currentFile = readOnly

	defer func() {
		db.currentFile = originalFile
		readOnly.Close()
	}()

	if err := db.Delete("name"); err == nil {
		t.Fatal("expected deletion write to fail")
	}

	after, exists := db.keydir["name"]

	if !exists {
		t.Fatal("key was removed despite failed deletion")
	}

	if before != after {
		t.Fatal("keydir metadata changed despite failed deletion")
	}

	assertDeleteValue(t, db, "name", "David")

	dataAfter := readDeleteDataFile(t, path)

	if !bytes.Equal(dataBefore, dataAfter) {
		t.Fatal("failed deletion modified the data file")
	}
}

func TestPutRejectsTombstoneValue(t *testing.T) {
	path := t.TempDir()
	db := openDeleteDB(t, path)

	putDeleteRecord(t, db, "name", "David")

	before := readDeleteDataFile(t, path)

	if err := db.Put("name", tombstoneValue); err == nil {
		t.Fatal("expected Put to reject reserved tombstone value")
	}

	if err := db.Put("new", tombstoneValue); err == nil {
		t.Fatal("expected Put to reject reserved tombstone value")
	}

	assertDeleteValue(t, db, "name", "David")
	assertDeletedKey(t, db, "new")

	after := readDeleteDataFile(t, path)

	if !bytes.Equal(before, after) {
		t.Fatal("rejected Put modified the data file")
	}
}

func TestDeleteMultipleRestarts(t *testing.T) {
	path := t.TempDir()

	db := openDeleteDB(t, path)

	putDeleteRecord(t, db, "name", "David")

	if err := db.Delete("name"); err != nil {
		t.Fatal(err)
	}

	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	for i := 0; i < 3; i++ {
		db = openDeleteDB(t, path)

		assertDeletedKey(t, db, "name")

		if err := db.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

func openDeleteDB(t *testing.T, path string) *DB {
	t.Helper()

	db, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		db.Close()
	})

	return db
}

func putDeleteRecord(t *testing.T, db *DB, key, value string) {
	t.Helper()

	if err := db.Put(key, value); err != nil {
		t.Fatalf("failed to put key %q: %v", key, err)
	}
}

func assertDeletedKey(t *testing.T, db *DB, key string) {
	t.Helper()

	if _, exists := db.keydir[key]; exists {
		t.Fatalf("key %q still exists in keydir", key)
	}

	if _, err := db.Get(key); err == nil {
		t.Fatalf("expected Get to fail for deleted key %q", key)
	}
}

func assertDeleteValue(t *testing.T, db *DB, key, expected string) {
	t.Helper()

	value, err := db.Get(key)
	if err != nil {
		t.Fatal(err)
	}

	if value != expected {
		t.Fatalf("key %q: expected %q, got %q", key, expected, value)
	}
}

func readDeleteDataFile(t *testing.T, path string) []byte {
	t.Helper()

	data, err := os.ReadFile(filepath.Join(path, mainFile))
	if err != nil {
		t.Fatal(err)
	}

	return data
}
