package userprofile

import (
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"slices"
	"unicode/utf8"
)

const DefaultVolumeStops int32 = 20

const DefaultRenderQuality int32 = 1

type Audio struct {
	Volume int32
	Muted  bool
}

const BuildQueueSlots = 10

type Profile struct {
	queues                                                           [BuildQueueSlots][]string
	wire                                                             *wireFields
	Selection                                                        *Selection
	Name                                                             string
	Player, Graphics                                                 []bool
	GraphicsLevel, Render, Globe, AA, Movie, Width, Height, MainMenu int32
	Master, Music, Effects, Speech, Ambience, Interface              Audio
	Speaker, MusicPath                                               string
	Voice                                                            bool
	CaptureVolume, PlaybackVolume, CaptureDevice, PlaybackDevice     int32
	Clock, Hours24, Grid, Yields, Scores, Map                        bool
	GlobeLayer, GlobeOption                                          int32
}

func (p *Profile) AudioChannels() [6]*Audio {
	return [6]*Audio{&p.Master, &p.Music, &p.Effects, &p.Speech, &p.Ambience, &p.Interface}
}

type reader struct {
	data []byte
	at   int
	err  error
}

func (r *reader) fail(reason string) {
	if r.err == nil {
		r.err = fmt.Errorf("PFL byte %d: %s", r.at, reason)
	}
}
func (r *reader) take(n int) []byte {
	if r.err != nil {
		return nil
	}
	if n < 0 || n > len(r.data)-r.at {
		r.fail("truncated field")
		return nil
	}
	v := r.data[r.at : r.at+n]
	r.at += n
	return v
}
func (r *reader) number() int32 {
	v := r.take(4)
	if v == nil {
		return 0
	}
	return int32(binary.LittleEndian.Uint32(v))
}
func (r *reader) bytestring() []byte {
	n := uint32(r.number())
	if uint64(n) > uint64(len(r.data)-r.at) {
		r.fail("truncated string")
		return nil
	}
	return r.take(int(n))
}
func (r *reader) bit() bool {
	b := r.take(1)
	if b == nil {
		return false
	}
	if b[0] > 1 {
		r.fail("invalid boolean")
	}
	return b[0] == 1
}
func (r *reader) bits(n int) []bool {
	if n < 0 || n > len(r.data)-r.at {
		r.fail("truncated SDK option array")
		return nil
	}
	if r.err != nil {
		return nil
	}
	bits := make([]bool, n)
	for i := range bits {
		bits[i] = r.bit()
	}
	return bits
}
func (r *reader) audio() Audio { return Audio{r.number(), r.bit()} }
func latin1(data []byte) string {
	buf := make([]byte, 0, len(data))
	for _, v := range data {
		buf = utf8.AppendRune(buf, rune(v))
	}
	return string(buf)
}

func Read(source io.Reader, players, graphics int) (*Profile, error) {
	if source == nil || players < 0 || graphics < 0 {
		return nil, errors.New("invalid PFL source or SDK option counts")
	}
	data, err := io.ReadAll(source)
	if err != nil {
		return nil, err
	}
	r := reader{data: data}
	p := &Profile{Name: latin1(r.bytestring())}
	version := r.number()
	if r.err != nil {
		return nil, r.err
	}
	if version != 41 {
		return nil, fmt.Errorf("unsupported PFL version %d", version)
	}
	opaque := r.take(1)
	p.Player = r.bits(players)
	p.GraphicsLevel = r.number()
	p.Graphics = r.bits(graphics)
	p.Render = r.number()
	p.Globe = r.number()
	p.AA = r.number()
	p.Movie = r.number()
	r.number()
	p.Width = r.number()
	p.Height = r.number()
	p.MainMenu = r.number()
	for _, bus := range p.AudioChannels() {
		*bus = r.audio()
	}
	p.Speaker = string(r.bytestring())
	p.MusicPath = string(r.bytestring())
	p.Voice = r.bit()
	p.CaptureVolume = r.number()
	p.PlaybackVolume = r.number()
	p.CaptureDevice = r.number()
	p.PlaybackDevice = r.number()
	p.Clock = r.bit()
	p.Hours24 = r.bit()
	for slot := range p.queues {
		count := r.number()
		if count < 0 || int64(count) > int64((len(data)-r.at)/4) {
			r.fail("invalid build queue count")
			break
		}
		for i := int32(0); i < count && r.err == nil; i++ {
			p.queues[slot] = append(p.queues[slot], string(r.bytestring()))
		}
		if r.err != nil {
			break
		}
	}
	p.Grid = r.bit()
	p.Yields = r.bit()
	p.GlobeLayer = r.number()
	p.GlobeOption = r.number()
	p.Scores = r.bit()
	p.Map = r.bit()
	if r.err != nil {
		return nil, r.err
	}
	if r.at != len(data) {
		return nil, fmt.Errorf("unrecognized PFL suffix (%d bytes)", len(data)-r.at)
	}
	p.wire = &wireFields{
		preOptions: opaque[0],
		players:    players, graphics: graphics, digest: sha256.Sum256(data),
	}
	return p, nil
}

func (p *Profile) BuildQueue(slot int) ([]string, error) {
	if p == nil || slot < 0 || slot >= len(p.queues) {
		return nil, errors.New("build queue requires an active profile and valid slot")
	}
	return slices.Clone(p.queues[slot]), nil
}
