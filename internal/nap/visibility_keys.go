package nap

import (
	"errors"
	"sort"
)

func validateVisibilityKeys(track *KFTrack) error {
	if track == nil || track.Mode != 5 || len(track.Keys) == 0 {
		return errors.New("expected a nonempty step visibility track")
	}
	for i, k := range track.Keys {
		if !finite32(k.Time) || i > 0 && k.Time <= track.Keys[i-1].Time || k.Value[0] != 0 && k.Value[0] != 1 {
			return errors.New("invalid step visibility key")
		}
	}
	return nil
}
func visibilityAt(track *KFTrack, t float32) bool {
	after := sort.Search(len(track.Keys), func(i int) bool { return track.Keys[i].Time > t })
	return track.Keys[max(0, after-1)].Value[0] != 0
}
