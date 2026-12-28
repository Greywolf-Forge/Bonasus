// SPDX-License-Identifier: MIT
package nap

type currentSourceTextureLink struct {
	receiver                           *currentSourceTexture
	extrasDone                         bool
	extrasError                        error
	controllerResolved, controllerDone bool
	controller                         *currentTimeController
	controllerError                    error
	pixelsResolved, pixelsDone         bool
	pixels                             *CurrentPixelData
	pixelsError                        error
}

func currentSourceTextureObjectNETHeader(t *currentSourceTexture) error {
	_, err := (CurrentSourceTextureReference{source: t}).live()
	return err
}

func (s *currentSourceStream) linkSourceTextureObjectNET(e *currentSourceRecord) (*currentSourceTexture, error) {
	if !e.baseRead || !e.textureCountRead {
		return nil, unsupportedCurrent("SOURCE texture Link lacks completed deferred Load")
	}
	if e.textureLink == nil {
		if err := currentSourceTextureObjectNETHeader(e.texture); err != nil {
			return nil, err
		}
		e.textureLink = &currentSourceTextureLink{receiver: e.texture}
	}
	frame := e.textureLink
	t := frame.receiver
	if err := currentSourceTextureObjectNETHeader(t); err != nil {
		return nil, err
	}
	if frame.extrasError != nil {
		return nil, frame.extrasError
	}
	if !frame.extrasDone {
		if err := s.linkObjectNETExtrasReached(&t.extras, e.extraRefs); err != nil {

			frame.extrasError = err
			return nil, err
		}
		frame.extrasDone = true
	}
	if !frame.controllerResolved {
		if e.controllerRef != -1 {
			if e.controllerRef < 0 || int(e.controllerRef) >= len(s.records) {
				return nil, unsupportedCurrent("SOURCE texture controller is outside its physical table")
			}
			frame.controller = s.records[e.controllerRef].controller
			if frame.controller == nil {
				return nil, unsupportedCurrent("SOURCE texture controller requires its actual typed factory")
			}
		}
		frame.controllerResolved = true
	}
	if frame.controllerError != nil {
		return nil, frame.controllerError
	}
	if !frame.controllerDone {
		if t.controller != nil && !t.controllerLinked {
			return nil, unsupportedCurrent("SOURCE texture controller assignment found a raw head without its owning store")
		}
		if err := setCurrentController(&t.controller, frame.controller); err != nil {
			if t.controller == frame.controller {

				t.controllerLinked = false
				frame.controllerError = err
			}
			return nil, err
		}
		t.controllerLinked, frame.controllerDone = true, true
	}
	return t, nil
}

func (s *currentSourceStream) linkSourceTexturePixels(e *currentSourceRecord, t *currentSourceTexture) error {
	frame := e.textureLink
	if frame.pixelsError != nil {
		return frame.pixelsError
	}
	if !frame.pixelsResolved {
		if e.textureCount == 0 {
			frame.pixelsResolved, frame.pixelsDone = true, true
			return nil
		}
		if !e.pixelRefRead {
			return unsupportedCurrent("SOURCE texture deferred count has no reference")
		}
		p, err := s.pixelForRecord(e.pixelRef)
		if err != nil {
			return err
		}
		frame.pixels, frame.pixelsResolved = p, true
	}
	if frame.pixelsDone {
		return nil
	}
	if t.pixelRetainPending {
		return unsupportedCurrent("SOURCE texture PixelData assignment found an incomplete owning store")
	}
	p := frame.pixels
	if t.pixels != p {
		if t.pixels != nil {
			if err := t.pixels.Release(); err != nil {
				return err
			}
		}
		t.pixels = p
		if p != nil {
			t.pixelRetainPending = true
			if err := p.Retain(); err != nil {
				frame.pixelsError = err
				return err
			}
			t.pixelRetainPending = false
		}
	}
	frame.pixelsDone = true
	return nil
}
