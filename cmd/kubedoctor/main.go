package main

import (
	"fmt"
	"os"

	"github.com/markusewalker/kubedoctor/internal/cli"
)

func main() {
	err := cli.Execute()
	if err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(cli.ExitCode(err))
	}
}
