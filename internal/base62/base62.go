// Package base62 writes 128-bit values as 22 characters in the order 0-9A-Za-z.
package base62

import (
	"encoding/binary"
	"math/bits"
	"strings"
)

// Length is the number of characters in every encoded value.
const Length = 22

const (
	alphabet = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"
	base     = uint64(len(alphabet))
	half     = 8
)

// Encode returns the value, left-padded with 0.
func Encode(block [16]byte) string {
	var text [Length]byte

	high, low := binary.BigEndian.Uint64(block[:half]), binary.BigEndian.Uint64(block[half:])

	for i := len(text) - 1; i >= 0; i-- {
		var digit uint64

		high, digit = high/base, high%base
		low, digit = bits.Div64(digit, low, base)
		text[i] = alphabet[digit]
	}

	return string(text[:])
}

// Shaped reports whether text has the right length and characters.
func Shaped(text string) bool {
	return len(text) == Length && strings.Trim(text, alphabet) == ""
}

// Decode rejects text with a wrong length or character, and values above 128 bits.
func Decode(text string) ([16]byte, bool) {
	var (
		block     [16]byte
		high, low uint64
	)

	if !Shaped(text) {
		return block, false
	}

	for i := range len(text) {
		var ok bool

		high, low, ok = shift(high, low, uint64(strings.IndexByte(alphabet, text[i]))) //nolint:gosec // Shaped found it.
		if !ok {
			return block, false
		}
	}

	binary.BigEndian.PutUint64(block[:half], high)
	binary.BigEndian.PutUint64(block[half:], low)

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
