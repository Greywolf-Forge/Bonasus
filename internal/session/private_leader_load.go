//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"
	"strings"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
)

func (s *PrivateLeaderhead) loadArt() error {
	s.phase = "leader load: read art definition"
	var err error
	s.initialPath, s.initialPresent, err = s.queries.initialNIF()
	if err != nil {
		return err
	}

	if !s.initialPresent {
		s.initialPath = ""
	}
	if strings.EqualFold(privateLeaderExtension(s.initialPath), ".dds") {
		return &nap.UnsupportedCurrent{Operation: "Leaderhead DDS image path requires the actual image owner"}
	}
	if !strings.EqualFold(privateLeaderExtension(s.initialPath), ".nif") {
		return &nap.UnsupportedCurrent{Operation: "Leaderhead non-NIF image branch has no qualified image receiver"}
	}
	process, err := s.assets.SourceTexturePolicyOwner()
	if err != nil {
		return err
	}
	s.phase = "leader load: get scene node"
	s.tree = process.NewCurrentTree(&s.host.inlineTime)
	root := s.tree.NewNodeWithCapacity("", 0)
	ref, err := s.tree.AVReference(root)
	if err != nil {
		return err
	}
	if err = s.root.Set(ref); err != nil {
		return err
	}
	if s.withBackground {
		if err = s.loadBackground(root); err != nil {
			return err
		}
	}
	if err = s.loadForeground(root); err != nil {
		return err
	}
	if err = s.bindNamedInputs(); err != nil {
		return err
	}
	s.phase = "leader load: identify foreground resources"
	sequence, found, err := s.foreground.Actor().LoadedSequence(1000)
	if err != nil {
		return err
	}
	s.family = found && !sequence.IsNull()

	if s.width <= 256 {
		s.width += s.width
	}
	if s.height <= 256 {
		s.height += s.height
	}
	return s.constructTarget(process)
}

func (h *services) privateNamedInputs() *currentNamedShaderInputs {
	if h.privateShaderInputs == nil {

		h.privateShaderInputs = &currentNamedShaderInputs{}
	}
	return h.privateShaderInputs
}

func (s *PrivateLeaderhead) bindNamedInputs() error {
	if s.namedWalkStarted {
		return errors.New("Leaderhead named-input prefix cannot be restarted")
	}
	s.namedWalkStarted = true
	s.phase = "leader load: register camera position"
	bank := s.host.privateNamedInputs()
	if err := bank.registerAVPosition(s.root.Borrow(), "f3CameraPos", s.camera.AVReference()); err != nil {
		return err
	}
	s.phase = "leader load: traverse scene properties"
	if err := bank.walkPhysical(s.root.Borrow(), s.root.Borrow()); err != nil {
		return err
	}
	s.namedWalkComplete = true
	return nil
}

func privateLeaderExtension(path string) string {
	path = privateSceneCString(path)
	if len(path) < 4 {
		return ""
	}
	return path[len(path)-4:]
}

func (s *PrivateLeaderhead) loadBackground(root int) error {
	s.phase = "leader load: select background replacement"
	path, err := s.queries.background()
	if err != nil {
		return err
	}
	s.backgroundPath = path
	if path == "" {
		return nil
	}
	s.phase = "leader load: load background KFM"
	s.pendingBackgroundKFM, err = s.assets.AcquireKFM(path, 8)
	if err != nil {
		return err
	}
	directory, err := nap.CurrentActorSourceDirectory(path)
	if err != nil {
		return err
	}
	var absent *nap.CurrentImport
	s.phase = "leader load: create background actor"
	s.pendingBackgroundActor, _, err = absent.BindCurrentKFM(s.pendingBackgroundKFM, directory)
	if err != nil {
		return err
	}
	s.background, err = presentation.NewCurrentAnimationWrapper(s.pendingBackgroundActor, s.assets, 2)
	if err != nil {
		return err
	}
	s.pendingBackgroundActor = nil
	s.background.SetRegisterText(false)
	s.phase = "leader load: resolve model path"
	model, present, err := s.background.Actor().BorrowKFM().CurrentModelResource()
	if err != nil {
		return err
	}
	if !present {
		return &nap.UnsupportedCurrent{Operation: "Leaderhead background direct Acquire reached NULL model resource"}
	}
	s.phase = "leader load: load background model"
	s.pendingBackgroundBody, err = s.assets.Acquire(model, 0x44)
	if err != nil {
		return err
	}
	if s.pendingBackgroundBody == nil || s.pendingBackgroundBody.Origin == nil {
		return &nap.UnsupportedCurrent{Operation: "Leaderhead background BODY returned NULL before Rebind"}
	}
	s.backgroundImport, err = s.tree.AdoptCurrent(s.pendingBackgroundBody.Origin)
	if err != nil {
		return err
	}
	_, err = s.background.Actor().RebindBody(s.backgroundImport, s.backgroundImport.Root())
	if err != nil {
		return err
	}
	s.phase = "leader load: preload background actions"
	if err = s.background.PreloadAll(true); err != nil {
		return err
	}
	s.phase = "leader load: attach background and select action"
	if err = s.tree.Attach(root, s.backgroundImport.Root(), false); err != nil {
		return err
	}
	if _, err = s.background.SelectSequence(0, s.background.RegisterText()); err != nil {
		return err
	}
	s.phase = "leader load: release background model"
	if err = s.pendingBackgroundBody.ReleaseRoot(); err != nil {
		return err
	}
	s.pendingBackgroundBody = nil
	s.phase = "leader load: release background KFM"
	if err = s.pendingBackgroundKFM.ReleaseRoot(); err != nil {
		return err
	}
	s.pendingBackgroundKFM = nil
	return nil
}

