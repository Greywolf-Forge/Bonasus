//go:build bts319 && x5modules && (linux || windows) && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

/*
#include <stddef.h>
int x5_capture_in_host_scope(char *, size_t);
*/
import "C"

import (
	"fmt"
	"os"
)

//export x5_game_capture_jpeg_v1
func x5_game_capture_jpeg_v1(path *C.char, length C.size_t) C.int {
	return C.x5_capture_in_host_scope(path, length)
}

//export x5_write_viewport_jpeg
func x5_write_viewport_jpeg(path *C.char, length C.size_t) C.int {
	client := activeClient.Load()
	if client == nil || Check(client.provider) != nil {
		return 0
	}
	h := client.host
	if h.gameFiles == nil || h.gameFiles.CaptureJPEG == nil || h.shuttingDown {
		fmt.Fprintln(os.Stderr, "viewport JPEG requires an active game window")
		return 0
	}
	name, err := h.gameFilename(path, length)
	if err == nil {
		err = h.gameFiles.CaptureJPEG(name)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "viewport JPEG %q: %v\n", name, err)
		return 0
	}
	return 1
}
