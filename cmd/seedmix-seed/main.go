// Command seedmix-seed is `seedmix seed` under its own name, for
// `go install`; see internal/cli/seed.
package main

import (
	"os"

	"github.com/lnd3/seedmix/internal/cli/seed"
)

func main() { os.Exit(seed.Main("seedmix-seed", os.Args[1:])) }
