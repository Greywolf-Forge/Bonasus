// SPDX-License-Identifier: MIT
package gfc

import "errors"

func (o *Owner) FirstCopyMainMinimapForCamera() error {
	if o == nil {
		return errors.New("first-copy minimap has no bound GFC owner")
	}
	return firstCopyMainMinimapForCamera(o.BorrowMainMinimapForCamera)
}

func firstCopyMainMinimapForCamera(borrow func() (MinimapCameraBorrow, bool)) error {
	if borrow == nil {
		return errors.New("first-copy minimap has no actual Main borrower")
	}
	if _, present := borrow(); !present {
		return nil
	}
	second, present := borrow()
	if !present {
		return errors.New("first-copy minimap lost the second selected Main child")
	}
	return second.MarkCameraChanged()
}
