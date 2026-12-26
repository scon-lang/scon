// Command scon-native reads, checks, hashes, evaluates and verifies SCON 0.1
// native .scon contracts directly in memory with zero JSON dependencies.
package main

import (
	"errors"
	"fmt"
	"os"

	"github.com/scon-lang/scon/internal/core"
)

func main() {
	err := core.RunCLI(os.Args[1:], os.Stdout)
	if err == nil {
		return
	}
	if errors.Is(err, core.ErrBlocked) {
		os.Exit(1)
	}
	fmt.Fprintln(os.Stderr, err)
	os.Exit(2)
}
