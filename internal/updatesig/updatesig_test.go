package updatesig_test

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"strings"
	"testing"

	"github.com/Joh221105/cubby/internal/updatesig"
)

func newKey(t *testing.T) (ed25519.PublicKey, string) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return pub, base64.StdEncoding.EncodeToString(priv.Seed())
}

func TestSignAndVerify(t *testing.T) {
	pub, seed := newKey(t)
	key, err := updatesig.ParsePrivateKey(seed + "\n") // as pasted into a secret
	if err != nil {
		t.Fatal(err)
	}
	digest, err := updatesig.Digest(strings.NewReader("Cubby.app"))
	if err != nil {
		t.Fatal(err)
	}
	file := updatesig.Sign(key, digest)
	if err := updatesig.Verify(pub, digest, file); err != nil {
		t.Fatalf("Verify: %v", err)
	}

	other, _ := updatesig.Digest(strings.NewReader("Cubby.app, changed"))
	if err := updatesig.Verify(pub, other, file); !errors.Is(err, updatesig.ErrBadSignature) {
		t.Errorf("another archive's digest: got %v, want ErrBadSignature", err)
	}
	stranger, _ := newKey(t)
	if err := updatesig.Verify(stranger, digest, file); !errors.Is(err, updatesig.ErrBadSignature) {
		t.Errorf("another key: got %v, want ErrBadSignature", err)
	}
}

func TestRefusesMalformedInput(t *testing.T) {
	for _, seed := range []string{"", "not base64!", base64.StdEncoding.EncodeToString(make([]byte, 64))} {
		if _, err := updatesig.ParsePrivateKey(seed); err == nil {
			t.Errorf("ParsePrivateKey(%q) accepted it", seed)
		}
	}
	pub, _ := newKey(t)
	for _, file := range []string{"", "%%%", base64.StdEncoding.EncodeToString([]byte("short"))} {
		if err := updatesig.Verify(pub, make([]byte, 32), []byte(file)); err == nil {
			t.Errorf("Verify accepted signature file %q", file)
		}
	}
}

func TestPublicKeyIsValid(t *testing.T) {
	if got := len(updatesig.PublicKeyBytes()); got != ed25519.PublicKeySize {
		t.Fatalf("PublicKey is %d bytes", got)
	}
}
