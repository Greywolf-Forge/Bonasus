// SPDX-License-Identifier: MIT
package userprofile

import (
	"errors"
	"slices"
)

func InitialRecord(player, graphics []bool) ([]byte, error) {
	if len(player) == 0 || len(graphics) == 0 {
		return nil, errors.New("missing initial profile options")
	}
	profile := Profile{
		Name:   "Default Profile",
		Player: slices.Clone(player), Graphics: slices.Clone(graphics),
		AA: 1, Speaker: "Stereo",
		Master: Audio{Volume: 20}, Music: Audio{Volume: 15}, Effects: Audio{Volume: 20},
		Speech: Audio{Volume: 15}, Ambience: Audio{Volume: 15}, Interface: Audio{Volume: 15},
		CaptureVolume: 67, PlaybackVolume: 67, GlobeLayer: -1, GlobeOption: -1, Scores: true,
		wire: &wireFields{players: len(player), graphics: len(graphics)},
	}
	return profile.Encode()
}
