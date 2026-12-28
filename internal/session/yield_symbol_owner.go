//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"unsafe"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/pc24"
	"bonasusx5/internal/presentation"
)

var yieldSymbolRenderClass int32 = 29

type yieldSymbolOwner struct {
	host                             *services
	plot                             *PlotVisual
	holder                           unsafe.Pointer
	serial                           uint64
	incarnation                      uint32
	fields                           presentation.UnitEntityFields
	alpha                            float32
	alphaState                       nap.CurrentEntityAlphaState
	initialized                      bool
	matrices                         [3]nap.NIFMatrix3Raw
	yieldAlpha                       [4]float32
	rootOwner                        nap.CurrentAVSlot
	output                           *nap.CurrentAsset
	cleanup                          interface{ FinishCleanup() error }
	origin                           *nap.CurrentImport
	tree                             *nap.CurrentTree
	root                             int
	path                             string
	reference                        nap.AssetRef
	spatial                          *presentation.EntitySpatialEntry
	spatialOwner                     *presentation.EntitySpatialOwner
	failure                          error
	dropRequested, retiring, retired bool
}

func newYieldSymbolOwner(h *services, v *PlotVisual, holder unsafe.Pointer) *yieldSymbolOwner {
	h.plots.yieldOrder = nil
	m := &yieldSymbolOwner{host: h, plot: v, holder: holder, serial: v.Serial,
		incarnation: h.render.epoch, fields: presentation.NewUnitEntityFields(), alpha: 1, root: -1}
	m.fields.Flags |= 0x22

	v.ID, v.Offset, v.X, v.Y, v.Type = 0, 0, 0, 0, -1
	v.Yields = nil
	v.Alpha, v.Scale = 1, 1
	return m
}

func (m *yieldSymbolOwner) checkHolder() error {
	if m == nil || m.host == nil || m.plot == nil || m.holder == nil || m.serial == 0 ||
		m.plot.Serial != m.serial || m.host.plots.handles[m.holder] != m.plot || m.plot.yield != m ||
		m.incarnation == 0 || m.incarnation != m.host.render.epoch {
		return errors.New("yield callback lost its physical PlotVisual/WORLD holder")
	}
	return nil
}
func (m *yieldSymbolOwner) check() error {
	if err := m.checkHolder(); err != nil {
		return err
	}
	if m.failure != nil {
		return m.failure
	}
	if m.retiring || m.retired || m.host.done || !m.host.render.live {
		return errors.New("yield callback reached its terminal WORLD owner")
	}
	return nil
}
func (m *yieldSymbolOwner) failed(action string, err error) error {
	if err == nil {
		return nil
	}
	if m.failure == nil {
		m.failure = fmt.Errorf("yield serial%d %s source%q: %w", m.serial, action, m.path, err)

		var alpha *nap.CurrentEntityAlphaCleanupError
		if !errors.As(err, &alpha) {
			errors.As(err, &m.cleanup)
		}
	}
	return m.failure
}

func (m *yieldSymbolOwner) acquireCurrent(path string) error {
	if m.output != nil || !m.rootOwner.Borrow().IsNull() || m.root >= 0 {
		return errors.New("yield acquisition would replace retained caller ownership")
	}
	m.path = path
	if m.host.graphicsAssets == nil {
		return errors.New("yield SOURCE lacks canonical CurrentAssets")
	}
	asset, err := m.host.graphicsAssets.Acquire(path, 0x24)
	m.output = asset
	if err != nil {
		return err
	}
	if asset == nil || asset.Origin == nil {
		return errors.New("yield SOURCE returned no physical acquisition")
	}
	ref, err := asset.RootReference()
	if err != nil {
		return err
	}
	if err := m.rootOwner.Set(ref); err != nil {
		return err
	}
	m.origin, m.reference = asset.Origin, asset.Reference
	if !ref.IsNull() {
		m.tree, m.root, err = ref.Resolve()
		if err != nil {
			return err
		}
		if m.origin.Tree() != m.tree || m.origin.Root() != m.root {
			return errors.New("yield SOURCE root lost its selected import namespace")
		}
	}
	if err := asset.ReleaseRoot(); err != nil {
		return err
	}
	m.output = nil
	return nil
}

