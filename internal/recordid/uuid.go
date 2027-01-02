package recordid

import (
	"crypto/cipher"
	"encoding/hex"
	"strings"
)

const uuidLength = 36

type uuidStyle struct{}

// encode encrypts until the result is a version 4 UUID, which keeps the mapping reversible. It takes 64 rounds on
// average.
func (uuidStyle) encode(cipherBlock cipher.Block, kind string, index uint64) string {
	block := plain(kind, index)

	for {
		cipherBlock.Encrypt(block[:], block[:])

		if inDomain(&block) {
			break
		}
	}

	text := hex.EncodeToString(block[:])

	return text[:8] + "-" + text[8:12] + "-" + text[12:16] + "-" + text[16:20] + "-" + text[20:]
}

func (uuidStyle) decode(cipherBlock cipher.Block, kind, id string) (uint64, bool) {
	var block [16]byte

	_, err := hex.Decode(block[:], []byte(strings.ReplaceAll(id, "-", "")))
	if err != nil || !inDomain(&block) {
		return 0, false
	}

	for {
		cipherBlock.Decrypt(block[:], block[:])

		if inDomain(&block) {
			return verify(block, kind)
		}
	}
}

func (uuidStyle) shaped(text string) bool {
	if len(text) != uuidLength {
		return false
	}

	for position := range len(text) {
		if !fitsUUID(position, text[position]) {
			return false
		}
	}

	return true
}

func fitsUUID(position int, char byte) bool {
	switch position {
	case 8, 13, 18, 23:
		return char == '-'
	default:
		return strings.IndexByte("0123456789abcdefABCDEF", char) >= 0
	}
}

func inDomain(block *[16]byte) bool {
	return block[versionByte]&versionMask == versionBits && block[variantByte]&variantMask == variantBits
}
