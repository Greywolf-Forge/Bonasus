//go:build bts319 && x5modules && !libgodot && amd64 && cgo

// SPDX-License-Identifier: MIT
package main

func confirmUnisolatedMod(string) (bool, error) { return false, errNamespaceDenied }
