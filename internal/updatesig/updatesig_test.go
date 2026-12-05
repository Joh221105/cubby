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

const archive = "Cubby-1.0.0-macos-universal-update.zip"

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
	file := updatesig.Sign(key, "1.0.0", archive, digest)
	if err := updatesig.Verify(pub, "1.0.0", archive, digest, file); err != nil {
		t.Fatalf("Verify: %v", err)
	}

	other, _ := updatesig.Digest(strings.NewReader("Cubby.app, changed"))
	stranger, _ := newKey(t)
	for name, check := range map[string]func() error{
		"another archive's digest": func() error { return updatesig.Verify(pub, "1.0.0", archive, other, file) },
		"another key":              func() error { return updatesig.Verify(stranger, "1.0.0", archive, digest, file) },
		// A genuine 1.0.0 archive offered as 9.9.9, to downgrade every Cubby.
		"another version": func() error { return updatesig.Verify(pub, "9.9.9", archive, digest, file) },
		"another platform": func() error {
			return updatesig.Verify(pub, "1.0.0", "Cubby-1.0.0-windows-amd64-update.zip", digest, file)
		},
	} {
		if err := check(); !errors.Is(err, updatesig.ErrBadSignature) {
			t.Errorf("%s: got %v, want ErrBadSignature", name, err)
		}
	}
}

func TestRefusesMalformedInput(t *testing.T) {
	for _, seed := range []string{"", "not base64!", base64.StdEncoding.EncodeToString(make([]byte, 64))} {
		if _, err := updatesig.ParsePrivateKey(seed); err == nil {
			t.Errorf("ParsePrivateKey(%q) accepted it", seed)
		}
	}
	pub, seed := newKey(t)
	key, _ := updatesig.ParsePrivateKey(seed)
	digest := make([]byte, 32)
	oneLine := strings.SplitN(string(updatesig.Sign(key, "1.0.0", archive, digest)), "\n", 2)[0]
	for _, file := range []string{"", "%%%\n%%%", base64.StdEncoding.EncodeToString([]byte("short")), oneLine} {
		if err := updatesig.Verify(pub, "1.0.0", archive, digest, []byte(file)); err == nil {
			t.Errorf("Verify accepted signature file %q", file)
		}
	}
}

func TestPublicKeyIsValid(t *testing.T) {
	if got := len(updatesig.PublicKeyBytes()); got != ed25519.PublicKeySize {
		t.Fatalf("PublicKey is %d bytes", got)
	}
}
