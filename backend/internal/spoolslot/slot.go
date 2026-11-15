// Package spoolslot encodes fixed authenticated local accounting slots. Queue
// owners supply identity bindings, payload validation and session recovery.
package spoolslot

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"io"
)

const Bytes = 2048
const FileBytes = 2 * Bytes
const HeaderBytes = 20
const PayloadBytes = Bytes - HeaderBytes - sha256.Size

var ErrIntegrity = errors.New("spool_accounting_slot_invalid")

type Writer interface {
	io.WriterAt
	Sync() error
}

func Encode(payload, key []byte, binding string, revision uint64) ([]byte, error) {
	if len(key) != 32 || binding == "" || revision == 0 || len(payload) < 1 || len(payload) > PayloadBytes {
		return nil, ErrIntegrity
	}
	raw := make([]byte, Bytes)
	copy(raw, "ASLOSS01")
	binary.BigEndian.PutUint64(raw[8:16], revision)
	binary.BigEndian.PutUint32(raw[16:20], uint32(len(payload)))
	copy(raw[HeaderBytes:], payload)
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(binding))
	mac.Write(raw[:Bytes-sha256.Size])
	copy(raw[Bytes-sha256.Size:], mac.Sum(nil))
	return raw, nil
}

func Decode(raw, key []byte, binding string) ([]byte, uint64, error) {
	if len(raw) != Bytes || len(key) != 32 || binding == "" || string(raw[:8]) != "ASLOSS01" {
		return nil, 0, ErrIntegrity
	}
	revision := binary.BigEndian.Uint64(raw[8:16])
	n := int(binary.BigEndian.Uint32(raw[16:20]))
	if revision == 0 || n < 1 || n > PayloadBytes {
		return nil, 0, ErrIntegrity
	}
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(binding))
	mac.Write(raw[:Bytes-sha256.Size])
	if !hmac.Equal(mac.Sum(nil), raw[Bytes-sha256.Size:]) {
		return nil, 0, ErrIntegrity
	}
	return raw[HeaderBytes : HeaderBytes+n], revision, nil
}

// Write does not imply media/host-loss durability. Callers advance their state
// only after full write+fsync and must fail closed on an ambiguous result.
func Write(file Writer, raw []byte, offset int64) error {
	n, err := file.WriteAt(raw, offset)
	if err != nil {
		return err
	}
	if n != len(raw) {
		return io.ErrShortWrite
	}
	return file.Sync()
}
