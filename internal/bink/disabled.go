//go:build !bink || (!linux && !windows) || !amd64 || !cgo

package bink

import (
	"bonasusx5/internal/assets"
	"context"
)

type Decoder struct{}

func Open(context.Context, *assets.Catalog, string, Selection) (*Decoder, error) {
	return nil, ErrDisabled
}
func (*Decoder) Info() Info                                       { return Info{} }
func (*Decoder) Next(context.Context) (Sample, error)             { return Sample{}, ErrDisabled }
func (*Decoder) NextInto(context.Context, Sample) (Sample, error) { return Sample{}, ErrDisabled }
func (*Decoder) Close() error                                     { return nil }
