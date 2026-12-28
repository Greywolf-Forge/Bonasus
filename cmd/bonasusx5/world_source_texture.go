//go:build bts319 && libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package main

import (
	"errors"
	"fmt"
	"time"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
	"bonasusx5/internal/window"
)

type sourceTextureOperation uint8

const (
	readSourceTextureRenderer sourceTextureOperation = iota
	createSourceTexture
	updateSourceTexture
	prepareSourceTexture
	releaseSourceTexture
	initializeSourceTextureErrors
	createPixelPalette
)

type sourceTextureRequest struct {
	operation        sourceTextureOperation
	process          *nap.EffectIssuer
	renderer         nap.CurrentSourceTextureRenderer
	source           nap.CurrentSourceTextureReference
	resident         nap.CurrentSourceTextureResident
	palette          *nap.CurrentPixelPalette
	publication      *sourceTexturePublication
	publicationOwner *worldLink
}
type sourceTextureReply struct {
	palette  nap.CurrentPixelPaletteResident
	renderer nap.CurrentSourceTextureRenderer
	resident nap.CurrentSourceTextureResident
	accepted bool
	err      error
}

type worldSourceTextureRenderer struct {
	link     *worldLink
	renderer nap.CurrentSourceTextureRenderer
}

func (b *worldLink) SourceTextureRenderer() (nap.CurrentSourceTextureRenderer, error) {
	r := b.sourceTextureRequest(sourceTextureRequest{operation: readSourceTextureRenderer})
	if r.err != nil || r.renderer == nil {
		return nil, r.err
	}
	return &worldSourceTextureRenderer{link: b, renderer: r.renderer}, nil
}

func (r *worldSourceTextureRenderer) CreateSourceTexture(source nap.CurrentSourceTextureReference) (nap.CurrentSourceTextureResident, bool, error) {
	if r == nil || r.link == nil || r.renderer == nil {
		return nil, false, errors.New("source texture create lost its captured renderer")
	}
	out := r.link.sourceTextureRequest(sourceTextureRequest{operation: createSourceTexture, renderer: r.renderer, source: source})
	return out.resident, out.accepted, out.err
}

func (r *worldSourceTextureRenderer) UpdateSourceTexture(source nap.CurrentSourceTextureReference) (nap.CurrentSourceTextureResident, bool, error) {
	if r == nil || r.link == nil || r.renderer == nil {
		return nil, false, errors.New("source texture update lost its captured renderer")
	}
	out := r.link.sourceTextureRequest(sourceTextureRequest{operation: updateSourceTexture, renderer: r.renderer, source: source})
	return out.resident, out.accepted, out.err
}

func (r *worldSourceTextureRenderer) CreatePixelPalette(palette *nap.CurrentPixelPalette) (nap.CurrentPixelPaletteResident, error) {
	if r == nil || r.link == nil || r.renderer == nil {
		return nil, errors.New("pixel palette create lost its captured renderer")
	}
	out := r.link.sourceTextureRequest(sourceTextureRequest{operation: createPixelPalette, renderer: r.renderer, palette: palette})
	return out.palette, out.err
}

func (b *worldLink) PrepareCurrentDrawSourceTexture(source nap.CurrentSourceTextureReference) (bool, error) {
	if b == nil {
		return false, &nap.UnsupportedCurrent{Operation: "source DRAW publication has no live transport"}
	}
	begin := b.unitFrameBegin
	frame := b.unitFrameRunning && begin != nil && begin.acknowledged
	loading := b.loadingSynchronous && b.unitCurrentTail.Load() == nil
	if !frame && !loading {
		return false, &nap.UnsupportedCurrent{Operation: "source DRAW publication requires an acknowledged Unit frame BEGIN or initial Loading"}
	}
	r := b.sourceTextureRequest(sourceTextureRequest{operation: prepareSourceTexture, source: source})
	if frame && (!b.unitFrameRunning || b.unitFrameBegin != begin || !begin.acknowledged) {
		return r.accepted, errors.Join(r.err, errors.New("source DRAW publication lost its exact Unit frame BEGIN"))
	}
	if !frame && (!b.loadingSynchronous || b.unitCurrentTail.Load() != nil) {
		return r.accepted, errors.Join(r.err, errors.New("source DRAW publication lost its initial Loading scope"))
	}
	return r.accepted, r.err
}

func (b *worldLink) PrepareCurrentSourceTexture(source nap.CurrentSourceTextureReference) (bool, error) {
	publication, err := b.newSourceTexturePublication(source)
	if err != nil {
		return false, err
	}
	r := b.sourceTextureRequest(sourceTextureRequest{operation: prepareSourceTexture, source: source, publication: publication, publicationOwner: b})
	return r.accepted, r.err
}

