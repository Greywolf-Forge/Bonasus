// SPDX-License-Identifier: MIT
package window

import "bonasusx5/internal/nap"

func modelPixelUpload(t *nap.NIFSourceTexture, v nap.NIFPixelData) (currentSourceTextureUpload, error) {
	return currentSourceTextureUploadPlan(v, nap.SourceTexturePreferences{
		PixelLayout: t.PixelLayout, AlphaFormat: t.AlphaFormat, MipMapFormat: t.MipMapFormat})
}
