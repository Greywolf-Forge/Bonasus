// SPDX-License-Identifier: MIT
package gfc

import "errors"

type controlRuntimeGObjectRelease struct {
	step     uint8
	value    uint32
	countOne bool
	links    *controlRuntimeGObjectReleaseLinks
	linked   controlRuntimeGObjectLinkedRelease
}

func (f *controlRuntimeGObjectRelease) resume(words controlRuntimeConstructorWords, terminal func(uint32) error) error {
	if words == nil || terminal == nil {
		return errControlRuntimeConstructorWords
	}
	for f.step < 10 {
		var err error
		switch f.step {
		case 0:
			f.value, err = words.ReadConstructorWord(12)
		case 1:
			if f.value == 0xbebc7c {
				f.step = 10
				continue
			}
			if f.value != 0xbebc84 {
				return errors.New("GObject release policy is not bound")
			}
		case 2:
			f.value, err = words.ReadConstructorWord(8)
		case 3:
			err = words.StoreConstructorWord(8, f.value-1)
		case 4:
			f.value, err = words.ReadConstructorWord(8)
		case 5:
			f.countOne = f.value == 1
			if f.value != 0 && f.value != 1 {
				f.step = 10
				continue
			}
		case 6:
			var link uint32
			link, err = words.ReadConstructorWord(0x10)
			if err == nil {

				if f.value == 1 {
					f.step = 10
					if link != 0 {
						f.value, f.step = link, 7
					}
					continue
				}
				f.value = link
			}
		case 7:
			if f.value != 0 {
				if err := f.linked.resume(words, f.value, f.countOne, terminal, f.links); err != nil {
					return err
				}
				f.step = 10
				continue
			}
		case 8:
			f.value, err = words.ReadConstructorWord(0)
		case 9:
			err = terminal(f.value)
		}
		if err != nil {
			return err
		}
		f.step++
	}
	return nil
}
