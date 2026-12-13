package main

import (
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"math"
	"time"
)

type Entry struct {
	Crc       uint32 //4 bytes
	Timestamp uint32 //4 bytes
	KeySize   uint16 //2 bytes
	ValueSize uint32 //2 bytes
}

func Serialize(key, value string) ([]byte, error) {
	ks := len(key)
	if ks > math.MaxUint16 {
		return nil, fmt.Errorf("the key %s has a higher value than the max allowed: %d", key, ks)
	}
	vs := len(value)
	if vs > math.MaxUint32 {
		return nil, fmt.Errorf("the value %s has a higher value than the max allowed: %d", key, ks)
	}

	timestamp := uint32(time.Now().Unix())

	e := Entry{
		Crc:       0,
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
