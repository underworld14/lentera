// Command lentera runs the checks of Lentera project lessons.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"

	"lentera/cli"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := cli.Command().ExecuteContext(ctx); err != nil {
		if !errors.Is(err, cli.ErrFailed) {
			fmt.Fprintf(os.Stderr, "lentera: %s\n", err)
		}
		os.Exit(1)
	}
}
