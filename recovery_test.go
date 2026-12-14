package main

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

func TestRecoveryEmptyDatabase(t *testing.T) {
	path := t.TempDir()
	db := openRecoveryDB(t, path)

	if len(db.keydir) != 0 {
		t.Fatalf("expected empty keydir, got %d entries", len(db.keydir))
	}
}

func TestRecoverySingleRecord(t *testing.T) {
	path := t.TempDir()

	writeRecoveryRecords(t, path, [][2]string{
		{"name", "David"},
	})

	db := openRecoveryDB(t, path)

	assertRecoveredValue(t, db, "name", "David")
}

func TestRecoveryMultipleRecords(t *testing.T) {
	path := t.TempDir()

	records := [][2]string{
		{"name", "David"},
		{"age", "24"},
		{"city", "Barcelona"},
		{"empty", ""},
		{"país", "España"},
		{"emoji", "🚀"},
		{"binary", "\x00\xFF\x01"},
		{"language", "Go"},
	}

	writeRecoveryRecords(t, path, records)

	db := openRecoveryDB(t, path)

	if len(db.keydir) != len(records) {
		t.Fatalf("expected %d entries, got %d", len(records), len(db.keydir))
	}

	for _, record := range records {
		assertRecoveredValue(t, db, record[0], record[1])
	}
}

func TestRecoveryOverwrittenKeys(t *testing.T) {
	path := t.TempDir()

	writeRecoveryRecords(t, path, [][2]string{
		{"name", "David"},
		{"age", "24"},
		{"name", "John"},
		{"age", "25"},
		{"name", "Alexander"},
	})

	db := openRecoveryDB(t, path)

	if len(db.keydir) != 2 {
		t.Fatalf("expected 2 entries, got %d", len(db.keydir))
	}

	assertRecoveredValue(t, db, "name", "Alexander")
	assertRecoveredValue(t, db, "age", "25")
}

func TestRecoveryOverwriteWithEmptyValue(t *testing.T) {
	path := t.TempDir()

	writeRecoveryRecords(t, path, [][2]string{
		{"name", "David"},
		{"name", ""},
	})

	db := openRecoveryDB(t, path)

	assertRecoveredValue(t, db, "name", "")
}

func TestRecoveryMultipleRestarts(t *testing.T) {
	path := t.TempDir()

	records := [][2]string{
		{"name", "David"},
		{"age", "24"},
		{"name", "John"},
		{"city", "Barcelona"},
	}

	for _, record := range records {
		writeRecoveryRecords(t, path, [][2]string{record})
	}

	db := openRecoveryDB(t, path)

	assertRecoveredValue(t, db, "name", "John")
	assertRecoveredValue(t, db, "age", "24")
	assertRecoveredValue(t, db, "city", "Barcelona")
}

func TestRecoveryNonexistentKey(t *testing.T) {
	path := t.TempDir()

	writeRecoveryRecords(t, path, [][2]string{
		{"name", "David"},
	})

	db := openRecoveryDB(t, path)

	_, err := db.Get("nonexistent")
	if err == nil {
		t.Fatal("expected an error for nonexistent key")
	}
}

func TestRecoveryKeydirMetadata(t *testing.T) {
	path := t.TempDir()

	const timestamp uint32 = 1700000000

	first := serializeRecoveryRecord(t, "name", "David", timestamp)
	second := serializeRecoveryRecord(t, "age", "24", timestamp+1)
	third := serializeRecoveryRecord(t, "name", "John", timestamp+2)

	data := append(first, second...)
	data = append(data, third...)

	if err := os.WriteFile(filepath.Join(path, mainFile), data, 0600); err != nil {
		t.Fatal(err)
	}

	db := openRecoveryDB(t, path)

	expected := []struct {
		key           string
		valueSize     uint32
		valuePosition int64
		timestamp     uint32
	}{
		{"name", 4, 60, timestamp + 2},
		{"age", 2, 40, timestamp + 1},
	}

	if len(db.keydir) != len(expected) {
		t.Fatalf("expected %d entries, got %d", len(expected), len(db.keydir))
	}

	for _, tt := range expected {
		entry, ok := db.keydir[tt.key]
		if !ok {
			t.Fatalf("missing key %q", tt.key)
		}

		if entry.fileID != mainFile {
			t.Errorf("%s: unexpected file ID %q",
				tt.key, entry.fileID)
		}

		if entry.valueSize != tt.valueSize {
			t.Errorf("%s: expected size %d, got %d",
				tt.key, tt.valueSize, entry.valueSize)
		}

		if entry.valuePosition != tt.valuePosition {
			t.Errorf("%s: expected position %d, got %d",
				tt.key, tt.valuePosition, entry.valuePosition)
		}

		if entry.timestamp != tt.timestamp {
			t.Errorf("%s: expected timestamp %d, got %d",
				tt.key, tt.timestamp, entry.timestamp)
		}
	}
}

func TestRecoveryIdenticalTimestamps(t *testing.T) {
	path := t.TempDir()

	const timestamp uint32 = 1700000000

	first := serializeRecoveryRecord(t, "name", "David", timestamp)
	second := serializeRecoveryRecord(t, "name", "John", timestamp)

	data := append(first, second...)

	if err := os.WriteFile(filepath.Join(path, mainFile), data, 0600); err != nil {
		t.Fatal(err)
	}

	db := openRecoveryDB(t, path)

	assertRecoveredValue(t, db, "name", "John")

	if len(db.keydir) != 1 {
		t.Fatalf("expected 1 entry, got %d", len(db.keydir))
	}
}

