// Package decoykey issues and recognizes decoy access keys without storage.
package decoykey

import (
	"crypto/cipher"
	"encoding/binary"
	"fmt"
	"time"

	"github.com/bpradana/utgard/internal/base62"
	"github.com/bpradana/utgard/internal/subkey"
)

// Length is the number of characters in a key without its profile prefix.
const Length = base62.Length

const (
	info   = "utgard/v1/decoy-key"
	window = 30 * 24 * time.Hour

	windowStart, recordStart, paddingStart = 2, 6, 10
)

// Key identifies the decoy, the time window and the record that issued a key.
type Key struct {
	Decoy  uint16
	Window uint32
	Record uint32
}

// Codec encodes with the current secret and decodes with the current and previous secrets.
type Codec struct {
	blocks []cipher.Block
}

// New derives the decoy keys. Previous secrets only decode.
func New(current []byte, previous ...[]byte) (*Codec, error) {
	blocks, err := subkey.Ciphers(info, current, previous)
	if err != nil {
		return nil, fmt.Errorf("decoy key ciphers: %w", err)
	}

	return &Codec{blocks: blocks}, nil
}

// Window returns the 30-day window that contains at.
func Window(at time.Time) uint32 {
	return uint32(at.Unix() / int64(window/time.Second)) //nolint:gosec // Fits until the year 350,000,000.
}

// Encode returns the key text without a profile prefix.
func (c *Codec) Encode(key Key) string {
	var block [16]byte

	binary.BigEndian.PutUint16(block[:], key.Decoy)
	binary.BigEndian.PutUint32(block[windowStart:], key.Window)
	binary.BigEndian.PutUint32(block[recordStart:], key.Record)
	c.blocks[0].Encrypt(block[:], block[:])

	return base62.Encode(block)
}

// Decode recognizes a key from any window. The caller decides which windows unlock a decoy.
func (c *Codec) Decode(text string) (Key, bool) {
	sealed, ok := base62.Decode(text)
	if !ok {
		return Key{}, false
	}

	for _, cipherBlock := range c.blocks {
		var block [16]byte

		cipherBlock.Decrypt(block[:], sealed[:])

		if [6]byte(block[paddingStart:]) == [6]byte{} {
			return Key{
				Decoy:  binary.BigEndian.Uint16(block[:]),
				Window: binary.BigEndian.Uint32(block[windowStart:]),
				Record: binary.BigEndian.Uint32(block[recordStart:]),
			}, true
		}
	}

	return Key{}, false
}
