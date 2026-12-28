//go:build x5portable && bink && linux && amd64 && cgo

// SPDX-License-Identifier: MIT

package bink

import "path/filepath"

const avConfigurationSHA = "172e8a56247093d54ea32a186e1616ece8be96765e75e2ba73a342b6bbfc5372"

var portableAV = map[string]struct{ file, sha string }{
	"avcodec":    {"libavcodec.so.63", "caa9043da4ca1ccf75ce33ae8fc888a4eb5f08c9ea20f73be2ecbd492862bbf1"},
	"avformat":   {"libavformat.so.63", "f47eaefb226398c60dbb99895d60e9f16472273f1035e6e8939615d04f88a221"},
	"avutil":     {"libavutil.so.61", "53b0e5b212a3c63ad5cb8081438687b6d8b05902c1c47dcf36317845fdeec4d1"},
	"swresample": {"libswresample.so.7", "d8c2ebefcdf4f09a28234b549c1d3560a897466918f42d21bbc568d2f37b422b"},
	"swscale":    {"libswscale.so.10", "3c213944fe26742de5f252c79d31290487d5bc36eb2534691259b071365444f6"},
}

func portableLocation(dir, file string) string { return filepath.Join(dir, "lib", file) }
