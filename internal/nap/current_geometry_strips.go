// SPDX-License-Identifier: MIT
package nap

import (
	"fmt"
	"sync/atomic"
)

type CurrentStripPoints struct {
	words       []uint16
	initialized int
	retired     atomic.Bool
}

func (p *CurrentStripPoints) retire() {
	if p != nil {
		p.retired.Store(true)
	}
}
func (p *CurrentStripPoints) ReadWord(at int) (uint16, error) {
	if p == nil {
		return 0, unsupportedCurrent("TriStrips point read through NULL physical +4C")
	}
	if p.retired.Load() {
		return 0, unsupportedCurrent("TriStrips point read through retired physical +4C")
	}
	if at < 0 || at >= len(p.words) {
		return 0, fmt.Errorf("TriStrips index read %d outside physical allocation %d", at, len(p.words))
	}
	if at >= p.initialized {
		return 0, unsupportedCurrent("TriStrips point read %d precedes completed SOURCE input", at)
	}
	return p.words[at], nil
}

func stripRowViews(lengths, points []uint16) [][]uint16 {
	rows := make([][]uint16, len(lengths))
	offset := 0
	for j, length := range lengths {
		available := min(int(length), len(points)-offset)
		rows[j] = points[offset : offset+available]
		offset += available
		if available != int(length) {
			break
		}
	}
	return rows
}

func generatedFlatStripTopology(input *StripTopology) *StripTopology {
	if input.Strips == nil || input.points != nil {
		return input
	}
	topology := *input
	count := 0
	for _, length := range input.Lengths {
		count += int(length)
	}
	topology.points = make([]uint16, count)
	offset := 0
	for j, length := range input.Lengths {
		offset += copy(topology.points[offset:], input.Strips[j][:int(length)])
	}
	topology.Strips = stripRowViews(topology.Lengths, topology.points)
	return &topology
}

type CurrentTriStripsBorrow struct{ data *CurrentGeometryData }

func (d *CurrentGeometryData) BorrowTriStrips() (CurrentTriStripsBorrow, error) {
	if err := d.live(); err != nil {
		return CurrentTriStripsBorrow{}, err
	}
	if d.current.kind != "NiTriStripsData" || d.value == nil {
		return CurrentTriStripsBorrow{}, unsupportedCurrent("GetTriangle requires actual NiTriStripsData storage")
	}
	if !d.streamIDKnown || d.current.issuer == nil {
		return CurrentTriStripsBorrow{}, unsupportedCurrent("GetTriangle requires its constructor-issued Data+0E and process")
	}
	return CurrentTriStripsBorrow{d}, nil
}
func (b CurrentTriStripsBorrow) Process() *EffectIssuer {
	if b.data == nil || b.data.current == nil {
		return nil
	}
	return b.data.current.issuer
}
func (b CurrentTriStripsBorrow) Key() (uint16, error) {
	if b.data == nil {
		return 0, unsupportedCurrent("GetTriangle has no physical Data borrow")
	}
	if err := b.data.live(); err != nil {
		return 0, err
	}
	return b.data.StreamID()
}
func (b CurrentTriStripsBorrow) ReadLength(index uint16) (uint16, error) {
	if b.data == nil || b.data.current == nil || b.data.current.freed&geometryStripLengths != 0 {
		return 0, unsupportedCurrent("TriStrips length read through retired physical +48")
	}
	topology := b.data.value.SourceStrips
	if topology == nil || int(index) >= len(topology.Lengths) {
		return 0, unsupportedCurrent("TriStrips length read %d outside physical +48", index)
	}
	return topology.Lengths[index], nil
}
func (b CurrentTriStripsBorrow) Points() *CurrentStripPoints {
	if b.data == nil {
		return nil
	}
	return b.data.stripPoints
}

type CurrentTriStripsProcess interface {
	CurrentTriStripsIssuer() *EffectIssuer
	CurrentTriStripsTriangle(CurrentTriStripsBorrow, uint32, *[3]uint16) error
}

func (p *EffectIssuer) BorrowTriStripsProcess(candidate CurrentTriStripsProcess) (CurrentTriStripsProcess, error) {
	if p == nil || !p.geometryDataIDReady || candidate == nil || candidate.CurrentTriStripsIssuer() != p {
		return nil, unsupportedCurrent("TriStrips process binding has a different construction owner")
	}
	p.geometryStripsMu.Lock()
	defer p.geometryStripsMu.Unlock()
	if p.geometryStrips == nil {
		p.geometryStrips = candidate
	}
	return p.geometryStrips, nil
}

func (d *CurrentGeometryData) TriStripsTriangle(index uint32, output *[3]uint16) error {
	borrow, err := d.BorrowTriStrips()
	if err != nil {
		return err
	}
	issuer := borrow.Process()
	issuer.geometryStripsMu.Lock()
	process := issuer.geometryStrips
	issuer.geometryStripsMu.Unlock()
	if process == nil {
		return unsupportedCurrent("GetTriangle lacks its borrowed process accessor")
	}
	return process.CurrentTriStripsTriangle(borrow, index, output)
}
