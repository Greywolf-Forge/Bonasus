//go:build milesaudio && ((pulse && linux) || (windows && bink)) && amd64 && cgo

package audio

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"sync"
	"time"
	"unsafe"
)

type sampleFormat uint8

const (
	signedPCM sampleFormat = iota
	floatPCM
	serviceInterval = 4 * time.Millisecond
)

type waitForDevice = func(func() (bool, error)) error

type voiceFade struct {
	start      time.Time
	duration   time.Duration
	from, gain float32
}

func (f *voiceFade) begin(now time.Time, seconds float32) {
	if f.start.IsZero() {
		f.restart(now, seconds)
	}
}

func (f *voiceFade) restart(now time.Time, seconds float32) {
	level := float32(1)
	if !f.start.IsZero() {
		if _, done := f.advance(now); done {
			return
		}
		level = f.gain
	}
	f.duration = 250 * time.Millisecond
	if seconds > 0 {
		f.duration = time.Duration(float64(seconds) * float64(time.Second))
	}
	f.start, f.from, f.gain = now, level, level
}

func (f *voiceFade) advance(now time.Time) (changed, done bool) {
	if f.start.IsZero() {
		return false, false
	}
	if now.Sub(f.start) >= f.duration {
		return false, true
	}
	level := f.from * (1 - float32(now.Sub(f.start))/float32(f.duration))
	if level <= 0 {
		return false, true
	}
	if level < f.gain {
		f.gain = level
		return true, false
	}
	return false, false
}

func (f *voiceFade) apply(level float32) float32 {
	if !f.start.IsZero() {
		return level * f.gain
	}
	return level
}

type sampleVoice struct {
	scriptCategory      Category
	scriptOrdinal       int32
	scriptID            string
	fade                voiceFade
	fadeInStart         time.Time
	fadeInDuration      time.Duration
	fadeInGain          float32
	retired             chan struct{}
	movie, stereoSample bool
	row                 *driverRow
	externalGain        float32
	category            int
	sourceGain          float32
	voiceData
	delay    *delayedVoice
	stream   *deviceStream
	position int
	repeat   bool
}

func (v *sampleVoice) configure2DOutput(code int, stereoSink bool) {
	v.stereoSample = stereoSink && (code == 2 || code == 0x10)
}

func (v *sampleVoice) categoryGain(mix Mix) float32 {
	if v.movie {
		return mix.movieGain()
	}
	gain, muted := mix.category(v.category)
	if muted {
		return 0
	}
	return gain
}

func (v *sampleVoice) effectiveGain(category float32) float32 {
	level := v.sourceGain * category * v.externalGain
	level = v.fade.apply(level)
	if v.fadeInDuration > 0 {
		level *= v.fadeInGain
	}
	if v.stereoSample {
		return stereoSampleGain(level)
	}
	return level
}

func (v *sampleVoice) connect(conn *playbackDevice, wait waitForDevice, mix Mix) error {
	stream, err := conn.stream(v.scriptID, int(v.pcm.rate), int(v.pcm.channels), v.effectiveGain(v.categoryGain(mix)), signedPCM, false)
	if err != nil {
		return err
	}
	v.stream = stream
	if err = wait(stream.ready); err != nil {
		return err
	}
	if v.fadeInDuration > 0 && v.fadeInStart.IsZero() {
		v.fadeInStart = time.Now()
	}
	if v.delay != nil {
		v.delay.phase = delayPlaying
	}
	_, err = v.pump()
	return err
}

func (v *sampleVoice) close() {
	v.releasePlayback()
	v.row.release()
	v.row = nil
	if v.retired != nil {
		close(v.retired)
		v.retired = nil
	}
}

func (v *sampleVoice) releasePlayback() {
	v.voiceData.release()
	v.position = 0
	if v.stream != nil {
		v.stream.close()
		v.stream = nil
	}
}