func (b *worldLink) newSourceTexturePublication(source nap.CurrentSourceTextureReference) (*sourceTexturePublication, error) {
	surface := b.initialSurface
	if world := b.latest.Load(); world != nil {
		surface = world.surface
	}
	if surface == nil || surface.FogEffect() == nil {
		return nil, nil
	}
	prior, err := surface.FogEffect().TextureEffect()
	if err != nil {
		return nil, err
	}
	current, err := source.Observe()
	if err != nil {
		return nil, err
	}
	if !prior.SourceTexture.SameSource(current) || current.Resident() == nil ||
		current.Resident() != prior.SourceTexture.Resident() || current.PixelData() == nil {
		return nil, nil
	}
	if samePublishedSourceTexture(prior.SourceTexture, current) {
		return nil, nil
	}
	units := b.unitCurrentTail.Load() != nil
	if b.loadingSynchronous && units && (b.commandReceiver == nil || !b.unitFrameReceiverLive.Load()) {

		return nil, &nap.UnsupportedCurrent{Operation: "FoW in-place update during Loading after Unit publication requires an ordered fresh Unit frame"}
	}
	return &sourceTexturePublication{units: units}, nil
}

func samePublishedSourceTexture(a, b *nap.CurrentSourceTextureObservation) bool {
	if !a.SameSource(b) || a.Resident() != b.Resident() {
		return false
	}
	ap, bp := a.PixelData(), b.PixelData()
	if ap == nil || bp == nil {
		return ap == nil && bp == nil
	}
	return ap.SamePixelData(bp) && ap.UploadRevision() == bp.UploadRevision()
}

type sourceTextureDraw struct {
	pending    *sourceTexturePublication
	tail       *unitCurrentCommit
	completion *sourceTextureDrawCompletion
	failure    error
}

type sourceTextureDrawCompletion struct {
	panAt           time.Time
	panOrigin       [2]float64
	releasingPan    bool
	zoom            *window.ResidentZoom
	staged          bool
	owner           *window.Land
	world           *worldObservation
	pending         *sourceTexturePublication
	ready           *unitCurrentCommit
	publication     *presentation.UnitFramePublication
	frame           presentation.UnitFrame
	progress        window.DrawProgress
	rows            []window.UnitFigureReport
	projected       bool
	frozen          *window.WorldBackdrop
	entered         bool
	endCalled       bool
	waterEnd        window.WaterEndOutcome
	capture         bool
	captureComplete bool
	stepAccepted    bool
}

func (d *sourceTextureDraw) fail(err error) error {
	if d.failure == nil {
		d.failure = err
	}
	return d.failure
}

func (d *sourceTextureDraw) currentCompletion(owner *window.Land, world *worldObservation, progress *window.DrawProgress) (*sourceTextureDrawCompletion, error) {
	if d.failure != nil {
		return nil, d.failure
	}
	c := d.completion
	if c == nil || owner == nil || world == nil || c.owner != owner || c.world != world ||
		c.pending != d.pending || c.ready != d.tail || c.progress.Begun == 0 ||
		(progress != nil && c.progress != *progress) {
		return nil, d.fail(errors.New("WORLD draw lost its exact prepared consumer or frame"))
	}
	if c.ready == nil {
		if c.projected || c.pending == nil || c.publication != nil {
			return nil, d.fail(errors.New("WORLD draw has no applied publication"))
		}
	} else if c.publication == nil || c.ready.value != c.publication || c.publication.Frame != c.frame {
		return nil, d.fail(errors.New("WORLD draw changed its applied publication"))
	}
	return c, nil
}

func (d *sourceTextureDraw) enterWater(owner *window.Land, world *worldObservation, progress window.DrawProgress) error {
	c, err := d.currentCompletion(owner, world, &progress)
	if err != nil {
		return err
	}
	if c.frozen != nil && !c.projected && !c.entered && !c.endCalled && !c.stepAccepted {
		if err := c.frozen.RequireInterfaceOnlyWater(owner, c.publication); err != nil {
			return d.fail(err)
		}
		c.entered = true
		return nil
	}
	if !c.projected || c.entered || c.endCalled || c.stepAccepted {
		return d.fail(errors.New("Water returning callback has no unconsumed prepared draw"))
	}
	c.entered = true
	if err := owner.RecordCurrentWaterDraw(c.publication); err != nil {
		return d.fail(err)
	}
	if err := owner.RequireCurrentWaterDraw(c.publication); err != nil {
		return d.fail(err)
	}
	return nil
}

