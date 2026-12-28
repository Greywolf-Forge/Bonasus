//go:build bts319 && libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package main

import (
	"errors"

	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/terrain"
)

type plotEffectReceiver func(terrain.PlotEffectRequest, terrain.PlotEffectObservation) error

type plotEffectPort struct {
	observations chan plotEffectObservationCall
}
type plotEffectObservationCall struct {
	target string
	stages chan plotEffectStage
	result chan plotEffectObservationResult
}
type plotEffectObservationResult struct {
	handled bool
	err     error
}
type plotEffectStageKind uint8

const (
	plotEffectBeforeWorld plotEffectStageKind = iota
	plotEffectConsume
)

type plotEffectStage struct {
	kind  plotEffectStageKind
	world lsystem.DefinitionTransform
	reply chan plotEffectStageReply
}
type plotEffectStageReply struct {
	admitted bool
	err      error
}

func (b *worldLink) requestPlotEffect(source terrain.PlotEffectRequest, observe terrain.PlotEffectObservation, geometry func(geometryRequest), text func(textWidthQuery)) error {
	request := plotCallbackRequest{
		kind: plotCallbackEffect, effect: source,
		port:  &plotEffectPort{observations: make(chan plotEffectObservationCall)},
		reply: make(chan error, 1),
	}
	return b.requestPlotCallback(request, observe, geometry, text)
}

func (r plotCallbackRequest) receiveEffect(receive plotEffectReceiver) error {
	if receive == nil || r.port == nil || r.port.observations == nil {
		return errors.New("Plot EFFECT has no current SDK receiver")
	}
	active, entered := true, false
	var failure error
	fail := func(err error) error {
		if failure == nil {
			failure = err
		}
		return failure
	}
	observe := func(target string, beforeWorld func() (bool, error), consume func(lsystem.DefinitionTransform) error) (bool, error) {
		if !active {
			return false, errors.New("Plot EFFECT SDK observation has ended")
		}
		if failure != nil {
			return false, failure
		}
		if entered || beforeWorld == nil || consume == nil {
			return false, fail(errors.New("Plot EFFECT SDK observation is invalid or repeated"))
		}
		entered = true
		call := plotEffectObservationCall{target: target, stages: make(chan plotEffectStage), result: make(chan plotEffectObservationResult, 1)}
		r.port.observations <- call
		for {
			select {
			case stage := <-call.stages:
				reply := plotEffectStageReply{err: failure}
				if failure == nil {
					switch stage.kind {
					case plotEffectBeforeWorld:
						reply.admitted, reply.err = beforeWorld()
					case plotEffectConsume:
						reply.err = consume(stage.world)
					default:
						reply.err = errors.New("Plot EFFECT observation has an unknown stage")
					}
					reply.err = fail(reply.err)
				}
				stage.reply <- reply
			case result := <-call.result:
				if failure != nil {
					return false, errors.Join(failure, result.err)
				}
				return result.handled, fail(result.err)
			}
		}
	}
	defer func() { active = false }()
	err := receive(r.effect, observe)
	active = false
	if failure != nil {
		return errors.Join(failure, err)
	}
	return err
}

func (b *worldLink) answerPlotEffectObservation(call plotEffectObservationCall, observe terrain.PlotEffectObservation, geometry func(geometryRequest), text func(textWidthQuery)) {
	active, exchanging := true, false
	var failure error
	exchange := func(kind plotEffectStageKind, world lsystem.DefinitionTransform) plotEffectStageReply {
		if !active {
			return plotEffectStageReply{err: errors.New("Plot EFFECT Window observation has ended")}
		}
		if failure != nil {
			return plotEffectStageReply{err: failure}
		}

		if exchanging {
			failure = errors.New("Plot EFFECT Window observation reentered an active stage")
			return plotEffectStageReply{err: failure}
		}
		exchanging = true
		stage := plotEffectStage{kind: kind, world: world, reply: make(chan plotEffectStageReply, 1)}
		reply := b.exchangePlotEffectStage(call.stages, stage, geometry, text)
		exchanging = false
		if failure != nil {
			return plotEffectStageReply{err: errors.Join(failure, reply.err)}
		}
		return reply
	}
	defer func() { active = false }()
	handled, err := observe(call.target,
		func() (bool, error) {
			reply := exchange(plotEffectBeforeWorld, lsystem.DefinitionTransform{})
			return reply.admitted, reply.err
		},
		func(world lsystem.DefinitionTransform) error {
			return exchange(plotEffectConsume, world).err
		},
	)
	active = false
	if failure != nil {
		handled, err = false, errors.Join(failure, err)
	}
	call.result <- plotEffectObservationResult{handled: handled, err: err}
}

func (b *worldLink) exchangePlotEffectStage(stages chan plotEffectStage, stage plotEffectStage, geometry func(geometryRequest), text func(textWidthQuery)) plotEffectStageReply {
	submit := stages
	var result <-chan plotEffectStageReply
	for {
		select {
		case submit <- stage:
			submit = nil
			result = stage.reply
		case reply := <-result:
			return reply
		case request := <-b.geometry:
			geometry(request)
		case query := <-b.textWidths:
			text(query)
		}
	}
}