func (v *sampleVoice) pump() (bool, error) {
	if err := requireReady(v.stream); err != nil {
		return false, err
	}
	paused, err := v.stream.paused()
	if err != nil || paused {
		return false, err
	}
	if v.stream.draining() {
		return v.stream.drained()
	}
	bytes, err := v.stream.writable()
	if err != nil {
		return false, err
	}
	frame := int(v.pcm.channels)
	words := int(bytes) / 2 / frame * frame
	for words > 0 {
		var chunk []int16
		var eof bool
		if v.mp3 != nil {
			n := min(words, len(v.scratch))
			n -= n % frame
			var err error
			chunk, eof, err = v.mp3.next(v.scratch[:n])
			if err != nil {
				return false, err
			}
		} else {
			count := min(words, len(v.pcm.samples)-v.position)
			chunk = v.pcm.samples[v.position : v.position+count]
			eof = v.position+count == len(v.pcm.samples)
		}
		if len(chunk) > 0 {
			if err := v.stream.write(unsafe.Pointer(&chunk[0]), 2*len(chunk)); err != nil {
				return false, err
			}
			v.position += len(chunk)
			words -= len(chunk)
		}
		if eof {
			if v.position == 0 {
				return false, errors.New("decoder produced no PCM after opening or rewind")
			}
			if !v.repeat {
				if err := v.stream.startDrain(); err != nil {
					return false, err
				}
				break
			}
			if v.mp3 != nil {
				if err := v.mp3.rewind(); err != nil {
					return false, err
				}
			}
			v.position = 0
		}
	}
	return false, nil
}
func requireReady(stream *deviceStream) error {
	if stream == nil {
		return errors.New("missing playback stream")
	}
	ready, err := stream.ready()
	if err != nil {
		return err
	}
	if !ready {
		return errors.New("playback stream left ready state")
	}
	return nil
}

