// SPDX-License-Identifier: MIT
package gfc

import "errors"

type controlRuntimeGObjectReleaseLink interface {
	controlRuntimeConstructorWords
	Detach() error
	ReleaseZero() error
}

type controlRuntimeGObjectReleaseLinks struct {
	Resolve       func(uint32) (controlRuntimeGObjectReleaseLink, error)
	CurrentF4Zero func(uint32) error
	StoreLinkZero func() error
}

type controlRuntimeGObjectLinkedRelease struct {
	step     uint8
	value    uint32
	table    uint32
	captured controlRuntimeGObjectReleaseLink
}

func (f *controlRuntimeGObjectLinkedRelease) resume(words controlRuntimeConstructorWords, address uint32, countOne bool, terminal func(uint32) error, links *controlRuntimeGObjectReleaseLinks) error {
	if links == nil {
		return errors.New("GObject callback-link release is not bound")
	}
	for f.step < 14 {
		var err error
		switch f.step {
		case 0:
			if links.Resolve == nil {
				return errors.New("captured GObject link is not bound")
			}
			f.captured, err = links.Resolve(address)
			if err == nil && f.captured == nil {
				return errors.New("non-NULL GObject link has no physical binding")
			}
		case 1:
			if countOne {
				f.value, err = f.captured.ReadConstructorWord(8)
			}
		case 2:
			if countOne && f.value != 0 {
				f.step = 14
				continue
			}
		case 3:
			f.table, err = words.ReadConstructorWord(0)
		case 4:
			if links.CurrentF4Zero == nil {
				return errors.New("current GObject vF4 is not bound")
			}
			err = links.CurrentF4Zero(f.table)
		case 5:
			f.value, err = f.captured.ReadConstructorWord(0x28)
		case 6:
			if f.value != 0 {
				err = f.captured.Detach()
			}
		case 7:
			err = f.captured.StoreConstructorWord(0x1c, 0)
		case 8:
			if links.StoreLinkZero == nil {
				return errors.New("GObject C10 clear has no physical binding")
			}
			err = links.StoreLinkZero()
		case 9:
			f.table, err = words.ReadConstructorWord(0)
		case 10:
			err = terminal(f.table)
		case 11:
			if countOne {
				f.step = 13
				continue
			}
			f.value, err = f.captured.ReadConstructorWord(8)
		case 12:
			if f.value != 0 {
				f.step = 14
				continue
			}
		case 13:
			err = f.captured.ReleaseZero()
		}
		if err != nil {
			return err
		}
		f.step++
	}
	return nil
}
