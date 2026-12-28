//go:build bts319 && linux && amd64 && cgo

package script

import _ "embed"

//go:embed replay_maps.py
var replayMaps string
