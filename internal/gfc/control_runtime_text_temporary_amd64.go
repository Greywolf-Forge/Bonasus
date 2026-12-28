// SPDX-License-Identifier: MIT
package gfc

import (
	"errors"
	"fmt"
)

type controlRuntimeTextTemporary struct {
	property                       *controlRuntimeTextProperty
	storage                        *controlRuntimeTextStorage
	input                          *controlRuntimeCountedWideCell
	initial                        controlRuntimeTextPropertyInit
	step                           uint8
	created                        *controlRuntimeTextProvider
	newEntered, newReturned        bool
	newError                       error
	old                            uint32
	oldRelease, unpublishedRelease *controlRuntimeTextRelease
	done, aborted                  bool
}

func (f *controlRuntimeTextTemporary) Run() (*controlRuntimeTextProperty, error) {
	if f == nil {
		return nil, errControlRuntimeText
	}
	if f.aborted {
		return f.property, errors.New("text temporary construction was abandoned")
	}
	if f.done {
		return f.property, nil
	}
	p := f.property
	if err := p.enter(f); err != nil {
		return p, err
	}
	defer func() { p.active = false }()
	for !f.done {
		var err error
		switch f.step {
		case 0:
			err = f.initial.run(p)
		case 1:
			if f.newEntered && !f.newReturned {
				return p, errors.New("text temporary provider construction has not returned")
			}
			if !f.newEntered {
				f.newEntered = true
				func() {
					defer func() {
						if cause := recover(); cause != nil {
							f.newError = fmt.Errorf("text temporary provider construction interrupted: %v", cause)
						}
					}()
					f.created, f.newError = newControlRuntimeTextProvider(f.storage, f.input, 0xbc81f0)
					f.newReturned = true
				}()
			}
			if f.newError != nil {
				return p, f.newError
			}
		case 2:
			f.old, err = p.read(8)
		case 3:
			if f.old != 0 {
				if f.oldRelease == nil {
					provider, e := p.providerAt(f.old)
					if e != nil {
						return p, e
					}
					f.oldRelease = &controlRuntimeTextRelease{provider: provider}
				}
				err = f.oldRelease.Run()
			}
		case 4:
			err = p.storeProvider(f.created)
		case 5:
			f.done, p.pending = true, nil
			return p, nil
		}
		if err != nil {
			return p, err
		}
		f.step++
	}
	return p, nil
}

func (f *controlRuntimeTextTemporary) CleanupUnpublished() error {
	if f == nil {
		return errControlRuntimeText
	}
	if f.aborted {
		return nil
	}
	p := f.property
	if f.done || f.step > 1 || p == nil || p.pending != f || p.active {
		return errors.New("text temporary publication must be continued")
	}
	if f.newEntered && !f.newReturned {
		return errors.New("text temporary provider result remains unknown")
	}
	p.active = true
	defer func() { p.active = false }()
	if f.created != nil {
		if f.created.constructed {
			if f.unpublishedRelease == nil {
				f.unpublishedRelease = &controlRuntimeTextRelease{provider: f.created}
			}
			if err := f.unpublishedRelease.Run(); err != nil {
				return err
			}
		} else {
			if err := f.created.cleanupIncomplete(); err != nil {
				return err
			}
		}
	}
	f.aborted, p.pending = true, nil
	return nil
}
