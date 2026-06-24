package main

import (
	"fmt"
	"os"

	"github.com/nishi2go/default-browser-hook-linux/internal/cli"
)

func main() {
	if err := cli.Run(os.Args, os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