func (m *yieldSymbolOwner) initialize(p gamecore.Provider, position func() error) error {
	if err := m.check(); err != nil {
		return err
	}
	m.fields.Flags |= 0x22
	identity := nap.NIFMatrix3Raw{1, 0, 0, 0, 1, 0, 0, 0, 1}
	m.matrices = [3]nap.NIFMatrix3Raw{identity, identity, identity}
	m.initialized = true
	if m.fields.Flags&1 != 0 {
		return nil
	}
	m.fields.Flags |= 1
	count := len(m.plot.Yields)
	if count < 1 {
		count = 1
	} else if count > 3 {
		count = 3
	}
	if err := m.acquireCurrent(fmt.Sprintf("Art/Interface/Symbols/Symbols_%d.nif", count)); err != nil {
		return err
	}
	if m.tree == nil || m.root < 0 {
		return &nap.UnsupportedCurrent{Operation: "yield symbol has no model for property lookup"}
	}
	pairs := make([][2]int32, len(m.plot.Yields))
	for i, value := range m.plot.Yields {
		pairs[i] = [2]int32{int32(value.Type), int32(value.Count)}
	}
	if err := m.tree.ApplyCurrentYieldSymbolTransforms(m.root, pairs, func() (int32, error) {
		return getDefineInt(p, "MAX_YIELD_STACK")
	}, &m.matrices); err != nil {
		return err
	}

	if _, err := m.host.graphicsAssets.ApplyCurrentShader(m.rootOwner.Borrow(), "SymbolShader", ^uint32(0)); err != nil {
		return err
	}
	fog, err := m.host.currentFogSourceTexture()
	if err != nil {
		return err
	}
	if err := m.tree.ApplyCurrentShaderTexture(m.root, 2, fog); err != nil {
		return err
	}
	if position == nil {
		return errors.New("yield symbol has no position handler")
	}
	if err := position(); err != nil {
		return err
	}
	if err := m.tree.PrepareUnitProperties(m.root); err != nil {
		return err
	}
	if err := m.tree.RefreshLightScopes(m.root); err != nil {
		return err
	}
	if err := m.tree.Update(m.root, nap.CurrentUpdate{Controllers: true, VisitHidden: true}); err != nil {
		return err
	}
	m.spatial, err = newEntitySpatialDescriptor(m, &m.fields)
	if err != nil {
		return err
	}

	if err := initializeEntitySpatialDescriptor(m.tree, m.root, nil, &m.fields, func() (float32, error) {
		return detailFloat(p, "EFFECT_DEFAULT_SIZE")
	}); err != nil {
		return err
	}
	m.spatialOwner, err = m.host.registerEntitySpatial(m.spatial)
	if err != nil {
		return err
	}
	m.fields.Visible(true)
	return nil
}

func (*yieldSymbolOwner) entityModelCutRecords() *nap.PlotCutRegistration { return nil }
func (*yieldSymbolOwner) SpatialRenderClass() int32                       { return yieldSymbolRenderClass }
func (*yieldSymbolOwner) SetSpatialRenderClass(value int32)               { yieldSymbolRenderClass = value }
func (m *yieldSymbolOwner) SpatialRenderPriority(gamecore.Provider) (int32, error) {
	return int32(uint32(m.plot.Type) + uint32(m.plot.Offset)), nil
}
func (m *yieldSymbolOwner) SpatialFlags() uint32     { return m.fields.Flags }
func (m *yieldSymbolOwner) SpatialRootPresent() bool { return !m.rootOwner.Borrow().IsNull() }
func (m *yieldSymbolOwner) SpatialVisible() (bool, error) {
	if err := m.check(); err != nil {
		return false, err
	}
	if _, err := currentUnitSpatialOwner(m.host, m.spatialOwner); err != nil {
		return false, err
	}
	return m.host.render.mask.Shows(presentation.RenderMask(0x8008)), nil
}
func (m *yieldSymbolOwner) SpatialReady() (bool, error) {
	if err := m.check(); err != nil {
		return false, err
	}
	return unitSpatialReady(&m.fields, m.host.readSpatialVisibilityDD)
}
func (m *yieldSymbolOwner) pose() error {
	return updateUnitParentCommonModel(m.tree, m.root, &m.fields, m.tree.Update)
}
func (m *yieldSymbolOwner) rootWorld() ([3]float32, error) {
	if m.tree == nil || m.root < 0 {
		return [3]float32{}, errors.New("yield WORLD read reached NULL model+C")
	}
	world, err := m.tree.World(m.root)
	return world.Translation, err
}

