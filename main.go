package main

import (
	"os"

	"github.com/mchisolm0/gh-ddupes/internal/bootstrap"
)

func main() {
	os.Exit(bootstrap.Run(os.Args[1:]))
}
