// SPDX-License-Identifier: MIT
package gfc

import "errors"

type ffontBaseNameArgument struct {
	kind    ffontBaseNameKind
	literal string
}

type ffontBaseNameKind uint8

const (
	ffontBaseNameAutomatic ffontBaseNameKind = iota
	ffontBaseNameUnchanged
	ffontBaseNameLiteral
)

func (b *ffontCompanionBase) initializeName() error {
	b.initPhase = "font name: read argument"
	arg := b.constructorName
	if arg == nil || arg.kind == ffontBaseNameAutomatic {
		b.initPhase = "font name: keep automatic name"
		b.nameCall = newFFontNameCall(&b.ffontNameReceiver, b.strings)
		if err := b.nameCall.run(); err != nil {
			if b.nameCall.sourceReturned && b.nameCall.cleanupError != nil {
				b.initPlatformCleanup = true
			}
			return err
		}
		return nil
	}
	if arg.kind == ffontBaseNameUnchanged {
		return nil
	}
	if arg.kind != ffontBaseNameLiteral {
		return errors.New("base name argument has no source pointer binding")
	}
	b.initPhase = "font name: get manager for explicit name"
	if !b.managerKnown {
		return errors.New("base explicit name manager+E0 is unknown")
	}
	av, manager := b.av, b.manager
	if manager != nil {
		b.initPhase = "font name: unregister old name"
		if err := manager.removeFFontName(av); err != nil {
			return err
		}

		arg = b.constructorName
	}
	b.initPhase = "font name: set explicit name"
	var name string
	present := false
	if arg != nil {
		switch arg.kind {
		case ffontBaseNameAutomatic:

		case ffontBaseNameLiteral:
			name, present = arg.literal, true
		default:
			return errors.New("reloaded base name is not a readable CString pointer")
		}
	}
	tree, object, err := av.Resolve()
	if err != nil {
		return err
	}
	if err := tree.SetNameCString(object, name, present); err != nil {
		return err
	}
	if manager != nil {
		b.initPhase = "font name: register new name"
		if err := manager.addFFontName(av); err != nil {
			return err
		}
	}
	return nil
}
