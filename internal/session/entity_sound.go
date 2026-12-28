//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"
	"fmt"
	"math"
	"os"
	"strings"

	"bonasusx5/internal/audio"
	"bonasusx5/internal/nap"
)

type entityAudioLease struct {
	output  *audio.Output
	handle  int32
	retired <-chan struct{}
}

func (v entityAudioLease) ended() bool {
	if v.retired == nil {
		return false
	}
	select {
	case <-v.retired:
		return true
	default:
		return false
	}
}

func (v entityAudioLease) stop() error {
	if v.handle == 0 || v.ended() {
		return nil
	}
	if v.handle < 0 || v.output == nil {
		return errors.New("entity sound lost its retained physical audio owner")
	}
	err := v.output.StopAndWait(v.handle)
	if err != nil && v.ended() {

		return nil
	}
	return err
}

type entitySoundQueries interface {
	check() error
	mapWrapX() (bool, error)
	mapWrapY() (bool, error)
	mapWidth() (int32, error)
	mapHeight() (int32, error)
	plotSize() (float32, error)
	footstepCount() (int32, error)
	footstepName(int32) (string, error)
	footstepScript([3]float32, int32) (footstepResult, error)
}

type soundOrigin struct {
	file, kfm string
	event     *nap.CurrentAnimationEvent
}

func (o soundOrigin) String() string {
	var s string
	if o.file != "" {
		s = fmt.Sprintf(" model=%.256q", o.file)
	}
	if o.event != nil {
		if o.kfm != "" {
			s += fmt.Sprintf(" kfm=%.256q", o.kfm)
		}
		s += fmt.Sprintf(" sequence=%d key=%d", o.event.Sequence, o.event.TextKey)
	}
	return s
}

type footstepResult struct {
	script, x, y     int32
	onMap            bool
	terrain, feature string
}

func (r footstepResult) String() string {
	if !r.onMap {
		return "outside map"
	}
	return fmt.Sprintf("plot=(%d,%d) terrain=%q feature=%q", r.x, r.y, r.terrain, r.feature)
}

type entitySoundSource struct {
	trace    unitSoundTokenTrace
	origin   soundOrigin
	hasRoot  bool
	locate   func() ([3]float32, error)
	validate func() error
	observe  func(*audio.Output) (audio.EntityContext, error)
}

func unitSoundMap(q entitySoundQueries) (audio.SpatialMap, error) {
	var m audio.SpatialMap
	var err error
	m.WrapX, err = q.mapWrapX()
	if err != nil {
		return m, err
	}
	var xSize, ySize float32
	if m.WrapX {
		m.Width, err = q.mapWidth()
		if err != nil {
			return m, err
		}
		xSize, err = q.plotSize()
		if err != nil {
			return m, err
		}
	}
	m.WrapY, err = q.mapWrapY()
	if err != nil {
		return m, err
	}
	if m.WrapY {
		m.Height, err = q.mapHeight()
		if err != nil {
			return m, err
		}
		ySize, err = q.plotSize()
		if err != nil {
			return m, err
		}
	}
	m.PlotSize, err = q.plotSize()
	if err != nil {
		return m, err
	}
	if m.WrapX && math.Float32bits(xSize) != math.Float32bits(m.PlotSize) || m.WrapY && math.Float32bits(ySize) != math.Float32bits(m.PlotSize) {
		return m, errors.New("entity sound SDK map changed within its synchronous source query")
	}
	return m, q.check()
}

func unitSoundASCII(name string) error {
	if strings.IndexByte(name, 0) >= 0 {
		return errors.New("entity sound name contains an embedded NUL")
	}
	for index := 0; index < len(name); index++ {
		if name[index] > 127 {
			return errors.New("entity sound name is outside the admitted ASCII source profile")
		}
	}
	return nil
}

func unitSoundTagEqual(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	for index := range len(a) {
		x, y := a[index], b[index]
		if x >= 'a' && x <= 'z' {
			x -= 'a' - 'A'
		}
		if y >= 'a' && y <= 'z' {
			y -= 'a' - 'A'
		}
		if x != y {
			return false
		}
	}
	return true
}

