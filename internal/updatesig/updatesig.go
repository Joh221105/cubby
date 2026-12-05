// Package updatesig signs and verifies Cubby's self-update archives.
//
// A release signs the SHA-256 digest of each update archive with an Ed25519
// key and publishes the signature next to it as "<archive>.sig", base64 text.
// The app pins PublicKey and refuses an update whose signature doesn't verify
// under it (D-051). The private key lives in the GitHub secret
// CUBBY_UPDATE_SIGNING_KEY (and its owner's keychain), never in the repository.
package updatesig

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"strings"
)

// PublicKey is the key every update must be signed with, base64.
const PublicKey = "R+q4ucFkTisqIqKWCWNed8aNBlcge5Ce58GyLbwYyFc="

// Ext is the extension of a signature file, added to the archive's name.
const Ext = ".sig"

// Algo is the updater's name for the scheme: Ed25519 over the raw digest.
const Algo = "ed25519"

// PublicKeyBytes returns PublicKey decoded.
func PublicKeyBytes() []byte {
	key, err := base64.StdEncoding.DecodeString(PublicKey)
	if err != nil || len(key) != ed25519.PublicKeySize {
		panic("updatesig: PublicKey isn't a base64 Ed25519 public key")
	}
	return key
}

// ParsePrivateKey reads a private key given as its base64 32-byte seed.
func ParsePrivateKey(encoded string) (ed25519.PrivateKey, error) {
	seed, err := base64.StdEncoding.DecodeString(strings.TrimSpace(encoded))
	if err != nil {
		return nil, fmt.Errorf("the signing key isn't base64: %w", err)
	}
	if len(seed) != ed25519.SeedSize {
		return nil, fmt.Errorf("the signing key is %d bytes; an Ed25519 seed is %d", len(seed), ed25519.SeedSize)
	}
	return ed25519.NewKeyFromSeed(seed), nil
}

// Digest returns the SHA-256 digest of r's contents.
func Digest(r io.Reader) ([]byte, error) {
	h := sha256.New()
	if _, err := io.Copy(h, r); err != nil {
		return nil, err
	}
	return h.Sum(nil), nil
}

// Sign returns the signature file's contents for an archive with this digest.
func Sign(key ed25519.PrivateKey, digest []byte) []byte {
	return []byte(base64.StdEncoding.EncodeToString(ed25519.Sign(key, digest)) + "\n")
}

// ParseSignature reads a signature file's contents.
func ParseSignature(file []byte) ([]byte, error) {
	sig, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(file)))
	if err != nil {
		return nil, fmt.Errorf("the signature isn't base64: %w", err)
	}
	if len(sig) != ed25519.SignatureSize {
		return nil, fmt.Errorf("the signature is %d bytes; Ed25519 signatures are %d", len(sig), ed25519.SignatureSize)
	}
	return sig, nil
}

// ErrBadSignature means a signature doesn't match the digest under the key.
var ErrBadSignature = errors.New("the signature doesn't match")

// Verify checks a signature file's contents against a digest and public key.
func Verify(publicKey, digest, file []byte) error {
	sig, err := ParseSignature(file)
	if err != nil {
		return err
	}
	if len(publicKey) != ed25519.PublicKeySize {
		return fmt.Errorf("the public key is %d bytes; Ed25519 keys are %d", len(publicKey), ed25519.PublicKeySize)
	}
	if !ed25519.Verify(publicKey, digest, sig) {
		return ErrBadSignature
	}
	return nil
}
