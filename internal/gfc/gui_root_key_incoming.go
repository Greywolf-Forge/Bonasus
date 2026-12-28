package gfc

import (
	"errors"

	"bonasusx5/internal/processinput"
)

var ErrGUIRootKeyAdapter = errors.New("GUIroot key adapter is unavailable")

type GUIRootKeyHost interface {
	Current(ActivityRef) (bool, error)
	ReadAppInputFlags() (uint8, error)
	ReportUnmappedKey(sourceSymbol uint32) error
	DispatchDirectGameKey(inputType int32, control, alt, shift bool) error
	EnsureKeyAdjustmentContext() error
	ReportKeyTranslation(before, after int32) error
	AppendKeyIncoming(self ActivityRef, record processinput.Record) error
	DispatchBaseKey(self ActivityRef, sourceSymbol, character, modifiers uint32, down bool) (bool, error)
}

type GUIRootKeyResult struct {
	Handled   bool
	Completed bool
}

type guiRootKeyRun struct {
	host GUIRootKeyHost
	self ActivityRef
}

func (r guiRootKeyRun) current() (bool, error) { return r.host.Current(r.self) }
func (r guiRootKeyRun) after(err error) (bool, error) {
	live, after := r.current()
	err = errors.Join(err, after)
	return live && err == nil, err
}

func (r guiRootKeyRun) appFlags() (uint8, bool, error) {
	flags, err := r.host.ReadAppInputFlags()
	live, err := r.after(err)
	return flags, live, err
}

func (r guiRootKeyRun) produce(sourceSymbol, modifiers uint32, down bool) (bool, error) {
	if sourceSymbol == ^uint32(0) {
		return true, nil
	}
	control := modifiers&0x30 != 0
	alt := modifiers&0x300 != 0
	shift := modifiers&0x03 != 0
	extended := modifiers&0x08 != 0
	inputType := GameInputTypeFromGFCSymbol(sourceSymbol)
	if inputType == 0 {
		return r.after(r.host.ReportUnmappedKey(sourceSymbol))
	}
	flags, live, err := r.appFlags()
	if err != nil || !live {
		return false, err
	}
	if flags&1 != 0 {
		return r.after(r.host.DispatchDirectGameKey(inputType, control, alt, shift))
	}

	record := processinput.Record{State: processinput.Up, X: -1, Y: -1, InputType: inputType}
	if control {
		record.Modifiers |= processinput.Control
	}
	if alt {
		record.Modifiers |= processinput.Alt
	}
	if shift {
		record.Modifiers |= processinput.Shift
	}
	if down {
		record.State = processinput.Down
	}
	flags, live, err = r.appFlags()
	if err != nil || !live {
		return false, err
	}
	if flags&2 == 0 {
		if live, err := r.after(r.host.EnsureKeyAdjustmentContext()); err != nil || !live {
			return false, err
		}
		var diagnosticErr error
		AdjustGameInputType(&record.InputType, extended, func(before, after int32) {
			diagnosticErr = r.host.ReportKeyTranslation(before, after)
		})
		if live, err := r.after(diagnosticErr); err != nil || !live {
			return false, err
		}
	}
	return r.after(r.host.AppendKeyIncoming(r.self, record))
}

func ApplyGUIRootKeyIncoming(host GUIRootKeyHost, self ActivityRef, sourceSymbol, character, modifiers uint32, down bool) (result GUIRootKeyResult, err error) {
	if host == nil {
		return result, ErrGUIRootKeyAdapter
	}
	r := guiRootKeyRun{host: host, self: self}
	if live, err := r.current(); err != nil || !live {
		return result, err
	}
	if live, err := r.produce(sourceSymbol, modifiers, down); err != nil || !live {
		return result, err
	}
	result.Handled, err = host.DispatchBaseKey(self, sourceSymbol, character, modifiers, down)
	result.Completed, err = r.after(err)
	return result, err
}
