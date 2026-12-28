package save

import (
	"encoding/binary"
	"math"
)

func (w *gameWire) index(limit int64, optional bool, name string) int32 {
	id := w.word()
	if optional && id == -1 {
		return id
	}
	if id < 0 || int64(id) >= limit {
		w.fail("saved " + name + " outside active SDK catalog")
	}
	return id
}

func (w *gameWire) reference(players int64) {
	owner := w.index(players, true, "reference owner")
	id := w.word()
	if (owner == -1) != (id == -1) {
		w.fail("incomplete SDK object reference")
	}
}

func (w *gameWire) modifiers(kinds, channels int64) {
	for n := w.count(); n > 0 && w.err == nil; n-- {
		w.index(kinds, false, "modifier type")
		w.index(channels, false, "modifier channel")
		w.word()
	}
}

func (w *gameWire) weights(classes int64) {
	n := w.count()
	if int64(n) > classes || n > w.r.Left()/8 {
		w.fail("invalid unit class weight count")
		return
	}
	previous := int32(-1)
	for ; n > 0 && w.err == nil; n-- {
		kind := w.index(classes, false, "weighted unit class")
		if kind <= previous {
			w.fail("duplicate or unordered unit class weight")
		}
		previous = kind
		w.word()
	}
}

func (w *gameWire) plotNames() {
	n := w.count()
	if n > w.r.Left()/12 {
		w.fail("truncated city name map")
		return
	}
	seen := make(map[[2]int32]bool)
	for ; n > 0 && w.err == nil; n-- {
		xy := [2]int32{w.word(), w.word()}
		if seen[xy] {
			w.fail("duplicate city name coordinate")
		}
		seen[xy] = true
		w.text(true)
	}
}

func (w *gameWire) consumptionRows(lengths []int32) {
	n := w.count()
	if n == 0 {
		return
	}
	if n != len(lengths) || n > w.r.Left()/4 {
		w.fail("plot group row count differs from SDK building catalog")
		return
	}
	for _, columns := range lengths {
		w.activeArray(w.count(), int(columns), 4, false)
		if w.err != nil {
			return
		}
	}
}

func (w *gameWire) turnValues(metrics int64) {
	previous := int32(-1)
	for left := w.count(); left > 0 && w.err == nil; {
		key := w.index(metrics, false, "metric")
		n := w.count()
		if key <= previous || n == 0 || n > left || n > w.r.Left() {
			w.fail("invalid metric series order or length")
			return
		}
		previous = key
		left -= n
		next := int64(math.MinInt32)
		for n > 0 && w.err == nil {
			start := int64(w.word())
			value := int64(w.word())
			buf := w.take(2)
			if buf == nil {
				return
			}
			size := int(binary.LittleEndian.Uint16(buf))
			if size == 0 || size > n || start < next || start+int64(size) > math.MaxInt32 {
				w.fail("invalid or overlapping metric chunk")
				return
			}
			next = start + int64(size)
			n -= size
			if size > 1 {
				width := w.countByte(true)
				if width != 1 && width != 2 && width != 4 {
					w.fail("invalid metric difference width")
					return
				}
				deltas := w.take(int64(size-1) * int64(width))
				for len(deltas) > 0 {
					switch width {
					case 1:
						value += int64(int8(deltas[0]))
					case 2:
						value += int64(int16(binary.LittleEndian.Uint16(deltas)))
					case 4:
						value += int64(int32(binary.LittleEndian.Uint32(deltas)))
					}
					if value < math.MinInt32 || value > math.MaxInt32 {
						w.fail("metric difference exceeds signed SDK value")
						return
					}
					deltas = deltas[width:]
				}
			}
		}
	}
}
