//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"
	"fmt"

	"bonasusx5/internal/cvrandom"
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/graphicscrt"
	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/nap"
)

type cityPreparationInputs struct {
	fields     *plotGraphicsProcessFields
	stream     *graphicscrt.Stream
	coordinate func(uint8) (int32, error)
	detail     func(string) (float32, error)
	plotSize   func() (float32, error)
	cuts       func([2]float32, float32, uint32, *[]*lsystem.Circle) error
	visible    func() ([]int32, int32, error)
	label      func(int32) (string, error)
	attributes lsystem.CityAttributeSource
	visibility func(int32) (float32, error)
	unbound    func(int32) error
	plotPoint  func() ([2]float32, error)
	ground     func([2]float32) (float32, float32, error)
	model      func() (*entityModelMetadata, error)
}

func (c *cityLSystemRuntime) prepareLayout(in cityPreparationInputs) (err error) {
	if c == nil {
		return errors.New("City layout preparation lacks its retained owner")
	}
	if c.failure != nil {
		return c.failure
	}
	if !c.ready || c.library == nil || c.instances == nil || c.terminalStarted || c.baseClearEntered {
		return c.fail(errors.New("City layout preparation outside its live LSystem"))
	}
	defer func() {
		if err != nil {
			err = c.fail(err)
		}
	}()
	if err := c.instances.ClearInstances(); err != nil {
		return err
	}
	layout := lsystem.CityLayout{Definition: c.library.definition, Draw: c.random.Draw}
	if _, err := layout.NewRoot(c.instances); err != nil {
		return err
	}
	if err := c.seedPreparation(in); err != nil {
		return err
	}

	if in.detail == nil {
		return errors.New("City layout reached unavailable NODE_WATERINESS")
	}
	value, err := in.detail("CITY_LAYOUT_NODE_WATERINESS")
	if err != nil {
		return err
	}
	c.nodeWateriness = value
	value, err = in.detail("CITY_LAYOUT_PRODUCTION_WATERINESS")
	if err != nil {
		return err
	}
	c.productionWateriness = value

	if err := c.prepareRegion(cityRegionInputs{
		precision: c.library.definition.Geometry.Precision,
		plotSize:  in.plotSize,
		cuts:      in.cuts,
		swell:     func() (float32, error) { return in.detail("CITY_LAYOUT_REGIONQUERY_SWELL") },
	}); err != nil {
		return err
	}

	c.members.flag = 0
	if in.visible == nil {
		return errors.New("City layout reached unavailable visible-building SDK call")
	}
	ids, genericCount, err := in.visible()
	if err != nil {
		return err
	}
	goals, err := c.library.definition.SelectCityGoalsFrom(ids, in.label, in.attributes, in.visibility, in.unbound)
	if err != nil {
		return err
	}
	if err := c.prepareGoals(goals.Goals, genericCount); err != nil {
		return err
	}
	return c.prepareLayoutPoseAndCut(in)
}

func (c *cityLSystemRuntime) seedPreparation(in cityPreparationInputs) error {
	if in.fields == nil {
		return errors.New("City layout lacks its actual process fields")
	}
	if in.fields.cityLayoutDebug != 0 && c.generationCount == 0 {
		if in.stream == nil {
			return errors.New("City layout lacks its actual graphics CRT")
		}
		cursor, known := in.stream.Begin()
		if !known {
			return &nap.UnsupportedCurrent{Operation: "City debug layout reached an unobserved graphics CRT state"}
		}
		word := cursor.Draw()
		if !cursor.Commit() {
			return errors.New("City layout lost its borrowed graphics CRT position")
		}
		c.random = cvrandom.Random(word)
		return nil
	}
	if in.coordinate == nil {
		return errors.New("City layout reached unavailable SDK coordinates")
	}
	y, err := in.coordinate(0)
	if err != nil {
		return err
	}
	x, err := in.coordinate(1)
	if err != nil {
		return err
	}
	if in.stream == nil {
		return errors.New("City layout lacks its actual graphics CRT")
	}
	c.random = cvrandom.Random(uint32(in.stream.First(graphicscrt.Coordinate(int(x), int(y)))) % 32767)
	return nil
}

func (h *services) cityDetailFirst(p gamecore.Provider, key string) (float32, error) {
	fader, err := h.detailFader(p, key)
	if err != nil {
		return 0, err
	}
	keys, err := fader.keysNow()
	if err != nil {
		return 0, err
	}
	return keys[0].Value, nil
}

func (h *services) warnCityUnbound(id int32) error {
	if h.trace == nil {
		return &nap.UnsupportedCurrent{Operation: "City unbound-building diagnostic has no reached LSystem.log sink"}
	}
	return h.emitSDKMessage("LSystem.log", fmt.Sprintf("Warning: building %d is not associated with a CvCityLSystem node; it will not be visible!", id), false)
}

func (h *services) prepareCityLSystemLayout(p gamecore.Provider, b *entityBinding, c *cityLSystemRuntime) error {
	if h == nil || b == nil || c == nil || b.Kind != CityEntity || b.sdk == 0 ||
		c.sdkCity != b.sdk || h.entities.byHolder[h.entities.bySDK[b.sdk]] != b {
		return errors.New("City preparation outside its actual SDK binding")
	}
	return c.prepareLayout(cityPreparationInputs{
		fields: h.plotGraphicsProcess, stream: &h.graphicsCRT,
		coordinate: func(axis uint8) (int32, error) { return h.cityCoordinateNow(p, c.sdkCity, axis) },
		detail:     func(key string) (float32, error) { return h.cityDetailFirst(p, key) },
		plotSize:   func() (float32, error) { return h.cityPlotSizeNow(p) },
		cuts:       h.queryEntityModelCuts,
		visible:    func() ([]int32, int32, error) { return h.cityVisibleBuildingsNow(p, c.sdkCity) },
		label:      func(id int32) (string, error) { return h.cityBuildingLabelNow(p, c.sdkCity, id) },
		attributes: h.cityAttributeSource(p, c.sdkCity),
		visibility: func(id int32) (float32, error) { return h.cityVisibilityNow(p, c.sdkCity, id) },
		unbound:    h.warnCityUnbound,
		plotPoint:  func() ([2]float32, error) { return h.cityPlotPoint(p, c.sdkCity) },
		ground:     h.cityGroundHeights,
		model: func() (*entityModelMetadata, error) {
			current := h.entities.byHolder[h.entities.bySDK[c.sdkCity]]
			if current != b || current == nil {
				return nil, errors.New("City preparation lost its actual common model")
			}
			return &current.entityModelMetadata, nil
		},
	})
}
