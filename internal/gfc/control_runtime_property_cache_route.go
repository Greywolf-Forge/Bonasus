package gfc

import "errors"

type controlRuntimePropertyCacheControl interface {
	controlRuntimeControlProperty
	controlRuntimePropertyFields
	RuntimePropertyManager20() (controlRuntimePropertyCacheManager, error)
}
type controlRuntimePropertyCacheManager interface {
	RuntimePropertyCacheF4() (*controlRuntimePropertyCache, error)
}

type controlRuntimePropertyCacheRouteHost interface {
	controlRuntimePropertyChainHost
	controlRuntimePropertyTypeSizeHost
	RuntimeControlThemeNamespaceWORD() (uint16, error)

	RuntimePropertyAnchorDWORD(controlRuntimePropertyFields) (uint32, error)

	BorrowRuntimePropertyOutput(output any, size uint32) ([]byte, error)

	BorrowRuntimePropertyCacheScratch16() (controlRuntimePropertyCacheValue, error)
}

func queryControlRuntimePropertyCacheRoute(host controlRuntimePropertyCacheRouteHost, self ActivityRef, receiver controlRuntimeControlProperty, style, property uint32, context, output any) (result controlRuntimePropertyCallResult, err error) {
	if host == nil || receiver == nil || output == nil {
		return result, errControlRuntimePropertyCache
	}
	owner := controlRuntimePropertyChainRun{host: host, self: self}
	defer func() {
		live, after := owner.after(err)
		err = after
		result.Completed = result.Completed && live && err == nil
	}()
	live, err := owner.after(nil)
	if err != nil || !live {
		return result, err
	}
	p, ok := receiver.(controlRuntimePropertyCacheControl)
	if !ok {
		return result, errControlRuntimePropertyCache
	}
	manager, err := p.RuntimePropertyManager20()
	if err != nil {
		return result, err
	}
	if manager != nil {
		var anchor controlRuntimePropertyFields = p
		provider, e := p.RuntimePropertyProvider18()
		if e != nil {
			return result, e
		}
		if provider == nil {
			provider, e = p.RuntimePropertyProvider14()
			if e != nil {
				return result, e
			}
			if provider == nil {
				anchor, e = p.RuntimePropertyInherited1C()
				if e != nil {
					return result, e
				}
			}
		}
		cache, e := manager.RuntimePropertyCacheF4()
		if e != nil {
			return result, e
		}
		if !cache.valid() {
			return result, errControlRuntimePropertyCache
		}
		var address uint32
		if anchor != nil {
			address, e = host.RuntimePropertyAnchorDWORD(anchor)
			if e != nil {
				return result, e
			}
			if address == 0 {
				return result, errControlRuntimePropertyCache
			}
		}
		key := makeControlRuntimePropertyCacheKey(uint16(style), uint16(property), address)
		position, found, e := cache.lookup(key)
		if e != nil {
			return result, e
		}
		if found {
			accepted, e := cache.copyHit(position, func(size uint32) ([]byte, error) {
				return host.BorrowRuntimePropertyOutput(output, size)
			})
			var al uint8
			if accepted {
				al = 1
			}
			return controlRuntimePropertyCallResult{AL: al, Completed: e == nil}, e
		}
		namespace, e := host.RuntimeControlThemeNamespaceWORD()
		if e != nil {
			return result, e
		}
		member, callErr := queryControlRuntimePropertyNamespace(host, uint16(property), namespace)
		live, e = owner.after(callErr)
		if e != nil || !live {
			return result, e
		}
		if member != 0 {

			cache, e = manager.RuntimePropertyCacheF4()
			if e != nil {
				return result, e
			}
			if !cache.valid() {
				return result, errControlRuntimePropertyCache
			}
			return fillControlRuntimePropertyCache(host, self, cache, key, anchor, context, output)
		}
	}

	namespace, err := host.RuntimeControlThemeNamespaceWORD()
	if err != nil {
		return result, err
	}
	member, callErr := queryControlRuntimePropertyNamespace(host, uint16(property), namespace)
	live, err = owner.after(callErr)
	if err != nil || !live {
		return result, err
	}
	if member != 0 {
		chain, e := queryControlRuntimePropertyChain(host, self, p, style, property, context, output)
		var al uint8
		if chain.Accepted {
			al = 1
		}
		return controlRuntimePropertyCallResult{AL: al, Completed: chain.Completed}, e
	}
	table, err := p.RuntimePropertyVtable()
	if err != nil {
		return result, err
	}
	if table == nil {
		return result, errControlRuntimePropertyCache
	}
	return table.CallRuntimePropertyEC(p, style, property, context, output)
}

func finishControlRuntimePropertyCacheCall(host controlRuntimePropertyChainHost, self ActivityRef, result controlRuntimePropertyCallResult, err error) (controlRuntimePropertyCallResult, error) {
	live, after := host.Current(self)
	err = errors.Join(err, after)
	result.Completed = result.Completed && live && err == nil
	return result, err
}
