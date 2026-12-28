//go:build bts319 && libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package main

import (
	"errors"

	"bonasusx5/internal/nap"
)

type rendererRetirementBatch struct {
	armed, began, suspended bool
}

func (b *worldLink) withRendererRetirementBatch(run func() error) (err error) {
	if b.rendererRetirements.armed {
		return errors.New("nested renderer retirement batch")
	}
	b.rendererRetirements.armed = true
	defer func() {
		endErr := b.endRendererRetirementSegment()
		b.rendererRetirements = rendererRetirementBatch{}
		if endErr != nil {
			err = errors.Join(err, endErr)
		}
	}()
	return run()
}

func (b *worldLink) rendererRetirementMarker(operation geometryOperation) error {
	reply := make(chan geometryReply)
	trace := worldLoadTraceEnabled && b.files.traceWorldLoad
	if trace {
		observeWorldLoad("SDK", "retirement-send-enter", map[string]any{"Operation": operation})
	}
	b.geometry <- geometryRequest{operation: operation, reply: reply}
	if trace {
		observeWorldLoad("SDK", "retirement-send-complete", map[string]any{"Operation": operation})
	}
	answer := <-reply
	if trace {
		message := ""
		if answer.err != nil {
			message = answer.err.Error()
		}
		observeWorldLoad("SDK", "retirement-reply-return", map[string]any{"Operation": operation, "Error": message})
	}
	return answer.err
}

func (b *worldLink) beginRendererRetirementSegment() error {
	s := &b.rendererRetirements
	if !s.armed || s.suspended || s.began {
		return nil
	}
	if err := b.rendererRetirementMarker(beginRendererRetirementGeometry); err != nil {
		return err
	}
	s.began = true
	return nil
}

func (b *worldLink) endRendererRetirementSegment() error {
	if !b.rendererRetirements.began {
		return nil
	}
	if err := b.rendererRetirementMarker(endRendererRetirementGeometry); err != nil {
		return err
	}
	b.rendererRetirements.began = false
	return nil
}

func (b *worldLink) withRendererRetirementDrawing(run func() error) error {
	if !b.rendererRetirements.armed {
		return run()
	}
	if err := b.endRendererRetirementSegment(); err != nil {
		return err
	}
	prior := b.rendererRetirements.suspended
	b.rendererRetirements.suspended = true
	defer func() { b.rendererRetirements.suspended = prior }()
	return run()
}

func (b *worldLink) answerRendererRetirementBatch(request geometryRequest) bool {
	var err error
	switch request.operation {
	case beginRendererRetirementGeometry:
		if b.rendererRetirementActive {
			err = errors.New("renderer retirement segment already active")
		} else {
			b.rendererRetirementActive = true
		}
	case endRendererRetirementGeometry:
		if !b.rendererRetirementActive {
			err = errors.New("renderer retirement segment is not active")
		} else {
			b.rendererRetirementActive = false
		}
	default:
		return false
	}
	request.reply <- geometryReply{err: err}
	return true
}

func (b *worldLink) answerGeometryDuringStop(request geometryRequest, backend nap.GeometryResidencyBackend) {
	if !b.answerRendererRetirementBatch(request) {
		request.answerDuringStop(backend)
	}
}
