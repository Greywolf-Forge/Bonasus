//go:build !milesaudio || !((pulse && linux) || (windows && bink)) || !amd64 || !cgo

package audio

import "context"

func StartPlayer(ctx context.Context, address string, clips *Clips) (*Player, error) {
	return nil, ErrPlaybackUnavailable
}
