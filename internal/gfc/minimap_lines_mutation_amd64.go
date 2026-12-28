// SPDX-License-Identifier: MIT
package gfc

import (
	"errors"
	"fmt"
	"math"

	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/nap"
)

type minimapLinesInput interface {
	Count() (int32, error)
	CaptureRecords() (minimapLinesRecords, error)
}

type minimapLinesRecords interface {
	Read32LE(byteOffset int) (uint32, error)
	ReadByteAt(byteOffset int) (byte, error)
}

type minimapLinesUpdateCall struct {
	wrapper *minimapIndicator
	input   minimapLinesInput

	entered, finished bool
	err               error
}

func (w *minimapIndicator) newLinesUpdate(input minimapLinesInput) *minimapLinesUpdateCall {
	return &minimapLinesUpdateCall{wrapper: w, input: input}
}

func (c *minimapLinesUpdateCall) run() error {
	if c == nil {
		return errors.New("minimap Lines update call is absent")
	}
	if c.entered {
		if !c.finished {
			return errors.New("minimap Lines update call is already executing")
		}
		return c.err
	}
	c.entered = true
	c.err = c.invoke()
	c.finished = true
	return c.err
}

func (w *minimapIndicator) linesUpdateData() (*nap.CurrentGeometryData, error) {
	if w == nil || !w.geometryKnown {
		return nil, errors.New("minimap Lines update has no reached geometry17C")
	}
	data, err := w.geometry17C.PhysicalGeometryData()
	if err != nil {
		return nil, err
	}
	if data == nil {
		return nil, errors.New("minimap Lines update reached NULL GeometryData")
	}
	return data, nil
}

func (c *minimapLinesUpdateCall) invoke() error {
	w := c.wrapper
	data, err := w.linesUpdateData()
	if err != nil {
		return err
	}

	err = data.WriteLinesGeometryStreams(func(positions []nap.NIFVec3, connections []byte) error {
		if c.input == nil {
			return errors.New("minimap Lines update reached absent input header")
		}
		count, err := c.input.Count()
		if err != nil {
			return err
		}
		records, err := c.input.CaptureRecords()
		if err != nil {
			return err
		}
		for index := int32(0); index < count; {
			if records == nil {
				return errors.New("minimap Lines update reached NULL records")
			}
			offset := int(index) * 20
			x1, err := records.Read32LE(offset + 4)
			if err != nil {
				return err
			}
			y1, err := records.Read32LE(offset + 8)
			if err != nil {
				return err
			}
			x2, err := records.Read32LE(offset + 12)
			if err != nil {
				return err
			}
			z1 := math.Float32frombits(math.Float32bits(ffontLoadStore32(math.Float32frombits(y1))) ^ 0x80000000)
			y2, err := records.Read32LE(offset + 16)
			if err != nil {
				return err
			}
			z2 := math.Float32frombits(math.Float32bits(ffontLoadStore32(math.Float32frombits(y2))) ^ 0x80000000)
			at := int(index) * 2
			if at >= len(positions) {
				return fmt.Errorf("minimap Lines update reached absent vertex %d", at)
			}

			positions[at].X = math.Float32frombits(x1)
			positions[at].Y = 0
			positions[at].Z = z1
			if at+1 >= len(positions) {
				return fmt.Errorf("minimap Lines update reached absent vertex %d", at+1)
			}
			positions[at+1].X = math.Float32frombits(x2)
			positions[at+1].Y = 0
			positions[at+1].Z = z2

			flag, err := records.ReadByteAt(offset)
			if err != nil {
				return err
			}
			var linked byte
			if flag == 0 {
				linked = 1
			}
			if at+1 >= len(connections) {
				return fmt.Errorf("minimap Lines update reached absent odd connection %d", at+1)
			}
			connections[at+1] = 0
			connections[at] = linked
			index++
			count, err = c.input.Count()
			if err != nil {
				return err
			}
		}

		dirtyData, err := w.linesUpdateData()
		if err != nil {
			return err
		}
		if err := dirtyData.MaskConsistency(0xffff, 1); err != nil {
			return err
		}
		countData, err := w.linesUpdateData()
		if err != nil {
			return err
		}
		vertices, err := countData.LinesVertexCount()
		if err != nil {
			return err
		}
		var bound nap.NIFBoundingSphere
		if vertices == 0 {
			if w.base.process == nil || w.base.process.issuer == nil {
				return errors.New("minimap Lines zero-count fit has no actual process origin")
			}

			bound.Center = w.base.process.issuer.ConstructionProfile().AVOrigin
		} else {
			if int(vertices) > len(positions) {
				return errors.New("minimap Lines WORD bound reaches unavailable captured positions")
			}
			input := make([][3]float32, int(vertices))
			for i, p := range positions[:int(vertices)] {
				input[i] = [3]float32{p.X, p.Y, p.Z}
			}
			fit := lsystem.FitSceneVertexBound(input)
			bound = nap.NIFBoundingSphere{
				Center: nap.NIFVec3{X: fit.Center[0], Y: fit.Center[1], Z: fit.Center[2]},
				Radius: fit.Radius,
			}
		}
		boundData, err := w.linesUpdateData()
		if err != nil {
			return err
		}
		return boundData.StoreBound(bound)
	})
	if err != nil {
		return fmt.Errorf("minimap line data and bounds: %w", err)
	}
	if err := w.geometry17C.Update(0, true); err != nil {
		return fmt.Errorf("minimap line geometry update: %w", err)
	}
	if err := storeFFontCompanionPosition(w.base.av, [3]float32{0, 0, -1}); err != nil {
		return err
	}
	if err := w.base.av.Update(0, true); err != nil {
		return fmt.Errorf("minimap line node update: %w", err)
	}
	return nil
}
