//go:build !pulse || !linux || !cgo

package audio

import (
	"context"
	"errors"
)

func PulseInventory(context.Context, string) (*Devices, error) {
	return nil, errors.New("PulseAudio inventory requires a Linux build with pulse and cgo")
}