func (m *yieldSymbolOwner) setPosition(point [3]float32) error {
	if m.root < 0 {
		return nil
	}
	local, err := m.tree.Local(m.root)
	if err != nil {
		return err
	}
	if local.Translation == point {
		return nil
	}
	local.Translation = point
	if err := m.tree.SetLocal(m.root, local); err != nil {
		return err
	}
	m.fields.Flags |= 2
	if m.fields.Descriptor != nil {
		owner, err := currentUnitSpatialOwner(m.host, m.spatialOwner)
		if err != nil {
			return err
		}
		if m.spatial == nil || m.spatial.Descriptor() != m.fields.Descriptor {
			return errors.New("yield position lost its retained descriptor")
		}
		center := [3]float32{point[0], point[1], float32(pc24.Add(float64(point[2]), float64(m.fields.HeightOffset)))}
		if err := owner.Relocate(m.spatial, center); err != nil {
			return err
		}
	}
	return nil
}

func (m *yieldSymbolOwner) unregister() error {
	h := m.host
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
}

func (m *yieldSymbolOwner) retire() error {
	if err := m.checkHolder(); err != nil {
		return err
	}
	if m.retired {
		return nil
	}
	m.retiring = true
	if m.cleanup != nil {
		if err := m.cleanup.FinishCleanup(); err != nil {
			return err
		}
		m.cleanup = nil
	}
	if m.output != nil {
		if err := m.output.ReleaseRoot(); err != nil {
			return err
		}
		m.output = nil
	}
	m.plot.Yields = nil
	if err := m.unregister(); err != nil {
		return err
	}
	if err := m.alphaState.RetireBuffers(); err != nil {
		return err
	}
	if err := m.rootOwner.Clear(); err != nil {
		return err
	}
	m.root, m.origin, m.tree = -1, nil, nil
	m.reference = nap.AssetRef{}

	if !m.host.done {
		if err := m.host.clearHoveredEntityIf(interfaceEntityIdentity{yield: m}); err != nil {
			return err
		}
	}
	if err := m.unregister(); err != nil {
		return err
	}
	m.retired, m.retiring = true, false
	return nil
}

func (p *plotScene) orderedYields() []*yieldSymbolOwner {
	if p.yieldOrder == nil {
		records := make([]*yieldSymbolOwner, 0)
		for _, v := range p.handles {
			if v.yield != nil {
				records = append(records, v.yield)
			}
		}
		slices.SortFunc(records, func(a, b *yieldSymbolOwner) int { return cmp.Compare(a.serial, b.serial) })
		p.yieldOrder = records
	}
	return p.yieldOrder
}

func (h *services) captureYieldSymbolLifetimes(publication *presentation.UnitFramePublication) error {
	if publication == nil {
		return errors.New("yield census lacks its frame publication")
	}
	ordinaryComplete := publication.OrdinaryEffects.Complete
	publication.OrdinaryEffects.Complete = false
	if publication.Frame.Incarnation != h.render.epoch {
		return errors.New("yield census belongs to a different WORLD incarnation")
	}
	if publication.OrdinaryEffects.Symbols != nil {
		return errors.New("yield census is already published")
	}
	roots := h.plots.yieldScratch[:0]
	for _, m := range h.plots.orderedYields() {
		if err := m.checkHolder(); err != nil {
			return err
		}
		if m.rootOwner.Borrow().IsNull() {
			if m.root >= 0 || m.origin != nil {
				return errors.New("yield census lost actual Entity+C ownership")
			}
			continue
		}
		if m.retired || m.origin == nil || m.tree == nil || m.origin.Tree() != m.tree || m.origin.Root() != m.root {
			return errors.New("yield census lost its retained physical root namespace")
		}
		roots = append(roots, m.origin.Identity())
	}
	h.plots.yieldScratch = roots
	set := h.plots.yieldRoots
	if !set.Equal(roots) {
		var err error
		if set, err = presentation.NewOrdinaryRootSet(roots); err != nil {
			return fmt.Errorf("yield census: %w", err)
		}
		h.plots.yieldRoots = set
	}
	for _, id := range publication.OrdinaryEffects.Roots {
		if set.Has(id) {
			return errors.New("yield census shares an instance identity")
		}
	}
	publication.OrdinaryEffects.Symbols = set
	publication.OrdinaryEffects.Complete = ordinaryComplete
	return nil
}

