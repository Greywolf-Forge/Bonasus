// SPDX-License-Identifier: MIT

package hostenv

import "os"

var libraries []string

const PackageVersion = "X5_PACKAGE_VERSION"
const OfflineKey = "X5_OFFLINE"

func Offline() bool { return os.Getenv(OfflineKey) == "1" }

func WithLibraries(env []string) []string {
	return append(env, libraries...)
}

func Child() []string {
	return WithLibraries(os.Environ())
}
