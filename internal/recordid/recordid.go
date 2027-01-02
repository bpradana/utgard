// Package recordid turns a record's kind and index into an ID that decodes without storage.
package recordid

import (
	"crypto/cipher"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"

	"github.com/bpradana/utgard/internal/subkey"
)

// MaxIndex is the largest index an ID can hold.
const MaxIndex = 1<<56 - 1

const (
	info       = "utgard/v1/id"
	kindPrefix = "utgard/v1/kind/"

	versionByte, versionBits, versionMask = 6, 0x40, 0xf0
	variantByte, variantBits, variantMask = 8, 0x80, 0xc0
)

var (
	errIndex  = errors.New("record index exceeds 56 bits")
	errStyle  = errors.New("unknown ID style")
	errPrefix = errors.New("ID prefix must be 1 to 16 lowercase letters")
)

// Style selects how IDs look. The empty style is UUID.
type Style string

const (
	// UUID is an encrypted version 4 UUID.
	UUID Style = "uuid"
	// Integer counts up from a start that the secret chooses for each kind. It is not encrypted, like most integer IDs.
	Integer Style = "integer"
	// Prefixed is a short prefix for the kind, an underscore and an encrypted base62 value.
	Prefixed Style = "prefixed"
)

// Format is a style with optional prefixes by kind. Other kinds get a prefix from their name.
type Format struct {
	Style    Style
	Prefixes map[string]string
}

// style converts between a record and its text under one secret.
type style interface {
	encode(block cipher.Block, kind string, index uint64) string
	decode(block cipher.Block, kind, id string) (uint64, bool)
	shaped(text string) bool
}

// Codec encodes with the current secret and decodes with the current and previous secrets.
type Codec struct {
	blocks []cipher.Block
	style  style
}

// New derives the ID keys. Previous secrets only decode.
func New(format Format, current []byte, previous ...[]byte) (*Codec, error) {
	chosen, err := format.style()
	if err != nil {
		return nil, err
	}

	blocks, err := subkey.Ciphers(info, current, previous)
	if err != nil {
		return nil, fmt.Errorf("record ID keys: %w", err)
	}

	return &Codec{blocks: blocks, style: chosen}, nil
}

// Encode returns the ID of one record. The same record always has the same ID.
func (c *Codec) Encode(kind string, index uint64) (string, error) {
	if index > MaxIndex {
		return "", errIndex
	}

	return c.style.encode(c.blocks[0], kind, index), nil
}

// Decode returns the record index, or false when id does not name one of the count records of this kind.
func (c *Codec) Decode(kind, id string, count uint64) (uint64, bool) {
	if !c.style.shaped(id) {
		return 0, false
	}

	for _, block := range c.blocks {
		index, ok := c.style.decode(block, kind, id)
		if ok && index < count {
			return index, true
		}
	}

	return 0, false
}

// Shaped reports whether text looks like an ID, without checking that it decodes.
func (c *Codec) Shaped(text string) bool {
	return c.style.shaped(text)
}

func (f Format) style() (style, error) { //nolint:ireturn // The style is the variation point.
	for _, prefix := range f.Prefixes {
		if !validPrefix(prefix) {
			return nil, fmt.Errorf("%q: %w", prefix, errPrefix)
		}
	}

	switch f.Style {
	case "", UUID:
		return uuidStyle{}, nil
	case Integer:
		return integerStyle{}, nil
	case Prefixed:
		return prefixedStyle{prefixes: f.Prefixes}, nil
	default:
		return nil, fmt.Errorf("%q: %w", f.Style, errStyle)
	}
}

// plain is the block that every encrypted style seals. Its fixed bytes prove that a decrypted value is genuine.
func plain(kind string, index uint64) [16]byte {
	var block [16]byte

	sum := sha256.Sum256([]byte(kindPrefix + kind))
	copy(block[:4], sum[:])
	binary.BigEndian.PutUint64(block[variantByte:], index)
	block[versionByte] = versionBits
	block[variantByte] = variantBits

	return block
}

// verify returns the index of a decrypted block, or false when it was not sealed for this kind.
func verify(block [16]byte, kind string) (uint64, bool) {
	index := binary.BigEndian.Uint64(block[variantByte:]) & MaxIndex

	return index, block == plain(kind, index)
}
