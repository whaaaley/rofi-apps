package main

import (
	"os"

	"github.com/whaaaley/rofi-apps/src/cli"
)

func main() {
	os.Exit(cli.Run(os.Args[1:], os.Getenv, os.Stdout, os.Stderr))
}
