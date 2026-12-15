package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"
)

const mainFile = "001.data"

type Options struct {
	SyncOnPut   bool
	MaxFileSize int64
}

type Option func(options *Options)

func WithSyncOnPut(enabled bool) Option {
	return func(options *Options) {
		options.SyncOnPut = enabled
	}
}

func WithMaxFileSize(size int64) Option {
	return func(options *Options) {
		options.MaxFileSize = size
	}
}

type DB struct {
	currentFile *os.File
	keydir      KeyDir
	options     Options
}

func Open(path string, opts ...Option) (*DB, error) {
	cfg := Options{SyncOnPut: false}
	for _, opt := range opts {
		opt(&cfg)
	}

	err := os.MkdirAll(path, 0700)
	if err != nil {
		return nil, err
	}
	f, err := os.OpenFile(filepath.Join(path, mainFile), os.O_CREATE|os.O_APPEND|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}

	db := &DB{currentFile: f, keydir: make(KeyDir), options: cfg}
	err = db.rebuildKeydir()
	if err != nil {
		return nil, errors.Join(err, f.Close())
	}

	return db, nil
}

func (db *DB) Close() error {
	return errors.Join(db.Sync(), db.currentFile.Close())
}

func (db *DB) Put(key, value string) error {
	if value == tombstoneValue {
		return fmt.Errorf("reserved tombstone value")
	}
	timestamp := uint32(time.Now().Unix())
	v, err := Serialize(key, value, timestamp)
	if err != nil {
		return err
	}

	fileSizeBeforeWrite, err := db.write(v)
	if err != nil {
		return err
	}

	valuePosition := fileSizeBeforeWrite + headerSize + int64(len(key))
	db.keydir.update(key, mainFile, uint32(len(value)), valuePosition, timestamp)

	if db.options.SyncOnPut {
		return db.Sync()
	}

	return nil
}

func (db *DB) Get(key string) (string, error) {
	v, ok := db.keydir[key]
	if !ok {
		return "", fmt.Errorf("key not found")
	}

	keyLength := int64(len(key))
	recordSize := headerSize + keyLength + int64(v.valueSize)
	recordStart := v.valuePosition - keyLength - headerSize

	buf := make([]byte, recordSize)
	_, err := db.currentFile.ReadAt(buf, recordStart)
	if err != nil {
		return "", err
	}

	record, err := DeserializeRecord(buf)
	if err != nil {
		return "", err
	}

	if int64(record.Header.KeySize) != keyLength ||
		record.Header.ValueSize != v.valueSize ||
		record.Header.Timestamp != v.timestamp {
		return "", fmt.Errorf("record metadata mismatch")
	}

	if string(record.Key) != key {
		return "", fmt.Errorf("record key mismatch")
	}

	return string(record.Value), nil
}

func (db *DB) Delete(key string) error {
	_, exists := db.keydir[key]
	if !exists {
		return fmt.Errorf("the key %s does not exist so it cannot be deleted", key)
	}

	timestamp := uint32(time.Now().Unix())
	v, err := Serialize(key, tombstoneValue, timestamp)
	if err != nil {
		return err
	}

	fileSizeBeforeWrite, err := db.write(v)
	if err != nil {
		return err
	}

	valuePosition := fileSizeBeforeWrite + headerSize + int64(len(key))
	db.keydir.update(key, mainFile, uint32(len(tombstoneValue)), valuePosition, timestamp)

	delete(db.keydir, key)

	if db.options.SyncOnPut {
		return db.Sync()
	}

	return nil
}

func (db *DB) Sync() error {
	return db.currentFile.Sync()
}

func (db *DB) write(v []byte) (int64, error) {
	fi, err := db.currentFile.Stat()
	if err != nil {
		return 0, err
	}

	_, err = db.currentFile.Write(v)
	return fi.Size(), err
}

func (db *DB) rebuildKeydir() error {
	var offset int64

	fi, err := db.currentFile.Stat()
	if err != nil {
		return err
	}

	fileSize := fi.Size()

	for {
		headerBuf := make([]byte, headerSize)

		n, err := db.currentFile.ReadAt(headerBuf, offset)
		if err == io.EOF && n == 0 {
			return nil
		}
		if err != nil {
			return err
		}

		h, err := DeserializeHeader(headerBuf)
		if err != nil {
			return err
		}

		payloadSize := int64(h.KeySize) + int64(h.ValueSize)
		recordSize := headerSize + payloadSize

		if recordSize > fileSize-offset {
			return fmt.Errorf("corrupted file")
		}

		buf := make([]byte, recordSize)
		copy(buf, headerBuf)

		_, err = db.currentFile.ReadAt(
			buf[headerSize:],
			offset+headerSize,
		)
		if err != nil {
			return err
		}

		record, err := DeserializeRecord(buf)
		if err != nil {
			return err
		}

		valuePosition := offset + headerSize + int64(record.Header.KeySize)

		if record.IsTombstone() {
			delete(db.keydir, string(record.Key))
		} else {
			db.keydir.update(
				string(record.Key),
				mainFile,
				record.Header.ValueSize,
				valuePosition,
				record.Header.Timestamp,
			)
		}

		offset += recordSize
	}
}
