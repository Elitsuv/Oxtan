package main

import (
	"os"

	"github.com/Elitsuv/Oxtan/internal/cli"
)

func main() {
	os.Exit(cli.Main(os.Args[1:]))
}
