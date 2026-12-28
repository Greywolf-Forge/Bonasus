//go:build bts319 && libgodot && (linux || windows) && amd64 && cgo

// SPDX-License-Identifier: MIT
package main

import (
	"image/jpeg"
	"os"

	"bonasusx5/internal/session"
)

func (b *worldLink) gameFiles(s *singlePlayerSaves) session.GameFiles {
	return session.GameFiles{
		Save: s.saveAs,
		CaptureJPEG: func(name string) error {
			return createGameOutput(s.directory, name, ".jpg", func(f *os.File) error {

				reply := b.geometryRequest(geometryRequest{operation: captureWorldClient})
				if reply.err != nil {
					return reply.err
				}
				return jpeg.Encode(f, reply.pixels, nil)
			})
		},
	}
}
