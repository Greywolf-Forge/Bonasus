// SPDX-License-Identifier: MIT

package nap

import (
	"errors"
	"fmt"
	"math"
	"strings"
)

type EmitterSample struct {
	System, Modifier int32
	BirthRate        float32
	Active           bool
}

type emitterTrack struct {
	system, modifier int32
	rate             *scalarTrack
	inactive         *bool
	activeKeys       *KFTrack
}

func (b emitterTrack) at(t float32) (EmitterSample, error) {
	v, err := b.rate.at(t)
	if err != nil {
		return EmitterSample{}, err
	}
	active := false
	if b.inactive != nil {
		active = !*b.inactive
	} else {
		active = visibilityAt(b.activeKeys, t)
	}
	return EmitterSample{b.system, b.modifier, v, active}, nil
}

func (r *Rig) emitterModifier(node int, id string) (int32, error) {
	records := r.geometry.Walk.Records
	modifier, err := namedVolumeModifier(records, node, id)
	if err != nil {
		return -1, err
	}
	system := records[node]
	bound := false
	seen := make(map[int32]bool)
	for i := recordLink(system, "controller"); i >= 0; i = recordLink(records[i], "next") {
		if int(i) >= len(records) || seen[i] {
			return -1, errors.New("invalid particle controller chain")
		}
		seen[i] = true
		row := records[i]
		if row.Type != "NiPSysEmitterCtlr" || row.Name != id {
			continue
		}
		if bound || row.Clock == nil || row.Clock.Target != int32(node) || row.Clock.Flags&0x20 == 0 || row.Clock.Interpolator != -1 || recordLink(row, "particle-emitter-vis-interpolator") != -1 {
			return -1, errors.New("emitter lacks a unique pair of managed controller slots")
		}
		bound = true
	}
	if !bound {
		return -1, fmt.Errorf("particle system %s has no managed controller for %q", system.Name, id)
	}
	return modifier, nil
}

func namedVolumeModifier(records []NIFRecordRange, node int, id string) (int32, error) {
	if node < 0 || node >= len(records) {
		return -1, errors.New("particle owner outside source")
	}
	system := records[node]
	if (system.Type != "NiParticleSystem" && system.Type != "NiMeshParticleSystem") || id == "" {
		return -1, errors.New("missing named particle system or emitter")
	}
	modifier := int32(-1)
	for _, link := range system.References {
		if !strings.HasPrefix(link.Role, "particle-modifier[") || link.Value < 0 {
			continue
		}
		if int(link.Value) >= len(records) {
			return -1, errors.New("particle modifier outside source")
		}
		m := records[link.Value]
		if m.Name != id {
			continue
		}
		if modifier >= 0 || m.Modifier == nil || m.Modifier.System != int32(node) {
			return -1, errors.New("ambiguous or foreign emitter modifier")
		}
		if m.Modifier.Volume == nil && m.Modifier.Mesh == nil {
			return -1, fmt.Errorf("unsupported particle emitter type %s", m.Type)
		}
		modifier = link.Value
	}
	if modifier < 0 {
		return -1, fmt.Errorf("particle system %s has no emitter %q", system.Name, id)
	}
	return modifier, nil
}

func (c *Clip) bindEmitter(node int, id, input string, source KFRecord, f *KFFile) error {
	modifier, err := c.rig.emitterModifier(node, id)
	if err != nil {
		return err
	}
	var track *emitterTrack
	for i := range c.emitters {
		if c.emitters[i].modifier == modifier {
			track = &c.emitters[i]
			break
		}
	}
	if track == nil {
		c.emitters = append(c.emitters, emitterTrack{system: int32(node), modifier: modifier})
		track = &c.emitters[len(c.emitters)-1]
	}
	it := source.Interpolator
	if it == nil {
		return errors.New("missing emitter interpolator")
	}
	switch input {
	case "BirthRate":
		if track.rate != nil || (source.Type != "NiFloatInterpolator" && source.Type != "NiBSplineCompFloatInterpolator") {
			return errors.New("duplicate or invalid BirthRate")
		}
		if it.Spline == nil && it.Data < 0 && (it.Scalar == -math.MaxFloat32 || !finite32(it.Scalar)) {
			return errors.New("unposed emitter BirthRate")
		}
		track.rate, err = bindScalar(it, f)
	case "EmitterActive":
		if track.inactive != nil || track.activeKeys != nil || source.Type != "NiBoolInterpolator" {
			return errors.New("duplicate or invalid EmitterActive")
		}
		track.inactive, track.activeKeys, err = bindBool(it, f)
	default:
		return fmt.Errorf("unknown emitter channel %q", input)
	}
	return err
}