func (m *yieldSymbolOwner) setScale(value float32) error {
	return setEntityImmediateScale(&m.fields, value,
		func() (float64, error) { return 1, nil },
		func() (*nap.CurrentTree, int, error) { return m.tree, m.root, nil }, nil)
}

func (m *yieldSymbolOwner) setAlpha(value float32) error {
	if m.rootOwner.Borrow().IsNull() {
		return nil
	}
	return m.tree.SetCurrentEntityAlpha(m.root, &m.alphaState, &m.fields.Flags, &m.alpha, value)
}

type yieldSymbolDrawCalls struct {
	model   *yieldSymbolOwner
	camera  presentation.WorldFrame
	publish func(*presentation.OrdinaryEffectDraw) error
}

func (c yieldSymbolDrawCalls) visible() (bool, error) { return c.model.SpatialVisible() }
func (c yieldSymbolDrawCalls) flags() uint32          { return c.model.fields.Flags }
func (c yieldSymbolDrawCalls) rootPresent() bool      { return c.model.SpatialRootPresent() }
func (c yieldSymbolDrawCalls) beforeDraw() error {
	m := c.model
	if !m.initialized {
		return &nap.UnsupportedCurrent{Operation: "yield symbol transform is uninitialized"}
	}

	_, _, err := m.host.graphicsAssets.UpdateCurrentYieldSymbolGlobals(m.matrices, m.yieldAlpha, m.alpha)
	return err
}
func (c yieldSymbolDrawCalls) priority() (int32, error) {
	return int32(uint32(c.model.plot.Type) + uint32(c.model.plot.Offset)), nil
}
func (c yieldSymbolDrawCalls) class() int32            { return c.model.SpatialRenderClass() }
func (c yieldSymbolDrawCalls) root() int               { return c.model.root }
func (c yieldSymbolDrawCalls) drawFlag() (bool, error) { return true, nil }
func (c yieldSymbolDrawCalls) debugEnabled() bool      { return c.model.host.render.mask&0x10 != 0 }
func (c yieldSymbolDrawCalls) debug() error            { return nil }
func (c yieldSymbolDrawCalls) emit(root int, class, key int32, flag bool) error {
	m := c.model
	if root < 0 || root != m.root || m.tree == nil || m.origin == nil || c.publish == nil || !flag {
		return errors.New("yield symbol lost its root, visibility or draw handler")
	}
	camera := c.camera.CurrentShaderDrawCamera()
	return m.tree.WithOrdinaryCull(root, nap.OrdinaryCurrentCullCamera(camera),
		func(object int, at float32, controllers bool) error {
			return m.tree.Update(object, nap.CurrentUpdate{Time: at, Controllers: controllers, VisitHidden: true})
		}, func(pass *nap.CurrentCullPass) error {
			projection, err := pass.Projection()
			if err != nil {
				return err
			}
			if projection.Len() == 0 {
				return m.tree.CompleteCullPacket(projection)
			}
			draw, err := presentation.CaptureCulledOrdinaryNamedRigidRenderPacket(m.origin, root, m.path,
				class, key, flag, c.camera, projection,
				func(request nap.CurrentShaderParameterRequest) (*nap.CurrentShaderParameterResult, error) {
					return m.host.graphicsAssets.ExecuteCurrentShaderDraw(request, camera)
				}, func() (*nap.CurrentShaderGlobalObservation, error) {
					return m.host.graphicsAssets.CaptureCurrentShaderGlobals(m.tree)
				})
			if err != nil {
				return err
			}
			draw.View.AssetRef = m.reference
			return c.publish(draw)
		})
}
func (h *services) drawYieldSymbol(p gamecore.Provider, m *yieldSymbolOwner, camera presentation.WorldFrame, publish func(*presentation.OrdinaryEffectDraw) error) error {
	if err := Check(p); err != nil {
		return err
	}
	if err := m.check(); err != nil {
		return err
	}
	return m.failed("flag: draw model", drawEntityModel[int](yieldSymbolDrawCalls{model: m, camera: camera, publish: publish}))
}
