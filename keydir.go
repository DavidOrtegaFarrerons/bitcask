package main

type KeydirEntry struct {
	fileID        string
	valueSize     uint32
	valuePosition int64
	timestamp     uint32
}

type KeyDir map[string]KeydirEntry

func (k KeyDir) update(key string, fileID string, valueSize uint32, valuePosition int64, timestamp uint32) {

	ke := KeydirEntry{
		fileID:        fileID,
		valueSize:     valueSize,
		valuePosition: valuePosition,
		timestamp:     timestamp,
	}

	k[key] = ke
}
