// SPDX-License-Identifier: MIT
package nap

import "slices"

type RefusedController struct {
	Source, Type string
	Record       int32
}

func IsRefusal(err error) bool {
	switch value := err.(type) {
	case *UnsupportedCurrent:
		return value != nil
	case interface{ Unwrap() []error }:
		causes := value.Unwrap()
		for _, cause := range causes {
			if !IsRefusal(cause) {
				return false
			}
		}
		return len(causes) != 0
	case interface{ Unwrap() error }:
		return IsRefusal(value.Unwrap())
	}
	return false
}

func (p *EffectIssuer) SetRefusedControllerReport(report func(RefusedController, error)) {
	if report == nil {
		p.refusedController.Store(nil)
		return
	}
	p.refusedController.Store(&report)
}

func (i *CurrentImport) visitController(id int32, visit func() error) error {
	if slices.Contains(i.refusedControllers, id) {
		return nil
	}
	err := visit()
	if err == nil || i.tree == nil || i.tree.effects == nil {
		return err
	}
	report := i.tree.effects.refusedController.Load()
	if report == nil || !IsRefusal(err) {
		return err
	}

	i.refusedControllers = append(slices.Clip(i.refusedControllers), id)
	refused := RefusedController{Record: id}
	if i.rig != nil {
		refused.Source = i.rig.sourcePath
		if records := i.rig.geometry.Walk.Records; id >= 0 && int(id) < len(records) {
			refused.Type = records[id].Type
		}
	}
	(*report)(refused, err)
	return nil
}
