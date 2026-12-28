package gfc

import (
	"encoding/binary"
	"errors"
)

var errControlRuntimePropertyInterface = errors.New("control property lookup needs the current interface ID and the caller's record")

type controlRuntimePropertyInterfaceSource interface {
	RuntimePropertyInterfaceDWORD() (uint32, error)
}

func copyControlRuntimePropertyInterface(source controlRuntimePropertyInterfaceSource, local *[4]byte) (*[4]byte, error) {
	if source == nil || local == nil {
		return nil, errControlRuntimePropertyInterface
	}
	value, err := source.RuntimePropertyInterfaceDWORD()
	if err != nil {
		return nil, err
	}
	binary.LittleEndian.PutUint32(local[:], value)
	return local, nil
}

func readControlRuntimePropertyInterface(record *[4]byte) (uint32, error) {
	if record == nil {
		return 0, errControlRuntimePropertyInterface
	}
	return binary.LittleEndian.Uint32(record[:]), nil
}

func queryControlRuntimePropertyInterface(source controlRuntimePropertyInterfaceSource, local *[4]byte) (uint32, error) {
	record, err := copyControlRuntimePropertyInterface(source, local)
	if err != nil {
		return 0, err
	}
	return readControlRuntimePropertyInterface(record)
}
