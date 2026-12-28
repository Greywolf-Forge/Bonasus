//go:build x5portable && linux && amd64

// SPDX-License-Identifier: MIT

package hostenv

import "os"

func init() {
	const key = "LD_LIBRARY_PATH"
	if path, ok := os.LookupEnv(key); ok {
		libraries = []string{key + "=" + path}
		if err := os.Unsetenv(key); err != nil {
			panic(err)
		}
	}
}
