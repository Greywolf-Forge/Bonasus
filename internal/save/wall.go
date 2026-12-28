package save

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math"
	"slices"
)

const wallPrefix = 6 * 4

type WallGroup struct {
	Owner, City             int32
	Phase                   uint32
	Height                  float32
	Lines, Points, Vertices int
}
type WallLine struct {
	Points [][3]float32
	Closed bool
}
type wallSpan struct{ offset, count int }
type storedWall struct {
	WallGroup
	lines                     []wallSpan
	borderOffset, phaseOffset int
}
type WallArchive struct {
	data   []byte
	groups []storedWall
}
type wallReader struct {
	wire []byte
	at   int
	err  error
}

func (r *wallReader) take(n int) []byte {
	if r.err != nil {
		return nil
	}
	if n < 0 || n > len(r.wire)-r.at {
		r.err = errors.New("truncated Great Wall archive")
		return nil
	}
	b := r.wire[r.at : r.at+n]
	r.at += n
	return b
}
func (r *wallReader) word() uint32 {
	p := r.take(4)
	if p == nil {
		return 0
	}
	return binary.LittleEndian.Uint32(p)
}
func (r *wallReader) version() {
	if r.word() != 0 && r.err == nil {
		r.err = errors.New("unknown Great Wall record version")
	}
}
func (r *wallReader) count(size int) int {
	n := int32(r.word())
	if n < 0 || int64(n)*int64(size) > int64(len(r.wire)-r.at) {
		r.err = errors.New("Great Wall count exceeds source")
		return 0
	}
	return int(n)
}

func ReadWallInterface(data []byte) (*WallArchive, bool, error) {
	var empty [wallPrefix]byte
	if len(data) < wallPrefix || !bytes.Equal(data[:wallPrefix], empty[:]) {
		return nil, false, nil
	}
	r := wallReader{wire: data, at: wallPrefix}
	r.version()
	count := r.count(28)
	a := &WallArchive{}
	for i := 0; i < count && r.err == nil; i++ {
		var g storedWall
		r.version()
		g.Lines = r.count(9)
		for j := 0; j < g.Lines && r.err == nil; j++ {
			r.version()
			n := r.count(12)
			g.lines = append(g.lines, wallSpan{r.at, n})
			g.Points += n
			r.take(n * 12)
			if b := r.take(1); b != nil && b[0] > 1 {
				r.err = errors.New("invalid Great Wall closure bit")
			}
		}
		g.Vertices = r.count(16)
		g.borderOffset = r.at
		for j := 0; j < g.Vertices && r.err == nil; j++ {
			r.version()
			r.take(12)
		}
		g.Owner = int32(r.word())
		g.City = int32(r.word())
		g.phaseOffset = r.at
		g.Phase = r.word()
		g.Height = math.Float32frombits(r.word())
		if g.Phase > 3 && r.err == nil {
			r.err = errors.New("unknown Great Wall motion phase")
		}
		a.groups = append(a.groups, g)
	}
	if r.err != nil {
		return nil, true, r.err
	}
	if r.at != len(data) {
		return nil, true, errors.New("trailing Great Wall manager data")
	}
	a.data = bytes.Clone(data)
	return a, true, nil
}
func (a *WallArchive) Groups() []WallGroup {
	if a == nil {
		return nil
	}
	rows := make([]WallGroup, len(a.groups))
	for i, g := range a.groups {
		rows[i] = g.WallGroup
	}
	return rows
}

func (a *WallArchive) Geometry(i int) ([]WallLine, [][3]int32, error) {
	if a == nil || i < 0 || i >= len(a.groups) {
		return nil, nil, errors.New("unknown archived wall")
	}
	g := &a.groups[i]
	lines := make([]WallLine, g.Lines)
	for i, span := range g.lines {
		line := &lines[i]
		line.Points = make([][3]float32, span.count)
		off := span.offset
		for j := range line.Points {
			for k := range line.Points[j] {
				line.Points[j][k] = math.Float32frombits(binary.LittleEndian.Uint32(a.data[off:]))
				off += 4
			}
		}
		line.Closed = a.data[off] != 0
	}
	border := make([][3]int32, g.Vertices)
	off := g.borderOffset
	for j := range border {
		off += 4
		for k := range border[j] {
			border[j][k] = int32(binary.LittleEndian.Uint32(a.data[off:]))
			off += 4
		}
	}
	return lines, border, nil
}

