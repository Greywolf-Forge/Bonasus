//go:build !x5modules || !bts319 || (!linux && !windows) || !amd64 || !cgo

// SPDX-License-Identifier: MIT

package gamecore

func localAdapterPin(rulesPair) (string, error) { return "", ErrUnavailable }
