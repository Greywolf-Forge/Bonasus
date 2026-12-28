// SPDX-License-Identifier: MIT
package terrain

import (
	"errors"
	"fmt"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
)

type plotAnimationCall struct {
	file     string
	phase    string
	kfm      *nap.CurrentKFMSource
	actor    *nap.CurrentActor
	wrapper  *presentation.CurrentAnimationWrapper
	cause    error
	complete bool
}

func (c *plotAnimationCall) Error() string {
	if c == nil {
		return "Plot animation caller is incomplete"
	}
	return fmt.Sprintf("Plot animation %s stopped at %s: %v", c.file, c.phase, c.cause)
}

func (c *plotAnimationCall) Unwrap() error {
	if c == nil {
		return nil
	}
	return c.cause
}

func (c *plotAnimationCall) FinishCaller() error {
	if c == nil || c.complete {
		return nil
	}
	return fmt.Errorf("Plot animation retains its unfinished %s caller: %w", c.phase, c.cause)
}

func (c *plotAnimationCall) FinishCleanup() error { return c.FinishCaller() }

func (c *plotAnimationCall) releaseKFM() error {
	if err := c.FinishCaller(); err != nil {
		return err
	}
	if c == nil || c.kfm == nil {
		return nil
	}
	return c.kfm.ReleaseRoot()
}

type PlotAnimationServices struct {
	InitializeCallbacks func() error
	PageMax             func() (int32, error)
}

func (s *PlotCurrentBuilder) BindAnimationServices(services PlotAnimationServices) error {
	if s == nil || s.finished || s.resetting || s.retiring || s.pending != nil ||
		services.InitializeCallbacks == nil || services.PageMax == nil {
		return errors.New("Plot animation services require the current SDK builder")
	}
	s.animationServices = services
	return nil
}

func (s *PlotCurrentBuilder) bindCurrentPlotAction(source *nap.CurrentImport, root int, model *nap.PlotModel, file string, sequence uint16) (call *plotAnimationCall, err error) {
	if file == "" {
		return nil, nil
	}
	call = &plotAnimationCall{file: file, phase: "plot animation: load KFM"}
	defer func() {
		if err != nil {
			call.cause = err
			err = call
		}
	}()
	if s == nil || s.assets == nil || source == nil || model == nil {
		return call, errors.New("Plot animation requires its acquired CURRENT and process assets")
	}
	call.kfm, err = s.assets.AcquireKFM(file, 0x08)
	if err != nil {
		return call, err
	}
	if call.kfm == nil {
		model.UnavailableAnimation = fmt.Sprintf("unavailable KFM %s", file)
		call.phase, call.complete = "complete", true
		return call, nil
	}
	model.KFM = call.kfm.Reference
	call.phase = "plot animation: resolve filename prefix"
	directory, err := nap.CurrentActorSourceDirectory(file)
	if err != nil {
		return call, err
	}
	call.phase = "plot animation: create actor and rebind model"
	call.actor, _, err = source.BindCurrentKFMAt(root, call.kfm, directory)
	if err != nil {
		return call, err
	}
	if call.actor == nil {
		return call, errors.New("physical Plot Actor factory returned no actual receiver")
	}

	call.phase = "plot animation: get callback"
	if s.animationServices.InitializeCallbacks == nil {
		return call, errors.New("Plot animation lacks its actual callback singleton initializer")
	}
	if err := s.animationServices.InitializeCallbacks(); err != nil {
		return call, err
	}
	call.phase = "plot animation: read wrapper settings"
	if s.animationServices.PageMax == nil {
		return call, errors.New("Plot animation lacks its actual DEFAULT_ANIM_PAGE_MAX reader")
	}
	pageMax, err := s.animationServices.PageMax()
	if err != nil {
		return call, err
	}
	call.phase = "plot animation: create wrapper"
	call.wrapper, err = presentation.NewCurrentAnimationWrapper(call.actor, s.assets, pageMax)
	if err != nil {
		return call, err
	}
	call.wrapper.SetRegisterText(true)
	call.phase = "plot animation: select sequence"
	accepted, err := call.wrapper.SelectSequence(sequence, true)
	if err != nil {
		return call, err
	}
	if !accepted {
		model.UnavailableAnimation = fmt.Sprintf("unavailable sequence %d in %s", sequence, file)
	}

	call.phase = "plot animation: register wrapper"
	s.animations = append(s.animations, call.wrapper)
	if err := s.parentState.AppendCurrentActor(call.actor); err != nil {
		return call, err
	}
	call.phase, call.complete = "complete", true
	return call, nil
}

func (s *PlotCurrentBuilder) destroyPlotAnimations() error {
	for index, wrapper := range s.animations {
		if wrapper == nil {
			continue
		}
		if err := wrapper.Destroy(); err != nil {
			return err
		}
		s.animations[index] = nil
	}
	s.animations = nil
	return nil
}
