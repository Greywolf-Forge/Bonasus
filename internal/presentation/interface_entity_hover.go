// SPDX-License-Identifier: MIT
package presentation

import "errors"

type InterfaceEntityHover[T comparable] struct {
	known bool
	value T
}

func (o *InterfaceEntityHover[T]) InitializeConstructor() error {
	if o == nil {
		return errors.New("Interface+10C constructor lacks its actual owner")
	}
	if !o.known {
		var zero T
		o.value, o.known = zero, true
	}
	return nil
}

func (o *InterfaceEntityHover[T]) ClearForLoading() error {
	if o == nil {
		return errors.New("Interface+10C loading clear lacks its actual owner")
	}
	var zero T
	o.value, o.known = zero, true
	return nil
}

func (o *InterfaceEntityHover[T]) Current() (T, error) {
	if o == nil || !o.known {
		var zero T
		return zero, errors.New("Interface+10C has not reached its actual initialization")
	}
	return o.value, nil
}

func (o *InterfaceEntityHover[T]) Change(next T) (changed bool, err error) {
	old, err := o.Current()
	if err != nil || old == next {
		return false, err
	}
	o.value = next
	return true, nil
}

func (o *InterfaceEntityHover[T]) ClearIf(entity T) (changed bool, err error) {
	var zero T
	if entity == zero {
		return false, errors.New("Interface+10C terminal clear requires the actual non-NULL Entity")
	}
	old, err := o.Current()
	if err != nil || old != entity {
		return false, err
	}
	o.value = zero
	return true, nil
}
