// SPDX-License-Identifier: MIT
package nap

import (
	"bonasusx5/internal/assets"
	"errors"
)

func (pass *LeaderPass) AlphaDecal(ordinal int, issuer *EffectIssuer, mounted *assets.EffectLibrary, live bool) error {
	if ordinal < 0 || ordinal >= len(pass.Shapes) {
		return errors.New("shape outside portrait draw")
	}
	sh := &pass.pose.Shapes[pass.Shapes[ordinal]]
	if sh.Shader != "TLeaderheadAlphaDecal" || sh.Bones != 0 || len(sh.Positions) == 0 || len(sh.Data.Vertices) != len(sh.Positions) || len(sh.Data.UVSets) == 0 || len(sh.Data.UVSets[0]) != len(sh.Positions) {
		return errors.New("alpha decal requires rigid geometry and TEXCOORD0")
	}
	if sh.Texturing == nil || len(sh.Texturing.Textures) <= 6 {
		return errors.New("alpha decal requires BASE and DECAL0")
	}
	if live && unitDecalCount(sh.Texturing) != 1 {
		return errors.New("live leader target requires one decal")
	}
	for _, slot := range []int{0, 6} {
		if live && slot == 6 {
			continue
		}
		d := sh.Texturing.Textures[slot]
		if !d.Enabled || d.SourceTexture < 0 || d.UVSet != 0 {
			return errors.New("invalid alpha decal sampler")
		}
	}
	group, err := issuer.mountedShaderGroup(mounted, sh.Shader)
	if err != nil {
		return err
	}
	if group == nil {
		return errors.New("missing leader alpha decal effect")
	}
	_, err = group.sceneTechnique(uint32(sh.ShaderImplementation), func(t *CurrentShaderTechnique) (bool, error) {
		src := t.Source()
		return src.EffectSHA256 == "c11e849aa490208b931c64fcb17f6a072ba3921085d659eedba262af02a4692a" && src.Technique == sh.Shader && src.Implementation == 0 && src.Ordinal == 4 && t.PassCount() == 1, nil
	})
	return err
}
