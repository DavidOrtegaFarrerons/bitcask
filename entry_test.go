package main

import (
	"encoding/binary"
	"hash/crc32"
	"math"
	"strings"
	"testing"
	"time"
)

func TestPutRecord(t *testing.T) {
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
		{"maximum key size", strings.Repeat("a", math.MaxUint16), "value"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			before := uint32(time.Now().Unix())

			record, err := Serialize(tt.key, tt.value)
			if err != nil {
				t.Fatal(err)
			}

			after := uint32(time.Now().Unix())

			expectedSize := 14 + len(tt.key) + len(tt.value)

			if len(record) != expectedSize {
				t.Fatalf("expected %d bytes, got %d", expectedSize, len(record))
			}

			storedCRC := binary.BigEndian.Uint32(record[0:4])
			timestamp := binary.BigEndian.Uint32(record[4:8])
			keySize := binary.BigEndian.Uint16(record[8:10])
			valueSize := binary.BigEndian.Uint32(record[10:14])

			if timestamp < before || timestamp > after {
				t.Errorf("unexpected timestamp: %d", timestamp)
			}

			if int(keySize) != len(tt.key) {
				t.Errorf("expected key size %d, got %d", len(tt.key), keySize)
			}

			if int(valueSize) != len(tt.value) {
				t.Errorf("expected value size %d, got %d", len(tt.value), valueSize)
			}

			keyEnd := 14 + len(tt.key)

			if string(record[14:keyEnd]) != tt.key {
				t.Error("stored key does not match original key")
			}

			if string(record[keyEnd:]) != tt.value {
				t.Error("stored value does not match original value")
			}

			expectedCRC := crc32.ChecksumIEEE(record[4:])

			if storedCRC != expectedCRC {
				t.Errorf("expected CRC %08x, got %08x", expectedCRC, storedCRC)
			}
		})
	}
}

func TestPutRejectsOversizedKey(t *testing.T) {
	key := strings.Repeat("a", math.MaxUint16+1)

	_, err := Serialize(key, "value")

	if err == nil {
		t.Fatal("expected an error for oversized key")
	}
}

func TestPutCorruptionDetection(t *testing.T) {
	record, err := Serialize("name", "David")
	if err != nil {
		t.Fatal(err)
	}

	storedCRC := binary.BigEndian.Uint32(record[:4])

	record[len(record)-1] ^= 1

	calculatedCRC := crc32.ChecksumIEEE(record[4:])

	if storedCRC == calculatedCRC {
		t.Fatal("checksum failed to detect corruption")
	}
}
