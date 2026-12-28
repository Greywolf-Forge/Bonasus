// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
)

func (m *ordinaryEffectModel) drawSnapshot(camera presentation.WorldFrame, process *presentation.ParticleProcess, publish func(*presentation.OrdinaryEffectDraw) error, debugMask func() bool, execute func(nap.CurrentShaderParameterRequest) (*nap.CurrentShaderParameterResult, error)) error {
	return m.draw(func(tree *nap.CurrentTree, root int, class, key int32, flag bool) error {
		if publish == nil {
			return &nap.UnsupportedCurrent{Operation: "effect: draw packet consumer is unavailable"}
		}
		if m.origin == nil || m.origin.Tree() != tree || m.asset == nil {
			return errors.New("ordinary DRAW lost its physical model import")
		}
		model := func(child int, at float32, controllers bool) error {
			return tree.Update(child, nap.CurrentUpdate{Time: at, VisitHidden: true, Controllers: controllers})
		}
		return tree.WithOrdinaryCull(root, nap.OrdinaryCurrentCullCamera(camera.CurrentShaderDrawCamera()), model, func(pass *nap.CurrentCullPass) error {
			projection, err := pass.Projection()
			if err != nil {
				return err
			}
			if projection.Len() == 0 {
				return nil
			}

			draw, err := presentation.CaptureCulledOrdinaryEffectDrawForCameraWithShaderRole(m.origin, root, m.asset.Path, class, key, flag, camera, process, projection, execute)
			if err != nil {
				return err
			}

			draw.CanonicalSun = m.canonicalSun
			draw.View.AssetRef = m.asset.Reference
			return publish(draw)
		})
	}, debugMask)
}

func (s *ordinaryEffectSlot) captureLifetimes(publication *presentation.UnitFramePublication) error {
	if publication == nil {
		return errors.New("ordinary lifetime census lacks its frame publication")
	}
	publication.OrdinaryEffects = presentation.OrdinaryEffectLifetimes{}
	seen := make(map[nap.CurrentImportIdentity]bool)
	appendModel := func(m *ordinaryEffectModel) error {
		if m == nil {
			return nil
		}
		if m.root < 0 {
			if m.origin != nil || m.asset != nil {
				return errors.New("ordinary root release has inconsistent retained fields")
			}
			return nil
		}
		if m.origin == nil || m.tree == nil || m.origin.Tree() != m.tree || m.retired {
			return errors.New("ordinary lifetime census lost its live physical root")
		}
		if m.animation == nil {
			if m.origin.Root() != m.root {
				return errors.New("ordinary NIF lost its acquired root")
			}
		} else {
			tree, root, err := m.rootOwner.Borrow().Resolve()
			if err != nil {
				return err
			}
			if tree != m.tree || root != m.root {
				return errors.New("ordinary KFM lost its owning Actor BODY root")
			}
		}
		id := m.origin.Identity()
		if id.IsNull() {
			return errors.New("ordinary live import has no constructed identity")
		}
		if !seen[id] {
			seen[id] = true
			publication.OrdinaryEffects.Roots = append(publication.OrdinaryEffects.Roots, id)
		}
		return nil
	}
	appendEntry := func(entry *triggeredEffectEntry) error {
		if entry == nil {
			return nil
		}
		instance, ok := entry.value.(*ordinaryEffectInstance)
		if !ok || instance == nil {
			return errors.New("effect: lifetime check found a foreign instance")
		}
		return appendModel(instance.model)
	}
	if s.owner != nil {
		if s.owner.walking {
			return errors.New("effect: lifetime check found an active callback")
		}
		for _, entry := range s.owner.entries {
			if err := appendEntry(entry); err != nil {
				return err
			}
		}
		if err := appendEntry(s.owner.retiring); err != nil {
			return err
		}
	}
	if s.incomplete != nil {
		if err := appendModel(s.incomplete.model); err != nil {
			return err
		}
	}
	publication.OrdinaryEffects.Complete = true
	return nil
}
