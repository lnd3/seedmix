// Command seedmix-sshkey is `seedmix sshkey` under its own name, for
// `go install`; see internal/cli/sshkey.
package main

import (
	"os"

	"github.com/lnd3/seedmix/internal/cli/sshkey"
)

func main() { os.Exit(sshkey.Main("seedmix-sshkey", os.Args[1:])) }
