// SPDX-License-Identifier: MIT
package gfc

import "errors"

type controlRuntimePhysicalReleaseLink struct {
	link          *controlRuntimePhysicalLink
	owner         *controlRuntimePhysicalControl
	caller        *controlRuntimeGObjectRelease
	outer         *controlRuntimePhysicalLinkRelease
	parentRelease func(*controlRuntimePhysicalControl, uint32) error
	parentFrame   *controlRuntimeGObjectRelease
	release       *controlRuntimePhysicalLinkRelease
}

func borrowControlRuntimePhysicalReleaseLink(owner *controlRuntimePhysicalControl, caller *controlRuntimeGObjectRelease, address uint32, outer *controlRuntimePhysicalLinkRelease) (*controlRuntimePhysicalReleaseLink, error) {
	if owner == nil || owner.self != owner || caller == nil || address == 0 {
		return nil, errControlRuntimePhysicalLink
	}
	link, err := owner.linkAt(address)
	if err != nil {
		return nil, err
	}
	v := &controlRuntimePhysicalReleaseLink{link: link, owner: owner, caller: caller, outer: outer}
	if err := v.checkBorrow(); err != nil {
		return nil, err
	}
	return v, nil
}

func (v *controlRuntimePhysicalReleaseLink) checkActivation() error {
	if v == nil || v.link == nil || v.link.self != v.link || v.owner == nil ||
		v.owner.self != v.owner || v.caller == nil || v.caller.step != 7 {
		return errControlRuntimePhysicalLink
	}
	return nil
}
func (v *controlRuntimePhysicalReleaseLink) checkBorrow() error {
	if err := v.checkActivation(); err != nil {
		return err
	}
	p := v.link
	if v.outer == nil {
		if p.active || p.pending != nil {
			return errors.New("captured link has a different pending activation")
		}
		return nil
	}
	outer := v.outer
	if p.pending != outer || !p.active || !outer.started || outer.done ||
		outer.link != p || outer.step != 13 || outer.parent != v.owner || outer.parentFrame != v.caller {
		return errors.New("captured link does not belong to this nested A-to-C activation")
	}

	return nil
}

func (v *controlRuntimePhysicalReleaseLink) ReadConstructorWord(offset uint32) (uint32, error) {
	if err := v.checkBorrow(); err != nil {
		return 0, err
	}
	return v.link.read(offset)
}
func (v *controlRuntimePhysicalReleaseLink) StoreConstructorWord(offset, value uint32) error {
	if err := v.checkBorrow(); err != nil {
		return err
	}
	if err := v.link.word(offset, value); err != nil {
		return err
	}
	if offset == 0x1c && value == 0 {
		v.link.parent = nil
	}
	return nil
}
func (v *controlRuntimePhysicalReleaseLink) Detach() error {
	if err := v.checkBorrow(); err != nil {
		return err
	}
	return errors.New("physical callback-link notification detach requires its existing owner binding")
}
func (v *controlRuntimePhysicalReleaseLink) ReleaseZero() error {
	if v == nil {
		return errControlRuntimePhysicalLink
	}
	if v.release != nil && v.release.done {
		return nil
	}
	if v.outer == nil && v.release != nil && v.link != nil &&
		v.link.pending == v.release && !v.link.active {
		if err := v.checkActivation(); err != nil {
			return err
		}
		return v.release.Run()
	}
	if err := v.checkBorrow(); err != nil {
		return err
	}
	if v.release == nil {
		v.release = &controlRuntimePhysicalLinkRelease{
			link: v.link, parentRelease: v.parentRelease, parentFrame: v.parentFrame,
		}
	}
	if v.outer != nil {

		return v.release.run()
	}
	return v.release.Run()
}
