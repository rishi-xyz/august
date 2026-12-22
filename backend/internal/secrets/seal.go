package secrets

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"

	"github.com/google/uuid"
)

// KeyBytes is the size of the wrapping key and of every data key (AES-256).
const KeyBytes = 32

// errKey is a data key wrapped by a key other than the configured one.
var errKey = errors.New("the org's data key was wrapped by another AUGUST_SECRETS_KEY")

// key seals and opens with AES-256-GCM; the random nonce is in front of
// the ciphertext.
type key struct {
	aead cipher.AEAD
	// id names the key without revealing it.
	id string
}

func newKey(b []byte) (key, error) {
	if len(b) != KeyBytes {
		return key{}, fmt.Errorf("a key must be %d bytes, not %d", KeyBytes, len(b))
	}
	block, err := aes.NewCipher(b)
	if err != nil {
		return key{}, err
	}
	aead, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return key{}, err
	}
	sum := sha256.Sum256(append([]byte("august key id\x00"), b...))
	return key{aead: aead, id: hex.EncodeToString(sum[:8])}, nil
}

// SECURITY: every ciphertext is bound to where it belongs (the additional
// data), so one copied to another org, repository or name does not open.

func (k key) seal(plain []byte, place string) []byte {
	return k.aead.Seal(nil, nil, plain, []byte(place)) //nolint:gosec // G407: this AEAD takes no nonce, it makes a random one
}

func (k key) open(sealed []byte, place string) ([]byte, error) {
	return k.aead.Open(nil, nil, sealed, []byte(place))
}

func keyPlace(orgID uuid.UUID) string { return "org key " + orgID.String() }

func secretPlace(orgID, repoID uuid.UUID, name string) string {
	return "secret " + orgID.String() + " " + repoID.String() + " " + name
}

// newDataKey returns a random data key.
func newDataKey() []byte {
	b := make([]byte, KeyBytes)
	_, _ = rand.Read(b) // never fails (crypto/rand)
	return b
}