func (s *PrivateLeaderhead) loadForeground(root int) error {

	s.phase = "leader load: select foreground replacement"
	path, _, err := s.queries.replacementForegroundKFM()
	if err != nil {
		return err
	}
	s.replacementForeground = path != "" && s.vertexVersion > 10 && s.pixelVersion > 10 && s.withBackground
	if !s.replacementForeground {
		s.phase = "leader load: resolve foreground KFM"
		path, _, err = s.queries.kfm()
		if err != nil {
			return err
		}
	}
	s.foregroundPath = path
	s.phase = "leader load: load foreground KFM"
	s.pendingForegroundKFM, err = s.assets.AcquireKFM(path, 8)
	if err != nil {
		return err
	}
	if s.pendingForegroundKFM == nil {
		return errors.New("Leaderhead foreground KFM returned NULL")
	}
	s.foregroundTool = s.pendingForegroundKFM.BorrowKFM()
	s.phase = "leader load: release KFM before actor setup"
	if err = s.pendingForegroundKFM.ReleaseRoot(); err != nil {
		return err
	}
	s.pendingForegroundKFM = nil
	directory, err := nap.CurrentActorSourceDirectory(path)
	if err != nil {
		return err
	}
	var absent *nap.CurrentImport
	s.phase = "leader load: create foreground actor"
	s.pendingForegroundActor, _, err = absent.BindCurrentKFMReference(s.foregroundTool, directory)
	if err != nil {
		return err
	}
	s.foreground, err = presentation.NewCurrentAnimationWrapper(s.pendingForegroundActor, s.assets, 3)
	if err != nil {
		return err
	}
	s.pendingForegroundActor = nil
	s.foreground.SetRegisterText(false)
	if s.replacementForeground {
		return &nap.UnsupportedCurrent{Operation: "Leaderhead replacement foreground requires its nested source owner"}
	}
	s.phase = "leader load: read foreground art"
	var nif string
	var present bool
	if s.vertexVersion > 10 && s.pixelVersion > 10 {

		nif, present, err = s.queries.nif()
	} else {
		nif, present, err = s.queries.noShaderNIF()
	}
	if err != nil {
		return err
	}
	if !present {
		return &nap.UnsupportedCurrent{Operation: "Leaderhead foreground direct Acquire reached NULL ArtInfo path"}
	}
	s.phase = "leader load: load foreground model"
	s.pendingForegroundOutput, err = s.assets.Acquire(nif, 0x44)
	if err != nil {
		return err
	}
	if s.pendingForegroundOutput == nil || s.pendingForegroundOutput.Origin == nil {
		return &nap.UnsupportedCurrent{Operation: "Leaderhead foreground BODY returned NULL"}
	}
	s.foregroundImport, err = s.tree.AdoptCurrent(s.pendingForegroundOutput.Origin)
	if err != nil {
		return err
	}
	ref, err := s.pendingForegroundOutput.RootReference()
	if err != nil {
		return err
	}
	s.phase = "leader load: retain local foreground"
	if err = s.foregroundLocal.Set(ref); err != nil {
		return err
	}
	s.phase = "leader load: release foreground output"
	if err = s.pendingForegroundOutput.ReleaseRoot(); err != nil {
		return err
	}
	s.pendingForegroundOutput = nil
	s.phase = "leader load: attach and rebind foreground"
	if err = s.tree.Attach(root, s.foregroundImport.Root(), false); err != nil {
		return err
	}
	if _, err = s.foreground.Actor().RebindBody(s.foregroundImport, s.foregroundImport.Root()); err != nil {
		return err
	}

	s.phase = "leader load: find imported camera"
	s.camera, err = s.tree.FindCurrentCameraReference(s.foregroundImport.Root())
	if err != nil {
		return err
	}
	s.phase = "leader load: initialize imported camera"
	return s.camera.Update(0, true)
}
