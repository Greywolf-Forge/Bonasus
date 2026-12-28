package gfc

import "errors"

var errControlRuntimePropertyChain = errors.New("Control property chain requires actual borrowed provider fields, output and virtual calls")

type controlRuntimePropertyFields interface {
	RuntimePropertyProvider18() (controlRuntimePropertyProvider, error)
	RuntimePropertyProvider14() (controlRuntimePropertyProvider, error)
	RuntimePropertyInherited1C() (controlRuntimePropertyFields, error)
}

type controlRuntimePropertyProvider interface {
	QueryRuntimeProperty18(property uint32, context, output any) (uint8, error)
}

type controlRuntimePropertyNamespace interface {
	QueryRuntimePropertyInterface8(token, zero uint32) (controlRuntimePropertyProvider, error)
}

type controlRuntimePropertyNamespaceOutput struct {
	Namespace controlRuntimePropertyNamespace
}

type controlRuntimePropertyChainHost interface {
	Current(ActivityRef) (bool, error)
	controlRuntimePropertyInterfaceSource
}

type controlRuntimePropertyChainResult struct {
	Accepted  bool
	Completed bool
}

type controlRuntimePropertyChainRun struct {
	host            controlRuntimePropertyChainHost
	self            ActivityRef
	style, property uint32
	context, output any
	namespace       controlRuntimePropertyNamespaceOutput
	iid             [4]byte
}

func (r *controlRuntimePropertyChainRun) after(callErr error) (bool, error) {
	live, err := r.host.Current(r.self)
	err = errors.Join(callErr, err)
	return live && err == nil, err
}

func (r *controlRuntimePropertyChainRun) attempt(read func() (controlRuntimePropertyProvider, error)) (accepted, completed bool, err error) {
	provider, err := read()
	if err != nil {
		return false, false, err
	}
	if provider == nil {
		return false, true, nil
	}
	al, err := provider.QueryRuntimeProperty18(r.property, r.context, r.output)
	live, err := r.after(err)
	if err != nil || !live {
		return false, false, err
	}
	if al != 0 {
		return true, true, nil
	}
	provider, err = read()
	if err != nil {
		return false, false, err
	}
	if provider == nil {
		return false, false, errControlRuntimePropertyChain
	}
	r.namespace.Namespace = nil
	_, err = provider.QueryRuntimeProperty18(r.style, provider, &r.namespace)
	live, err = r.after(err)
	if err != nil || !live {
		return false, false, err
	}
	namespace := r.namespace.Namespace
	token, err := queryControlRuntimePropertyInterface(r.host, &r.iid)
	live, err = r.after(err)
	if err != nil || !live {
		return false, false, err
	}
	if namespace == nil {
		return false, true, nil
	}
	provider, err = namespace.QueryRuntimePropertyInterface8(token, 0)
	live, err = r.after(err)
	if err != nil || !live {
		return false, false, err
	}
	if provider == nil {
		return false, true, nil
	}
	al, err = provider.QueryRuntimeProperty18(r.property, r.context, r.output)
	live, err = r.after(err)
	if err != nil || !live {
		return false, false, err
	}
	return al != 0, true, nil
}

func queryControlRuntimePropertyChain(host controlRuntimePropertyChainHost, self ActivityRef, initial controlRuntimePropertyFields, style, property uint32, context, output any) (result controlRuntimePropertyChainResult, err error) {
	if host == nil || initial == nil || output == nil {
		return result, errControlRuntimePropertyChain
	}
	defer func() {
		live, after := host.Current(self)
		err = errors.Join(err, after)
		result.Completed = result.Completed && live && err == nil
	}()
	live, err := host.Current(self)
	if err != nil || !live {
		return result, err
	}
	r := controlRuntimePropertyChainRun{host: host, self: self, style: style, property: property, context: context, output: output}
	accepted, completed, err := r.attempt(initial.RuntimePropertyProvider18)
	if err != nil || !completed {
		return result, err
	}
	if accepted {
		return controlRuntimePropertyChainResult{Accepted: true, Completed: true}, nil
	}
	for p := initial; p != nil; {
		accepted, completed, err = r.attempt(p.RuntimePropertyProvider14)
		if err != nil || !completed {
			return result, err
		}
		if accepted {
			return controlRuntimePropertyChainResult{Accepted: true, Completed: true}, nil
		}
		p, err = p.RuntimePropertyInherited1C()
		if err != nil {
			return result, err
		}
	}
	return controlRuntimePropertyChainResult{Completed: true}, nil
}
