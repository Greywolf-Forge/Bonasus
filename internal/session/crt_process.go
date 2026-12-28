// SPDX-License-Identifier: MIT

package session

import (
	"bonasusx5/internal/platform"
	"errors"
	"fmt"

	"bonasusx5/internal/crtlocale"
	"bonasusx5/internal/fstring"
	"bonasusx5/internal/gamecore"
)

var (
	ErrCRTConsumersLive  = errors.New("application CRT consumer terminal is not proven")
	ErrCRTRepeatedAttach = errors.New("application CRT attach was already attempted")
)

type pythonRuntimeLifetime struct {
	active     bool
	unresolved bool
}

type crtConsumerTerminals struct {
	Python gamecore.TerminalState
	SDK    gamecore.TerminalState
	Fonts  gamecore.TerminalState
	Signs  gamecore.TerminalState
}

type applicationCRTProcess struct {
	input           *CRTProcessInput
	python          *pythonRuntimeLifetime
	process         *crtlocale.Process
	thread          *crtlocale.Thread
	tid             int
	attachAttempted bool
	attached        bool
	attachFailure   error
	fonts           gamecore.TerminalState
	signs           gamecore.TerminalState
	threadClosed    bool
	closed          bool
	retireFailure   error
}

func newApplicationCRTProcess(input *CRTProcessInput, python *pythonRuntimeLifetime) (*applicationCRTProcess, error) {
	if input == nil {
		return nil, nil
	}
	if !input.ready || input.origin == nil || python == nil {
		return nil, ErrCRTProcessUnbound
	}
	return &applicationCRTProcess{
		input:  input,
		python: python,
		fonts:  gamecore.TerminalNotStarted,
		signs:  gamecore.TerminalNotStarted,
	}, nil
}

func (owner *applicationCRTProcess) attach() error {
	if owner == nil {
		return nil
	}
	if owner.attachAttempted {
		return errors.Join(ErrCRTRepeatedAttach, owner.attachFailure)
	}
	owner.attachAttempted = true
	owner.tid = platform.ThreadID()
	owner.process, owner.attachFailure = crtlocale.Attach(owner.input.image, owner.input.origin)
	if owner.attachFailure != nil {
		return owner.attachFailure
	}
	if owner.process == nil {
		owner.attachFailure = ErrCRTProcessUnbound
		return owner.attachFailure
	}
	owner.thread, owner.attachFailure = owner.process.CurrentThread()
	if owner.attachFailure != nil {
		return owner.attachFailure
	}
	owner.attached = true
	return nil
}

func (owner *applicationCRTProcess) borrower() (fstring.BorrowMultibyteConversionState, error) {
	if owner == nil || !owner.attached || owner.process == nil || owner.thread == nil {
		return nil, ErrCRTProcessUnbound
	}
	if owner.closed || owner.threadClosed {
		return nil, crtlocale.ErrClosed
	}
	if platform.ThreadID() != owner.tid {
		return nil, crtlocale.ErrWrongThread
	}
	if owner.retireFailure != nil {
		return nil, owner.retireFailure
	}

	return owner.process.BorrowMultibyteConversionState, nil
}

func (owner *applicationCRTProcess) graphicsBorrower() (fstring.BorrowMultibyteConversionState, error) {
	borrow, err := owner.borrower()
	if err != nil {
		return nil, err
	}

	owner.fonts = gamecore.TerminalUnknown
	owner.signs = gamecore.TerminalUnknown
	return borrow, nil
}

func (owner *applicationCRTProcess) fontTerminal(err error) {
	if owner == nil {
		return
	}
	owner.fonts = gamecore.TerminalUnknown
	if err == nil {
		owner.fonts = gamecore.TerminalComplete
	}
}

func (owner *applicationCRTProcess) signTerminal(err error) {
	if owner == nil {
		return
	}
	owner.signs = gamecore.TerminalUnknown
	if err == nil {
		owner.signs = gamecore.TerminalComplete
	}
}

func checkCRTConsumerTerminals(terminals crtConsumerTerminals) error {
	for _, consumer := range []struct {
		name string
		fact gamecore.TerminalState
	}{
		{"Python", terminals.Python},
		{"SDK", terminals.SDK},
		{"fonts", terminals.Fonts},
		{"Signs", terminals.Signs},
	} {
		switch consumer.fact {
		case gamecore.TerminalNotStarted, gamecore.TerminalComplete:
		default:
			return fmt.Errorf("%w: %s", ErrCRTConsumersLive, consumer.name)
		}
	}
	return nil
}

func (owner *applicationCRTProcess) retire(python, sdk gamecore.TerminalState) error {
	if owner == nil {
		return nil
	}
	if owner.closed {
		return nil
	}
	if owner.attachFailure != nil {
		return owner.attachFailure
	}
	if !owner.attached || owner.process == nil || owner.thread == nil {
		return ErrCRTProcessUnbound
	}
	if platform.ThreadID() != owner.tid {
		return crtlocale.ErrWrongThread
	}
	if owner.retireFailure != nil {
		return owner.retireFailure
	}
	if owner.python == nil {
		return ErrCRTProcessUnbound
	}
	if owner.python.active || owner.python.unresolved {
		return fmt.Errorf("%w: Python lifetime history", ErrCRTConsumersLive)
	}
	if err := checkCRTConsumerTerminals(crtConsumerTerminals{
		Python: python, SDK: sdk, Fonts: owner.fonts, Signs: owner.signs,
	}); err != nil {
		return err
	}
	if err := owner.thread.Close(); err != nil {
		owner.retireFailure = fmt.Errorf("application CRT thread terminal: %w", err)
		return owner.retireFailure
	}
	owner.threadClosed = true
	if err := owner.process.Close(); err != nil {
		owner.retireFailure = fmt.Errorf("application CRT process terminal: %w", err)
		return owner.retireFailure
	}
	owner.closed = true
	return nil
}
