package main

import (
	"fmt"
	"os"

	"github.com/simulith/simulith/runtime/cli"
)

func main() {
	if err := cli.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
