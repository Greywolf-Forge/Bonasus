// SPDX-License-Identifier: MIT
package gfc

import (
	"errors"
	"fmt"

	"bonasusx5/internal/fstring"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/native32"
)

type ffontNameReceiver struct {
	av           nap.CurrentAVReference
	manager      ffontNameManager
	managerKnown bool
}

type ffontNameManager interface {
	removeFFontName(nap.CurrentAVReference) error
	addFFontName(nap.CurrentAVReference) error
}

type ffontNameCall struct {
	receiver                             *ffontNameReceiver
	owner                                *fstring.Owner
	newGUID                              func() (ffontGUIDFrame, error)
	entered, sourceReturned, cleanupDone bool
	phase                                string
	stopped                              error
	cleanupError                         error
	slot                                 *fstring.Slot
	guid                                 ffontGUIDFrame
	invocation                           native32.GUIDInvocation
	args                                 [4]uint32
	argsKnown                            [4]bool
	format                               *fstring.FormatCall
	av                                   nap.CurrentAVReference
	manager                              ffontNameManager
	capturedData                         fstring.Data
	namePrefix                           []byte
}

func newFFontNameCall(receiver *ffontNameReceiver, owner *fstring.Owner) *ffontNameCall {
	return &ffontNameCall{receiver: receiver, owner: owner, newGUID: newNativeFFontGUIDFrame}
}

func (c *ffontNameCall) stop(err error) error {
	c.stopped = fmt.Errorf("FFont name %s: %w", c.phase, err)
	return c.stopped
}

func (c *ffontNameCall) run() error {
	if c == nil {
		return errors.New("FFont name call is absent")
	}
	if c.sourceReturned {
		return c.finishPlatformCleanup()
	}
	if c.entered {
		if c.stopped != nil {
			return c.stopped
		}
		return errors.New("FFont name call is already active")
	}
	c.entered = true
	c.phase = "font label: initialize shared string"
	var err error
	c.slot, err = c.owner.NewSlot()
	if err != nil {
		return c.stop(err)
	}
	c.phase = "font label: retain GUID storage"
	if c.newGUID == nil {
		return c.stop(errors.New("GUID frame factory is unbound"))
	}
	c.guid, err = c.newGUID()
	if err != nil {
		return c.stop(err)
	}
	if c.guid == nil {
		return c.stop(errors.New("GUID frame factory returned NULL"))
	}
	c.phase = "font label: generate GUID"
	c.invocation = c.guid.Invoke()
	if !c.invocation.NormalReturn {
		cause := c.invocation.Cause
		if cause == nil {
			cause = errors.New("GUID invocation did not return normally")
		}
		return c.stop(cause)
	}

	c.phase = "font label: read GUID high word"
	word, err := c.guid.Read16LE(6)
	if err != nil {
		return c.stop(err)
	}
	c.args[2], c.argsKnown[2] = uint32(word), true
	c.phase = "font label: read GUID middle word"
	word, err = c.guid.Read16LE(4)
	if err != nil {
		return c.stop(err)
	}
	c.args[1], c.argsKnown[1] = uint32(word), true
	c.phase = "font label: read GUID tail"
	address, err := c.guid.Address32(8)
	if err != nil {
		return c.stop(err)
	}
	c.args[3], c.argsKnown[3] = address, true
	c.phase = "font label: read first GUID field"
	dword, err := c.guid.Read32LE(0)
	if err != nil {
		return c.stop(err)
	}
	c.args[0], c.argsKnown[0] = dword, true
	c.phase = "font label: format name"
	c.format = c.owner.FormatHex(c.slot, fstring.Bytes("%X%X%X%X\x00"), fstring.DWORDs(c.args[:]), fstring.WriteHex)
	if err := c.format.Run(); err != nil {
		return c.stop(err)
	}
	c.phase = "font label: get scene manager"
	if c.receiver == nil {
		return c.stop(errors.New("companion receiver is absent"))
	}

	if _, _, err := c.receiver.av.Resolve(); err != nil {
		return c.stop(err)
	}
	if !c.receiver.managerKnown {
		return c.stop(errors.New("companion manager word is unknown"))
	}
	c.av, c.manager = c.receiver.av, c.receiver.manager
	c.capturedData = c.slot.Data
	if c.manager != nil {
		c.phase = "font label: unregister previous name"
		if err := c.manager.removeFFontName(c.av); err != nil {
			return c.stop(err)
		}
	}
	c.phase = "font label: set name bytes"
	c.namePrefix, err = c.capturedData.ReadCString()
	if err != nil {
		return c.stop(err)
	}
	tree, object, err := c.av.Resolve()
	if err != nil {
		return c.stop(err)
	}

	c.phase = "CURRENT same-AV name sink"
	if err := tree.SetName(object, string(c.namePrefix)); err != nil {
		return c.stop(err)
	}
	if c.manager != nil {
		c.phase = "font label: register name"
		if err := c.manager.addFFontName(c.av); err != nil {
			return c.stop(err)
		}
	}
	c.phase = "font label: release local name"
	if err := c.owner.ReleaseData(c.slot.Data); err != nil {
		return c.stop(err)
	}
	c.sourceReturned = true
	return c.finishPlatformCleanup()
}

func (c *ffontNameCall) finishPlatformCleanup() error {
	if !c.sourceReturned {
		return errors.New("FFont name source suffix has not returned")
	}
	if c.cleanupDone {
		return nil
	}
	c.phase = "native GUID frame release after source return"
	if c.guid == nil {
		return c.stop(errors.New("GUID frame release has no retained owner"))
	}
	if err := c.guid.Release(); err != nil {
		c.cleanupError = fmt.Errorf("FFont name %s: %w", c.phase, err)
		return c.cleanupError
	}
	c.cleanupError = nil
	c.cleanupDone = true
	c.phase = "name returned"
	return nil
}
