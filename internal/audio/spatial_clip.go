package audio

import (
	"errors"
	"fmt"
	"math"
	"strconv"

	"bonasusx5/internal/xmlhost"
)

type spatialVoice struct {
	Position                 [3]float32
	Relative                 bool
	Radius, Cutoff, Dry, Wet float32
	Pitch                    int32
}
type spatialMixConfig struct {
	Rate, Effect, Preference int
	SpeakerRows              []string
	Err                      error
}

func readSpatialMixConfig(root xmlhost.Cursor) (cfg spatialMixConfig) {
	cfg.Effect = -1
	system := root
	if !system.ChildByTag("AudioSystemInit") {
		cfg.Err = errors.New("missing AudioSystemInit")
		return
	}
	r, err := field(system, "iSampleRate")
	if err == nil {
		cfg.Rate, err = strconv.Atoi(r)
	}
	if err != nil || cfg.Rate <= 0 {
		cfg.Err = fmt.Errorf("invalid audio driver sample rate %q", r)
		return
	}
	raw, err := field(system, "iMultiChannelPref")
	if err == nil {
		cfg.Preference, err = strconv.Atoi(raw)
	}
	if err != nil {
		cfg.Err = fmt.Errorf("invalid iMultiChannelPref %q", raw)
		return
	}
	speakers := root
	if !speakers.ChildByTag("SpeakerConfigs") {
		cfg.Err = errors.New("missing speaker configurations")
		return
	}
	if err = visitRows(speakers, "SpeakerConfig", func(c xmlhost.Cursor) error { cfg.SpeakerRows = append(cfg.SpeakerRows, c.Text()); return nil }); err != nil {
		cfg.Err = err
		return
	}
	effects := root
	if !effects.ChildByTag("Effects") {
		return
	}
	var selected string
	cfg.Err = visitRows(effects, "GameEnvironmentMap", func(row xmlhost.Cursor) error {
		name, e := field(row, "GameEnvironmentType")
		if e != nil {
			return e
		}
		if name == "GENERAL" && selected == "" {
			selected, e = field(row, "EffectType")
		}
		return e
	})
	if cfg.Err != nil || selected == "" {
		return
	}
	types := root
	if !types.ChildByTag("EffectTypes") {
		cfg.Err = errors.New("missing EffectTypes for GENERAL")
		return
	}
	index := 0
	cfg.Err = visitRows(types, "EffectType", func(c xmlhost.Cursor) error {
		if c.Text() == selected && cfg.Effect < 0 {
			cfg.Effect = index
		}
		index++
		return nil
	})
	if cfg.Err == nil && cfg.Effect < 0 {
		cfg.Err = fmt.Errorf("undefined room type %s", selected)
	}
	return
}
func (b *Clips) readSpatialRows() error {
	if b.spatialRows != nil {
		return nil
	}
	var doc xmlhost.Cursor
	f := schemas[ThreeD]
	if err := doc.LoadWithCodePage(b.vfs, f.file, b.cp); err != nil {
		return err
	}
	if doc.Tag() != f.root {
		return fmt.Errorf("invalid %s root", f.file)
	}
	rows := make([]xmlhost.Cursor, 0)
	if err := visitRows(doc, f.record, func(c xmlhost.Cursor) error { rows = append(rows, c); return nil }); err != nil {
		return err
	}
	b.spatialRows = rows
	return nil
}

