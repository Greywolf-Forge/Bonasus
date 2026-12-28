package gfc

import (
	"errors"

	"bonasusx5/internal/processinput"
)

type GUIInputLease interface {
	InputBuffers() *GUIRootInputBuffers
	ReleaseGUIInput() error
}

type GUIInputAccessors struct {
	AcquireCurrentGUI func() (GUIInputLease, error)
}

func (a GUIInputAccessors) withCurrentBuffers(use func(*GUIRootInputBuffers) error) (err error) {
	if a.AcquireCurrentGUI == nil {
		return ErrGUIInputAdapter
	}
	lease, err := a.AcquireCurrentGUI()
	if lease != nil {
		defer func() { err = errors.Join(err, lease.ReleaseGUIInput()) }()
	}
	if err != nil {
		return err
	}
	if lease == nil {
		return ErrGUIInputAdapter
	}
	buffers := lease.InputBuffers()
	if buffers == nil {
		return ErrGUIInputAdapter
	}
	return use(buffers)
}

func (a GUIInputAccessors) PrepareBatch() (prepared bool, err error) {
	err = a.withCurrentBuffers(func(buffers *GUIRootInputBuffers) error {
		buffers.Prepare()
		prepared = true
		return nil
	})
	return prepared, err
}

func (a GUIInputAccessors) ProcessedCount() (count int, err error) {
	err = a.withCurrentBuffers(func(buffers *GUIRootInputBuffers) error {
		count = buffers.ProcessedCount()
		return nil
	})
	return count, err
}

func (a GUIInputAccessors) ProcessedRecord(index int) (record processinput.Record, err error) {
	err = a.withCurrentBuffers(func(buffers *GUIRootInputBuffers) error {
		var readErr error
		record, readErr = buffers.ProcessedRecord(index)
		return readErr
	})

	return record, err
}
