// SPDX-License-Identifier: MIT
package save

import (
	"encoding/binary"
	"errors"
	"math"
	"slices"
)

type MapLines struct {
	LastID, LastGroup uint32
	Rows              []MapLine
}

type MapLine struct {
	Visible   []byte
	Owner     int32
	ID, Group uint32
	Points    [][3]float32
}

func finiteLineCoordinate(x float32) bool {
	return x >= -math.MaxFloat32 && x <= math.MaxFloat32
}

func SplitMapLines(data []byte, slots int) (MapLines, []byte, error) {
	var out MapLines
	_, at, err := readSignBlock(data, false)
	if err != nil {
		return out, nil, err
	}
	if slots <= 0 || slots > math.MaxInt32 {
		return out, nil, errors.New("invalid Line player domain")
	}
	r := wallReader{wire: data, at: at}
	r.version()
	count := r.count(20 + slots)
	for i := 0; i < count && r.err == nil; i++ {
		r.version()
		row := MapLine{Visible: slices.Clone(r.take(slots)), Owner: int32(r.word()), ID: r.word(), Group: r.word()}
		n := r.count(12)
		if r.err != nil {
			break
		}
		if row.Owner < 0 || int(row.Owner) >= slots {
			return MapLines{}, nil, errors.New("Line owner outside SDK player domain")
		}
		for _, v := range row.Visible {
			if v > 1 {
				return MapLines{}, nil, errors.New("invalid Line visibility bit")
			}
		}
		if n > 0 {
			row.Points = make([][3]float32, n)
		}
		for j := range row.Points {
			for k := range row.Points[j] {
				row.Points[j][k] = math.Float32frombits(r.word())
				if !finiteLineCoordinate(row.Points[j][k]) {
					return MapLines{}, nil, errors.New("non-finite Line coordinate")
				}
			}
		}
		out.Rows = append(out.Rows, row)
	}
	out.LastID, out.LastGroup = r.word(), r.word()
	if r.err != nil {
		return MapLines{}, nil, errors.New("invalid or truncated Line archive")
	}
	return out, append(make([]byte, wallPrefix), data[r.at:]...), nil
}

func (m MapLines) WithWall(wall []byte, slots int) ([]byte, error) {
	if len(wall) < wallPrefix+8 || len(m.Rows) > math.MaxInt32 || slots <= 0 {
		return nil, errors.New("invalid Line manager framing")
	}
	out := make([]byte, 8)
	word := func(x uint32) { out = binary.LittleEndian.AppendUint32(out, x) }
	word(0)
	word(uint32(len(m.Rows)))
	for _, row := range m.Rows {
		if len(row.Visible) != slots || row.Owner < 0 || int(row.Owner) >= slots || len(row.Points) > math.MaxInt32 {
			return nil, errors.New("invalid Line row")
		}
		word(0)
		for _, v := range row.Visible {
			if v > 1 {
				return nil, errors.New("invalid Line visibility bit")
			}
		}
		out = append(out, row.Visible...)
		word(uint32(row.Owner))
		word(row.ID)
		word(row.Group)
		word(uint32(len(row.Points)))
		for _, p := range row.Points {
			for _, x := range p {
				if !finiteLineCoordinate(x) {
					return nil, errors.New("non-finite Line coordinate")
				}
				word(math.Float32bits(x))
			}
		}
	}
	word(m.LastID)
	word(m.LastGroup)
	return append(out, wall[wallPrefix:]...), nil
}
