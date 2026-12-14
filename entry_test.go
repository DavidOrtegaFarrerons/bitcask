package main

import (
	"encoding/binary"
	"hash/crc32"
	"math"
	"strings"
	"testing"
)

const testTimestamp uint32 = 1700000000

func TestSerializeRecord(t *testing.T) {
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
			record, err := Serialize(tt.key, tt.value, testTimestamp)
			if err != nil {
				t.Fatal(err)
			}

			expectedSize := 14 + len(tt.key) + len(tt.value)

			if len(record) != expectedSize {
				t.Fatalf("expected %d bytes, got %d", expectedSize, len(record))
			}

			storedCRC := binary.BigEndian.Uint32(record[0:4])
			timestamp := binary.BigEndian.Uint32(record[4:8])
			keySize := binary.BigEndian.Uint16(record[8:10])
			valueSize := binary.BigEndian.Uint32(record[10:14])

			if timestamp != testTimestamp {
				t.Errorf("expected timestamp %d, got %d", testTimestamp, timestamp)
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

func TestSerializeRejectsOversizedKey(t *testing.T) {
	key := strings.Repeat("a", math.MaxUint16+1)

	_, err := Serialize(key, "value", testTimestamp)

	if err == nil {
		t.Fatal("expected an error for oversized key")
	}
}

func TestSerializeCorruptionDetection(t *testing.T) {
	record, err := Serialize("name", "David", testTimestamp)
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

func TestDeserializeHeader(t *testing.T) {
	data := []byte{
		0x12, 0x34, 0x56, 0x78,
		0x00, 0x00, 0x03, 0xE8,
		0x00, 0x04,
		0x00, 0x00, 0x00, 0x05,
	}

	entry, err := DeserializeHeader(data)
	if err != nil {
		t.Fatal(err)
	}

	expected := Header{
		CRC:       0x12345678,
		Timestamp: 1000,
		KeySize:   4,
		ValueSize: 5,
	}

	if entry != expected {
		t.Fatalf("expected %+v, got %+v", expected, entry)
	}
}

func TestDeserializeHeaderRoundTrip(t *testing.T) {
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

	const timestamp uint32 = 1700000000

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			record, err := Serialize(tt.key, tt.value, timestamp)
			if err != nil {
				t.Fatal(err)
			}

			entry, err := DeserializeHeader(record[:14])
			if err != nil {
				t.Fatal(err)
			}

			expected := Header{
				CRC:       crc32.ChecksumIEEE(record[4:]),
				Timestamp: timestamp,
				KeySize:   uint16(len(tt.key)),
				ValueSize: uint32(len(tt.value)),
			}

			if entry != expected {
				t.Fatalf("expected %+v, got %+v", expected, entry)
			}
		})
	}
}

func TestDeserializeHeaderEmpty(t *testing.T) {
	_, err := DeserializeHeader([]byte{})

	if err == nil {
		t.Fatal("expected an error for an empty header")
	}
}

func TestDeserializeHeaderIncomplete(t *testing.T) {
	for size := 1; size < 14; size++ {
		data := make([]byte, size)

		_, err := DeserializeHeader(data)

		if err == nil {
			t.Errorf("expected an error for a %d-byte header", size)
		}
	}
}

func TestDeserializeHeaderWithPayload(t *testing.T) {
	record, err := Serialize("name", "David", 1000)
	if err != nil {
		t.Fatal(err)
	}

	entry, err := DeserializeHeader(record)
	if err != nil {
		t.Fatal(err)
	}

	if entry.Timestamp != 1000 {
		t.Errorf("unexpected timestamp: %d", entry.Timestamp)
	}

	if entry.KeySize != 4 {
		t.Errorf("unexpected key size: %d", entry.KeySize)
	}

	if entry.ValueSize != 5 {
		t.Errorf("unexpected value size: %d", entry.ValueSize)
	}
}
