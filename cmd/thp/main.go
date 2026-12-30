// Command thp is The Happy Programmer's CLI.
package main

import (
	"os"

	"github.com/the-happy-programmer/thp-cli/internal/cli"
)

func main() {
	os.Exit(cli.Execute())
}
