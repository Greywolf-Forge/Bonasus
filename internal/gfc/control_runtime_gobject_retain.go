// SPDX-License-Identifier: MIT
package gfc

import "fmt"

type controlRuntimeGObjectRetain struct {
	step          uint8
	policy, count uint32
}

func (f *controlRuntimeGObjectRetain) resume(words controlRuntimeConstructorWords) error {
	if words == nil {
		return errControlRuntimeConstructorWords
	}
	for f.step < 4 {
		var err error
		switch f.step {
		case 0:
			f.policy, err = words.ReadConstructorWord(12)
		case 1:
			switch f.policy {
			case 0xbebc7c, 0xbece54:
				f.step = 4
				continue
			case 0xbebc84, 0xbece4c:
			default:
				return fmt.Errorf("GObject retain policy %08x is not bound", f.policy)
			}
		case 2:
			f.count, err = words.ReadConstructorWord(8)
		case 3:
			err = words.StoreConstructorWord(8, f.count+1)
		}
		if err != nil {
			return err
		}
		f.step++
	}
	return nil
}
