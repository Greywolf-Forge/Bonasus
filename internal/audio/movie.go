package audio

import (
	"context"
	"errors"
	"sync"
	"time"

	"bonasusx5/internal/bink"
)

type MovieState struct {
	Ready, Started, Drained     bool
	Err                         error
	SourceFrames, SilenceFrames int64
	Rate                        int
	Epoch, StartedAt            time.Time
}

type MovieVoice struct {
	mu     sync.Mutex
	ctx    context.Context
	cancel context.CancelFunc
	output *Output
	path   string
	track  int
	open   bink.Opener
	state  MovieState
}

func (o *Output) PrepareMovie(ctx context.Context, path string, track int) (*MovieVoice, error) {
	return o.PrepareMovieFrom(ctx, path, track, nil)
}

func (o *Output) PrepareMovieFrom(ctx context.Context, path string, track int, open bink.Opener) (*MovieVoice, error) {
	if ctx == nil || path == "" || track < 0 {
		return nil, errors.New("invalid movie voice request")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(ctx)
	v := &MovieVoice{ctx: ctx, cancel: cancel, output: o, path: path, track: track, open: open}
	if !o.Submit(Command{Kind: PrepareMovieVoice, Movie: v}) {
		cancel()
		return nil, ErrPlaybackUnavailable
	}
	return v, nil
}

func (v *MovieVoice) Start(epoch time.Time) {
	if epoch.IsZero() {
		return
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.state.Epoch.IsZero() {
		v.state.Epoch = epoch
	}
}

func (v *MovieVoice) State() MovieState {
	v.mu.Lock()
	defer v.mu.Unlock()
	s := v.state
	if s.Err == nil && !s.Drained {
		s.Err = v.ctx.Err()
		if s.Err == nil && !v.output.Ready() {
			s.Err = ErrPlaybackUnavailable
		}
	}
	return s
}

func (v *MovieVoice) Close() { v.cancel() }
