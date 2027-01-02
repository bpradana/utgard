// Package decoykey issues and recognizes decoy access keys without storage.
package decoykey

import (
	"crypto/cipher"
	"encoding/binary"
	"fmt"
	"math/bits"
	"strings"
	"time"

	"github.com/bpradana/utgard/internal/subkey"
)

// Length is the number of characters in a key without its profile prefix.
const Length = 22

const (
	info     = "utgard/v1/decoy-key"
	window   = 30 * 24 * time.Hour
	alphabet = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"
	base     = uint64(len(alphabet))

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

	return toBase62(block)
}

// Decode recognizes a key from any window. The caller decides which windows unlock a decoy.
func (c *Codec) Decode(text string) (Key, bool) {
	sealed, ok := fromBase62(text)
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

func toBase62(block [16]byte) string {
	var text [Length]byte

	high, low := binary.BigEndian.Uint64(block[:8]), binary.BigEndian.Uint64(block[8:])

	for i := len(text) - 1; i >= 0; i-- {
		var digit uint64

		high, digit = high/base, high%base
		low, digit = bits.Div64(digit, low, base)
		text[i] = alphabet[digit]
	}

	return string(text[:])
}

func fromBase62(text string) ([16]byte, bool) {
	var (
		block     [16]byte
		high, low uint64
	)

	if len(text) != Length {
		return block, false
	}

	for i := range len(text) {
		digit := strings.IndexByte(alphabet, text[i])
		if digit < 0 {
			return block, false
		}

		var ok bool

		high, low, ok = shift(high, low, uint64(digit))
		if !ok {
			return block, false
		}
	}

	binary.BigEndian.PutUint64(block[:8], high)
	binary.BigEndian.PutUint64(block[8:], low)

	return block, true
}

// shift returns value*62 + digit, or false when the result does not fit in 128 bits.
func shift(high, low, digit uint64) (uint64, uint64, bool) {
	overflow, high := bits.Mul64(high, base)
	carryHigh, low := bits.Mul64(low, base)

	low, carry := bits.Add64(low, digit, 0)
	high, carry = bits.Add64(high, carryHigh, carry)

	return high, low, overflow == 0 && carry == 0
}
