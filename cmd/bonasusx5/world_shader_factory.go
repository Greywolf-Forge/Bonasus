//go:build bts319 && libgodot && linux && amd64 && cgo

package main

import (
	"errors"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/window"
)

type shaderFactoryOperation uint8

const (
	readShaderFactoryState shaderFactoryOperation = iota
	readShaderParameterUsed
	setShaderSoftwareProcessing
	resetShaderTextureStages
	validateShaderTechnique
	setShaderStateManager
	applyShaderGlobal
)

type shaderFactoryRequest struct {
	operation shaderFactoryOperation
	technique *nap.CurrentShaderTechnique
	parameter int
	software  bool
	global    *nap.CurrentShaderGlobalRequest
}

var _ nap.CurrentShaderFactoryBackend = (*worldLink)(nil)
var _ nap.CurrentShaderGlobalBackend = (*worldLink)(nil)

func (b *worldLink) ShaderFactoryState() (nap.CurrentShaderFactoryState, error) {
	reply := b.geometryRequest(geometryRequest{operation: shaderFactoryGeometry, shader: &shaderFactoryRequest{operation: readShaderFactoryState}})
	return reply.shaderState, reply.err
}

func (b *worldLink) ShaderParameterUsed(technique *nap.CurrentShaderTechnique, parameter int) (bool, error) {
	reply := b.geometryRequest(geometryRequest{operation: shaderFactoryGeometry, shader: &shaderFactoryRequest{
		operation: readShaderParameterUsed, technique: technique, parameter: parameter,
	}})
	return reply.shaderBool, reply.err
}

func (b *worldLink) SetShaderSoftwareVertexProcessing(value bool) error {
	return b.geometryRequest(geometryRequest{operation: shaderFactoryGeometry, shader: &shaderFactoryRequest{
		operation: setShaderSoftwareProcessing, software: value,
	}}).err
}

func (b *worldLink) ResetShaderTextureStages() error {
	return b.geometryRequest(geometryRequest{operation: shaderFactoryGeometry, shader: &shaderFactoryRequest{operation: resetShaderTextureStages}}).err
}

func (b *worldLink) ValidateShaderTechnique(technique *nap.CurrentShaderTechnique) (bool, error) {
	reply := b.geometryRequest(geometryRequest{operation: shaderFactoryGeometry, shader: &shaderFactoryRequest{
		operation: validateShaderTechnique, technique: technique,
	}})
	return reply.shaderBool, reply.err
}

func (b *worldLink) SetShaderStateManager(technique *nap.CurrentShaderTechnique) error {
	return b.geometryRequest(geometryRequest{operation: shaderFactoryGeometry, shader: &shaderFactoryRequest{
		operation: setShaderStateManager, technique: technique,
	}}).err
}

func (b *worldLink) ShaderGlobal(request nap.CurrentShaderGlobalRequest) (bool, error) {
	if begin := b.unitFrameBegin; begin != nil && begin.globalsBorrowed && request.FrameOperation() {

		if !b.unitFrameRunning || !begin.acknowledged {
			return false, errors.New("shader GLOBAL lost its acknowledged frame")
		}
		select {
		case <-b.stop:
			return false, window.ErrClosed
		default:
		}
		return begin.cpu.ApplyShaderGlobal(begin.frame.Incarnation, begin.frame.Ordinal, request)
	}
	call := geometryRequest{operation: shaderFactoryGeometry, shader: &shaderFactoryRequest{
		operation: applyShaderGlobal, global: &request,
	}, reply: make(chan geometryReply, 1)}
	select {
	case b.geometry <- call:
	case <-b.stop:
		return false, window.ErrClosed
	}

	reply := <-call.reply
	return reply.shaderBool, reply.err
}

func (r *shaderFactoryRequest) answer(geometry nap.GeometryResidencyBackend) (nap.CurrentShaderFactoryState, bool, error) {
	var state nap.CurrentShaderFactoryState
	if r == nil {
		return state, false, errors.New("shader factory request lacks its reached operation")
	}
	backend, ok := geometry.(nap.CurrentShaderFactoryBackend)
	if !ok {
		return state, false, &nap.UnsupportedCurrent{Operation: "renderer has no qualified source shader factory receiver"}
	}
	switch r.operation {
	case readShaderFactoryState:
		value, err := backend.ShaderFactoryState()
		return value, false, err
	case readShaderParameterUsed:
		value, err := backend.ShaderParameterUsed(r.technique, r.parameter)
		return state, value, err
	case setShaderSoftwareProcessing:
		return state, false, backend.SetShaderSoftwareVertexProcessing(r.software)
	case resetShaderTextureStages:
		return state, false, backend.ResetShaderTextureStages()
	case validateShaderTechnique:
		value, err := backend.ValidateShaderTechnique(r.technique)
		return state, value, err
	case setShaderStateManager:
		return state, false, backend.SetShaderStateManager(r.technique)
	case applyShaderGlobal:
		if r.global == nil {
			return state, false, errors.New("shader GLOBAL request lost its physical operation")
		}
		global, ok := geometry.(nap.CurrentShaderGlobalBackend)
		if !ok {
			return state, false, &nap.UnsupportedCurrent{Operation: "renderer has no serialized shader GLOBAL receiver"}
		}
		value, err := global.ShaderGlobal(*r.global)
		return state, value, err
	default:
		return state, false, errors.New("unknown source shader factory operation")
	}
}

func (b *worldLink) ShaderMaximumVertexStreams() (uint32, error) {
	reply := b.geometryRequest(geometryRequest{operation: shaderDeclarationStreams})
	return reply.shaderStreams, reply.err
}
