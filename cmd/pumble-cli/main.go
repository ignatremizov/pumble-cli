// Command pumble-cli provides the pumble CLI entrypoint.
package main

import (
	"context"
	"os"

	"github.com/ignat/pumble-cli/internal/cli"
)

func main() {
	os.Exit(cli.Execute(context.Background(), os.Args[1:], cli.StandardIO()))
}
