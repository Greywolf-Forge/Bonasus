//go:build libgodot && linux && amd64 && cgo

package window

import (
	"bonasusx5/internal/gfc"
	"bonasusx5/internal/gfc/theme"
	"fmt"
)

type activityFlagQuery struct {
	*windowActivity
	style theme.Style
}

func (q *activityFlagQuery) HasControlManager(ref activityRef) (bool, error) {
	return q.HasFocusManager(ref)
}
func (q *activityFlagQuery) ControlFlagPropertyID(name string) (uint16, error) {
	return q.window.nativeMessages.propertyWord(name)
}
func (q *activityFlagQuery) QueryControlFlags(self activityRef, id uint16, out *gfc.ControlFlagWords) (bool, error) {
	property, ok := q.window.nativeMessages.properties.Describe(id)
	if !ok || !property.Complete {
		return false, errActivityProfile
	}
	if q.style.Name == "" {

		if self.Allocation != 0 {
			return false, errActivityProfile
		}
		return false, nil
	}
	value, present, e := q.style.ControlFlags(property.Name)
	if e != nil {
		return false, e
	}
	*out = gfc.ControlFlagWords{Primary: uint32(value), Secondary: uint32(value >> 32)}
	return present, nil
}

func (n *activityControl) negotiate(request gfc.ControlFlagWords, force uint8) error {
	old := gfc.ControlFlagWords{Primary: n.words.Primary, Secondary: n.words.Dynamic}
	if request.Secondary&0xff000000 != 0 || n.request.Primary&^old.Primary != 0 || n.request.Secondary&^old.Secondary != 0 {
		return errActivityProfile
	}
	q := activityFlagQuery{n.host, n.style}
	id, e := q.ControlFlagPropertyID(gfc.InvalidateControlProperty)
	if e != nil {
		return e
	}
	result, e := gfc.NegotiateControlFlags(&q, n.ref, gfc.ControlFlagNegotiationRequest{
		OldEffective: old, OldRequested: n.request, NewRequested: request, Force: force, InvalidateProperty: id,
	})
	if e != nil {
		return e
	}
	if !result.Completed {
		return errDialogTreeRetired
	}
	next := result.Effective
	if next == old {
		return nil
	}
	if (old.Primary^next.Primary)&0xb != 0 || (old.Secondary^next.Secondary)&0x01040300 != 0 || result.Changes&6 != 0 {
		return fmt.Errorf("control flags %v -> %v: %w", old, next, errActivityProfile)
	}
	n.request = request
	n.words = gfc.ControlFocusWords{Primary: next.Primary, Dynamic: next.Secondary}
	return nil
}