func (d *sourceTextureDraw) checkWater(owner *window.Land, world *worldObservation, progress window.DrawProgress) error {
	c, err := d.currentCompletion(owner, world, &progress)
	if err != nil {
		return err
	}
	if c.frozen != nil && !c.projected && c.entered && !c.endCalled && !c.stepAccepted {
		if err := c.frozen.RequireInterfaceOnlyWater(owner, c.publication); err != nil {
			return d.fail(err)
		}
		c.endCalled = true
		return nil
	}
	if !c.projected || !c.entered || c.endCalled || c.stepAccepted {
		return d.fail(errors.New("Water END check has no exact returning draw"))
	}
	c.endCalled = true
	outcome, err := owner.CheckCurrentWaterEnd(c.publication)
	if err != nil {
		return d.fail(err)
	}
	switch outcome {
	case window.WaterEndSampled, window.WaterEndNoVisible, window.WaterEndNoSurface, window.WaterEndNoMesh:
		c.waterEnd = outcome
	default:
		return d.fail(fmt.Errorf("Water END returned unknown outcome %d", outcome))
	}
	return nil
}

func (d *sourceTextureDraw) afterStep(owner *window.Land, world *worldObservation, closed bool, stepErr error) (*sourceTextureDrawCompletion, error) {
	if stepErr != nil {
		return nil, d.fail(stepErr)
	}
	if d.failure != nil {
		return nil, d.failure
	}
	if closed {
		if d.completion != nil || d.pending != nil || d.tail != nil {
			d.fail(window.ErrClosed)
		}
		return nil, nil
	}
	if d.completion == nil {
		if d.pending != nil || d.tail != nil {
			return nil, d.fail(errors.New("accepted Step has no joined WORLD draw"))
		}
		return nil, nil
	}
	c, err := d.currentCompletion(owner, world, nil)
	if err != nil {
		return nil, err
	}
	if c.frozen != nil && (c.projected || c.capture || !c.entered || !c.endCalled || c.waterEnd != window.WaterEndUnknown) {
		return nil, d.fail(errors.New("interface-only Water lacks exact suppression at both DRAW boundaries"))
	}
	if c.stepAccepted || c.projected && (!c.entered || !c.endCalled ||
		(c.waterEnd != window.WaterEndSampled && c.waterEnd != window.WaterEndNoVisible &&
			c.waterEnd != window.WaterEndNoSurface && c.waterEnd != window.WaterEndNoMesh)) {
		return nil, d.fail(errors.New("accepted Step lacks its exact Water END evidence"))
	}

	c.stepAccepted = true
	return c, nil
}

func (d *sourceTextureDraw) retirePending(link *worldLink) error {
	if d.failure != nil {
		return d.failure
	}
	c := d.completion
	if c == nil || !c.stepAccepted || c.capture && !c.captureComplete {
		return d.fail(errors.New("WORLD upload retirement precedes its accepted capture terminal"))
	}

	if !link.sourceTexturePending.CompareAndSwap(d.pending, nil) {
		return d.fail(errors.New("WORLD upload token changed before its completion suffix"))
	}
	return nil
}

func (b *worldLink) sourceTextureDrawReady(observed *worldObservation) (sourceTextureDraw, bool, error) {
	pending := b.sourceTexturePending.Load()
	full := observed.projectedWater()
	tail := b.unitCurrentTail.Load()
	if tail != nil && tail.withdrawn {

		return sourceTextureDraw{}, false, nil
	}
	if pending == nil && !full {
		return sourceTextureDraw{}, true, nil
	}
	var world *worldObservation
	if pending != nil {
		world = pending.world.Load()
		if world == nil || observed == nil || world.surface == nil || observed.surface == nil {
			return sourceTextureDraw{}, false, nil
		}
	}
	draw := sourceTextureDraw{pending: pending}
	candidates := []*worldObservation{observed}

	if full || pending != nil && pending.units {
		draw.tail = tail
		ready := draw.tail
		if full {

			if ready != nil && ready.mark != observed.unitMark {
				return sourceTextureDraw{}, false, nil
			}
			if err := observed.checkProjectedWater(ready); err != nil {
				return sourceTextureDraw{}, false, err
			}
		} else if ready == nil || ready.world == nil || ready.world.surface == nil || ready.value == nil ||
			ready.world.unitIncarnation != observed.unitIncarnation || ready.mark != observed.unitMark {
			return sourceTextureDraw{}, false, nil
		}
		if pending == nil {
			return draw, true, nil
		}
		candidates = append(candidates, ready.world)
	}
	expected, err := world.surface.FogEffect().TextureEffect()
	if err != nil {
		return sourceTextureDraw{}, false, err
	}
	for _, candidate := range candidates {
		actual, err := candidate.surface.FogEffect().TextureEffect()
		if err != nil {
			return sourceTextureDraw{}, false, err
		}
		if !samePublishedSourceTexture(expected.SourceTexture, actual.SourceTexture) {
			return sourceTextureDraw{}, false, nil
		}
	}
	return draw, true, nil
}

