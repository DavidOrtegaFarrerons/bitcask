package main

import (
	"os"
	"path/filepath"
)

type DB struct {
	currentFile *os.File
}

func Open(path string) (*DB, error) {
	err := os.MkdirAll(path, 0700)
	if err != nil {
		return nil, err
	}
	f, err := os.OpenFile(filepath.Join(path, "001.data"), os.O_CREATE|os.O_APPEND|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}

	return &DB{currentFile: f}, nil
}

func (db *DB) Close() error {
	return db.currentFile.Close()
}

func (db *DB) Put(key, value string) error {
	v, err := Serialize(key, value)
	if err != nil {
		return err
	}

	return db.write(v)
}

func (db *DB) write(v []byte) error {
	_, err := db.currentFile.Write(v)
	return err
}
