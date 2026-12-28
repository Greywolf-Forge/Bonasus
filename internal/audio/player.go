package audio

import (
	"bonasusx5/internal/assets"
	"errors"
	"fmt"
	"os"
	"sync"
)

type Player struct {
	Output                    *Output
	ended                     chan struct{}
	mu                        sync.Mutex
	last                      error
	started, stopped, refused uint64
	lastRefusal               string
	lastSource                assets.Source
}
type PlaybackState struct {
	Started, Stopped, Refused uint64
	LastRefusal               string
	LastSource                assets.Source
}

func (p *Player) State() PlaybackState {
	p.mu.Lock()
	defer p.mu.Unlock()
	return PlaybackState{Started: p.started, Stopped: p.stopped, Refused: p.refused, LastRefusal: p.lastRefusal, LastSource: p.lastSource}
}
func (p *Player) Close() error {
	p.Output.Close()
	<-p.ended
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.last
}

type contentRefusal struct{ error }

func (e contentRefusal) Unwrap() error { return e.error }

func IsContentRefusal(err error) bool {
	var refused contentRefusal
	return errors.As(err, &refused)
}

func (p *Player) refuse(play Play, reason error) {
	message := fmt.Sprintf("%s (category %d, row %d): %v", play.ScriptID, play.Category, play.Ordinal, reason)
	p.mu.Lock()
	p.refused++
	p.lastRefusal = message
	p.mu.Unlock()
	fmt.Fprintln(os.Stderr, "Audio script declined:", message)
}

func (p *Player) failed(e error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.last == nil {
		p.last = e
	}
}

var ErrPlaybackUnavailable = errors.New("physical audio requires a Linux milesaudio + pulse build")
