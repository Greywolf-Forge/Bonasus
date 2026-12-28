package audio

import (
	"bonasusx5/internal/userprofile"
	"fmt"
	"math"
)

type Mix struct {
	Speaker string
	Gains   [6]float32
	Muted   [6]bool
}

func defaultMix() Mix { return Mix{Gains: [6]float32{1, .5, .5, .5, .5, .5}} }
func ProfileMix(p *userprofile.Profile) (Mix, error) {
	m := Mix{Speaker: p.Speaker}
	for i, v := range p.AudioChannels() {
		if v.Volume < 0 || v.Volume > userprofile.DefaultVolumeStops {
			return Mix{}, fmt.Errorf("audio profile slot %d has invalid volume %d", i, v.Volume)
		}
		m.Gains[i] = float32(v.Volume) / float32(userprofile.DefaultVolumeStops-1)
		m.Muted[i] = v.Muted
	}
	return m, nil
}
func (m Mix) category(i int) (float32, bool) {
	if i < 0 {
		return 1, false
	}
	gain, muted := m.Gains[0], m.Muted[0]
	if i == 0 {
		return gain, muted
	}
	if i >= len(m.Gains) {
		return gain * .5, muted
	}
	return gain * m.Gains[i], muted || m.Muted[i]
}

func stereoSampleGain(level float32) float32 {
	return float32(math.Pow(float64(level), 1.6666666269302368)) * 0.8122522234916687
}

func (m Mix) movieGain() float32 {
	if m.Muted[0] || m.Muted[1] {
		return 0
	}
	level := min(float64(m.Gains[0])*float64(m.Gains[1]), 1.0)
	units := int(level * 32768)
	if units <= 0 {
		return 0
	}
	scale := float64(float32(1.0 / 32767))
	db := math.Round(float64(float32(10000.0/3)) * math.Log10(float64(min(units, 32767))*scale))
	if db <= -10000 {
		return 0
	}
	return float32(math.Pow(10, db/2000))
}
