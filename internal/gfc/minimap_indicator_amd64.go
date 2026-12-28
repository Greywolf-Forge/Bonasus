// SPDX-License-Identifier: MIT
package gfc

import (
	"errors"
	"fmt"

	"bonasusx5/internal/nap"
)

type minimapIndicatorKind uint8

const (
	minimapIndicatorLines minimapIndicatorKind = iota + 1
	minimapIndicatorShape
)

type minimapIndicator struct {
	base          ffontCompanionBase
	kind          minimapIndicatorKind
	geometry17C   nap.CurrentAVReference
	geometryKnown bool

	constructorKind    minimapIndicatorKind
	constructorStopped error
	constructed        bool
	constructing       bool
	producer           *minimapIndicatorProducer
}

func (w *minimapIndicator) construct(tree *nap.CurrentTree, process *ffontProcess, renderer FFontRendererSource, kind minimapIndicatorKind) error {
	if w == nil {
		return errors.New("minimap indicator constructor has no allocation")
	}
	if w.constructorStopped != nil {
		return w.constructorStopped
	}
	if w.constructed {
		return nil
	}
	if w.constructing {
		return errors.New("minimap indicator constructor is already executing")
	}
	if kind != minimapIndicatorLines && kind != minimapIndicatorShape {
		return errors.New("minimap indicator has no qualified derived class")
	}
	w.constructing = true
	defer func() { w.constructing = false }()
	if !w.base.initEntered {
		w.constructorKind = kind
	}
	var err error
	if w.base.initPlatformCleanup {

		err = w.base.initialize(nil, nil, nil)
	} else {
		err = w.base.initialize(tree, process, renderer)
	}
	if err != nil {
		if !w.base.initPlatformCleanup {
			w.constructorStopped = err
		}
		return err
	}

	w.kind = w.constructorKind
	w.geometry17C = nap.CurrentAVReference{}
	w.geometryKnown = true
	w.constructed = true

	if err := w.base.av.BindFxWidgetTerminal(&w.base); err != nil {
		w.constructorStopped = err
		return err
	}
	return nil
}

type minimapIndicatorProducer struct {
	wrapper *minimapIndicator
	phase   uint8

	material    nap.CurrentPropertyReference
	listCleanup *nap.CurrentPropertyListCleanupError
	stopped     error
	running     bool
	returned    bool
}

func (w *minimapIndicator) produce() error {
	if w == nil || !w.constructed || w.constructorStopped != nil {
		return errors.New("minimap geometry producer has no returned wrapper constructor")
	}
	if w.producer == nil {
		if w.base.destroyed || w.base.closeCall != nil {
			return errors.New("minimap geometry producer has no live wrapper")
		}
		w.producer = &minimapIndicatorProducer{wrapper: w}
	}
	return w.producer.run()
}

func (c *minimapIndicatorProducer) stop(err error) error {
	c.stopped = fmt.Errorf("minimap geometry producer phase%d: %w", c.phase, err)
	return c.stopped
}

func (w *minimapIndicator) geometry() (*nap.CurrentTree, int, error) {
	if !w.geometryKnown {
		return nil, -1, errors.New("minimap indicator +17C is unknown")
	}
	return w.geometry17C.Resolve()
}

func (c *minimapIndicatorProducer) run() error {
	if c.stopped != nil {
		return c.stopped
	}
	if c.returned {
		return nil
	}
	if c.running {
		return errors.New("minimap geometry producer is already executing")
	}
	c.running = true
	defer func() { c.running = false }()
	w := c.wrapper
	for {
		switch c.phase {
		case 0:
			tree, _, err := w.base.av.Resolve()
			if err != nil {
				return c.stop(err)
			}
			var object int
			switch w.kind {
			case minimapIndicatorLines:
				positions := make([]nap.NIFVec3, 12)
				colors := make([]nap.NIFVec4, 12)
				connections := make([]byte, 12)
				for i := range colors {
					colors[i] = nap.NIFVec4{X: 1, Y: 1, Z: 1, W: 1}
					connections[i] = byte(1 - i%2)
				}

				object, err = tree.NewLines(12, positions, colors, nil, 0, 0, connections)
			case minimapIndicatorShape:
				positions := make([]nap.NIFVec3, 4)
				colors := make([]nap.NIFVec4, 4)
				for i := range colors {
					colors[i] = nap.NIFVec4{X: 1, Y: 1, Z: 1, W: 1}
				}
				object, err = tree.NewGeometry(nap.RestShape{
					Coordinates: nap.ShapeModelLocal,
					Data: nap.NIFTriShapeDataRaw{
						NIFGeometryDataRaw: nap.NIFGeometryDataRaw{
							VertexCount: 4, Vertices: positions, VertexColors: colors,
						},
						TriangleCount: 2, TriangleIndices: []uint16{0, 1, 2, 0, 2, 3},
					},
				})
			default:
				return c.stop(errors.New("unqualified minimap geometry class"))
			}
			if err != nil {
				return c.stop(err)
			}
			ref, err := tree.AVReference(object)
			if err != nil {
				return c.stop(err)
			}
			w.geometry17C = ref
		case 1:
			var err error
			c.material, err = w.base.process.issuer.NewCurrentProperty("NiMaterialProperty")
			if err != nil {
				return c.stop(err)
			}

			for i := 0; i < 5; i++ {
				if err := c.material.AdvanceMaterialRevision(); err != nil {
					return c.stop(err)
				}
			}
			material, err := c.material.Material()
			if err != nil {
				return c.stop(err)
			}
			rgb := nap.NIFVec3{}
			if w.kind == minimapIndicatorLines {
				rgb = nap.NIFVec3{X: 1, Y: 1, Z: 1}
			}
			material.Ambient = rgb
			material.Diffuse = rgb
			material.Specular = rgb
			material.Emissive = rgb
			material.Alpha = 1
		case 2:
			if c.listCleanup != nil {

				if err := c.listCleanup.FinishCleanup(); err != nil {
					return err
				}
				c.listCleanup = nil
			} else {
				tree, object, err := w.geometry()
				if err != nil {
					return c.stop(err)
				}
				if err := tree.AttachPropertyReference(object, c.material); err != nil {
					if errors.As(err, &c.listCleanup) {
						return err
					}
					return c.stop(err)
				}
			}
		case 3:
			tree, object, err := w.geometry()
			if err != nil {
				return c.stop(err)
			}
			if err := tree.PrepareUnitProperties(object); err != nil {

				return c.stop(err)
			}
		case 4:
			if err := w.geometry17C.Update(0, true); err != nil {
				return c.stop(err)
			}
		case 5:
			tree, object, err := w.geometry()
			if err != nil {
				return c.stop(err)
			}
			wrapperTree, wrapperID, err := w.base.av.Resolve()
			if err != nil {
				return c.stop(err)
			}
			if wrapperTree != tree {
				return c.stop(errors.New("minimap v78 operands have different trees"))
			}
			if err := tree.Attach(wrapperID, object, false); err != nil {
				return c.stop(err)
			}
		case 6:
			if err := storeFFontCompanionPosition(w.base.av, [3]float32{0, 0, -10}); err != nil {
				return c.stop(err)
			}
		case 7:
			tree, object, err := w.base.av.Resolve()
			if err != nil {
				return c.stop(err)
			}
			if err := tree.PrepareUnitProperties(object); err != nil {
				return c.stop(err)
			}
		case 8:
			if err := w.base.av.Update(0, true); err != nil {
				return c.stop(err)
			}
		case 9:
			c.returned = true
			return nil
		default:
			return c.stop(errors.New("unknown minimap producer phase"))
		}
		c.phase++
	}
}
