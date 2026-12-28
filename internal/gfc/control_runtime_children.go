package gfc

import "errors"

var errControlRuntimeChildren = errors.New("runtime child walk requires held physical list, context, region and endpoint views")

type controlRuntimeChildList interface {
	RuntimeChildrenBegin() (controlRuntimeChildArray, error)
	RuntimeChildrenEndDistance(capturedBegin controlRuntimeChildArray) (uint32, error)
}
type controlRuntimeChildArray interface {
	ReadRuntimeChild(index uint32) (ControlFocusTarget, error)
}

func countControlRuntimeChildren(list controlRuntimeChildList) (uint32, error) {
	if list == nil {
		return 0, errControlRuntimeChildren
	}
	begin, err := list.RuntimeChildrenBegin()
	if err != nil || begin == nil {
		return 0, err
	}
	distance, err := list.RuntimeChildrenEndDistance(begin)
	if err != nil {
		return 0, err
	}
	return uint32(int32(distance) >> 2), nil
}

type controlRuntimeRegionObjectStorage interface {
	AllocateRuntimeRegion1C() *controlRegion
	FreeRuntimeRegion1C(*controlRegion)
}

type controlRuntimeRegionEndpoint interface {
	ControlRuntimeEndpoint
	RuntimeTokenRegionB0(token uint32, region *controlRegion) error
}

type controlRuntimeChildrenEndpoint interface {
	ControlRuntimeEndpoint
	controlRuntimeTokenEndpoint
	RuntimeTokenCC(token uint32) error
	RuntimeTokenC0(token uint32) error
	RuntimeCommitC8() error
}

type controlRuntimeChildRegionHost interface {
	controlRuntimeTokenSetupHost
	controlRuntimeRegionObjectStorage
	controlRectVectorStorage
	controlRegionBitmapStorage
	RuntimeChildren(ActivityRef) (controlRuntimeChildList, error)
	RuntimeChildViewport(ActivityRef) (ControlBounds, error)
	OwnContextProperty(ActivityRef) (ControlContextProperty, error)
}

type controlRuntimeChildRun struct {
	host controlRuntimeChildRegionHost
	self ActivityRef
}

func (r controlRuntimeChildRun) after(ref ActivityRef, callErr error) (bool, error) {
	return (controlContextRun{host: r.host, self: r.self}).after(ref, callErr)
}
func (r controlRuntimeChildRun) context(ref ActivityRef) (*controlRuntimeContext, error) {
	c, err := r.host.RuntimeContext(ref)
	if err != nil {
		return nil, err
	}
	if c == nil {
		return nil, errControlRuntimeContext
	}
	return c, nil
}
func (r controlRuntimeChildRun) child(index uint32) (ActivityRef, error) {
	list, err := r.host.RuntimeChildren(r.self)
	if err != nil {
		return ActivityRef{}, err
	}
	if list == nil {
		return ActivityRef{}, errControlRuntimeChildren
	}
	begin, err := list.RuntimeChildrenBegin()
	if err != nil {
		return ActivityRef{}, err
	}
	if begin == nil {
		return ActivityRef{}, errControlRuntimeChildren
	}
	child, err := begin.ReadRuntimeChild(index)
	if err != nil {
		return ActivityRef{}, err
	}
	if !child.Present {
		return ActivityRef{}, errControlRuntimeChildren
	}
	return child.Ref, nil
}
func (r controlRuntimeChildRun) allocateRegion() *controlRegion {
	region := r.host.AllocateRuntimeRegion1C()
	if region == nil {
		panic(errControlRuntimeChildren)
	}
	return region
}
func (r controlRuntimeChildRun) destroyRegion(region *controlRegion) {
	if region != nil {
		region.disposeStorage(r.host)
		r.host.FreeRuntimeRegion1C(region)
	}
}

func runtimeChildrenPresenceWord(list controlRuntimeChildList) uint32 {
	if list != nil {
		return 1
	}
	return 0
}
