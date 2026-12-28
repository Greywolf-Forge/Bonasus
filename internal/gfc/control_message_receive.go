package gfc

import "errors"

var ErrControlMessageReceiveAdapter = errors.New("Control message receiver has no physical adapter")

type ControlMessageReceiveHost interface {
	ControlMessageMapsHost
	PreprocessControlMessage(*ControlPendingLocalMessage) (uint32, error)
	ReceiveControlMessage(*ControlPendingLocalMessage) (uint32, error)
}

type ControlMessageReceiveResult struct {
	Value     uint32
	Maps      ControlMessageMapResult
	Completed bool
}

func ApplyControlMessageFallback(host ControlMessageReceiveHost, incoming *ControlPendingLocalMessage) (result ControlMessageReceiveResult, err error) {
	if host == nil || incoming == nil {
		return result, ErrControlMessageReceiveAdapter
	}
	live, err := host.Current()
	if err != nil || !live {
		return result, err
	}
	defer func() {
		live, after := host.Current()
		err = errors.Join(err, after)
		result.Completed = result.Completed && live && err == nil
	}()
	value, err := host.PreprocessControlMessage(incoming)
	if value != 0 {
		result.Value = value - 1
		result.Completed = err == nil
		return result, err
	}
	if err != nil {
		return result, err
	}
	live, err = host.Current()
	if err != nil || !live {
		return result, err
	}
	result.Maps, err = ApplyControlMessageMaps(host, incoming)
	if err != nil || !result.Maps.Completed {
		return result, err
	}
	if result.Maps.Consumed {
		result.Value, result.Completed = 1, true
		return result, nil
	}
	result.Value, err = host.ReceiveControlMessage(incoming)
	result.Completed = err == nil
	return result, err
}

type ControlUIToggleHost interface {
	Current() (bool, error)
	UIToggleEvent() (uint16, error)
	SendControlMessage(*ControlPendingLocalMessage) (uint32, error)
	ReleasePendingLocalPayload(uint32) error
}

type ControlUIToggleResult struct {
	Invoked   bool
	Completed bool
}

func SendControlUIToggle(host ControlUIToggleHost, requestedChoice int32) (result ControlUIToggleResult, err error) {
	if host == nil {
		return result, ErrControlMessageReceiveAdapter
	}
	live, err := host.Current()
	if err != nil || !live {
		return result, err
	}
	event, err := host.UIToggleEvent()
	if err != nil {
		return result, err
	}
	message := ControlPendingLocalMessage{Event: event, P: [6]uint32{uint32(requestedChoice)}}
	defer func() {
		if message.Flags&0x24924 != 0 {
			err = errors.Join(err, releaseControlPendingLocalPayloads(host, &message))
		}
		live, after := host.Current()
		err = errors.Join(err, after)
		result.Completed = result.Completed && live && err == nil
	}()
	result.Invoked = true
	_, err = host.SendControlMessage(&message)
	result.Completed = err == nil
	return result, err
}
