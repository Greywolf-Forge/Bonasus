package gfc

import "errors"

var ErrControlPendingProducerAdapter = errors.New("Control pending producer has no physical message adapter")

type ControlPendingLocalMessage struct {
	Flags uint32
	P     [6]uint32
	Event uint16
}

func (m *ControlPendingLocalMessage) EventWORD() uint16 { return m.Event }
func (m *ControlPendingLocalMessage) P0DWORD() uint32   { return m.P[0] }
func (m *ControlPendingLocalMessage) P1DWORD() uint32   { return m.P[1] }

type ControlPendingProducerHost interface {
	Current(ActivityRef) (bool, error)
	RuntimeEvent(ControlPendingSlot) (uint16, error)
	SendPendingLocalMessage(ActivityRef, *ControlPendingLocalMessage) (value uint32, completed bool, err error)
	ReleasePendingLocalPayload(uint32) error
}

type ControlPendingProducerCompletion struct {
	Invoked   bool
	Completed bool
}

type ControlPendingProducerBool struct {
	ControlPendingProducerCompletion
	Value bool
}

func SendControlPending400(host ControlPendingProducerHost, self ActivityRef, value uint32) (result ControlPendingProducerCompletion, err error) {
	result, _, err = sendControlPendingLocal(host, self, ControlPendingOR400, 0, value)
	return result, err
}

func SendControlPending200(host ControlPendingProducerHost, self ActivityRef, value uint32) (result ControlPendingProducerBool, err error) {
	var raw uint32
	result.ControlPendingProducerCompletion, raw, err = sendControlPendingLocal(host, self, ControlPendingOR200, 0, value)
	result.Value = raw != 0
	return result, err
}

func SendControlPending800Zero(host ControlPendingProducerHost, self ActivityRef) (result ControlPendingProducerBool, err error) {
	var raw uint32
	result.ControlPendingProducerCompletion, raw, err = sendControlPendingLocal(host, self, ControlPendingPreserve800, 4, 0)
	result.Value = raw != 0
	return result, err
}

func sendControlPendingLocal(host ControlPendingProducerHost, self ActivityRef, slot ControlPendingSlot, flags, p0 uint32) (result ControlPendingProducerCompletion, value uint32, err error) {
	if host == nil {
		return result, 0, ErrControlPendingProducerAdapter
	}
	live, err := host.Current(self)
	if err != nil || !live {
		return result, 0, err
	}
	event, err := host.RuntimeEvent(slot)
	if err != nil {
		return result, 0, err
	}
	message := ControlPendingLocalMessage{Flags: flags, P: [6]uint32{p0}, Event: event}
	defer func() {

		if message.Flags&0x24924 != 0 {
			err = errors.Join(err, releaseControlPendingLocalPayloads(host, &message))
		}
		live, after := host.Current(self)
		err = errors.Join(err, after)
		result.Completed = result.Completed && live && err == nil
	}()
	result.Invoked = true
	value, result.Completed, err = host.SendPendingLocalMessage(self, &message)
	return result, value, err
}

type controlPendingPayloadReleaser interface {
	ReleasePendingLocalPayload(uint32) error
}

func releaseControlPendingLocalPayloads(host controlPendingPayloadReleaser, message *ControlPendingLocalMessage) (err error) {
	for index := 0; index < len(message.P); index++ {
		if (message.Flags>>uint(3*index))&7 != 4 {
			continue
		}
		if value := message.P[index]; value != 0 {
			err = errors.Join(err, host.ReleasePendingLocalPayload(value))
		}
	}
	message.Flags &= 0xfffc0000
	return err
}