func StartPlayer(ctx context.Context, address string, clips *Clips) (*Player, error) {
	if ctx == nil || address == "" || strings.ContainsRune(address, 0) || clips == nil {
		return nil, errors.New("invalid audio server or clip source")
	}
	if clips.driver.err != nil {
		return nil, clips.driver.err
	}
	p := &Player{Output: NewOutput(), ended: make(chan struct{})}
	ready := make(chan error, 1)
	go p.serve(ctx, address, clips, ready)
	if err := <-ready; err != nil {
		<-p.ended
		return nil, err
	}
	return p, nil
}
func (p *Player) serve(ctx context.Context, address string, clips *Clips, ready chan<- error) {
	defer close(p.ended)
	defer p.Output.Close()
	conn, err := openPlayback(address)
	if err != nil {
		ready <- err
		return
	}
	defer conn.close()
	wait := func(condition func() (bool, error)) error {
		for {
			if err := conn.iterate(); err != nil {
				return err
			}
			ok, err := condition()
			if ok || err != nil {
				return err
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-p.Output.done:
				return errors.New("audio output closed")
			case <-time.After(time.Millisecond):
			}
		}
	}
	var stereoSink bool
	if err := conn.route(wait, &stereoSink); err != nil {
		ready <- err
		return
	}
	clips.loadGeneric()
	ready <- nil
	mix := defaultMix()
	voices := make(map[int32]*sampleVoice)
	var spatial spatialDevice
	rows := clips.driver.slots.rows()

	var nextHandle int64 = 1
	var startupSpeaker *int
	defer spatial.close()
	movies := make(map[*MovieVoice]*movieStream)
	var movieWorkers sync.WaitGroup
	closeMovies := func() {
		for owner, m := range movies {
			m.close()
			delete(movies, owner)
		}
		movieWorkers.Wait()
	}
	defer closeMovies()
	layers := WorldLayers{allowed: !mix.Muted[0] && !mix.Muted[4]}
	layers.near.musicDisabled = mix.Muted[0] || mix.Muted[1]
	spatial.onRetire = layers.retired
	retire := func(handle int32) {
		retired := false
		if v, ok := voices[handle]; ok {
			delete(voices, handle)
			layers.retired(handle)
			v.close()
			retired = true
		} else {
			retired = spatial.retire(handle)
		}
		if retired {
			p.mu.Lock()
			p.stopped++
			p.mu.Unlock()
		}
	}
	defer func() {
		for id := range voices {
			retire(id)
		}
	}()

	epoch := time.Now()
	startWithFade := func(play Play, fadeInSeconds float32, context *EntityContext, grouped bool, gain float32) startedVoice {
		if context != nil && (context.output != p.Output || !context.mapReady) {
			return startedVoice{err: errors.New("entity start lost its actual camera/map/audio owner")}
		}
		startPose := p.Output.pose.Load()
		if context != nil {
			value := context.pose
			startPose = &value
		}
		cat, e := clips.category(play)
		if e != nil {
			return startedVoice{err: contentRefusal{e}}
		}
		_, muted := mix.category(cat)
		if muted {
			return startedVoice{err: errBusMuted}
		}
		if nextHandle > math.MaxInt32 {
			return startedVoice{err: errors.New("audio owner exhausted its non-reused signed voice identities")}
		}
		handle := int32(nextHandle)

		var data voiceData
		selected, delay, e := data.first(clips, play, startPose, float32(time.Since(epoch).Seconds()))
		if e != nil {
			var empty emptySoundFamily
			var missing *missingSoundID
			if errors.As(e, &empty) || errors.As(e, &missing) {
				p.refuse(play, e)
				if missing != nil {
					return startedVoice{reason: noVoiceMissingID}
				}
				return startedVoice{reason: noVoiceEmptyFamily}
			}
			return startedVoice{err: e}
		}
		if selected.skipped {
			return startedVoice{reason: noVoiceProbability}
		}
		if grouped && selected.groupLoop {
			selected.loop = true
		}
		code := clips.spatialConfig.Preference
		if startupSpeaker != nil {
			code = *startupSpeaker
		}
		row, e := rows.available(selected.spatial != nil, selected.streamed)
		if e != nil {
			data.release()
			p.refuse(play, e)
			return startedVoice{reason: noVoicePoolFull}
		}
		if selected.spatial != nil {
			if code != 2 && !(code == 0x10 && stereoSink) {
				return startedVoice{err: contentRefusal{fmt.Errorf("spatial output for Miles speaker configuration %x is unavailable", code)}}
			}
			sample := &spatialSample{row: row, ordinal: play.Ordinal, handle: handle, category: cat, delay: delay}
			if err := sample.prepare(selected, data.pcm, startPose, clips.spatialConfig, true); err != nil {
				return startedVoice{err: err}
			}
			if delay == nil {
				if err := spatial.activate(conn, wait, sample, clips.spatialConfig); err != nil {
					return startedVoice{err: err}
				}
			}
			spatial.voices = append(spatial.voices, sample)
		} else {
			v := &sampleVoice{voiceData: data, delay: delay, row: row, externalGain: gain, repeat: selected.loop && delay == nil, category: cat, sourceGain: selected.gain,
				scriptCategory: play.Category, scriptOrdinal: play.Ordinal, scriptID: play.ScriptID}
			if grouped {

				v.externalGain = 0
			}
			if fadeInSeconds > 0 {
				v.fadeInDuration = time.Duration(float64(fadeInSeconds) * float64(time.Second))
			}
			v.configure2DOutput(code, stereoSink)
			if delay == nil {
				if err := v.connect(conn, wait, mix); err != nil {
					v.close()
					return startedVoice{err: err}
				}
			}
			voices[handle] = v
		}
		row.handle = handle
		nextHandle++
		p.mu.Lock()
		p.started++
		p.lastSource = selected.source
		p.mu.Unlock()
		return startedVoice{handle: handle, sourceGain: selected.gain}
	}
	start := func(play Play) (int32, error) { return startWithFade(play, 0, nil, false, 1).result() }
	setGain := func(v *sampleVoice, gain float32) error {
		if v.delay != nil && !v.delay.playing() {
			return nil
		}
		return v.stream.gain(v.effectiveGain(gain), wait)
	}
	applyMix := func(v *sampleVoice, old, next Mix) error {
		oldGain := v.categoryGain(old)
		gain := v.categoryGain(next)
		if gain == oldGain {
			return nil
		}
		return setGain(v, gain)
	}
	setExternalGain := func(id int32, weight float32) error {
		v := voices[id]
		if v == nil {
			if sample := spatial.find(id); sample != nil {
				sample.externalGain = weight
				return nil
			}
			return errors.New("voice lost its physical stream")
		}
		v.externalGain = weight
		gain := v.categoryGain(mix)
		return setGain(v, gain)
	}
	fade := func(id int32, seconds float32, restart bool) {
		var f *voiceFade
		if v := voices[id]; v != nil {
			f = &v.fade
		} else if sample := spatial.find(id); sample != nil {
			f = &sample.fade
		} else {
			return
		}
		if restart {
			f.restart(time.Now(), seconds)
		} else {
			f.begin(time.Now(), seconds)
		}
	}
	mixer := layerMixer{group: groupDriver{
		clips: clips,
		start: func(play Play) (int32, error) { return startWithFade(play, 0, nil, true, 1).result() },
		voice: func(id int32) (groupVoice, bool) {
			if v := voices[id]; v != nil {
				return groupVoice{v.sourceGain, v.externalGain, v.delay.playing()}, true
			}
			if v := spatial.find(id); v != nil {
				return groupVoice{v.base, v.externalGain, v.delay.playing()}, true
			}
			return groupVoice{}, false
		},
	}, start: start, setGain: setExternalGain, stop: retire, replace: func(id int32) { fade(id, 1, false) },
		place: func(id int32, pos [3]float32) error {
			sample := spatial.find(id)
			if sample == nil {
				return errors.New("moving layer lost its spatial sample")
			}
			sample.place(pos)
			return nil
		},
		soundtrack: func(id int32, gain float32) error {

			if voices[id] == nil {
				return nil
			}
			return setExternalGain(id, gain)
		},
		report: func(play Play, err error) {
			var refused contentRefusal
			if errors.As(err, &refused) {
				p.refuse(play, refused.error)
			} else {
				p.failed(err)
			}
		},
	}
	var service []int32
	tick := time.NewTicker(serviceInterval)
	defer tick.Stop()
	for {
		select {
		case <-p.Output.done:
			return
		case <-ctx.Done():
			return
		case <-tick.C:
		case <-p.Output.Commands.Ready():
		}
		if e := conn.iterate(); e != nil {
			p.failed(e)
			return
		}
		for _, cmd := range p.Output.Commands.Take() {
			switch cmd.Kind {
			case PrepareMovieVoice:
				if cmd.Movie != nil {
					movies[cmd.Movie] = newMovieStream(cmd.Movie, clips.vfs, &movieWorkers)
				}
			case SetMix, SetBusValue:
				next := cmd.Mix
				if cmd.Kind == SetBusValue {
					var err error
					next, err = mix.ApplyBusChange(cmd.Bus)
					if err != nil {
						p.failed(err)
						return
					}
				} else if startupSpeaker == nil {
					code := clips.spatialConfig.speakerCode(next.Speaker)
					startupSpeaker = &code
				}
				for _, v := range voices {
					if e := applyMix(v, mix, next); e != nil {
						p.failed(e)
					}
				}
				mix = next
				layers.musicGate(!mix.Muted[0] && !mix.Muted[1], retire)
				if cmd.Kind == SetMix {
					layers.gate(!mix.Muted[0] && !mix.Muted[4], retire)
				}
			case OpenWorldAmbience:
				layers.attach(cmd.Ambient, cmd.Play, retire)
			case CloseWorldAmbience:
				if layers.camera == cmd.Ambient {
					layers.attach(nil, Play{}, retire)
				}
			case AmbientGate:
				layers.gate(cmd.Ready, retire)
				close(cmd.AmbientAck)
			case FadeSoundtrack:
				fade(cmd.Handle, cmd.FadeOutSeconds, true)
			case setTrackGain:
				if voices[cmd.Handle] != nil {
					if err := setExternalGain(cmd.Handle, cmd.Volume); err != nil {
						p.failed(err)
					}
				}
			case WorldLayerGate:
				layers.ApplyGate(cmd.Ready, retire, cmd.Voice)
			case Pause2DVoice:
				var id int32
				var err error
				if voice := voices[cmd.Handle]; voice != nil {
					done := false
					if voice.delay == nil {
						done, err = voice.stream.drained()
					}
					if done {
						retire(cmd.Handle)
					} else if err == nil {
						err = voice.setPaused(cmd.Ready, wait)
						if err == nil {
							id = cmd.Handle
						}
					}
				}
				if cmd.Voice != nil {
					cmd.Voice.Complete(id, err)
				}
			case Observe2DVoice:
				var state Voice2DState
				var err error
				if voice := voices[cmd.Handle]; voice != nil {
					state, err = voice.observe2D(cmd.Handle)
				}
				if cmd.Voice != nil {
					cmd.Voice.complete2D(state, err)
				}
			case retireWorldVoices:

				layers.attach(nil, Play{}, retire)
				layers.worldGate(true, retire)
				layers.scapes.clearAll(retire)
				closeMovies()
				for i := range rows.all {
					if id := rows.all[i].handle; id != 0 {
						retire(id)
					}
				}
				spatial.close()
				p.Output.pose.Store(nil)
				p.Output.pendingRemoval.Store(false)
				cmd.Voice.Complete(0, nil)
			case RetireScriptVoices:
				for i := range rows.all {
					if row := &rows.all[i]; row.remove {
						retire(row.handle)
					}
				}
			case ObserveScriptVoice, SetScriptVolume, SetScriptPosition, DestroyScriptVoice, StopScriptVoice:
				var playing int32
				var err error
				if row := rows.script(cmd.Handle); row != nil {
					h := row.handle
					switch cmd.Kind {
					case ObserveScriptVoice:
						if v := voices[h]; v != nil && cmd.Play.Category == TwoD && v.scriptOrdinal == cmd.Play.Ordinal {
							var state Voice2DState
							state, err = v.observe2D(h)
							if state.Playing {
								playing = cmd.Handle
							}
						} else if v := spatial.find(h); v != nil && cmd.Play.Category == ThreeD && v.ordinal == cmd.Play.Ordinal && v.delay.playing() {
							playing = cmd.Handle
						}
					case SetScriptVolume:
						if v := spatial.find(h); v != nil {
							v.externalGain = cmd.Volume
						} else {
							err = setExternalGain(h, cmd.Volume)
						}
					case SetScriptPosition:
						if v := spatial.find(h); v != nil {
							v.place(cmd.Play.Position)
						}
					case DestroyScriptVoice:
						row.remove = true
						p.Output.pendingRemoval.Store(true)
					case StopScriptVoice:
						retire(h)
					}
				}
				if cmd.Voice != nil {
					cmd.Voice.Complete(playing, err)
				}
			case StopVoice:
				retire(cmd.Handle)
				if cmd.Voice != nil {
					cmd.Voice.Complete(0, nil)
				}
			case Start2DVoice, StartEntityVoice, StartScriptVoice, PlayScript:
				if cmd.Kind == PlayScript && cmd.Play.Category == Soundscape {
					layers.scapes.direct(mixer, cmd.Play)
					continue
				}
				gain := float32(1)
				if cmd.Kind == Start2DVoice {
					gain = cmd.Volume
				}
				reply := startWithFade(cmd.Play, cmd.FadeInSeconds, cmd.Entity, false, gain)
				if reply.err == errBusMuted {
					reply = startedVoice{reason: noVoiceMuted}
				}
				if cmd.Voice != nil {
					id := reply.handle
					var row *driverRow
					if voice := voices[id]; voice != nil {
						row = voice.row
						voice.retired = cmd.Voice.retired
					} else if voice := spatial.find(id); voice != nil {
						row = voice.row
						voice.retired = cmd.Voice.retired
					}
					if cmd.Kind == StartScriptVoice && row != nil {
						row.published = true
						reply.handle = row.number
					}
					if !cmd.Voice.completeStart(reply) {
						retire(id)
					}
				} else if e := reply.err; e != nil {
					var refused contentRefusal
					if errors.As(e, &refused) {
						p.refuse(cmd.Play, refused.error)
					} else {
						p.failed(e)
					}
				}
			case SelectionReady:
			default:
				p.failed(errors.New("unknown physical audio command"))
			}
		}
		layers.nearby(mixer)
		if !mix.Muted[0] && !mix.Muted[4] {
			if err := layers.step(start, setExternalGain); err != nil {
				var refused contentRefusal
				if errors.As(err, &refused) {
					p.refuse(layers.script, refused.error)
				} else {
					p.failed(err)
					layers.releaseCloud(retire)
					layers.blocked = true
				}
			}
		}
		layers.updateSoundscapes(mixer, float32(time.Since(epoch).Seconds()))
		retired, spatialErr := spatial.pump(p.Output.pose.Load(), mix)
		if retired != 0 {
			p.mu.Lock()
			p.stopped += uint64(retired)
			p.mu.Unlock()
		}
		if spatialErr != nil {
			p.failed(spatialErr)
			spatial.close()
		}
		for key, movie := range movies {
			finished, err := movie.pump(conn, mix, applyMix)
			if err != nil || finished {
				key.mu.Lock()
				key.state.Err = err
				key.state.Drained = finished && err == nil
				key.mu.Unlock()
				movie.close()
				delete(movies, key)
			}
		}
		now := time.Now()
		at := float32(now.Sub(epoch).Seconds())
		service = service[:0]
		for i := 0; i < len(spatial.voices); {
			v := spatial.voices[i]
			if _, done := v.fade.advance(now); done {
				retire(v.handle)
				continue
			}
			i++
			if v.delay.ready(at) {
				service = append(service, v.handle)
			}
		}
		for id, v := range voices {
			if !v.delay.playing() {
				if _, done := v.fade.advance(now); done {
					retire(id)
					continue
				}
				if v.delay.ready(at) {
					service = append(service, id)
				}
				continue
			}
			if v.fadeInDuration > 0 && v.fadeInGain < 1 {
				level := min(float32(now.Sub(v.fadeInStart))/float32(v.fadeInDuration), 1)
				if level > v.fadeInGain {
					v.fadeInGain = level
					category := v.categoryGain(mix)
					if err := v.stream.gain(v.effectiveGain(category), nil); err != nil {
						p.failed(err)
						retire(id)
						continue
					}
				}
			}
			if changed, done := v.fade.advance(now); done {
				retire(id)
				continue
			} else if changed {
				category := v.categoryGain(mix)
				if err := v.stream.gain(v.effectiveGain(category), nil); err != nil {
					p.failed(err)
					retire(id)
					continue
				}
			}
			done, e := v.pump()
			if e != nil {
				p.failed(e)
			}
			if done && e == nil && v.delay != nil {
				v.delay.phase = delayFinished
				service = append(service, id)
			} else if done || e != nil {
				retire(id)
			}
		}

		slices.Sort(service)
		for _, id := range service {
			var err error
			var request Play
			var selected clip
			if v := voices[id]; v != nil {
				request = v.delay.script
				if v.delay.phase == delayFinished {
					selected, err = v.renew(clips, at)
				} else {
					err = v.connect(conn, wait, mix)
				}
			} else if sample := spatial.find(id); sample != nil {
				request = sample.delay.script
				if sample.delay.phase == delayFinished {
					selected, err = sample.renew(clips, p.Output.pose.Load(), at)
				} else {
					err = spatial.activate(conn, wait, sample, clips.spatialConfig)
				}
			} else {
				err = errors.New("scheduled audio lost its admitted voice")
			}
			if err != nil {
				if IsContentRefusal(err) {
					p.refuse(request, err)
				} else {
					p.failed(err)
				}
				retire(id)
			} else if selected.source.Path != "" {
				p.mu.Lock()
				p.lastSource = selected.source
				p.mu.Unlock()
			}
		}
	}
}
