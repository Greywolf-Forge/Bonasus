package userprofile

import (
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"math"
)

type wireFields struct {
	preOptions        byte
	players, graphics int
	digest            [sha256.Size]byte
}

func (p *Profile) Encode() ([]byte, error) {
	if p == nil || p.wire == nil {
		return nil, errors.New("PFL writer needs a complete version 41 record")
	}
	if len(p.Player) != p.wire.players || len(p.Graphics) != p.wire.graphics {
		return nil, errors.New("PFL option arrays differ from the loaded SDK")
	}
	var name []byte
	for _, r := range p.Name {
		if r > 255 {
			return nil, errors.New("PFL profile name is not representable in Latin-1")
		}
		name = append(name, byte(r))
	}
	if uint64(len(name)) > math.MaxUint32 || uint64(len(p.Speaker)) > math.MaxUint32 || uint64(len(p.MusicPath)) > math.MaxUint32 {
		return nil, errors.New("PFL string exceeds its 32-bit length field")
	}
	var wire []byte
	number := func(v int32) { wire = binary.LittleEndian.AppendUint32(wire, uint32(v)) }
	text := func(v string) {
		wire = binary.LittleEndian.AppendUint32(wire, uint32(len(v)))
		wire = append(wire, v...)
	}
	bit := func(v bool) {
		if v {
			wire = append(wire, 1)
		} else {
			wire = append(wire, 0)
		}
	}
	text(string(name))
	number(41)
	wire = append(wire, p.wire.preOptions)
	for _, v := range p.Player {
		bit(v)
	}
	number(p.GraphicsLevel)
	for _, v := range p.Graphics {
		bit(v)
	}
	for _, v := range []int32{p.Render, p.Globe, p.AA, p.Movie, 0, p.Width, p.Height, p.MainMenu} {

		number(v)
	}
	for _, bus := range p.AudioChannels() {
		number(bus.Volume)
		bit(bus.Muted)
	}
	text(p.Speaker)
	text(p.MusicPath)
	bit(p.Voice)
	for _, v := range []int32{p.CaptureVolume, p.PlaybackVolume, p.CaptureDevice, p.PlaybackDevice} {
		number(v)
	}
	bit(p.Clock)
	bit(p.Hours24)
	for _, queue := range p.queues {
		if len(queue) > math.MaxInt32 {
			return nil, errors.New("PFL queue exceeds its signed count")
		}
		number(int32(len(queue)))
		for _, name := range queue {
			if uint64(len(name)) > math.MaxUint32 {
				return nil, errors.New("PFL queue item exceeds its 32-bit length field")
			}
			text(name)
		}
	}
	bit(p.Grid)
	bit(p.Yields)
	number(p.GlobeLayer)
	number(p.GlobeOption)
	bit(p.Scores)
	bit(p.Map)
	return wire, nil
}
