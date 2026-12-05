// Command sign-update signs Cubby's self-update archives for a release:
//
//	CUBBY_UPDATE_SIGNING_KEY=<base64 seed> go run ./cmd/sign-update FILE...
//
// For each FILE it writes FILE.sig, then checks the signature against the
// public key the app pins (updatesig.PublicKey). A key that doesn't match it
// fails here, rather than shipping updates no installed Cubby would accept.
package main

import (
	"fmt"
	"os"

	"github.com/Joh221105/cubby/internal/updatesig"
)

const keyEnv = "CUBBY_UPDATE_SIGNING_KEY"

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "sign-update:", err)
		os.Exit(1)
	}
}

func run(files []string) error {
	if len(files) == 0 {
		return fmt.Errorf("no files to sign; usage: %s=<key> sign-update FILE", keyEnv)
	}
	encoded := os.Getenv(keyEnv)
	if encoded == "" {
		return fmt.Errorf("%s is empty", keyEnv)
	}
	key, err := updatesig.ParsePrivateKey(encoded)
	if err != nil {
		return err
	}
	pinned := updatesig.PublicKeyBytes()
	for _, name := range files {
		f, err := os.Open(name)
		if err != nil {
			return err
		}
		digest, err := updatesig.Digest(f)
		_ = f.Close()
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		sig := updatesig.Sign(key, digest)
		if err := updatesig.Verify(pinned, digest, sig); err != nil {
			return fmt.Errorf("%s: %s doesn't match the public key Cubby pins (internal/updatesig.PublicKey): %w", name, keyEnv, err)
		}
		if err := os.WriteFile(name+updatesig.Ext, sig, 0o644); err != nil {
			return err
		}
		fmt.Printf("signed %s\n", name)
	}
	return nil
}
