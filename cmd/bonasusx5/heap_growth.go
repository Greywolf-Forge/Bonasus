// SPDX-License-Identifier: MIT
package main

import (
	"os"
	"runtime/debug"
)

func limitHeapGrowth() {
	if os.Getenv("GOGC") == "" {
		debug.SetGCPercent(50)
	}
}
