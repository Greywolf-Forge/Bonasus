//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"
	"fmt"
	"os"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
	"bonasusx5/internal/presentationdiag"
	"bonasusx5/internal/terrain"
)

func (h *services) startTriggeredEffects() error {
	if _, err := h.currentEntitySpatial(); err != nil {
		return err
	}
	return h.ordinaryEffects.initialize()
}

func (h *services) advanceTriggeredEffects(p gamecore.Provider, delta float32) error {
	if err := Check(p); err != nil {
		return err
	}
	if activeClient.Load().host != h {
		return errors.New("ordinary frame reached a foreign SDK host")
	}
	return h.ordinaryEffects.advance(delta)
}

func (h *services) clearTriggeredEffects() error { return h.ordinaryEffects.clear() }

func (h *services) captureOrdinaryEffectLifetimes(publication *presentation.UnitFramePublication) error {
	return h.ordinaryEffects.captureLifetimes(publication)
}

func (h *services) constructOrdinaryEffect(p gamecore.Provider, request TriggeredEffect) (bool, error) {
	if err := Check(p); err != nil {
		return false, err
	}
	if activeClient.Load().host != h {
		return false, errors.New("ordinary factory reached a foreign SDK host")
	}
	return h.ordinaryEffects.construct(request, h.ordinaryEffectCalls(p))
}

func (h *services) ordinaryEffectCalls(p gamecore.Provider) ordinaryEffectConstruction {
	return ordinaryEffectConstruction{
		disabled: func() (bool, error) { return ClientOption(p, true, 6) },
		acquire: func(path string, flags uint32) (*nap.CurrentAsset, error) {
			if h.graphicsAssets == nil {
				return nil, errors.New("ordinary factory has no canonical CURRENT asset owner")
			}
			return h.graphicsAssets.AcquireEffect(path, flags)
		},
		loadKFM: func(m *ordinaryEffectModel, path string) error {
			return m.loadKFM(path, h.ordinaryKFMConstruction(p, m, (*nap.CurrentActor).BorrowBody, (*nap.CurrentActor).ObserveSoundBody))
		},
		assets: h.graphicsAssets, attach: h.currentAttachServices(p), process: nap.ProcessEffects(),
		sun: h.attachOrdinaryEffectSun,
		fog: func(model *ordinaryEffectModel) error {
			return attachOrdinaryEffectFog(model, func() (nap.CurrentEffectReference, error) {
				fog, err := h.currentFogEffect()
				if err != nil {
					return nap.CurrentEffectReference{}, err
				}
				return fog.EffectReference()
			})
		},
		defaultSize: func() (float32, error) { return detailFloat(p, "EFFECT_DEFAULT_SIZE") },
		register: func(model *ordinaryEffectModel) error {
			model.visible = func() (bool, error) { return h.render.mask&0x100000 != 0, nil }
			model.readVisibilityDD = h.readSpatialVisibilityDD
			if err := model.initializeSpatial(func() (float32, error) { return detailFloat(p, "EFFECT_DEFAULT_SIZE") }); err != nil {
				return err
			}
			var err error
			model.spatialOwner, err = h.registerEntitySpatial(model.spatial)
			return err
		},
		position: h.positionOrdinaryEffect,
		retire:   h.retireOrdinaryEffect,
		missing:  h.ordinaryEffectFileObserver(),
		projectile: func(e *ordinaryEffectInstance, source any) error {
			return h.initializeAnimationProjectile(p, e, source)
		},
	}
}

func (h *services) ordinaryEffectFileObserver() *ordinaryEffectFileObserver {
	slot := &h.ordinaryEffects
	owner, journal, epoch := slot.owner, h.presentationDiagnostics, h.render.epoch
	return &ordinaryEffectFileObserver{
		check: func() error {
			if owner == nil || slot.owner != owner || slot.failure != nil || slot.incomplete != nil ||
				owner.walking || owner.retiring != nil || h.presentationDiagnostics != journal || h.render.epoch != epoch {
				return errors.New("missing effect lost its WORLD owner")
			}
			return nil
		},
		observe: func(req TriggeredEffect, cause error) error {
			if journal == nil {
				_, err := fmt.Fprintf(os.Stderr, "Effect %d model %s failed to load: %v\n", req.ID, req.Path, cause)
				return err
			}
			event := presentationdiag.Event{
				Family: "missing_effect_model", Operation: "AcquireEffect", Source: req.Path,
				Callsite: "session.constructOrdinaryEffectAt", Cause: cause.Error(),
				Owner:  presentationdiag.Owner{Kind: "EffectInfo", Incarnation: epoch, Member: req.ID},
				Action: presentationdiag.ObservedLimitation, Disposition: presentationdiag.EffectOmitted,
				Prefix: "completed file search and retired the unpublished model",
			}
			if frame := h.unitFrame.activeFrame; frame != nil && frame.Incarnation == epoch {
				event.At.FrameKnown, event.At.Frame = true, frame.Ordinal
			}
			return journal.Observe(event)
		},
	}
}

