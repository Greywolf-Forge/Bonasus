//go:build bts319 && libgodot && linux && amd64 && cgo

package main

import (
	"errors"
	"image"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
	"bonasusx5/internal/terrain"
	"bonasusx5/internal/window"
)

type geometryOperation uint8

const (
	queueGeometry geometryOperation = iota
	flushGeometry
	prepareWorldCamera
	shaderFactoryGeometry
	resetOrdinaryLightingGeometry
	invalidateOrdinaryLightingGeometry
	shaderDeclarationStreams
	rendererWordGeometry
	sourceTextureGeometry
	retireEffectGeometry
	retireMaterialGeometry
	retireGeometryData
	retireCurrentGeometryDraw
	retireParticleGeometryData
	retireSkinGeometry
	retireSkinPartitionGeometry
	skinCapabilitiesGeometry
	queueSkinGeometry
	resetCurrentSamplerSRGBGeometry
	invalidateCurrentSamplerSRGBGeometry
	resetSourceSamplerSRGBGeometry
	focusWorldGraphicsRoot
	beginRendererRetirementGeometry
	endRendererRetirementGeometry
	shaderDrawGeometry
	privateSceneGeometry
	privateSceneImageGeometry
	captureWorldClient
)

type geometryReply struct {
	pixels            *image.NRGBA
	privateScene      privateSceneReply
	privateSceneImage window.PrivateSceneImageReply
	shaderDraw        *nap.CurrentShaderParameterResult
	skinCaps          nap.SkinRendererCapabilities
	skinEntries       []nap.CurrentSkinResidencyEntry
	texture           sourceTextureReply
	shaderState       nap.CurrentShaderFactoryState
	shaderBool        bool
	shaderStreams     uint32

	frame    presentation.WorldFrame
	resident nap.GeometryResident
	queued   bool
	err      error
}

type geometryRequest struct {
	privateScene       *privateSceneRequest
	privateSceneImage  window.PrivateSceneImageCall
	shaderDraw         *nap.CurrentShaderParameterRequest
	shaderDrawCamera   nap.CurrentShaderDrawCamera
	sourceCapabilities presentation.SourceDeviceCapabilities

	partitionView    nap.CurrentSkinPartitionView
	declaration      *nap.CurrentShaderDeclaration
	skin             nap.CurrentSkinReference
	skinPartition    nap.CurrentSkinPartitionReference
	effect           nap.CurrentEffectReference
	material         *nap.NIFMaterialPropertyRaw
	shader           *shaderFactoryRequest
	texture          *sourceTextureRequest
	word             uint32
	operation        geometryOperation
	camera           *initialWorldCamera
	data             *nap.CurrentGeometryData
	geometryDraw     nap.CurrentGeometryDrawBorrow
	drawTail         *unitCurrentCommit
	particleData     nap.CurrentParticleDataReference
	reply            chan geometryReply
	retirementTiming *rendererRetirementTiming
}

type initialWorldCamera struct {
	incarnation uint32
	surface     *terrain.Surface
	lens        presentation.OrdinaryLens
	topology    presentation.CameraMap
	frame       presentation.WorldFrame
	complete    bool
}

func (b *worldLink) PrepareWorldCamera(incarnation uint32, surface *terrain.Surface, lens presentation.OrdinaryLens, topology presentation.CameraMap, camera presentation.WorldFrame) (presentation.WorldFrame, error) {
	reply := b.geometryRequest(geometryRequest{operation: prepareWorldCamera, camera: &initialWorldCamera{incarnation: incarnation, surface: surface, lens: lens, topology: topology, frame: camera}})
	if reply.err == nil {
		b.initialSurface = surface
	}
	return reply.frame, reply.err
}

func (b *worldLink) CompleteWorldCamera(incarnation uint32, camera presentation.WorldFrame) error {
	reply := b.geometryRequest(geometryRequest{operation: prepareWorldCamera, camera: &initialWorldCamera{incarnation: incarnation, frame: camera, complete: true}})
	return reply.err
}

func (b *worldLink) QueueGeometry(data *nap.CurrentGeometryData) (nap.GeometryResident, bool, error) {
	if data == nil {
		return nil, false, errors.New("geometry request lacks physical CURRENT Data")
	}
	request := geometryRequest{operation: queueGeometry, data: data, reply: make(chan geometryReply, 1)}
	select {
	case b.geometry <- request:
	case <-b.stop:
		return nil, false, window.ErrClosed
	}

	reply := <-request.reply
	return reply.resident, reply.queued, reply.err
}

