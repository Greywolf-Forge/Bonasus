package nap

import (
	"errors"
	"fmt"
	"math"
)

type TextureTrack struct {
	Slot  int
	Clock KFController
	Keys  KFTrack
}

func (s *RestShape) TextureTracks(records []NIFRecordRange, forceLoop bool) ([]TextureTrack, error) {
	owner := s.texturingID
	if s.Texturing == nil || owner < 0 || int(owner) >= len(records) || records[owner].Type != "NiTexturingProperty" {
		return nil, errors.New("shape lacks the recorded effective texture owner")
	}
	var id int32 = -1
	for _, r := range records[owner].References {
		if r.Role == "controller" {
			id = r.Value
			break
		}
	}
	var tracks []TextureTrack
	seen := make(map[int32]bool)
	for id >= 0 {
		if seen[id] {
			return nil, errors.New("cyclic NIF texture controller chain")
		}
		seen[id] = true
		c := records[id].TextureMotion
		if c == nil || c.Target != owner || c.ShaderMap || c.Member != 0 || (c.Flags != 0x88 && !(forceLoop && c.Flags == 0x8c)) || c.Interpolator < 0 {
			return nil, fmt.Errorf("unsupported NIF texture controller %d for owner %d", id, owner)
		}
		it := records[c.Interpolator].FloatInterpolator
		if it == nil || it.Data < 0 || records[it.Data].FloatData == nil {
			return nil, errors.New("animated texture lacks a scalar track")
		}
		t := tcbChannel(*records[it.Data].FloatData)
		if len(t.Keys) == 0 || !finite32(c.Start) || !finite32(c.Stop) || !finite32(c.Frequency) || !finite32(c.Phase) || !(c.Stop > c.Start) || c.Frequency <= 0 {
			return nil, errors.New("invalid looping texture controller")
		}
		if err := validateTrack(t); err != nil {
			return nil, err
		}
		tracks = append(tracks, TextureTrack{Slot: int(c.Slot), Clock: c.KFController, Keys: t})
		id = c.Next
	}
	return tracks, nil
}
func (t *TextureTrack) OffsetU(seconds float64, phase float32) float32 {
	return channel(t.Keys, t.loopTime(seconds, phase), 0)
}
func (t *TextureTrack) loopTime(seconds float64, phase float32) float32 {

	span := float64(t.Clock.Stop) - float64(t.Clock.Start)
	tx := math.Mod(seconds*float64(t.Clock.Frequency)+float64(phase)-float64(t.Clock.Start), span)
	if tx < 0 {
		tx += span
	}
	return t.Clock.Start + float32(tx)
}
