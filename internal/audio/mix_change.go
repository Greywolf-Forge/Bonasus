package audio

import (
	"fmt"

	"bonasusx5/internal/userprofile"
)

type BusChange struct {
	Index  int
	Kind   BusChangeKind
	Volume int32
	Muted  bool
}

type BusChangeKind uint8

const (
	BusVolume BusChangeKind = iota + 1
	BusMute
)

func (m Mix) ApplyBusChange(change BusChange) (Mix, error) {
	if change.Index < 0 || change.Index >= len(m.Gains) {
		return m, fmt.Errorf("audio category %d outside the profile bus table", change.Index)
	}
	switch change.Kind {
	case BusVolume:

		m.Gains[change.Index] = float32(float64(change.Volume) / float64(userprofile.DefaultVolumeStops-1))
	case BusMute:
		m.Muted[change.Index] = change.Muted
	default:
		return m, fmt.Errorf("unknown audio category write %d", change.Kind)
	}
	return m, nil
}
