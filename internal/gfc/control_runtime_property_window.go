package gfc

import (
	"encoding/binary"
	"errors"
)

var errControlRuntimePropertyWindow = errors.New("Control property vEC requires its actual Window v80, physical Control and returned DWORD")

type controlRuntimePropertyWindowHost interface {
	ControlRuntimeEndpointHost
	controlRuntimePropertyRegistryHost
	RuntimeWindowPropertyNamespaceWORD() (uint16, error)
	RuntimePropertyControlRef(controlRuntimeControlProperty) (ActivityRef, error)
	BorrowRuntimePropertyOutput(output any, size uint32) ([]byte, error)
}

type controlRuntimePropertyWindow interface {
	ControlRuntimeWindow
	RuntimeProperty80(property uint32) (controlRuntimeWordReturn, error)
}

type controlRuntimePropertyWindowOwner struct {
	ControlRuntimeEndpointHost
	outer ActivityRef
}

func (h controlRuntimePropertyWindowOwner) Current(ref ActivityRef) (bool, error) {
	live, err := h.ControlRuntimeEndpointHost.Current(h.outer)
	if err != nil || !live || ref == h.outer {
		return live && err == nil, err
	}
	return h.ControlRuntimeEndpointHost.Current(ref)
}

func queryControlRuntimePropertyWindow(host controlRuntimePropertyWindowHost, self ActivityRef, receiver controlRuntimeControlProperty, property uint32, output any) (result controlRuntimePropertyCallResult, err error) {
	if host == nil || receiver == nil || output == nil {
		return result, errControlRuntimePropertyWindow
	}
	owner := controlRuntimePropertyWindowOwner{ControlRuntimeEndpointHost: host, outer: self}
	selected := self
	defer func() {
		live, after := owner.Current(selected)
		err = errors.Join(err, after)
		result.Completed = result.Completed && live && err == nil
	}()
	live, err := owner.Current(self)
	if err != nil || !live {
		return result, err
	}
	namespace, err := host.RuntimeWindowPropertyNamespaceWORD()
	if err != nil {
		return result, err
	}
	member, callErr := queryControlRuntimePropertyNamespace(host, uint16(property), namespace)
	live, after := owner.Current(self)
	err = errors.Join(callErr, after)
	if err != nil || !live {
		return result, err
	}
	if member == 0 {
		return controlRuntimePropertyCallResult{Completed: true}, nil
	}
	receiverRef, err := host.RuntimePropertyControlRef(receiver)
	if err != nil {
		return result, err
	}
	selected = receiverRef
	live, err = owner.Current(selected)
	if err != nil || !live {
		return result, err
	}
	window, complete, callErr := resolveControlRuntimeWindow(owner, selected)
	live, after = owner.Current(selected)
	err = errors.Join(callErr, after)
	if err != nil || !complete || !live {
		return result, err
	}
	if window == nil {
		return controlRuntimePropertyCallResult{Completed: true}, nil
	}
	actual, ok := window.(controlRuntimePropertyWindow)
	if !ok {
		return result, errControlRuntimePropertyWindow
	}
	value, callErr := actual.RuntimeProperty80(property)
	if !value.Executed || !value.Returned {
		return result, errors.Join(callErr, errControlRuntimePropertyWindow)
	}

	dst, storeErr := host.BorrowRuntimePropertyOutput(output, 4)
	err = errors.Join(callErr, storeErr)
	if storeErr != nil {
		return result, err
	}
	if len(dst) < 4 {
		return result, errors.Join(err, errControlRuntimePropertyWindow)
	}
	binary.LittleEndian.PutUint32(dst[:4], value.EAX)
	result.AL = 1
	result.Completed = true
	return result, err
}
