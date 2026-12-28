//go:build !bts319 || !linux || !amd64 || !cgo

package main

import (
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/save"
)

func inspectSaveSDK(string, []byte, int64, string, saveStage, string, string, resumeOptions) (*save.Envelope, *saveInitDisplay, error) {
	return nil, nil, gamecore.ErrUnavailable
}
