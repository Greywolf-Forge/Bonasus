//go:build !bts319 || !linux || !amd64 || !cgo

package main

import (
	"errors"
	"io"
)

func runSDK(command string, _ []string, _ io.Writer) error {
	return errors.New(command + " requires the Linux x64 BTS profile; build using tools/x5-sdk with -tags bts319")
}
