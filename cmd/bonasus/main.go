//go:build x5bundle && linux && amd64

// SPDX-License-Identifier: MIT

package main

import (
	_ "embed"
	"fmt"
	"os"

	"bonasusx5/internal/portable"
)

//go:embed runtime.zip
var payload string

var version string

func main() {
	if err := portable.Run(payload, version, os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "Bonasus:", err)
		os.Exit(1)
	}
}
