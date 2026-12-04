// Command wd2law is a project-management toolkit for AI coding agents.
package main

import (
	"os"

	"github.com/lesismal/wd2law/internal/cli"
)

func main() {
	os.Exit(cli.Main(os.Args[1:], os.Stdout, os.Stderr))
}
