package save

import (
	"errors"
	"math"
)

func ReplayBlocks(raw []byte, size int) ([]byte, error) {
	if size <= 0 || size%4 != 0 || size > math.MaxInt32/size {
		return nil, errors.New("unrepresentable SDK replay image extent")
	}
	w := gameWire{r: NewReader(raw)}
	version := w.word()
	if version < 2 || version > 4 {
		return nil, errors.New("unsupported SDK replay version")
	}
	w.take(8)
	for range 4 {
		w.text(true)
	}
	if version >= 4 {
		w.text(true)
	}
	w.take(20)
	for range 2 {
		w.take(int64(w.count()) * 4)
	}
	w.word()
	for n := w.count(); n > 0 && w.err == nil; n-- {
		w.take(20)
		w.text(true)
		w.word()
	}
	w.take(12)
	w.text(true)
	w.take(8)
	for n := w.count(); n > 0 && w.err == nil; n-- {
		w.take(8)
		w.take(int64(w.count()) * 16)
	}
	w.take(8)
	pixels := w.take(int64(size * size / 2))
	w.bools(1)
	if version >= 3 {
		w.text(false)
	}
	if w.err != nil {
		return nil, w.err
	}
	if w.r.Left() != 0 {
		return nil, errors.New("trailing SDK replay data")
	}
	return pixels, nil
}
