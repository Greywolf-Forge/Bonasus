// SPDX-License-Identifier: MIT
package window

import (
	"fmt"
	"slices"

	"bonasusx5/internal/nap"
)

type currentSourcePixelBytes struct {
	offset uint32
	data   []byte
}

type currentSourceTextureRegion struct {
	x, y, width, height uint32
	rgba                []byte
}

type currentSourceTextureKnownUpload struct {
	width, height  uint32
	rendererFormat uint32
	nativeFormat   int32
	regions        []currentSourceTextureRegion
	knownBytes     uint64
	complete       bool
}

func currentSourceTextureKnownRGBAPlan(v nap.NIFPixelData, spans []currentSourcePixelBytes, preferences nap.SourceTexturePreferences) (currentSourceTextureKnownUpload, error) {
	return currentSourceTextureKnownRGBAPlanWithDefaultMips(v, spans, preferences, nil)
}

func currentSourceTextureKnownRGBAPlanWithDefaultMips(v nap.NIFPixelData, spans []currentSourcePixelBytes, preferences nap.SourceTexturePreferences, readDefaultMips func() (bool, error)) (currentSourceTextureKnownUpload, error) {
	unsupported := func(reason string) (currentSourceTextureKnownUpload, error) {
		return currentSourceTextureKnownUpload{}, &nap.UnsupportedCurrent{Operation: "source known-region upload: " + reason}
	}
	if len(v.Pixels) != 0 {
		return unsupported("layout must not contain a synthesized dense pixel buffer")
	}
	bgra, width, height, err := currentSourceTextureRGBALayout(v)
	if err != nil {
		return currentSourceTextureKnownUpload{}, err
	}
	legacy := preferences == (nap.SourceTexturePreferences{PixelLayout: 2, AlphaFormat: 2, MipMapFormat: 0})
	generatedRGBA := !bgra && preferences == (nap.SourceTexturePreferences{PixelLayout: 3, AlphaFormat: 3, MipMapFormat: 0})
	defaultRGBA := !bgra && preferences == (nap.SourceTexturePreferences{PixelLayout: 6, AlphaFormat: 3, MipMapFormat: 2})
	if !legacy && !generatedRGBA && !defaultRGBA {
		return unsupported("requires RGBA32 selection 2/2/0 or 3/3/0, or default selection 6/3/2")
	}

	rowBytes := uint64(width) * 4
	limit := uint64(v.BytesPerFace)
	var merged []currentSourcePixelBytes
	var previousEnd uint64
	for i, span := range spans {
		begin, count := uint64(span.offset), uint64(len(span.data))
		if count == 0 || begin > limit || count > limit-begin {
			return unsupported("known byte span is empty or outside its physical allocation")
		}
		if i != 0 && begin < previousEnd {
			return unsupported("known byte spans must be ordered and non-overlapping")
		}
		if len(merged) != 0 && begin == previousEnd {
			last := &merged[len(merged)-1]
			last.data = append(last.data, span.data...)
		} else {
			merged = append(merged, currentSourcePixelBytes{offset: span.offset, data: slices.Clone(span.data)})
		}
		previousEnd = begin + count
	}
	upload := currentSourceTextureKnownUpload{
		width: width, height: height,
		rendererFormat: sourceTextureRendererBGRA32, nativeFormat: godotSourceTextureRGBA8,
	}
	for _, span := range merged {
		if span.offset%4 != 0 || len(span.data)%4 != 0 {
			return unsupported("known bytes do not cover whole four-byte texels")
		}
		upload.knownBytes += uint64(len(span.data))
		offset, consumed := uint64(span.offset), 0
		for consumed < len(span.data) {
			xBytes := offset % rowBytes
			count := min(uint64(len(span.data)-consumed), rowBytes-xBytes)
			row := currentSourceTextureRegion{
				x: uint32(xBytes / 4), y: uint32(offset / rowBytes),
				width: uint32(count / 4), height: 1,
				rgba: slices.Clone(span.data[consumed : consumed+int(count)]),
			}
			if bgra {
				for i := 0; i < len(row.rgba); i += 4 {
					row.rgba[i], row.rgba[i+2] = row.rgba[i+2], row.rgba[i]
				}
			}

			if n := len(upload.regions); n != 0 {
				last := &upload.regions[n-1]
				if last.x == row.x && last.width == row.width && last.y+last.height == row.y {
					last.rgba = append(last.rgba, row.rgba...)
					last.height++
				} else {
					upload.regions = append(upload.regions, row)
				}
			} else {
				upload.regions = append(upload.regions, row)
			}
			offset += count
			consumed += int(count)
		}
	}
	if upload.knownBytes > limit {
		return currentSourceTextureKnownUpload{}, fmt.Errorf("source known-byte coverage exceeds its checked extent")
	}
	upload.complete = upload.knownBytes == limit

	if defaultRGBA {
		useMips, err := currentSourceTextureMipPolicy(preferences.MipMapFormat, readDefaultMips)
		if err != nil {
			return currentSourceTextureKnownUpload{}, err
		}
		if useMips {
			return unsupported("actual DEFAULT mip policy requires generation outside the single-level known-region receiver")
		}
	}
	return upload, nil
}
