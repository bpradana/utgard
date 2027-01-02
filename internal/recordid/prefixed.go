package recordid

import (
	"crypto/cipher"
	"strings"

	"github.com/bpradana/utgard/internal/base62"
)

const (
	lowercase         = "abcdefghijklmnopqrstuvwxyz"
	maxPrefixLength   = 16
	shortPrefixLength = 3
)

type prefixedStyle struct {
	prefixes map[string]string
}

func (s prefixedStyle) encode(cipherBlock cipher.Block, kind string, index uint64) string {
	block := plain(kind, index)
	cipherBlock.Encrypt(block[:], block[:])

	return s.prefix(kind) + "_" + base62.Encode(block)
}

func (s prefixedStyle) decode(cipherBlock cipher.Block, kind, id string) (uint64, bool) {
	prefix, sealed, _ := strings.Cut(id, "_")

	block, ok := base62.Decode(sealed)
	if !ok || prefix != s.prefix(kind) {
		return 0, false
	}

	cipherBlock.Decrypt(block[:], block[:])

	return verify(block, kind)
}

func (prefixedStyle) shaped(text string) bool {
	prefix, sealed, _ := strings.Cut(text, "_")

	return validPrefix(prefix) && base62.Shaped(sealed)
}

// prefix returns the configured prefix, or the first letter and the next consonants of the kind: usr for users.
func (s prefixedStyle) prefix(kind string) string {
	configured, ok := s.prefixes[kind]
	if ok {
		return configured
	}

	letters := strings.Map(onlyLetters, strings.ToLower(kind))
	if letters == "" {
		return "id"
	}

	consonants := letters[:1] + strings.Map(dropVowels, letters[1:])
	if len(consonants) < shortPrefixLength {
		return letters[:min(len(letters), maxPrefixLength)]
	}

	return consonants[:shortPrefixLength]
}

func onlyLetters(char rune) rune {
	if strings.ContainsRune(lowercase, char) {
		return char
	}

	return -1
}

func dropVowels(char rune) rune {
	if strings.ContainsRune("aeiou", char) {
		return -1
	}

	return char
}

func validPrefix(prefix string) bool {
	return prefix != "" && len(prefix) <= maxPrefixLength && strings.Trim(prefix, lowercase) == ""
}