func (a *WallArchive) AppendGroup(owner, city int32, phase uint32, height float32, lines []WallLine, border [][3]int32) error {
	if a == nil || phase > 3 {
		return errors.New("invalid Great Wall group")
	}
	if len(a.groups) >= math.MaxInt32 || len(lines) > math.MaxInt32 || len(border) > math.MaxInt32 {
		return errors.New("Great Wall group count exceeds BTS int32")
	}
	base := len(a.data)
	if base == 0 {
		base = wallPrefix + 8
	}
	size := uint64(28) + uint64(len(border))*16
	points := 0
	for _, line := range lines {
		if len(line.Points) > math.MaxInt32 {
			return errors.New("Great Wall point count exceeds BTS int32")
		}
		size += 9 + uint64(len(line.Points))*12
		if size > uint64(math.MaxInt-base) {
			return errors.New("Great Wall archive exceeds addressable memory")
		}
		points += len(line.Points)
	}
	if size > uint64(math.MaxInt-base) {
		return errors.New("Great Wall archive exceeds addressable memory")
	}
	if len(a.data) == 0 {
		a.data = make([]byte, base)
	}
	a.data = slices.Grow(a.data, int(size))
	wire := a.data
	word := func(value uint32) { wire = binary.LittleEndian.AppendUint32(wire, value) }
	g := storedWall{WallGroup: WallGroup{Owner: owner, City: city, Phase: phase, Height: height, Lines: len(lines), Points: points, Vertices: len(border)}}
	word(0)
	word(uint32(len(lines)))
	for _, line := range lines {
		word(0)
		word(uint32(len(line.Points)))
		g.lines = append(g.lines, wallSpan{len(wire), len(line.Points)})
		for _, point := range line.Points {
			for _, v := range point {
				word(math.Float32bits(v))
			}
		}
		if line.Closed {
			wire = append(wire, 1)
		} else {
			wire = append(wire, 0)
		}
	}
	word(uint32(len(border)))
	g.borderOffset = len(wire)
	for _, v := range border {
		word(0)
		for _, k := range v {
			word(uint32(k))
		}
	}
	word(uint32(owner))
	word(uint32(city))
	g.phaseOffset = len(wire)
	word(phase)
	word(math.Float32bits(height))
	a.groups = append(a.groups, g)
	binary.LittleEndian.PutUint32(wire[wallPrefix+4:], uint32(len(a.groups)))
	a.data = wire
	return nil
}

func (a *WallArchive) SetMotion(index int, phase uint32, height float32) error {
	if a == nil || index < 0 || index >= len(a.groups) || phase > 3 {
		return errors.New("invalid Great Wall motion target")
	}
	g := &a.groups[index]
	g.Phase, g.Height = phase, height
	binary.LittleEndian.PutUint32(a.data[g.phaseOffset:], phase)
	binary.LittleEndian.PutUint32(a.data[g.phaseOffset+4:], math.Float32bits(height))
	return nil
}

func (a *WallArchive) EraseRetiredGroup(index int) error {
	if a == nil || index < 0 || index >= len(a.groups) || a.groups[index].Phase != 3 {
		return errors.New("Great Wall group has not retired")
	}
	first := wallPrefix + 8
	if index > 0 {
		first = a.groups[index-1].phaseOffset + 8
	}
	end := a.groups[index].phaseOffset + 8
	a.data = slices.Delete(a.data, first, end)
	a.groups = slices.Delete(a.groups, index, index+1)
	for i := index; i < len(a.groups); i++ {
		g := &a.groups[i]
		g.phaseOffset -= end - first
		g.borderOffset -= end - first
		for j := range g.lines {
			g.lines[j].offset -= end - first
		}
	}
	binary.LittleEndian.PutUint32(a.data[wallPrefix+4:], uint32(len(a.groups)))
	return nil
}

func (a *WallArchive) Sink(owner, city int32) {
	if a == nil {
		return
	}
	a.sink(owner, city, len(a.groups))
}

func (a *WallArchive) sink(owner, city int32, prior int) {
	for i := range prior {
		g := &a.groups[i]
		if g.Owner == owner && g.City == city {
			g.Phase = 1
			binary.LittleEndian.PutUint32(a.data[g.phaseOffset:], 1)
		}
	}
}

func (a *WallArchive) ReplaceCityGroup(owner, city int32, phase uint32, height float32, lines []WallLine, border [][3]int32) error {
	if a == nil {
		return errors.New("missing Great Wall archive")
	}
	prior := len(a.groups)
	if err := a.AppendGroup(owner, city, phase, height, lines, border); err != nil {
		return err
	}
	a.sink(owner, city, prior)
	return nil
}

func (a *WallArchive) Bytes() []byte {
	if a == nil {
		return nil
	}
	if len(a.data) == 0 {
		return make([]byte, wallPrefix+8)
	}
	return bytes.Clone(a.data)
}
