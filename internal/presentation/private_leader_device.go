// SPDX-License-Identifier: MIT
package presentation

type PrivateLeaderheadDevice interface {
	PrivateLeaderheadShaderVersions() (vertex, pixel uint32, err error)
	PrivateLeaderheadHardwareGuard() (bool, error)
}
