// Command cubby validates and manages Cubby apps from a terminal.
package main

import (
	"os"

	"github.com/Joh221105/cubby/internal/cli"
)

func main() {
	os.Exit(cli.Run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}
