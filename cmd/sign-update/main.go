// Command sign-update signs Cubby's self-update archives for a release:
//
//	CUBBY_UPDATE_SIGNING_KEY=<base64 seed> go run ./cmd/sign-update -version 1.2.3 FILE...
//
// For each FILE it writes FILE.sig (see internal/updatesig), signing both the
// archive's digest and which version and archive it is, then checks the
// result against the public key the app pins. A key that doesn't match fails
// here, rather than shipping updates no installed Cubby would accept.
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Joh221105/cubby/internal/updatesig"
)

const keyEnv = "CUBBY_UPDATE_SIGNING_KEY"

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "sign-update:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	flags := flag.NewFlagSet("sign-update", flag.ContinueOnError)
	version := flags.String("version", "", "the release's version, without a leading v (1.2.3)")
	if err := flags.Parse(args); err != nil {
		return err
	}
	files := flags.Args()
	if *version == "" || len(files) == 0 {
		return fmt.Errorf("no version or no files; usage: %s=<key> sign-update -version 1.2.3 FILE", keyEnv)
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
		archive := filepath.Base(name)
		// The app offers the release's tag as the version; an archive named
		// for another version would never verify there.
		if !strings.HasPrefix(archive, "Cubby-"+*version+"-") {
			return fmt.Errorf("%s isn't named for version %s", archive, *version)
		}
		f, err := os.Open(name)
		if err != nil {
			return err
		}
		digest, err := updatesig.Digest(f)
		_ = f.Close()
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		sig := updatesig.Sign(key, *version, archive, digest)
		if err := updatesig.Verify(pinned, *version, archive, digest, sig); err != nil {
			return fmt.Errorf("%s: %s doesn't match the public key Cubby pins (internal/updatesig.PublicKey): %w", name, keyEnv, err)
		}
		if err := os.WriteFile(name+updatesig.Ext, sig, 0o644); err != nil {
			return err
		}
		fmt.Printf("signed %s as version %s\n", archive, *version)
	}
	return nil
}