func (h *services) positionOrdinaryEffect(model *ordinaryEffectModel, point [3]float32) error {
	return model.setPosition(point, func(center [3]float32) error {
		owner, err := h.currentEntitySpatial()
		if err != nil {
			return err
		}
		if owner != model.spatialOwner || model.spatial == nil || model.spatial.Descriptor() != model.fields.Descriptor {
			return errors.New("ordinary position lost its physical WORLD entry")
		}
		return owner.Relocate(model.spatial, center)
	}, model.positionMetadataSuffix)
}

func (h *services) attachOrdinaryEffectSun(model *ordinaryEffectModel) error {
	manager := h.graphicsLights
	if manager == nil {
		return errors.New("ordinary Sun attachment lacks its constructed light owner")
	}
	if manager.failure != nil {
		return manager.failure
	}
	light := manager.sun
	if light.asset == nil || light.asset.Origin == nil {
		return errors.New("ordinary Sun attachment lost its physical selected light")
	}
	ref, err := light.asset.Origin.Tree().EffectReference(light.object)
	if err != nil {
		return err
	}
	if err := model.tree.AttachEffectReference(model.root, ref); err != nil {
		return err
	}

	model.canonicalSun = ref.Provenance()
	return nil
}

func (m *ordinaryEffectModel) SpatialRenderPriority(gamecore.Provider) (int32, error) { return 0, nil }

func (h *services) poseOrdinaryEffect(p gamecore.Provider, model *ordinaryEffectModel) error {
	if err := Check(p); err != nil {
		return err
	}
	return model.pose(func() (bool, error) { return h.plotAnimationDisabled, nil }, func(point [3]float32, normal, water bool) (float32, [3]float32, error) {
		land, ok := h.landscape.(*terrain.Relief)
		if !ok || land == nil {
			return 0, [3]float32{}, errors.New("ordinary contour node lacks its actual terrain owner")
		}
		return land.SampleCurrentTerrainWithQueries(point, normal, water, func(axis int) (bool, error) { return h.currentMapWrap(p, axis) })
	}, func(point [3]float32) error { return h.positionOrdinaryEffect(model, point) })
}
func (h *services) drawOrdinaryEffect(p gamecore.Provider, model *ordinaryEffectModel, camera presentation.WorldFrame, publish func(*presentation.OrdinaryEffectDraw) error) error {
	if err := Check(p); err != nil {
		return err
	}
	return model.drawSnapshot(camera, h.particleProcess, publish, func() bool { return h.render.mask&0x10 != 0 },
		func(request nap.CurrentShaderParameterRequest) (*nap.CurrentShaderParameterResult, error) {
			return h.graphicsAssets.ExecuteCurrentShaderDraw(request, camera.CurrentShaderDrawCamera())
		})
}

func (h *services) retireOrdinaryEffect(model *ordinaryEffectModel) (err error) {
	if observed := h.beginMissionModelRetirement(model); observed != nil {
		defer func() { observed(err) }()
	}
	return model.retire(ordinaryEffectRetirement{
		unregister: func(m *ordinaryEffectModel) error {
			err := unitRetireSelection(&m.fields, h.enginePresent, h.done, func() error {
				h.entities.time.removeFirst(m)
				return h.removeUnitSpatial(m.spatialOwner, m.spatial, &m.fields)
			}, func() error {
				return h.withdrawSelectedEntity(m)
			}, func() error { return detachUnitSpatialRoot(m.tree, m.root) })
			if err == nil && m.fields.Descriptor == nil {
				m.spatial, m.spatialOwner = nil, nil
			}
			return err
		},
		releaseRoot: func(m *ordinaryEffectModel) error {

			if m.animation != nil {
				return m.rootOwner.Clear()
			}
			return m.asset.ReleaseRoot()
		},
		afterRoot: func(m *ordinaryEffectModel) error {
			if h.done {
				return nil
			}
			return h.clearHoveredEntityIf(interfaceEntityIdentity{ordinary: m})
		},
	})
}
