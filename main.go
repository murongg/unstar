package main

import (
	"os"

	"github.com/murongg/unstar/cmd"
)

func main() {
	os.Exit(cmd.Main(os.Args[1:], os.Getenv, os.UserHomeDir, os.Stdout, os.Stderr))
}
