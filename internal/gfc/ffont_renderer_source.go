// SPDX-License-Identifier: MIT
package gfc

import "bonasusx5/internal/nap"

type FFontOnscreenColorBufferSource interface {
	WithCurrentOnscreenColorBuffer(read func(nap.Current2DBufferReference) error) error
}

type FFontRendererSource interface {
	CurrentFFontRenderer() (FFontOnscreenColorBufferSource, error)
}
