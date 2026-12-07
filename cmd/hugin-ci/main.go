// Command hugin-ci runs local CI checks through global Git hooks.
package main

import (
	"os"

	"github.com/Tefouet/hugin-ci/internal/cli"
)

func main() {
	os.Exit(cli.Execute(os.Args[1:], os.Stdout, os.Stderr))
}
