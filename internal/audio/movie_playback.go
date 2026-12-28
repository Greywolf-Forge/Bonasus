//go:build milesaudio && ((pulse && linux) || (windows && bink)) && amd64 && cgo

package audio

import (
	"errors"
	"fmt"
	"io"
	"math"
	"sync"
	"time"
	"unsafe"

	"bonasusx5/internal/assets"
	"bonasusx5/internal/bink"
)

type movieChunk struct {
	rate   int
	sample bink.Sample
	err    error
}

func movieFeed(workers *sync.WaitGroup, catalog *assets.Catalog, v *MovieVoice) <-chan movieChunk {
	ctx, track := v.ctx, v.track
	out := make(chan movieChunk, 1)
	workers.Go(func() {
		defer close(out)
		send := func(chunk movieChunk) bool {
			select {
			case out <- chunk:
				return true
			case <-ctx.Done():
				return false
			}
		}
		open := v.open
		if open == nil {
			open = bink.FromCatalog(catalog, v.path)
		}
		d, err := open(ctx, bink.Selection{Streams: bink.Audio, AudioTrack: track})
		if err != nil {
			send(movieChunk{err: err})
			return
		}
		defer d.Close()
		tracks := d.Info().AudioTracks
		if track >= len(tracks) {
			send(movieChunk{err: fmt.Errorf("movie audio track %d unavailable", track)})
			return
		}
		if !send(movieChunk{rate: tracks[track].SampleRate}) {
			return
		}
		for {
			sample, err := d.NextInto(ctx, bink.Sample{})
			if !send(movieChunk{sample: sample, err: err}) || err != nil {
				return
			}
		}
	})
	return out
}

type movieStream struct {
	owner                  *MovieVoice
	feed                   <-chan movieChunk
	voice                  sampleVoice
	mix                    Mix
	rate                   int
	data, silence          []float32
	gap, written, material int64
	eof, primed            bool
}

func newMovieStream(v *MovieVoice, catalog *assets.Catalog, workers *sync.WaitGroup) *movieStream {
	return &movieStream{owner: v, feed: movieFeed(workers, catalog, v),
		voice: sampleVoice{category: 1, sourceGain: 1, externalGain: 1, movie: true}}
}

func (m *movieStream) close() {
	m.owner.cancel()
	if m.voice.stream != nil {
		m.voice.close()
	}
}

func (m *movieStream) receive() (movieChunk, bool) {
	select {
	case row, ok := <-m.feed:
		if !ok {
			return movieChunk{err: io.ErrUnexpectedEOF}, true
		}
		return row, true
	default:
		return movieChunk{}, false
	}
}

func (m *movieStream) connect(conn *playbackDevice, mix Mix) error {
	row, ok := m.receive()
	if !ok {
		return nil
	}
	if row.err != nil {
		return row.err
	}
	if row.rate <= 0 {
		return errors.New("Bink voice: missing source sample rate")
	}
	m.rate = row.rate
	stream, err := conn.stream(m.owner.path, row.rate, 2, mix.movieGain(), floatPCM, true)
	if err != nil {
		return err
	}
	m.voice.stream = stream
	m.mix = mix
	m.owner.mu.Lock()
	m.owner.state.Rate = row.rate
	m.owner.mu.Unlock()
	return nil
}

func movieFrameAt(pts time.Duration, rate int) (int64, error) {
	if pts < 0 || rate <= 0 {
		return 0, errors.New("invalid movie audio timestamp or rate")
	}
	secs := int64(pts / time.Second)
	fraction := (int64(pts%time.Second)*int64(rate) + int64(time.Second)/2) / int64(time.Second)
	if secs > (math.MaxInt64-fraction)/int64(rate) {
		return 0, errors.New("movie timestamp exceeds native audio extent")
	}
	return secs*int64(rate) + fraction, nil
}

func (m *movieStream) fill() error {
	writable, err := m.voice.stream.writable()
	if err != nil {
		return err
	}
	space := int(writable) / 8
	for space > 0 && !m.eof {
		if m.gap == 0 && len(m.data) == 0 {
			row, ok := m.receive()
			if !ok {
				break
			}
			if row.err == io.EOF {
				m.eof = true
				break
			}
			if row.err != nil {
				return row.err
			}
			frame, err := movieFrameAt(row.sample.PTS, m.rate)
			if err != nil {
				return err
			}
			if frame < m.written || row.sample.Stream != bink.Audio || len(row.sample.Stereo) == 0 || len(row.sample.Stereo)%2 != 0 {
				return errors.New("invalid movie audio block or overlapping PTS")
			}
			m.gap = frame - m.written
			m.data = row.sample.Stereo
		}
		var data []float32
		if m.gap > 0 {
			n := min(int64(space), m.gap)
			if int(n)*2 > len(m.silence) {
				m.silence = make([]float32, int(n)*2)
			}
			data = m.silence[:int(n)*2]
			m.gap -= n
		} else {
			n := min(space, len(m.data)/2)
			data = m.data[:n*2]
			m.data = m.data[n*2:]
			m.material += int64(n)
		}
		if err := m.voice.stream.write(unsafe.Pointer(&data[0]), len(data)*4); err != nil {
			return err
		}
		m.written += int64(len(data) / 2)
		space -= len(data) / 2
	}
	if (m.written > 0 && space == 0) || m.eof {
		m.primed = true
	}
	m.owner.mu.Lock()
	m.owner.state.SourceFrames = m.material
	m.owner.state.SilenceFrames = m.written - m.material
	m.owner.state.Ready = m.primed
	m.owner.mu.Unlock()
	return nil
}

func (m *movieStream) pump(conn *playbackDevice, mix Mix, apply func(*sampleVoice, Mix, Mix) error) (bool, error) {
	if err := m.owner.ctx.Err(); err != nil {
		return false, err
	}
	if m.voice.stream == nil {
		return false, m.connect(conn, mix)
	}
	stream := m.voice.stream
	if ready, err := stream.ready(); !ready || err != nil {
		return false, err
	}
	if m.mix != mix {
		if err := apply(&m.voice, m.mix, mix); err != nil {
			return false, err
		}
		m.mix = mix
	}
	if stream.draining() {
		return stream.drained()
	}
	if !m.eof {
		if err := m.fill(); err != nil {
			return false, err
		}
	}
	state := m.owner.State()
	if !state.Started {
		if !m.primed || state.Epoch.IsZero() || time.Now().Before(state.Epoch) {
			return false, nil
		}
		if started, err := stream.resumeMovie(); !started || err != nil {
			return false, err
		}
		m.owner.mu.Lock()
		m.owner.state.Started = true
		m.owner.state.StartedAt = time.Now()
		m.owner.mu.Unlock()
	}
	if m.eof {
		if err := stream.startDrain(); err != nil {
			return false, err
		}
	}
	return false, nil
}
