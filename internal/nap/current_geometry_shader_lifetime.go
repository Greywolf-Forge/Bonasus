// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"math"
)

type currentGeometryShaderLifetime struct {
	references        uint32
	terminal, retired bool
	namePending       bool
	rawName           *currentRawCString
	derived           *currentShaderState
}

func newCurrentBaseGeometryShader() *CurrentGeometryShader {
	return &CurrentGeometryShader{descriptor: true, current: new(currentGeometryShaderLifetime)}
}

func hasCurrentGeometryShaderLifetime(shader *CurrentGeometryShader) bool {
	if shader == nil || shader.current == nil {
		return false
	}
	return shader.descriptor || shader.current.derived != nil &&
		shader.current.derived.identity == shader && shader.current.derived.factory != nil
}

func retainCurrentGeometryShader(shader *CurrentGeometryShader) error {
	if !hasCurrentGeometryShaderLifetime(shader) {
		return unsupportedCurrent("Geometry shader requires its actual typed strong owners")
	}
	if shader.current.terminal {
		return unsupportedCurrent("Geometry shader is terminal")
	}
	if shader.current.references == math.MaxUint32 {
		return unsupportedCurrent("Geometry shader DWORD reference count would overflow")
	}
	shader.current.references++
	return nil
}

func releaseCurrentGeometryShader(shader *CurrentGeometryShader) error {
	if !hasCurrentGeometryShaderLifetime(shader) {
		return unsupportedCurrent("Geometry shader release requires its actual typed strong owners")
	}
	life := shader.current
	if life.retired {
		return nil
	}
	if !life.terminal {
		if life.references == 0 {
			return unsupportedCurrent("Geometry shader has no releasable strong owner")
		}
		life.references--
		if life.references != 0 {
			return nil
		}
		life.terminal = true
	}
	if !shader.descriptor {

		return unsupportedCurrent("derived shader cleanup requires its factory, renderer and resources")
	}

	if life.rawName != nil {
		if err := life.rawName.release(); err != nil {
			return err
		}
	}
	life.retired = true
	return nil
}

func setCurrentGeometryShader(node *plotCurrentAV, shader *CurrentGeometryShader) error {
	if node == nil || node.geometry == nil || node.effectSnapshot {
		return unsupportedCurrent("Geometry BC store lacks its physical constructor")
	}
	old := node.shader
	if old == shader {
		return nil
	}
	if shader != nil && (!hasCurrentGeometryShaderLifetime(shader) || shader.current.terminal) {
		return unsupportedCurrent("Geometry BC store requires the derived shader's actual strong owners")
	}
	if old != nil {
		if err := releaseCurrentGeometryShader(old); err != nil {
			return err
		}
	}
	node.shader = shader
	if shader != nil {
		return retainCurrentGeometryShader(shader)
	}
	return nil
}

func (r *nifRecordReader) readCurrentGeometryShader() error {
	node := r.sourceStream.records[r.sourceRecord].av
	if node == nil || node.geometry == nil {
		return errors.New("SOURCE Geometry shader lacks its physical constructor")
	}
	shader := newCurrentBaseGeometryShader()
	if err := setCurrentGeometryShader(node, shader); err != nil {
		return err
	}
	f := nifFields{r: r}
	r.shader = f.rawCStringAt(currentGeometryShaderNameLocation{shader: shader}, shader.observeRawName)
	if f.err == nil {
		implementation := f.word()
		if f.err == nil {
			r.materialExtra = int32(implementation)
			shader.implementation = implementation
		}
	}
	return f.err
}
