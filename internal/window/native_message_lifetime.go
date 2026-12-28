//go:build libgodot && linux && amd64 && cgo

package window

import "errors"

var errNativeMessageHold = errors.New("native message target has no live physical owner")
var errNativeMessageRelease = errors.New("native message target release has no acquired hold")

func (d *nativeTable) retainMessageTarget() error {
	if d == nil || d.retired || d.released || d.closing || !d.attached {
		return errNativeMessageHold
	}
	if err := errors.Join(d.window.check(), d.err, d.window.guiFailure, d.window.drawFailure); err != nil {
		return err
	}
	d.messageHolds++
	return nil
}

func (d *nativeTable) releaseMessageTarget() error {
	if d == nil || d.messageHolds <= 0 {
		return errNativeMessageRelease
	}
	d.messageHolds--
	if err := d.window.check(); err != nil {
		return err
	}
	return d.window.withNativeCall(func() {
		d.queueCloseIfReady()
	})
}

func (d *nativeTable) messageCurrent() (bool, error) {
	if d == nil || d.retired || d.released || d.closing || !d.attached {
		return false, nil
	}
	err := errors.Join(d.window.check(), d.err, d.window.guiFailure, d.window.drawFailure)
	return err == nil, err
}
