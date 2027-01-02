// Package recordid encrypts a record's kind and index into a version 4 UUID that decodes without storage.
package recordid

import (
	"crypto/cipher"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"

	"github.com/bpradana/utgard/internal/subkey"
)

// MaxIndex is the largest index an ID can hold.
const MaxIndex = 1<<56 - 1

const (
	info       = "utgard/v1/id"
	kindPrefix = "utgard/v1/kind/"
	textLength = 36

	versionByte, versionBits, versionMask = 6, 0x40, 0xf0
	variantByte, variantBits, variantMask = 8, 0x80, 0xc0
)

var errIndex = errors.New("record index exceeds 56 bits")

// Codec encodes with the current secret and decodes with the current and previous secrets.
type Codec struct {
	blocks []cipher.Block
}

// New derives the ID keys. Previous secrets only decode.
func New(current []byte, previous ...[]byte) (*Codec, error) {
	blocks, err := subkey.Ciphers(info, current, previous)
	if err != nil {
		return nil, fmt.Errorf("record ID keys: %w", err)
	}

	return &Codec{blocks: blocks}, nil
}

// Encode returns the ID of one record. The same record always has the same ID.
func (c *Codec) Encode(kind string, index uint64) (string, error) {
	if index > MaxIndex {
		return "", errIndex
	}

	block := plain(kind, index)

	// Encrypting until the result looks like a UUID keeps the mapping reversible. It takes 64 rounds on average.
	for {
		c.blocks[0].Encrypt(block[:], block[:])

		if inDomain(&block) {
			return format(&block), nil
		}
	}
}

// Decode returns the record index, or false when id does not name a record of this kind.
func (c *Codec) Decode(kind, id string) (uint64, bool) {
	sealed, ok := parse(id)
	if !ok || !inDomain(&sealed) {
		return 0, false
	}

	for _, cipherBlock := range c.blocks {
		index, ok := open(cipherBlock, sealed, kind)
		if ok {
			return index, true
		}
	}

	return 0, false
}

// Shaped reports whether text looks like an ID, without checking that it decodes.
func Shaped(text string) bool {
	if len(text) != textLength {
		return false
	}

	for position := range len(text) {
		if !fits(position, text[position]) {
			return false
		}
	}

	return true
}

func fits(position int, char byte) bool {
	switch position {
	case 8, 13, 18, 23:
		return char == '-'
	default:
		return strings.IndexByte("0123456789abcdefABCDEF", char) >= 0
	}
}

func open(cipherBlock cipher.Block, block [16]byte, kind string) (uint64, bool) {
	for {
		cipherBlock.Decrypt(block[:], block[:])

		if inDomain(&block) {
			break
		}
	}

	index := binary.BigEndian.Uint64(block[variantByte:]) & MaxIndex

	return index, block == plain(kind, index)
}

func plain(kind string, index uint64) [16]byte {
	var block [16]byte

	sum := sha256.Sum256([]byte(kindPrefix + kind))
	copy(block[:4], sum[:])
	binary.BigEndian.PutUint64(block[variantByte:], index)
	block[versionByte] = versionBits
	block[variantByte] = variantBits

	return block
}

func inDomain(block *[16]byte) bool {
	return block[versionByte]&versionMask == versionBits && block[variantByte]&variantMask == variantBits
}

func format(block *[16]byte) string {
	text := hex.EncodeToString(block[:])

	return text[:8] + "-" + text[8:12] + "-" + text[12:16] + "-" + text[16:20] + "-" + text[20:]
}

func parse(id string) ([16]byte, bool) {
	var block [16]byte

	if !Shaped(id) {
		return block, false
	}

	_, err := hex.Decode(block[:], []byte(strings.ReplaceAll(id, "-", "")))

	return block, err == nil
}