func (b *Clips) prepareSpatial(p Play, phase preparation) (clip, error) {
	if e := b.readSpatialRows(); e != nil {
		return clip{}, e
	}
	if p.Ordinal < 0 || int64(p.Ordinal) >= int64(len(b.spatialRows)) {
		return clip{}, fmt.Errorf("3D ordinal %d unavailable", p.Ordinal)
	}
	row := b.spatialRows[p.Ordinal]
	id, e := field(row, "ScriptID")
	if e != nil || fold(id) != fold(p.ScriptID) {
		return clip{}, fmt.Errorf("3D script identity differs for %q", p.ScriptID)
	}
	relative := p.Position == ([3]float32{-1, -1, -1})
	for _, v := range p.Position {
		if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
			return clip{}, errors.New("non-finite 3D source")
		}
	}
	if b.spatialConfig.Err != nil {
		return clip{}, b.spatialConfig.Err
	}
	source, e := b.scriptSource(row, true)
	if e != nil {
		return clip{}, e
	}
	var parseErr error
	integer := func(tag string) int32 {
		if parseErr != nil {
			return 0
		}
		raw, err := field(row, tag)
		if err != nil {
			parseErr = err
			return 0
		}
		v, err := strconv.ParseInt(raw, 10, 32)
		if err != nil {
			parseErr = fmt.Errorf("%s: %w", tag, err)
		}
		return int32(v)
	}
	ordered := func(low, high string) soundRange {
		r := soundRange{integer(low), integer(high)}
		if r[0] > r[1] && parseErr == nil {
			parseErr = fmt.Errorf("inverted %s/%s", low, high)
		}
		return r
	}
	level := func(tag string) float32 {
		if parseErr != nil {
			return 0
		}
		raw, err := field(row, tag)
		if err != nil {
			parseErr = err
			return 0
		}
		v, err := strconv.ParseFloat(raw, 32)
		if err != nil || !(v >= 0 && v <= 1) {
			parseErr = fmt.Errorf("invalid %s=%s", tag, raw)
		}
		return float32(v)
	}
	vol := ordered("iMinVolume", "iMaxVolume")
	pitch := ordered("iPitchChangeDown", "iPitchChangeUp")
	radius := ordered("iMinDistanceForMaxVolume", "iMaxDistanceForMaxVolume")
	cutoff := ordered("iMinCutoffDistance", "iMaxCutoffDistance")
	delay := ordered("iMinTimeDelay", "iMaxTimeDelay")
	var distance, velocity soundRange
	if relative {
		distance = ordered("iMinDistanceFromListener", "iMaxDistanceFromListener")
		velocity = ordered("iMinVelocity", "iMaxVelocity")
	}
	loop, taper, skip := integer("bLooping"), integer("bTaperForSoundtracks"), integer("iNotPlayPercent")
	dryMin, dryMax := level("fMinDryLevel"), level("fMaxDryLevel")
	wetMin, wetMax := level("fMinWetLevel"), level("fMaxWetLevel")
	if parseErr != nil {
		return clip{}, parseErr
	}
	if vol[0] < 0 || radius[0] <= 0 || cutoff[0] < radius[1] {
		return clip{}, errors.New("invalid volume or distance envelope")
	}
	if taper != 0 || dryMin != dryMax || wetMin != wetMax {
		return clip{}, errors.New("unavailable taper or changing mix level")
	}
	groupLoop := delay[1] <= 0
	delay, e = loopDelay(loop != 0, delay)
	if e != nil {
		return clip{}, e
	}
	var placement relativePlacement
	if relative {
		placement, e = b.relativePlacement(row, distance, velocity, phase.listener)
		if e != nil {
			return clip{}, e
		}
	}
	payload, e := b.prepareVariant(phase, source, skip, clip{loop: loop != 0, delay: delay, groupLoop: groupLoop})
	if e != nil || payload.skipped {
		return payload, e
	}
	pos := p.Position
	if relative {
		pos = placement.offset(b, phase.listener.Eye)
	}
	v := &spatialVoice{Position: pos, Relative: relative, Radius: float32(radius.sample(b)), Cutoff: float32(cutoff.sample(b)), Dry: dryMin, Wet: wetMin}
	payload.gain = float32(vol.sample(b)) * .01
	v.Pitch = pitch.sample(b)
	b.draw(0)
	b.draw(0)
	payload.spatial = v
	return payload, nil
}

func (c spatialMixConfig) speakerCode(name string) int {
	codes := [...]int{1, 2, 0x10, 0x20, 0x30, 0x40, 0x50, 0x60, 0x70, 0x80, 0x90, 0xa0, 0xc0, 0xc0, 0xd0, 0xe0}
	if name != "" {
		for i, row := range c.SpeakerRows {
			if fold(name) == fold(row) {
				if i < len(codes) {
					return codes[i]
				}
				break
			}
		}
	}
	return c.Preference
}
