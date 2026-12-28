//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"
	"fmt"

	"bonasusx5/internal/presentation"
)

type currentWaterColdPair struct {
	owner    *Window
	early    *SourceFrameV2
	consumer *drawConsumer
	progress DrawProgress
	packets  [2]currentWaterRolePacket
}

func (p *currentWaterColdPair) release() error {
	if p.owner == nil {
		return nil
	}
	var result error
	for i := range p.packets {
		h := p.packets[i].hold
		if h != nil {
			result = errors.Join(result, p.owner.retireSourceRendererGroupHold(h))
		}
	}
	*p = currentWaterColdPair{}
	return result
}

func (l *Land) lowerCurrentWaterPair(publication *presentation.UnitFramePublication, pair [2]*presentation.WaterSelection, targets *[2]waterTarget) (cold currentWaterColdPair, err error) {
	return l.lowerCurrentWaterPairForFrame(publication, pair, targets, nil, nil)
}

func (l *Land) lowerCurrentWaterPairForFrame(publication *presentation.UnitFramePublication, pair [2]*presentation.WaterSelection, targets *[2]waterTarget, frame *SourceFrameV2, upload *waterUpload) (cold currentWaterColdPair, err error) {
	if frame != nil {
		if err = l.checkSourceEarlyBegin(frame); err != nil {
			return cold, err
		}
	}
	w := l.window
	if w == nil || !w.drawRunning || w.drawConsumer == nil || w.drawFrame.Begun == 0 || w.drawFrame.Begun != w.drawFrame.Completed+1 {
		return cold, errors.New("Water cold preparation requires the current renderer pre-draw")
	}
	if publication == nil || targets == nil || pair[0] == nil || pair[1] == nil || pair[0] != publication.Reflection || pair[1] != publication.Refraction || pair[0] == pair[1] {
		return cold, errors.New("Water cold preparation lost its ordered selection pair")
	}
	cold.owner, cold.consumer, cold.progress, cold.early = w, w.drawConsumer, w.drawFrame, frame
	defer func() {
		if err != nil {
			if cleanup := cold.release(); cleanup != nil {
				err = errors.Join(err, cleanup)
			}
		}
	}()
	for i, selection := range pair {
		if upload != nil {
			cold.packets[i], err = upload.acquire(l, publication, selection, &targets[i], frame, i)
		} else {
			cold.packets[i], err = l.lowerCurrentWaterRoleForFrame(publication, selection, &targets[i], frame, nil)
		}
		if err != nil {
			return cold, fmt.Errorf("Water %s target prefix: %w", selection.Role, err)
		}
	}
	return cold, nil
}

func (p *currentWaterColdPair) check(w *Window, publication *presentation.UnitFramePublication, targets *[2]waterTarget) error {
	if w == nil || p.owner != w || !w.drawRunning || p.consumer == nil || p.consumer != w.drawConsumer || p.progress != w.drawFrame ||
		publication == nil || targets == nil {
		return errors.New("Water cold pair escaped its original Window consumer or draw")
	}
	for i, selection := range [2]*presentation.WaterSelection{publication.Reflection, publication.Refraction} {
		packet := &p.packets[i]
		if packet.publication != publication || selection == nil || packet.selection != selection || packet.target != &targets[i] ||
			packet.hold == nil || packet.hold.released || packet.hold.group != packet.target || packet.early != p.early {
			return errors.New("Water cold pair lost the exact publication, target or prospective hold")
		}
	}
	return nil
}

func (r *sourceRendererFrameOwner) waterNormalFrame() bool {
	return r != nil && r.normalState == sourceRendererInside && r.offscreenState == 0 && r.frame != nil && r.frame.token > 0
}

func (p *currentWaterColdPair) admit(w *Window, publication *presentation.UnitFramePublication, targets *[2]waterTarget) error {
	if err := p.check(w, publication, targets); err != nil {
		return err
	}
	r, err := w.currentSourceRendererFrame()
	if err != nil {
		return err
	}
	frame := r.frame
	if !r.waterNormalFrame() || !frame.normalEnclosing || p.consumer.source == nil {
		return errors.New("Water recording requires the returning normal frame")
	}
	if p.early != nil {
		if err := p.early.land.checkSourceEarlyDraw(p.early); err != nil {
			return err
		}
	} else if w.normalCallbackV2 {
		return errors.New("V2 Water DRAW has no early-frame-bound cold pair")
	}
	for i := range p.packets {
		if err := w.admitCurrentWaterRolePacket(&p.packets[i], publication); err != nil {
			return err
		}
		if r.frame != frame {
			return errors.New("Water changed its enclosing frame between roles")
		}
	}
	return nil
}