func (b *worldLink) QueueSkinGeometry(data *nap.CurrentGeometryData, partition nap.CurrentSkinPartitionView, declaration *nap.CurrentShaderDeclaration) ([]nap.CurrentSkinResidencyEntry, error) {
	if data == nil {
		return nil, errors.New("Skin geometry request lacks physical CURRENT Data")
	}
	request := geometryRequest{operation: queueSkinGeometry, data: data, partitionView: partition, declaration: declaration, reply: make(chan geometryReply, 1)}
	select {
	case b.geometry <- request:
	case <-b.stop:
		return nil, window.ErrClosed
	}
	reply := <-request.reply
	return reply.skinEntries, reply.err
}

func (b *worldLink) CurrentSkinCapabilities() (nap.SkinRendererCapabilities, error) {
	reply := b.geometryRequest(geometryRequest{operation: skinCapabilitiesGeometry})
	return reply.skinCaps, reply.err
}

func (b *worldLink) FlushGeometry() error {
	return b.geometryRequest(geometryRequest{operation: flushGeometry}).err
}

func (b *worldLink) geometryRequest(r geometryRequest) geometryReply {
	r.reply = make(chan geometryReply, 1)
	select {
	case b.geometry <- r:
	case <-b.stop:
		return geometryReply{err: window.ErrClosed}
	}

	return <-r.reply
}