func (b *worldLink) sourceTextureRequest(request sourceTextureRequest) sourceTextureReply {

	if backend := b.sourceTextureOwnerBackend(); backend != nil {
		return request.answer(backend)
	}
	r := geometryRequest{operation: sourceTextureGeometry, texture: &request, reply: make(chan geometryReply, 1)}
	select {
	case b.geometry <- r:
	case <-b.stop:
		return sourceTextureReply{err: window.ErrClosed}
	}

	out := <-r.reply
	if out.err != nil {
		out.texture.err = out.err
	}
	return out.texture
}

func (b *worldLink) ReleaseSourceTexture(resident nap.CurrentSourceTextureResident) error {
	if b == nil || resident == nil {
		return errors.New("source texture release lacks its current transport or physical resident")
	}
	request := sourceTextureRequest{operation: releaseSourceTexture, resident: resident}
	if backend := b.sourceTextureOwnerBackend(); backend != nil {
		return request.answer(backend).err
	}
	r := geometryRequest{operation: sourceTextureGeometry, texture: &request, reply: make(chan geometryReply, 1)}
	return b.retirementGeometryRequest(r).err
}

func (r *sourceTextureRequest) answer(backend nap.GeometryResidencyBackend) sourceTextureReply {
	var out sourceTextureReply
	if r == nil {
		out.err = errors.New("source texture operation has no payload")
		return out
	}
	switch r.operation {
	case initializeSourceTextureErrors:
		if receiver, ok := backend.(interface {
			InitializeSourceTextureErrors(*nap.EffectIssuer) error
		}); ok {
			out.err = receiver.InitializeSourceTextureErrors(r.process)
		} else {
			out.err = &nap.UnsupportedCurrent{Operation: "renderer lacks its actual source error format initializer"}
		}
	case readSourceTextureRenderer:
		if receiver, ok := backend.(interface {
			SourceTextureRenderer() (nap.CurrentSourceTextureRenderer, error)
		}); ok {
			out.renderer, out.err = receiver.SourceTextureRenderer()
		} else {
			out.err = &nap.UnsupportedCurrent{Operation: "renderer has no actual SourceTexture allocation receiver"}
		}
	case createSourceTexture:
		if r.renderer == nil {
			out.err = errors.New("source texture create lacks its captured renderer")
		} else {
			out.resident, out.accepted, out.err = r.renderer.CreateSourceTexture(r.source)
		}
	case updateSourceTexture:
		if receiver, ok := r.renderer.(interface {
			UpdateSourceTexture(nap.CurrentSourceTextureReference) (nap.CurrentSourceTextureResident, bool, error)
		}); ok {
			out.resident, out.accepted, out.err = receiver.UpdateSourceTexture(r.source)
		} else {
			out.err = &nap.UnsupportedCurrent{Operation: "renderer has no explicit SourceTexture pixel-update receiver"}
		}
	case createPixelPalette:
		if receiver, ok := r.renderer.(nap.CurrentPixelPaletteRenderer); ok {
			out.palette, out.err = receiver.CreatePixelPalette(r.palette)
		} else {
			out.err = &nap.UnsupportedCurrent{Operation: "renderer has no actual pixel palette allocation receiver"}
		}
	case prepareSourceTexture:
		if receiver, ok := backend.(interface {
			PrepareCurrentSourceTexture(nap.CurrentSourceTextureReference) (bool, error)
		}); ok {
			if r.publication != nil {
				if r.publicationOwner == nil {
					out.err = errors.New("source texture publication lost its live world transport")
					return out
				}

				r.publicationOwner.sourceTexturePending.Store(r.publication)
			}
			out.accepted, out.err = receiver.PrepareCurrentSourceTexture(r.source)
		} else {
			out.err = &nap.UnsupportedCurrent{Operation: "renderer has no live SourceTexture Create/Update preparation"}
		}
	case releaseSourceTexture:
		if receiver, ok := backend.(interface {
			ReleaseSourceTextureResident(nap.CurrentSourceTextureResident) error
		}); ok {
			out.err = receiver.ReleaseSourceTextureResident(r.resident)
		} else {
			out.err = &nap.UnsupportedCurrent{Operation: "renderer has no owner-thread physical SourceTexture release receiver"}
		}
	default:
		out.err = errors.New("unknown SourceTexture operation")
	}
	return out
}

var _ nap.CurrentSourceTextureBackend = (*worldLink)(nil)
var _ nap.CurrentSourceTextureRenderer = (*worldSourceTextureRenderer)(nil)

var _ nap.CurrentSourceTextureUpdater = (*worldSourceTextureRenderer)(nil)
var _ nap.CurrentPixelPaletteRenderer = (*worldSourceTextureRenderer)(nil)
var _ nap.CurrentSourceTextureReleaseTransport = (*worldLink)(nil)
