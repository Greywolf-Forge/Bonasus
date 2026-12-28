//go:build ((x5portable && linux) || windows) && bink && amd64 && cgo

// SPDX-License-Identifier: MIT

package bink

import "C"

import (
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"bonasusx5/internal/platform"
)

//export x5PortableAVOrigin
func x5PortableAVOrigin(component, origin, configuration *C.char) C.int {
	exe, err := os.Executable()
	pin, ok := portableAV[C.GoString(component)]
	if err != nil || !ok || configuration == nil || fmt.Sprintf("%x", sha256.Sum256([]byte(C.GoString(configuration)))) != avConfigurationSHA {
		return 0
	}
	path := portableLocation(filepath.Dir(exe), pin.file)
	if C.GoString(origin) != path {
		return 0
	}
	st, err := os.Lstat(path)
	if err != nil || !st.Mode().IsRegular() {
		return 0
	}
	f, err := platform.OpenImage(path)
	if err != nil {
		return 0
	}
	defer f.Close()
	if opened, err := f.Stat(); err != nil || !os.SameFile(st, opened) {
		return 0
	}
	h := sha256.New()
	if _, err = io.Copy(h, f); err != nil || fmt.Sprintf("%x", h.Sum(nil)) != pin.sha {
		return 0
	}
	return 1
}
