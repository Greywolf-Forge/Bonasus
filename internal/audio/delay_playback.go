//go:build milesaudio && ((pulse && linux) || (windows && bink)) && amd64 && cgo

// SPDX-License-Identifier: MIT
package audio

import (
	"errors"
	"fmt"
)

type delayPhase uint8

const (
	delayWaiting delayPhase = iota
	delayPlaying
	delayFinished
)

type delayedVoice struct {
	script Play
	phase  delayPhase
	due    float32
	paused bool
}

func (d *delayedVoice) playing() bool {
	return d == nil || d.phase == delayPlaying
}
func (d *delayedVoice) ready(now float32) bool {
	return d != nil && (d.phase == delayFinished || d.phase == delayWaiting && !d.paused && now > d.due)
}

type voiceData struct {
	pcm     pcm
	mp3     *mp3Reader
	scratch []int16
}

func (v *voiceData) release() {
	if v.mp3 != nil {
		v.mp3.close()
	}
	*v = voiceData{}
}

func (v *voiceData) decode(c clip) error {
	if c.stream == nil {
		var err error
		v.pcm, err = decodeWAV(c.data)
		return err
	}
	reader, err := openMP3(c.stream)
	if err != nil {
		return err
	}
	v.pcm.rate, v.pcm.channels = reader.rate, reader.channels
	scratch := make([]int16, int(reader.channels)*2048)
	if c.spatial == nil {
		v.mp3, v.scratch = reader, scratch
		return nil
	}

	defer reader.close()
	for {
		block, done, err := reader.next(scratch)
		if err != nil {
			return err
		}
		v.pcm.samples = append(v.pcm.samples, block...)
		if done {
			return nil
		}
	}
}

func (v *voiceData) load(b *Clips, play Play, phase preparation) (clip, error) {
	selected, err := b.prepare(play, phase)
	if err != nil {
		return clip{}, contentRefusal{err}
	}
	if selected.skipped {
		return selected, nil
	}
	if err = v.decode(selected); err != nil {
		return clip{}, contentRefusal{fmt.Errorf("%s: %w", selected.source.Path, err)}
	}
	selected.stream, selected.data = nil, nil
	if selected.spatial != nil && len(v.pcm.samples) == 0 {
		return clip{}, contentRefusal{errors.New("spatial source has no PCM")}
	}
	return selected, nil
}

func (v *voiceData) first(b *Clips, play Play, listener *ListenerPose, now float32) (clip, *delayedVoice, error) {
	selected, err := v.load(b, play, preparation{listener: listener})
	if err != nil || selected.delay == (soundRange{}) {
		return selected, nil, err
	}
	v.release()
	d := &delayedVoice{script: play}
	selected, err = d.rearm(b, v, listener, now)
	return selected, d, err
}

func (d *delayedVoice) rearm(b *Clips, v *voiceData, listener *ListenerPose, now float32) (clip, error) {
	selected, err := v.load(b, d.script, preparation{listener: listener, restart: &now})
	if err != nil {
		return clip{}, err
	}
	d.phase, d.due = delayWaiting, selected.due
	return selected, nil
}

func (v *sampleVoice) renew(b *Clips, at float32) (clip, error) {
	v.releasePlayback()
	selected, err := v.delay.rearm(b, &v.voiceData, nil, at)
	if err == nil {
		v.sourceGain = selected.gain
	}
	return selected, err
}

func (s *spatialSample) renew(b *Clips, pose *ListenerPose, at float32) (clip, error) {
	s.audio = pcm{}
	var data voiceData
	selected, err := s.delay.rearm(b, &data, pose, at)
	if err == nil {
		err = s.prepare(selected, data.pcm, pose, b.spatialConfig, false)
	}
	return selected, err
}
