//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"
	"fmt"

	"bonasusx5/internal/gfc"
	"bonasusx5/internal/nap"
)

type projectedPortrait struct {
	mount           *tabMount
	root            nodeRef
	box             gfc.Rect
	model, backdrop string
	motion          gfc.PortraitMotion
}

func (s *scene) mountProjectedPortraits() error {
	for _, p := range s.tree.projections {
		first := len(s.tree.speakers)
		port, err := s.portraitLayers(p.root, p.box, p.model, p.backdrop, p.motion)
		if err != nil {
			return fmt.Errorf("projected portrait %s: %w", p.model, err)
		}
		if port == nil {
			return fmt.Errorf("projected portrait %s produced no draw", p.model)
		}
		for _, speaker := range s.tree.speakers[first:] {
			speaker.mount = p.mount
		}
	}
	s.tree.projections = nil
	return s.err
}

func (s *scene) leaderTarget(parent nodeRef, model string, motion gfc.PortraitMotion) (nodeRef, error) {
	const extent = 256
	box := gfc.Rect{Width: extent, Height: extent}
	src, err := s.w.groundSource(motion.KFM, model)
	if err != nil {
		return nil, err
	}
	pose, camera, err := portraitPose(src, box, false)
	if err != nil {
		return nil, err
	}
	vp := s.add(parent, "SubViewport")
	s.set(vp, "set_size", vec2{2 * extent, 2 * extent})
	s.setupPortraitViewport(vp, sourceDisplayMIXProfile)
	if s.err != nil {
		return nil, s.err
	}
	target, err := s.w.borrowSpatialTarget(vp)
	if err != nil {
		return nil, err
	}
	shown, err := s.portraitActor(vp, target, src, pose, camera, motion, false, nil)
	if err != nil {
		return nil, err
	}
	if !shown {
		return nil, errors.New("nested leader produced no draw")
	}
	tex := s.borrowedNode(vp, "get_texture")
	return tex, s.err
}

func (s *scene) leaderDecalPass(sh *nap.RestShape, pass *nap.LeaderPass, ordinal int, live bool) (string, error) {
	fx, err := s.w.textures.catalog.EffectLibrary()
	if err != nil {
		return "", err
	}
	if err = pass.AlphaDecal(ordinal, s.w.rendererIssuer, fx, live); err != nil {
		return "", err
	}
	mode, cut, output, err := portraitRaster(sh)
	if err != nil {
		return "", err
	}
	base, uv, err := portraitBase(sh)
	if err != nil {
		return "", err
	}

	return "shader_type spatial;render_mode unshaded," + mode + ";" + spatialDisplayRGB + base +
		"uniform sampler2D leader_decal:filter_linear,repeat_enable;" +
		"void fragment(){vec4 b=texture(albedo_tex," + uv + ");vec4 d=texture(leader_decal,UV);" +
		"float alpha=b.a*d.a;" + cut + "ALBEDO=display_rgb(d.rgb+b.rgb*b.a);" + output + "}", nil
}

func (s *scene) bindLeaderDecal(part *spatialPart, sh *nap.RestShape, source string, live nodeRef) error {
	if live != nil {
		s.set(part.material, "set_shader_parameter", "leader_decal", live)
		return s.err
	}
	if len(sh.TextureFiles) <= 6 || sh.TextureFiles[6] == "" {
		return fmt.Errorf("portrait %s has no DECAL0 source", source)
	}
	tex, err := s.w.loadModelTexture(source, sh.TextureFiles[6])
	if err != nil {
		return err
	}
	return bindSpatialTexture(part, "leader_decal", tex)
}
