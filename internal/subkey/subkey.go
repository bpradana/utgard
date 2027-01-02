// Package subkey derives independent keys from an engine secret.
package subkey

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/sha256"
	"fmt"
)

const length = 32

// Derive returns the 32-byte HKDF-SHA-256 key for info.
func Derive(secret []byte, info string) ([]byte, error) {
	key, err := hkdf.Key(sha256.New, secret, nil, info, length)
	if err != nil {
		return nil, fmt.Errorf("derive %s: %w", info, err)
	}

	return key, nil
}

// Ciphers returns one AES-256 cipher per secret, current first.
func Ciphers(info string, current []byte, previous [][]byte) ([]cipher.Block, error) {
	blocks := make([]cipher.Block, 0, 1+len(previous))

	for _, secret := range append([][]byte{current}, previous...) {
		key, err := Derive(secret, info)
		if err != nil {
			return nil, err
		}

		block, err := aes.NewCipher(key)
		if err != nil {
			return nil, fmt.Errorf("create cipher for %s: %w", info, err)
		}

		blocks = append(blocks, block)
	}

	return blocks, nil
}
