package gfc

import "errors"

var errControlRuntimePropertyEntry = errors.New("Control property entry requires the same physical P, captured vtable and actual routing callbacks")

type controlRuntimeControlProperty interface {
	RuntimePropertyVtable() (controlRuntimePropertyVtable, error)
	RuntimePropertyStyle88() (uint16, error)
	RuntimePropertyRequestedSecondary38() (uint32, error)
}

type controlRuntimePropertyCallResult struct {
	AL        uint8
	Completed bool
}

type controlRuntimePropertyVtable interface {
	CallRuntimeProperty24(receiver controlRuntimeControlProperty, style, property uint32, context, output any) (controlRuntimePropertyCallResult, error)
	CallRuntimePropertyEC(receiver controlRuntimeControlProperty, style, property uint32, context, output any) (controlRuntimePropertyCallResult, error)
}

type controlRuntimePropertyEntryHost interface {
	Current(ActivityRef) (bool, error)
	RuntimeControlProperty(ActivityRef) (controlRuntimeControlProperty, error)
}

type controlRuntimePropertyContextHost interface {
	controlRuntimePropertyEntryHost
	FocusParentControl(ActivityRef) (ControlFocusTarget, error)
	RuntimeControlThemeNamespaceWORD() (uint16, error)
	RuntimePropertyNamespaceMember(property, namespace uint16) (uint8, error)
	CallRuntimePropertyCacheRoute(receiver controlRuntimeControlProperty, style, property uint32, context, output any) (controlRuntimePropertyCallResult, error)
}

type controlRuntimePropertyEntryRun struct {
	host controlRuntimePropertyEntryHost
	self ActivityRef
}

func (r controlRuntimePropertyEntryRun) after(ref ActivityRef, callErr error) (bool, error) {
	live, err := r.host.Current(r.self)
	if err == nil && live && ref != r.self {
		live, err = r.host.Current(ref)
	}
	err = errors.Join(callErr, err)
	return live && err == nil, err
}

func (r controlRuntimePropertyEntryRun) finish(ref ActivityRef, result controlRuntimePropertyCallResult, callErr error) (controlRuntimePropertyCallResult, error) {
	live, err := r.after(ref, callErr)
	result.Completed = result.Completed && live && err == nil
	return result, err
}

func queryControlRuntimePropertyEntry(host controlRuntimePropertyEntryHost, self ActivityRef, property uint32, context, output any) (result controlRuntimePropertyCallResult, err error) {
	if host == nil || output == nil {
		return result, errControlRuntimePropertyEntry
	}
	r := controlRuntimePropertyEntryRun{host: host, self: self}
	defer func() { result, err = r.finish(self, result, err) }()
	live, err := r.after(self, nil)
	if err != nil || !live {
		return result, err
	}
	p, err := host.RuntimeControlProperty(self)
	if err != nil {
		return result, err
	}
	if p == nil {
		return result, errControlRuntimePropertyEntry
	}
	table, err := p.RuntimePropertyVtable()
	if err != nil {
		return result, err
	}
	if table == nil {
		return result, errControlRuntimePropertyEntry
	}
	style, err := p.RuntimePropertyStyle88()
	if err != nil {
		return result, err
	}
	return table.CallRuntimeProperty24(p, uint32(style), property, context, output)
}

func queryControlRuntimePropertyContext(host controlRuntimePropertyContextHost, self ActivityRef, style, property uint32, context, output any) (result controlRuntimePropertyCallResult, err error) {
	if host == nil || output == nil {
		return result, errControlRuntimePropertyEntry
	}
	r := controlRuntimePropertyEntryRun{host: host, self: self}
	defer func() { result, err = r.finish(self, result, err) }()
	live, err := r.after(self, nil)
	if err != nil || !live {
		return result, err
	}
	p, err := host.RuntimeControlProperty(self)
	if err != nil {
		return result, err
	}
	if p == nil {
		return result, errControlRuntimePropertyEntry
	}
	secondary, err := p.RuntimePropertyRequestedSecondary38()
	if err != nil {
		return result, err
	}
	if secondary&0x40000 == 0 {
		result, err = host.CallRuntimePropertyCacheRoute(p, style, property, context, output)
		return r.finish(self, result, err)
	}
	namespace, err := host.RuntimeControlThemeNamespaceWORD()
	if err != nil {
		return result, err
	}
	member, err := host.RuntimePropertyNamespaceMember(uint16(property), namespace)
	live, err = r.after(self, err)
	if err != nil || !live {
		return result, err
	}
	if member == 0 {
		table, err := p.RuntimePropertyVtable()
		if err != nil {
			return result, err
		}
		if table == nil {
			return result, errControlRuntimePropertyEntry
		}
		result, err = table.CallRuntimePropertyEC(p, style, property, context, output)
		return r.finish(self, result, err)
	}
	current := self
	for {
		parent, callErr := host.FocusParentControl(current)
		live, err = r.after(current, callErr)
		if err != nil || !live {
			return result, err
		}
		if !parent.Present {
			return controlRuntimePropertyCallResult{Completed: true}, nil
		}
		live, err = r.after(parent.Ref, nil)
		if err != nil || !live {
			return result, err
		}
		p, err = host.RuntimeControlProperty(parent.Ref)
		if err != nil {
			return result, err
		}
		if p == nil {
			return result, errControlRuntimePropertyEntry
		}
		secondary, err = p.RuntimePropertyRequestedSecondary38()
		if err != nil {
			return result, err
		}
		if secondary&0x40000 == 0 {
			result, err = host.CallRuntimePropertyCacheRoute(p, style, property, context, output)
			return r.finish(parent.Ref, result, err)
		}
		current = parent.Ref
	}
}
