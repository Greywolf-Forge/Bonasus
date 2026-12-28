//go:build bink && amd64 && cgo

// SPDX-License-Identifier: MIT
package bink

import "path/filepath"

const avConfigurationSHA = "458ec74f8304921cf2091d0955d794627244d050b5ce8e6232f46ceceb6dc14f"

var portableAV = map[string]struct{ file, sha string }{
	"avcodec":    {"avcodec-63.dll", "d8d0a0f71a8dcc7fb3214a57d0b71e5ee8e672d690b7f052a1a54adce9002f06"},
	"avformat":   {"avformat-63.dll", "090a2b21c1accec1e57405e4534ddbee49e02cef61d627fb054d89cc31cdecc3"},
	"avutil":     {"avutil-61.dll", "f6e3f31a5dd4b687320b19c8ef74eb96674ad080235b10adf9c608bdf1cbbd75"},
	"swresample": {"swresample-7.dll", "95d0b35ac8ffba5a177ce88553196e949c12296f829ef67fa671df6bc843aa67"},
	"swscale":    {"swscale-10.dll", "b8d1157e30bd708905963fd87967f77cf1214b5ded6becc92f3fc3fa060c0211"},
}

func portableLocation(dir, file string) string { return filepath.Join(dir, file) }
