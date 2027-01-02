package arcade

import (
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"time"

	"github.com/bpradana/utgard/experimental/arcade/internal/blocks"
)

const (
	tokenLifetime = 2 * time.Hour
	tokenVersion  = "blocks/1"
)

var (
	errToken   = errors.New("session is not valid")
	errExpired = errors.New("session has expired")
)

// session is the content of a token. It has a fixed size.
type session struct {
	Issued int64 // Unix seconds.
	Game   blocks.Game
}

// seal encrypts a game with AES-256-GCM and a random nonce. An old token stays valid until it expires, so a visitor can
// go back in a game. That is harmless, because the prize is a decoy key.
func seal(key []byte, game blocks.Game, now time.Time) (string, error) {
	aead, err := newAEAD(key)
	if err != nil {
		return "", err
	}

	plain, err := binary.Append(nil, binary.BigEndian, session{Issued: now.Unix(), Game: game})
	if err != nil {
		return "", fmt.Errorf("encode session: %w", err)
	}

	// The cipher adds its own random nonce.
	sealed := aead.Seal(nil, nil, plain, []byte(tokenVersion)) //nolint:gosec // See above.

	return base64.RawURLEncoding.EncodeToString(sealed), nil
}

// open accepts only what seal returned for the same key.
func open(key []byte, token string, now time.Time) (blocks.Game, error) {
	aead, err := newAEAD(key)
	if err != nil {
		return blocks.Game{}, err
	}

	sealed, err := base64.RawURLEncoding.Strict().DecodeString(token)
	if err != nil {
		return blocks.Game{}, errToken
	}

	plain, err := aead.Open(nil, nil, sealed, []byte(tokenVersion))
	if err != nil {
		return blocks.Game{}, errToken
	}

	var found session

	_, err = binary.Decode(plain, binary.BigEndian, &found)
	if err != nil {
		return blocks.Game{}, errToken
	}

	if now.Sub(time.Unix(found.Issued, 0)) > tokenLifetime {
		return blocks.Game{}, errExpired
	}

	return found.Game, nil
}

func newAEAD(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("create session cipher: %w", err)
	}

	aead, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return nil, fmt.Errorf("create session cipher: %w", err)
	}

	return aead, nil
}
