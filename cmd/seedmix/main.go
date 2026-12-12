// Command seedmix is seedmix's tools in one program, the one hearth
// installs (hearth links one command per product):
//
//	seedmix sshkey -f FILE [-C comment] [-mouse] [-a rounds]
//	seedmix seed [-mouse] [-o FILE]
//	seedmix hex [-n COUNT] [-mouse] BYTES
//	seedmix version
//
// seedmix-sshkey and seedmix-seed are the same tools under their own
// names, for `go install`.
package main

import (
	"fmt"
	"os"

	"github.com/lnd3/seedmix/internal/cli/hexcmd"
	"github.com/lnd3/seedmix/internal/cli/seed"
	"github.com/lnd3/seedmix/internal/cli/sshkey"
)

// version is set by build/build.sh (-X main.version=vX.Y.Z).
var version = "devel"

func usage() {
	fmt.Fprint(os.Stderr, `usage: seedmix COMMAND [options]

  sshkey   an Ed25519 SSH key from the OS's randomness mixed with yours
  seed     a device seed for a server nobody can ask, piped straight to it
  hex      random hex strings, e.g. 'seedmix hex 32' for 64 characters
  version  print the version

'seedmix COMMAND -h' shows a command's options.
`)
}

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	cmd, args := os.Args[1], os.Args[2:]
	switch cmd {
	case "sshkey":
		os.Exit(sshkey.Main("seedmix sshkey", args))
	case "seed":
		os.Exit(seed.Main("seedmix seed", args))
	case "hex":
		os.Exit(hexcmd.Main("seedmix hex", args))
	case "version", "-version", "--version":
		fmt.Println("seedmix", version)
	case "help", "-h", "-help", "--help":
		usage()
	default:
		fmt.Fprintf(os.Stderr, "seedmix: unknown command %q\n\n", cmd)
		usage()
		os.Exit(2)
	}
}
