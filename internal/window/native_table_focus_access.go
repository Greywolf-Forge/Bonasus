//go:build libgodot && linux && amd64 && cgo

package window

import (
	"errors"

	"bonasusx5/internal/gfc"
)

type nativeTableControlEntry struct {
	Control          uint64
	WrapperFlags     uint32
	ActivationPolicy uint32
}
type nativeTableControlsAccess struct {
	entries  map[gfc.TablePosition]nativeTableControlEntry
	onSelect func(*gfc.TableSelectNotice) error
}

func (a *nativeTableControlsAccess) Query(kind uint32, pos gfc.TablePosition) (uint32, error) {
	switch kind {
	case 0:
		return 0x01000043, nil
	case 12:
		cell, ok := a.entries[pos]
		if !ok {
			return 0, nil
		}
		flags := cell.WrapperFlags
		if cell.Control != 0 {
			flags |= 0x30
		}
		return flags | 0x1000, nil
	case 13, 14:
		return 0, nil
	default:
		return 0, errors.New("native ControlsAccess query is outside its bound Table profile")
	}
}
func (a *nativeTableControlsAccess) Control(pos gfc.TablePosition, descriptor uint32) (uint64, error) {

	return a.entries[pos].Control, nil
}
func (a *nativeTableControlsAccess) ActivationPolicy(id uint64) (uint32, error) {
	for _, cell := range a.entries {
		if cell.Control == id && id != 0 {
			return cell.ActivationPolicy, nil
		}
	}
	return 0, errors.New("native ControlsAccess primary flags require its actual child")
}
func (a *nativeTableControlsAccess) OnSelect(n *gfc.TableSelectNotice) error {
	if a.onSelect != nil {
		return a.onSelect(n)
	}
	return nil
}
