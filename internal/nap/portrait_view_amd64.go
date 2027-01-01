// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"math"
	"slices"

	"bonasusx5/internal/pc24"
)

func FitPortraitFrustum(old, next [6]float32, background bool) [6]float32 {
	wideV := pc24.Div(float64(old[2]), float64(next[2]))
	storedV := float32(wideV)
	storedH := float32(pc24.Div(float64(old[1]), float64(next[1])))
	scale := storedH
	if background {
		if wideV < float64(storedH) {
			scale = storedV
		}
	} else if storedH < storedV {
		scale = storedV
	}
	for i := 0; i < 4; i++ {
		next[i] = float32(pc24.Mul(float64(next[i]), float64(scale)))
	}
	return next
}

func (p *Pose) PortraitView(width, height int32, background bool) (MovieView, error) {
	if p == nil {
		return MovieView{}, errors.New("missing portrait pose")
	}
	c, err := p.rig.PortraitCamera(width, height, background)
	if err != nil {
		return MovieView{}, err
	}
	if err := c.observe(p); err != nil {
		return MovieView{}, err
	}
	return c.view, nil
}

type PortraitCamera struct {
	rig     *Rig
	record  int
	frustum [6]float32
	chain   []int
	view    MovieView
	basis   NIFMatrix3Raw
	ready   bool
}

func (r *Rig) PortraitCamera(width, height int32, background bool) (*PortraitCamera, error) {
	if r == nil || r.geometry == nil || width <= 0 || height <= 0 || width == math.MaxInt32 {
		return nil, errors.New("invalid portrait viewport")
	}
	width = (width + 1) &^ 1
	for i, record := range r.geometry.Walk.Records {
		c := record.Camera
		if c == nil || c.Orthographic || c.Viewport != [4]float32{0, 1, 1, 0} {
			continue
		}
		f := c.Frustum
		if !(f[1] > f[0] && f[2] > f[3] && f[4] > 0 && f[5] > f[4]) {
			continue
		}
		diagonal := pc24.DiagonalFieldOfView(f[0], f[1], f[2], f[3])
		x, y := pc24.DiagonalLensExtents(diagonal, pc24.Int32Ratio(width, height))
		fitted := FitPortraitFrustum(f, [6]float32{-x, x, y, -y, f[4], f[5]}, background)
		if !finite32(fitted[2]) || fitted[2] <= 0 {
			return nil, errors.New("invalid fitted portrait lens")
		}
		camera := &PortraitCamera{rig: r, record: i, frustum: fitted}
		if r.billboards {

			for n := i; n != -1; n = r.graph[n].parent {
				if n < 0 || n >= len(r.graph) || n >= len(r.geometry.Walk.Records) || len(camera.chain) >= len(r.graph) {
					return nil, errors.New("invalid portrait camera parent chain")
				}
				if r.geometry.Walk.Records[n].BillboardMode != nil {
					return nil, errors.New("a portrait camera cannot face itself through a billboard")
				}
				camera.chain = append(camera.chain, n)
			}
			slices.Reverse(camera.chain)
		}
		return camera, nil
	}
	return nil, errors.New("no authored perspective portrait camera")
}

func (c *PortraitCamera) View() MovieView { return c.view }

func (c *PortraitCamera) observe(p *Pose) error {
	if c.record < 0 || c.record >= len(p.world) {
		return errors.New("portrait camera lacks world transform")
	}
	view := viewFromWorld(p.world[c.record], float64(c.frustum[2]), c.frustum)
	if !finite32(view.Origin.X) || !finite32(view.Origin.Y) || !finite32(view.Origin.Z) {
		return errors.New("nonfinite portrait camera position")
	}
	if c.ready && c.view == view {
		return nil
	}
	basis, err := CameraRotation(NIFVec3{}, view.Forward, view.Up)
	if err != nil {
		return err
	}
	c.view, c.basis, c.ready = view, basis, true
	return nil
}

func (c *PortraitCamera) Apply(p *Pose, backdrop bool) error {
	if err := c.validate(p, backdrop); err != nil {
		return err
	}
	return c.apply(p, nil, backdrop)
}

func (c *PortraitCamera) At(play *Playback, seconds float64, backdrop bool) error {
	if play == nil || play.clip == nil || play.clip.sequence == nil || play.Mesh == nil || play.Mesh.rig != play.clip.rig {
		return errors.New("portrait camera lacks its playback")
	}
	if err := c.validate(play.Mesh, backdrop); err != nil {
		return err
	}
	if err := play.sampleNodes(seconds, nil); err != nil {
		return err
	}
	return c.apply(play.Mesh, play.nodes, backdrop)
}

func (c *PortraitCamera) AtKFM(play *KFMPlayback, seconds float64, backdrop bool) error {
	if play == nil || play.play == nil {
		return errors.New("portrait camera lacks its KFM playback")
	}
	if err := c.validate(play.Mesh(), backdrop); err != nil {
		return err
	}
	if err := play.sampleNodes(seconds); err != nil {
		return err
	}
	return c.apply(play.Mesh(), play.play.nodes, backdrop)
}

func (c *PortraitCamera) validate(p *Pose, backdrop bool) error {
	if p == nil || p.rig == nil || p.current != nil || c == nil || c.rig == nil || !backdrop && (p.rig != c.rig || c.record >= len(p.world)) {
		return errors.New("portrait camera requires its own foreground rig")
	}
	if backdrop && !c.ready {
		return errors.New("portrait backdrop has no foreground view")
	}
	return nil
}

func (c *PortraitCamera) apply(p *Pose, overrides map[int]PoseNode, backdrop bool) error {
	if p.RequiresCamera() {
		if !backdrop {
			if err := p.applyGraphOrder(overrides, c.chain); err != nil {
				return err
			}
			if err := c.observe(p); err != nil {
				return err
			}
		}
		p.Viewpoint, p.CameraBasis = &c.view.Origin, &c.basis
	}
	if err := p.Apply(overrides); err != nil {
		return err
	}
	if !backdrop && !p.RequiresCamera() {
		return c.observe(p)
	}
	return nil
}
