package gfc

import "errors"

var errControlFlagBit2Adapter = errors.New("Control flag notification requires actual self.v10C")

type controlFlagBit2Host interface {
	Current(ActivityRef) (bool, error)
	FlagBit2EventWORD() (uint16, error)
	DispatchControlFlagBit2(ActivityRef, *ControlPendingLocalMessage) (completed bool, err error)
	controlPendingPayloadReleaser
}

type controlFlagBit2Completion struct {
	Invoked   bool
	Completed bool
}

func sendControlFlagBit2Notification(host controlFlagBit2Host, self ActivityRef, old, next uint32) (result controlFlagBit2Completion, err error) {
	if old&2 == next&2 {
		result.Completed = true
		return result, nil
	}
	if host == nil {
		return result, errControlFlagBit2Adapter
	}
	live, err := host.Current(self)
	if err != nil || !live {
		return result, err
	}
	p0 := uint32(0)
	if next&2 == 0 {
		p0 = 1
	}
	event, err := host.FlagBit2EventWORD()
	if err != nil {
		return result, err
	}
	message := ControlPendingLocalMessage{Flags: 0, P: [6]uint32{p0}, Event: event}
	defer func() {
		if message.Flags&0x24924 != 0 {
			err = errors.Join(err, releaseControlPendingLocalPayloads(host, &message))
		}
		live, after := host.Current(self)
		err = errors.Join(err, after)
		result.Completed = result.Completed && live && err == nil
	}()
	result.Invoked = true
	result.Completed, err = host.DispatchControlFlagBit2(self, &message)
	return result, err
}
