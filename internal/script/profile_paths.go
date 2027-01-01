//go:build bts319 && x5modules && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package script

import (
	_ "embed"
	"os"
)

//go:embed profile_paths.py
var profileScript string

func init() {
	if os.Getenv("X5_CAMPAIGN_VIEW") != "" {
		profilePaths = "\n" + profileScript
	}
}
