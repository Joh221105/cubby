// Package updatesig signs and verifies Cubby's self-update archives.
//
// A release publishes "<archive>.sig" next to each update archive: two lines
// of base64, both Ed25519 signatures by the release key.
//
//   - The first signs the archive's SHA-256 digest. Wails's updater checks it
//     against the digest of the bytes it downloads.
//   - The second signs Statement(version, archive name, digest), so a genuine
//     archive can't be offered as another version or platform: a release page
//     that attaches an old archive under a newer tag, to downgrade every
//     installed Cubby, fails here. Cubby checks it before offering an update.
//
// The app pins PublicKey (D-051). The private key lives in the GitHub secret
// CUBBY_UPDATE_SIGNING_KEY (and its owner's keychain), never in the repository.
package updatesig

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"strings"
)

// PublicKey is the key every update must be signed with, base64.
const PublicKey = "R+q4ucFkTisqIqKWCWNed8aNBlcge5Ce58GyLbwYyFc="

// Ext is the extension of a signature file, added to the archive's name.
const Ext = ".sig"

// Algo is the updater's name for the digest signature: Ed25519 over the raw
// digest.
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

// Statement is what the second signature covers: which release version and
// archive a digest belongs to. The archive name carries the platform.
func Statement(version, archive string, digest []byte) []byte {
	return []byte("cubby-update/1\n" + version + "\n" + archive + "\n" + hex.EncodeToString(digest) + "\n")
}

// Sign returns the signature file for an archive of a release.
func Sign(key ed25519.PrivateKey, version, archive string, digest []byte) []byte {
	enc := base64.StdEncoding.EncodeToString
	return []byte(enc(ed25519.Sign(key, digest)) + "\n" + enc(ed25519.Sign(key, Statement(version, archive, digest))) + "\n")
}

// Signatures is a parsed signature file.
type Signatures struct {
	Digest    []byte // over the archive's digest
	Statement []byte // over Statement(version, archive, digest)
}

// ParseSignatures reads a signature file.
func ParseSignatures(file []byte) (Signatures, error) {
	lines := strings.Fields(string(file))
	if len(lines) != 2 {
		return Signatures{}, fmt.Errorf("the signature file has %d lines; it should have 2", len(lines))
	}
	var sigs [2][]byte
	for i, line := range lines {
		sig, err := base64.StdEncoding.DecodeString(line)
		if err != nil {
			return Signatures{}, fmt.Errorf("the signature isn't base64: %w", err)
		}
		if len(sig) != ed25519.SignatureSize {
			return Signatures{}, fmt.Errorf("a signature is %d bytes; Ed25519 signatures are %d", len(sig), ed25519.SignatureSize)
		}
		sigs[i] = sig
	}
	return Signatures{Digest: sigs[0], Statement: sigs[1]}, nil
}

// ErrBadSignature means a signature doesn't match under the key.
var ErrBadSignature = errors.New("the signature doesn't match")

// VerifyStatement checks that the release key said this archive, with this
// digest, is this version.
func VerifyStatement(publicKey []byte, version, archive string, digest []byte, sigs Signatures) error {
	if len(publicKey) != ed25519.PublicKeySize {
		return fmt.Errorf("the public key is %d bytes; Ed25519 keys are %d", len(publicKey), ed25519.PublicKeySize)
	}
	if !ed25519.Verify(publicKey, Statement(version, archive, digest), sigs.Statement) {
		return fmt.Errorf("%w: it wasn't signed as %s of version %s", ErrBadSignature, archive, version)
	}
	return nil
}

// Verify checks both signatures in a signature file.
func Verify(publicKey []byte, version, archive string, digest, file []byte) error {
	sigs, err := ParseSignatures(file)
	if err != nil {
		return err
	}
	if err := VerifyStatement(publicKey, version, archive, digest, sigs); err != nil {
		return err
	}
	if !ed25519.Verify(publicKey, digest, sigs.Digest) {
		return ErrBadSignature
	}
	return nil
}
