// SPDX-License-Identifier: MIT
package presentation

import (
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
	"time"
)

func (s *EngineSettings) MapFrameLimit(profile int, uncapped bool) (int, error) {
	if text, ok := s.Text("FrameCap"); ok {

		cap, err := strconv.ParseUint(text, 10, 32)
		if err != nil || cap > uint64(time.Second) {
			return 0, fmt.Errorf("invalid FrameCap %q: expected a nonnegative FPS with a representable period", text)
		}
		if cap > 0 && (profile == 0 || int(cap) < profile) {
			profile = int(cap)
		}
	}
	if uncapped {
		return 0, nil
	}
	return profile, nil
}

type TextureSampling struct {
	WorldBias, UIBias float32
	Anisotropy        int
	SharpenDetail     bool
	DetailMarker      [8]byte

	PreviewTarget [2]uint16
}

func (s *EngineSettings) TextureSampling() (TextureSampling, error) {
	text, ok := s.Text("TextureSampling")
	if !ok {
		return TextureSampling{}, nil
	}
	fields := strings.Fields(text)
	var out TextureSampling
	if (len(fields) != 5 && len(fields) != 7) || len(fields[4]) != hex.EncodedLen(len(out.DetailMarker)) {
		return TextureSampling{}, fmt.Errorf("invalid TextureSampling %q", text)
	}
	var bias [2]float32
	if err := settingFloats("TextureSampling", bias[:], fields[:2]); err != nil {
		return TextureSampling{}, err
	}
	level, err := strconv.ParseUint(fields[2], 10, 32)
	if err != nil || level == 0 || level > 16 || level&(level-1) != 0 {
		return TextureSampling{}, fmt.Errorf("invalid texture anisotropy %q", fields[2])
	}
	if fields[3] != "0" && fields[3] != "1" {
		return TextureSampling{}, fmt.Errorf("invalid terrain detail switch %q", fields[3])
	}
	if _, err := hex.Decode(out.DetailMarker[:], []byte(fields[4])); err != nil {
		return TextureSampling{}, fmt.Errorf("invalid terrain detail marker: %w", err)
	}
	if len(fields) == 7 {
		for i, v := range fields[5:] {
			dimension, err := strconv.ParseUint(v, 10, 16)
			if err != nil || dimension == 0 {
				return TextureSampling{}, fmt.Errorf("invalid preview target %q", fields[5:])
			}
			out.PreviewTarget[i] = uint16(dimension)
		}
	}
	out.WorldBias, out.UIBias = bias[0], bias[1]
	out.Anisotropy = int(level)
	out.SharpenDetail = fields[3] == "1"
	return out, nil
}
