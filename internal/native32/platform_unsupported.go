//go:build (!linux || !amd64) && !windows

// SPDX-License-Identifier: MIT
package native32

import "errors"

var errPlatform = errors.New("native32 platform storage is not implemented for this target")

func mapMemory(int) ([]byte, error) { return nil, errPlatform }
func unmapMemory([]byte) error      { return errPlatform }
func mappingAddress([]byte) uint64  { return 0 }
func fillGUID([]byte) (int, error)  { return 0, errPlatform }
