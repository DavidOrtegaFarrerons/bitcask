package main

import (
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"math"
)

const headerSize int64 = 14
const tombstoneValue = "\x00BITCASK_TOMBSTONE\x00"

type Header struct {
	CRC       uint32 //4 bytes
	Timestamp uint32 //4 bytes
	KeySize   uint16 //2 bytes
	ValueSize uint32 //4 bytes
}

func Serialize(key, value string, timestamp uint32) ([]byte, error) {
	ks := len(key)
	if ks > math.MaxUint16 {
		return nil, fmt.Errorf("the key %s has a higher value than the max allowed: %d", key, ks)
	}
	vs := len(value)
	if vs > math.MaxUint32 {
		return nil, fmt.Errorf("the value %s has a higher value than the max allowed: %d", key, ks)
	}

	e := Header{
		CRC:       0,
		Timestamp: timestamp,
		KeySize:   uint16(ks),
		ValueSize: uint32(vs),
	}

	buf := make([]byte, binary.Size(e), binary.Size(e)+ks+vs) //We make the buffer of the size of the struct + the size of the key and the size of the value
	_, err := binary.Encode(buf, binary.BigEndian, e)
	if err != nil {
		return nil, err
	}

	buf = append(buf, key...)
	buf = append(buf, value...)

	crc := crc32.ChecksumIEEE(buf[4:])

	binary.BigEndian.PutUint32(buf, crc)

	return buf, nil
}

func DeserializeHeader(data []byte) (Header, error) {
	var h Header
	_, err := binary.Decode(data, binary.BigEndian, &h)
	if err != nil {
		return Header{}, err
	}

	return h, nil
}

type Record struct {
	Header Header
	Key    []byte
	Value  []byte
}

func DeserializeRecord(data []byte) (Record, error) {
	if int64(len(data)) < headerSize {
		return Record{}, fmt.Errorf("incomplete record header")
	}

	h, err := DeserializeHeader(data[:headerSize])
	if err != nil {
		return Record{}, err
	}

	expectedSize := headerSize + int64(h.KeySize) + int64(h.ValueSize)

	if int64(len(data)) != expectedSize {
		return Record{}, fmt.Errorf("record size mismatch")
	}

	if err := ValidateCRC(data[4:], h.CRC); err != nil {
		return Record{}, err
	}

	keyEnd := headerSize + int64(h.KeySize)

	return Record{
		Header: h,
		Key:    data[headerSize:keyEnd],
		Value:  data[keyEnd:],
	}, nil
}

func ValidateCRC(data []byte, expected uint32) error {
	if crc32.ChecksumIEEE(data) != expected {
		return fmt.Errorf("invalid CRC: corrupted file")
	}

	return nil
}

func (r Record) IsTombstone() bool {
	return string(r.Value) == tombstoneValue
}