func (r geometryRequest) answer(backend nap.GeometryResidencyBackend) {
	r.startRetirementTiming()
	var reply geometryReply
	switch {
	case backend == nil:
		reply.err = errors.New("geometry request has no renderer owner")
	case r.operation == queueGeometry:
		reply.resident, reply.queued, reply.err = backend.QueueGeometry(r.data)
	case r.operation == flushGeometry:
		reply.err = backend.FlushGeometry()
	case r.operation == queueSkinGeometry:
		if receiver, ok := backend.(nap.SkinGeometryResidencyBackend); ok {
			reply.skinEntries, reply.err = receiver.QueueSkinGeometry(r.data, r.partitionView, r.declaration)
		} else {
			reply.err = &nap.UnsupportedCurrent{Operation: "renderer has no actual cold Skin Partition queue receiver"}
		}
	case r.operation == skinCapabilitiesGeometry:
		if receiver, ok := backend.(interface {
			CurrentSkinCapabilities() (nap.SkinRendererCapabilities, error)
		}); ok {
			reply.skinCaps, reply.err = receiver.CurrentSkinCapabilities()
		} else {
			reply.err = &nap.UnsupportedCurrent{Operation: "renderer has no actual cold Skin capability receiver"}
		}
	case r.operation == shaderDeclarationStreams:
		if receiver, ok := backend.(nap.CurrentShaderDeclarationBackend); ok {
			reply.shaderStreams, reply.err = receiver.ShaderMaximumVertexStreams()
		} else {
			reply.err = &nap.UnsupportedCurrent{Operation: "renderer has no reached source declaration stream-capability receiver"}
		}
	case r.operation == resetOrdinaryLightingGeometry || r.operation == invalidateOrdinaryLightingGeometry ||
		r.operation == resetCurrentSamplerSRGBGeometry || r.operation == invalidateCurrentSamplerSRGBGeometry ||
		r.operation == resetSourceSamplerSRGBGeometry:
		reply.err = r.answerOrdinaryLighting(backend)
	case r.operation == shaderDrawGeometry:
		if r.shaderDraw == nil {
			reply.err = errors.New("shader draw request lost its reached role")
		} else if receiver, ok := backend.(nap.CurrentShaderDrawBackend); ok {
			reply.shaderDraw, reply.err = receiver.ShaderDraw(*r.shaderDraw, r.shaderDrawCamera)
		} else {
			reply.err = &nap.UnsupportedCurrent{Operation: "renderer has no serialized shader draw receiver"}
		}
	case r.operation == shaderFactoryGeometry:
		reply.shaderState, reply.shaderBool, reply.err = r.shader.answer(backend)
	case r.operation == retireEffectGeometry:
		if receiver, ok := backend.(interface {
			RetireCurrentEffect(nap.CurrentEffectReference) error
		}); ok {
			reply.err = receiver.RetireCurrentEffect(r.effect)
		} else {
			reply.err = &nap.UnsupportedCurrent{Operation: "renderer has no actual DynamicEffect retirement receiver"}
		}
	case r.operation == retireMaterialGeometry:
		if receiver, ok := backend.(interface {
			RetireCurrentMaterial(*nap.NIFMaterialPropertyRaw) error
		}); ok {
			reply.err = receiver.RetireCurrentMaterial(r.material)
		} else {
			reply.err = &nap.UnsupportedCurrent{Operation: "renderer has no actual Material retirement receiver"}
		}
	case r.operation == retireCurrentGeometryDraw:
		if receiver, ok := backend.(nap.GeometryDrawRetirementBackend); ok {
			reply.err = receiver.RetireCurrentGeometryDraw(r.geometryDraw)

			if r.drawTail != nil && errors.Is(r.geometryDraw.Admit(), nap.ErrCurrentGeometryOccurrenceRetired) {
				r.drawTail.withdrawGeometry(r.geometryDraw)
			}
		} else {
			reply.err = &nap.UnsupportedCurrent{Operation: "renderer has no actual Geometry draw retirement receiver"}
		}
	case r.operation == retireGeometryData:
		if receiver, ok := backend.(nap.GeometryDataRetirementBackend); ok {
			reply.err = receiver.RetireGeometryData(r.data)
		} else {
			reply.err = &nap.UnsupportedCurrent{Operation: "renderer has no actual GeometryData retirement receiver"}
		}
	case r.operation == retireParticleGeometryData:
		if receiver, ok := backend.(nap.ParticleDataRetirementBackend); ok {
			reply.err = receiver.RetireParticleData(r.particleData)
		} else {
			reply.err = &nap.UnsupportedCurrent{Operation: "renderer has no actual ParticleData retirement receiver"}
		}
	case r.operation == retireSkinGeometry:
		if receiver, ok := backend.(interface {
			RetireCurrentSkin(nap.CurrentSkinReference) error
		}); ok {
			reply.err = receiver.RetireCurrentSkin(r.skin)
		} else {
			reply.err = &nap.UnsupportedCurrent{Operation: "renderer has no actual Skin retirement receiver"}
		}
	case r.operation == retireSkinPartitionGeometry:
		if receiver, ok := backend.(interface {
			RetireCurrentSkinPartition(nap.CurrentSkinPartitionReference) error
		}); ok {
			reply.err = receiver.RetireCurrentSkinPartition(r.skinPartition)
		} else {
			reply.err = &nap.UnsupportedCurrent{Operation: "renderer has no actual SkinPartition retirement receiver"}
		}
	case r.operation == privateSceneGeometry:
		reply.privateScene, reply.err = r.privateScene.answer(backend)
	case r.operation == privateSceneImageGeometry:
		if receiver, ok := backend.(interface {
			ApplyPrivateSceneImageCall(window.PrivateSceneImageCall) (window.PrivateSceneImageReply, error)
		}); ok {
			reply.privateSceneImage, reply.err = receiver.ApplyPrivateSceneImageCall(r.privateSceneImage)
		} else {
			reply.err = &nap.UnsupportedCurrent{Operation: "renderer has no actual PrivateScene image receiver"}
		}
	case r.operation == sourceTextureGeometry:
		reply.texture = r.texture.answer(backend)
		reply.err = reply.texture.err
	case r.operation == rendererWordGeometry:
		if receiver, ok := backend.(interface{ SetRendererWord3E4(uint32) error }); ok {
			reply.err = receiver.SetRendererWord3E4(r.word)
		} else {
			reply.err = &nap.UnsupportedCurrent{Operation: "renderer has no reached source word3E4 store"}
		}

	default:
		reply.err = errors.New("unknown geometry operation")
	}

	r.finishRetirementTiming()
	r.reply <- reply
}

func (r geometryRequest) answerDuringStop(backend nap.GeometryResidencyBackend) {
	if r.operation == retireEffectGeometry || r.operation == retireMaterialGeometry ||
		r.operation == retireCurrentGeometryDraw || r.operation == retireGeometryData || r.operation == retireParticleGeometryData || r.operation == retireSkinGeometry ||
		r.operation == retireSkinPartitionGeometry || r.operation == invalidateOrdinaryLightingGeometry ||
		r.operation == invalidateCurrentSamplerSRGBGeometry ||
		r.operation == privateSceneGeometry && r.privateScene.terminal() ||
		r.operation == privateSceneImageGeometry && r.privateSceneImage.Terminal() ||
		r.operation == sourceTextureGeometry && r.texture != nil && r.texture.operation == releaseSourceTexture {
		r.answer(backend)
		return
	}
	r.reply <- geometryReply{err: window.ErrClosed}
}