func TestRecoveryCorruptedRecord(t *testing.T) {
	tests := []struct {
		name    string
		corrupt func([]byte)
	}{
		{
			"corrupted CRC",
			func(data []byte) {
				data[0] ^= 0xFF
			},
		},
		{
			"corrupted timestamp",
			func(data []byte) {
				data[4] ^= 0xFF
			},
		},
		{
			"corrupted key",
			func(data []byte) {
				data[14] ^= 0xFF
			},
		},
		{
			"corrupted value",
			func(data []byte) {
				data[18] ^= 0xFF
			},
		},
		{
			"corrupted key size",
			func(data []byte) {
				binary.BigEndian.PutUint16(data[8:10], 65535)
			},
		},
		{
			"corrupted value size",
			func(data []byte) {
				binary.BigEndian.PutUint32(data[10:14], 4294967295)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := t.TempDir()

			data := serializeRecoveryRecord(t, "name", "David", 1700000000)

			tt.corrupt(data)

			assertRecoveryRejected(t, path, data)
		})
	}
}

func TestRecoveryTruncatedRecord(t *testing.T) {
	tests := []struct {
		name string
		size int
	}{
		{"incomplete CRC", 2},
		{"incomplete timestamp", 6},
		{"incomplete header", 13},
		{"missing payload", 14},
		{"incomplete key", 16},
		{"missing value", 18},
		{"incomplete value", 21},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := t.TempDir()

			data := serializeRecoveryRecord(t, "name", "David", 1700000000)

			assertRecoveryRejected(t, path, data[:tt.size])
		})
	}
}

func TestRecoveryValidRecordFollowedByIncompleteRecord(t *testing.T) {
	path := t.TempDir()

	first := serializeRecoveryRecord(t, "name", "David", 1700000000)
	second := serializeRecoveryRecord(t, "age", "24", 1700000001)

	data := append(first, second[:7]...)

	assertRecoveryRejected(t, path, data)
}

func TestRecoveryValidRecordFollowedByCorruptedRecord(t *testing.T) {
	path := t.TempDir()

	first := serializeRecoveryRecord(t, "name", "David", 1700000000)
	second := serializeRecoveryRecord(t, "age", "24", 1700000001)

	second[len(second)-1] ^= 0xFF

	data := append(first, second...)

	assertRecoveryRejected(t, path, data)
}

func TestRecoveryLargeValue(t *testing.T) {
	path := t.TempDir()

	value := string(bytes.Repeat([]byte("a"), 1024*1024))

	writeRecoveryRecords(t, path, [][2]string{
		{"large", value},
		{"name", "David"},
	})

	db := openRecoveryDB(t, path)

	assertRecoveredValue(t, db, "large", value)
	assertRecoveredValue(t, db, "name", "David")
}

func TestRecoveryDoesNotModifyDataFile(t *testing.T) {
	path := t.TempDir()

	writeRecoveryRecords(t, path, [][2]string{
		{"name", "David"},
		{"age", "24"},
		{"name", "John"},
	})

	filePath := filepath.Join(path, mainFile)

	before, err := os.ReadFile(filePath)
	if err != nil {
		t.Fatal(err)
	}

	db := openRecoveryDB(t, path)

	assertRecoveredValue(t, db, "name", "John")

	after, err := os.ReadFile(filePath)
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(before, after) {
		t.Fatal("recovery modified the data file")
	}
}

func openRecoveryDB(t *testing.T, path string) *DB {
	t.Helper()

	db, err := Open(path)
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

func writeRecoveryRecords(t *testing.T, path string, records [][2]string) {
	t.Helper()

	db, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}

	defer func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	}()

	for _, record := range records {
		if err := db.Put(record[0], record[1]); err != nil {
			t.Fatalf("failed to write key %q: %v", record[0], err)
		}
	}
}

func serializeRecoveryRecord(t *testing.T, key, value string, timestamp uint32) []byte {
	t.Helper()

	data, err := Serialize(key, value, timestamp)
	if err != nil {
		t.Fatal(err)
	}

	return data
}

func assertRecoveredValue(t *testing.T, db *DB, key, expected string) {
	t.Helper()

	value, err := db.Get(key)
	if err != nil {
		t.Fatalf("failed to retrieve %q: %v", key, err)
	}

	if value != expected {
		t.Fatalf("key %q: expected %d bytes, got %d bytes; values differ",
			key, len(expected), len(value))
	}
}

func assertRecoveryRejected(t *testing.T, path string, data []byte) {
	t.Helper()

	filePath := filepath.Join(path, mainFile)

	if err := os.WriteFile(filePath, data, 0600); err != nil {
		t.Fatal(err)
	}

	db, err := Open(path)

	if db != nil {
		db.Close()
	}

	if err == nil {
		t.Fatal("expected recovery to fail")
	}

	if db != nil {
		t.Fatal("expected nil database when recovery fails")
	}

	actual, err := os.ReadFile(filePath)
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(actual, data) {
		t.Fatal("recovery modified the corrupted data file")
	}
}
