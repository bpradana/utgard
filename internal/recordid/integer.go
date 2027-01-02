package recordid

import (
	"crypto/cipher"
	"encoding/binary"
	"strconv"
	"strings"
)

const (
	maxIntegerLength = 18
	firstStart       = 1_000
	startRange       = 900_000
)

type integerStyle struct{}

func (integerStyle) encode(cipherBlock cipher.Block, kind string, index uint64) string {
	return strconv.FormatUint(start(cipherBlock, kind)+index, 10)
}

func (integerStyle) decode(cipherBlock cipher.Block, kind, id string) (uint64, bool) {
	value, err := strconv.ParseUint(id, 10, 64)
	first := start(cipherBlock, kind)

	return value - first, err == nil && value >= first
}

// shaped accepts digits without a leading zero, so each record has one ID.
func (integerStyle) shaped(text string) bool {
	return text != "" && len(text) <= maxIntegerLength && text[0] != '0' && strings.Trim(text, "0123456789") == ""
}

// start returns the ID of the first record of a kind.
func start(cipherBlock cipher.Block, kind string) uint64 {
	block := plain(kind, MaxIndex)
	cipherBlock.Encrypt(block[:], block[:])

	return firstStart + binary.BigEndian.Uint64(block[:])%startRange
}
