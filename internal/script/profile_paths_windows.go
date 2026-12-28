//go:build bts319 && x5modules && amd64 && cgo

// SPDX-License-Identifier: MIT
package script

import (
	_ "embed"
	"os"
)

//go:embed profile_paths_windows.py
var profileScript string

func init() {
	if os.Getenv("X5_CAMPAIGN_DIR") != "" {
		profilePaths = "\n" + profileScript
	}
}
