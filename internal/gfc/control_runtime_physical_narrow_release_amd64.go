// SPDX-License-Identifier: MIT
package gfc

import (
	"bonasusx5/internal/native32"
	"errors"
)

type controlRuntimePhysicalNarrowRelease struct {
	memory       *native32.Allocation
	offset       int
	emptyName    *native32.Allocation
	backing      *native32.Allocation
	free         func(*native32.Allocation) error
	step         uint8
	value, empty uint32
}

func (f *controlRuntimePhysicalNarrowRelease) run() error {
	for f.step < 4 {
		var err error
		switch f.step {
		case 0:
			f.value, err = f.memory.Read32LE(f.offset)
		case 1:
			f.empty, err = f.emptyName.Address32(0)
		case 2:
			if f.value == f.empty {
				f.step = 4
				continue
			}
			if f.free == nil {
				return errors.New("narrow string captured backing/free is not bound")
			}
			if f.value != 0 {
				if f.backing == nil {
					return errors.New("narrow string captured backing is not bound")
				}
				actual, e := f.backing.Address32(0)
				if e != nil {
					return e
				}
				if actual != f.value {
					return errors.New("narrow string captured address differs from backing")
				}
			} else if f.backing != nil {
				return errors.New("NULL narrow string has an unrelated backing")
			}
		case 3:
			err = f.free(f.backing)
		}
		if err != nil {
			return err
		}
		f.step++
	}
	return nil
}
