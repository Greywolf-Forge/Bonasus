package bink

import (
	"context"
	"errors"
	"time"

	"bonasusx5/internal/assets"
)

type Cursor interface {
	Info() Info
	NextInto(context.Context, Sample) (Sample, error)
	Close() error
}

type Opener func(context.Context, Selection) (Cursor, error)

func FromCatalog(catalog *assets.Catalog, path string) Opener {
	return func(ctx context.Context, sel Selection) (Cursor, error) {
		return Open(ctx, catalog, path, sel)
	}
}

type Streams uint8

const (
	All Streams = iota
	Video
	Audio
)

type Selection struct {
	Streams    Streams
	AudioTrack int
}

type AudioTrack struct {
	StreamIndex, ID      int
	SampleRate, Channels int
}

type Info struct {
	Source                     assets.Source
	Width, Height              int
	Frames                     int64
	FrameRateNum, FrameRateDen int
	Duration                   time.Duration
	AudioTracks                []AudioTrack
}

type Sample struct {
	Stream Streams
	PTS    time.Duration
	RGBA   []byte
	Stereo []float32
}

var ErrDisabled = errors.New("Bink decoder unavailable in this build")