func (h *services) dispatchEntitySound(name string, fade float32, q entitySoundQueries, source entitySoundSource) (entityAudioLease, error) {
	out := h.output

	if !out.Ready() {
		source.trace.noVoice("output_unavailable")
		return entityAudioLease{}, nil
	}
	allowed, err := h.entityWorldAudioAllowed()
	if err != nil {
		return entityAudioLease{}, err
	}
	if !allowed {
		source.trace.noVoice("world_disabled")
		return entityAudioLease{}, nil
	}
	var point [3]float32
	var context *audio.EntityContext
	if source.hasRoot {
		if point, err = source.locate(); err != nil {
			return entityAudioLease{}, err
		}
		observed, err := source.observe(out)
		if err != nil {
			return entityAudioLease{}, err
		}
		m, err := unitSoundMap(q)
		if err != nil {
			return entityAudioLease{}, err
		}
		observed, err = observed.WithMap(m)
		if err != nil {
			return entityAudioLease{}, err
		}
		if err = source.validate(); err != nil {
			return entityAudioLease{}, err
		}
		inRange, err := observed.InRange(point)
		if err != nil {
			return entityAudioLease{}, err
		}
		if !inRange {
			source.trace.noVoice("out_of_range")
			return entityAudioLease{}, nil
		}
		context = &observed
	}
	category := audio.ScriptCategory(name)
	if category == audio.ThreeD && !source.hasRoot {
		source.trace.noVoice("rootless_3d")
		return entityAudioLease{}, nil
	}
	if category != audio.TwoD && category != audio.ThreeD {
		source.trace.noVoice("unknown_category")
		fmt.Fprintf(os.Stderr, "Entity SOUND: unknown category, token bytes=%d value=%.160q%s\n", len(name), name, source.origin.String())
		return entityAudioLease{}, nil
	}
	if err = unitSoundASCII(name); err != nil {
		return entityAudioLease{}, err
	}
	ordinal := int32(-1)
	footstep := int32(-1)
	var step footstepResult
	if category == audio.ThreeD {
		count, err := q.footstepCount()
		if err != nil {
			return entityAudioLease{}, err
		}
		if count < 0 {
			return entityAudioLease{}, errors.New("negative actual SDK Footstep count")
		}
		for index := int32(0); index < count; index++ {
			tag, err := q.footstepName(index)
			if err != nil {
				return entityAudioLease{}, err
			}
			if err = unitSoundASCII(tag); err != nil {
				return entityAudioLease{}, err
			}
			if !unitSoundTagEqual(tag, name) {
				continue
			}
			footstep = index
			step, err = q.footstepScript(point, index)
			ordinal = step.script
			if err != nil {
				return entityAudioLease{}, err
			}
			break
		}
	}
	if ordinal == -1 {
		ordinal, err = h.tags.Lookup(category, name)
		if err != nil {
			return entityAudioLease{}, err
		}
	}
	validate := func() error {
		if err := source.validate(); err != nil {
			return err
		}
		if h.output != out || !out.Ready() {
			return errors.New("entity sound continuation changed the actual audio attachment")
		}
		allowed, err := h.entityWorldAudioAllowed()
		if err != nil {
			return err
		}
		if !allowed {
			return errors.New("entity sound continuation changed world-layer admission")
		}
		return nil
	}

	if ordinal == -1 {
		if err = validate(); err != nil {
			return entityAudioLease{}, err
		}
		if footstep >= 0 {
			source.trace.noVoice("missing_footstep_script")
			fmt.Fprintf(os.Stderr, "Entity SOUND: Footstep[%d] %q at %v has no plot or named script (%s)%s\n", footstep, name, point, step, source.origin.String())
		} else {
			source.trace.noVoice("missing_script")
			fmt.Fprintf(os.Stderr, "Entity SOUND: could not find string %.160q%s\n", name, source.origin.String())
		}
		return entityAudioLease{}, nil
	}
	if ordinal < 0 {
		return entityAudioLease{}, fmt.Errorf("entity sound metadata has no admitted %q script", name)
	}
	selector := int32(1)
	if category == audio.ThreeD {
		selector = 2
	}
	play, found, err := h.tags.NumberedPlay(selector, ordinal, point)
	if err != nil {
		return entityAudioLease{}, err
	}
	if !found {
		return entityAudioLease{}, fmt.Errorf("entity sound ordinal %d is absent in category %d", ordinal, category)
	}
	if err = validate(); err != nil {
		return entityAudioLease{}, err
	}
	start, err := out.StartEntityObserved(play, fade, context)
	voice := entityAudioLease{output: out, handle: start.Handle, retired: start.Retired}
	if err == nil {
		err = validate()
	}
	if err != nil {

		return voice, err
	}
	if start.Handle == 0 {
		source.trace.noVoice(start.NoVoice)
		return entityAudioLease{}, nil
	}
	return voice, nil
}
