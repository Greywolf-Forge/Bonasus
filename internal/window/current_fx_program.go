//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"fmt"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/window/fxprogram"
)

type currentFXProgram struct {
	stages    *fxprogram.Program
	selection nap.CurrentShaderSelection
	nullBasis bool
}

func compileCurrentFX(t *nap.CurrentShaderTechnique) (*currentFXProgram, error) {
	if t.PassCount() != 1 {
		return nil, &nap.UnsupportedCurrent{Operation: "programmable effect requires its actual pass sequence"}
	}
	vs, ps, err := t.PassPrograms(0)
	if err != nil {
		return nil, err
	}
	effect, index := t.Compiled()
	program, err := fxprogram.Compile(effect, index, vs, ps)
	if err != nil {
		return nil, &nap.UnsupportedCurrent{Operation: fmt.Sprintf("effect %q: %v", t.Source().Technique, err)}
	}
	return &currentFXProgram{stages: program}, nil
}

func (f *currentFXProgram) shader(raster, mode, blend string) string {
	return "shader_type spatial;render_mode unshaded,fog_disabled," + raster + "," + mode + ";\n" + spatialDisplayRGB +
		"uniform int unit_alpha_func;uniform float unit_alpha_ref;\n" + f.stages.Source +
		"float alpha=fx_result.a;\n" +
		"if(unit_alpha_func==7||(unit_alpha_func==1&&!(alpha<unit_alpha_ref))||" +
		"(unit_alpha_func==2&&!(alpha==unit_alpha_ref))||(unit_alpha_func==3&&!(alpha<=unit_alpha_ref))||" +
		"(unit_alpha_func==4&&!(alpha>unit_alpha_ref))||(unit_alpha_func==5&&!(alpha!=unit_alpha_ref))||" +
		"(unit_alpha_func==6&&!(alpha>=unit_alpha_ref)))discard;\n" +
		"ALBEDO=fx_result.rgb;" + currentMechNonShaderDisplay(mode) + blend + "}"
}
