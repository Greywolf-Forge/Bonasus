//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/nap"
)

func (s *PrivateLeaderhead) DetachTarget() error {
	if err := s.check(); err != nil {
		return err
	}
	if s.detached || s.terminal {
		return nil
	}
	if err := s.unload(); err != nil {
		return err
	}
	s.detached = true
	return nil
}

func (s *PrivateLeaderhead) pendingLoad() bool {
	return s.targetConstruction != nil || s.image.Pending() || s.pendingBackgroundKFM != nil || s.pendingForegroundKFM != nil ||
		s.pendingBackgroundActor != nil || s.pendingForegroundActor != nil ||
		s.pendingBackgroundBody != nil || s.pendingForegroundOutput != nil ||
		!s.foregroundLocal.Borrow().IsNull()
}

func (s *PrivateLeaderhead) unload() error {
	if err := s.postprocess.UnfinishedDraw(); err != nil {
		return err
	}

	if s.pendingLoad() {
		return &nap.UnsupportedCurrent{Operation: "Leaderhead interrupted loader retains actual caller locals"}
	}
	for {
		switch s.unloadStage {
		case 0:
			if s.nested != nil {
				if err := s.nested.Close(); err != nil {
					return err
				}
				s.nested = nil
			}
		case 1:
			if !s.root.Borrow().IsNull() {
				s.phase = "leader cleanup: unregister named inputs"
				if err := s.host.privateNamedInputs().retirePhysical(s.root.Borrow()); err != nil {
					return err
				}
				s.namedRetired = true
			}
		case 2:

			s.phase = "leader cleanup: release foreground KFM cache"
			if s.foreground != nil {
				if _, err := s.foreground.ForgetCachedSequences(); err != nil {
					return err
				}
			}
		case 3:
			s.phase = "leader cleanup: release background KFM cache"
			if s.background != nil {
				if _, err := s.background.ForgetCachedSequences(); err != nil {
					return err
				}
			}
		case 4:
			s.phase = "leader cleanup: destroy foreground wrapper"
			if s.foreground != nil {
				if err := s.foreground.Destroy(); err != nil {
					return err
				}
				s.foreground = nil
			}
		case 5:
			s.phase = "leader cleanup: destroy background wrapper"
			if s.background != nil {
				if err := s.background.Destroy(); err != nil {
					return err
				}
				s.background = nil
			}
		case 6:
			if s.target != 0 {
				if err := s.renderer.DestroyPrivateSceneTarget(s.target); err != nil {
					return err
				}
				s.target = 0
			}
		case 7:
			if s.callback != nil {
				s.callback.owner = nil
				s.callback = nil
			}
		case 8:
			s.phase = "leader cleanup: release post-processing after target"
			if s.postprocess != nil {
				if err := s.postprocess.Close(); err != nil {
					return err
				}
				s.postprocess = nil
			}
		case 9:
			s.phase = "leader cleanup: release child cache"
			if err := s.retireChildCaches(); err != nil {
				return err
			}
		case 10:
			if !s.root.Borrow().IsNull() {
				if err := s.root.Clear(); err != nil {
					return err
				}
			}
		default:
			return nil
		}
		s.unloadStage++
	}
}

type privateLeaderChildCacheRetirement struct {
	phase   uint8
	index   int
	child   nap.CurrentAVReference
	local   nap.CurrentAVSlot
	pending *nap.CurrentCacheForgetError
	failure error
}

func (s *PrivateLeaderhead) retireChildCaches() error {
	f := &s.childRetirement
	if f.failure != nil {
		return f.failure
	}
	for {
		switch f.phase {
		case 0:
			if s.root.Borrow().IsNull() {
				f.phase = 6
				return nil
			}
			root, err := s.sceneRoot()
			if err != nil {
				return err
			}
			count, err := s.tree.ChildSlotCount(root)
			if err != nil {
				return err
			}
			if count == 0 {
				f.phase = 6
				return nil
			}
			f.phase = 1
		case 1:

			root, err := s.sceneRoot()
			if err != nil {
				return err
			}
			count, err := s.tree.ChildSlotCount(root)
			if err != nil {
				return err
			}
			if f.index >= count {
				f.phase = 5
				continue
			}
			child, err := s.tree.Child(root, f.index)
			if err != nil {
				return err
			}
			if child < 0 || !s.tree.IsNode(child) {
				f.phase = 5
				continue
			}
			f.child, err = s.tree.AVReference(child)
			if err != nil {
				return err
			}
			f.phase = 2
		case 2:
			if err := f.local.Set(f.child); err != nil {
				return err
			}
			f.phase = 3
		case 3:
			var err error
			if f.pending != nil {
				_, err = f.pending.Resume()
			} else {
				name, present, nameErr := f.child.PhysicalName()
				if nameErr != nil {
					return nameErr
				}
				if !present {
					name = ""
				}
				_, err = s.assets.ForgetCachedAVName(name)
			}
			if err != nil {
				var pending *nap.CurrentCacheForgetError
				if errors.As(err, &pending) {
					f.pending = pending
				} else {
					f.failure = err
				}
				return err
			}
			f.pending = nil
			f.phase = 4
		case 4:

			if err := f.local.Clear(); err != nil {
				return err
			}
			f.phase = 5
		case 5:

			root, err := s.sceneRoot()
			if err != nil {
				return err
			}
			count, err := s.tree.ChildSlotCount(root)
			if err != nil {
				return err
			}
			f.index++
			f.child = nap.CurrentAVReference{}
			if f.index >= count {
				f.phase = 6
				return nil
			}
			f.phase = 1
		default:
			return nil
		}
	}
}

func (s *PrivateLeaderhead) Close() error {
	if s == nil {
		return nil
	}
	if err := s.check(); err != nil {
		return err
	}
	if s.terminal {
		return nil
	}
	if err := s.unload(); err != nil {
		return err
	}

	if err := s.image.Release(); err != nil {
		return err
	}
	s.metadata.narrow = ""
	s.metadata.wide = ""
	s.terminal = true
	return nil
}
