//go:build libgodot && linux && amd64 && cgo

package window

import (
	"errors"

	"bonasusx5/internal/gfc"
)

type nativeChoiceCallbacks struct {
	OnToggle   func(int32) error
	OnUIToggle func(int32) error
}

func (d *nativeTable) NewChoiceMember(pos gfc.TablePosition, choice int32, callbacks nativeChoiceCallbacks) (*gfc.ChoiceMember, error) {
	if _, err := d.current(); err != nil {
		return nil, err
	}
	b := d.toggleBindings[pos]
	if b == nil || (b.skin == nil && b.art == nil) {
		return nil, errors.New("native choice needs a bound Toggle")
	}
	if b.choice != nil {
		return nil, errors.New("native Toggle already has a choice member")
	}
	if err := b.check(); err != nil {
		return nil, err
	}
	call := func(use func(int32) error) func(int32) error {
		return func(value int32) error {
			if use == nil {
				return nil
			}
			err := use(value)
			err = errors.Join(err, d.err, d.window.guiFailure, d.window.drawFailure)
			if err != nil {
				d.fail(err)
			}
			return err
		}
	}
	member := gfc.NewChoiceMember(choice, gfc.ChoiceHooks{
		Current: func() (bool, error) {
			if err := errors.Join(d.err, d.window.guiFailure, d.window.drawFailure); err != nil {
				return false, err
			}
			if d.retired || d.released {
				return false, nil
			}
			err := b.check()
			if err != nil {
				d.fail(err)
			}
			return err == nil, err
		},
		Project: func(logical, hint bool) error {

			retired := errors.New("native choice projection retired")
			view := b.scene()
			view.nativeGuard = func() error {
				if err := errors.Join(d.err, d.window.guiFailure, d.window.drawFailure); err != nil {
					return err
				}
				if d.retired || d.released {
					return retired
				}
				return b.check()
			}
			if !view.checkNativeGuard() {
				return view.err
			}
			node := view.objectByID(b.controlID)
			view.set(node, "set_pressed_no_signal", logical || hint)
			err := view.err
			if err == nil {
				var active bool
				active, err = view.buttonWindowActive(node)
				if err == nil {
					err = b.update(&view, node, active)
				}
			}
			if view.err == retired && (err == nil || err == retired) && d.err == nil && d.window.guiFailure == nil && d.window.drawFailure == nil {
				return nil
			}
			err = errors.Join(err, view.err)
			if err != nil {
				d.fail(err)
			}
			return err
		},
		OnToggle: call(callbacks.OnToggle), OnUIToggle: call(callbacks.OnUIToggle),
	})
	b.choice = member
	view := b.scene()
	view.noticeRetained(view.objectByID(b.controlID), "tree_exiting", member.Retire, d.owner().keepSignal)
	if view.err != nil {
		member.Retire()
		d.fail(view.err)
		return nil, errors.Join(view.err, d.Close())
	}
	return member, nil
}
