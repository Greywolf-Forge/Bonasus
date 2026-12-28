package gfc

import "errors"

var errControlRuntimeProvider = errors.New("runtime provider requires its actual physical value and creator")

type controlRuntimeVariantView interface {
	RuntimeVariantTag() (uint8, error)
	RuntimeIndirect04() (controlRuntimeVariantView, error)
	RuntimeDescriptor04() (controlRuntimeDescriptorView, error)
}

type controlRuntimeDescriptorView interface {
	RuntimeCreator10() (controlRuntimeCreatorView, error)
}

type controlRuntimeCreatorView interface {
	CallRuntimeCreatorCdecl(mode, zeroA, zeroB uint32) (controlRuntimeResource, error)
}

type controlRuntimeResource interface {
	RetainRuntimeResource() error
	ReleaseRuntimeResourceZero() error
	CreateRuntimeSurface(controlRuntimeWrapper, uint32, uint32) (controlRuntimeSurface, error)
}

type controlRuntimeWrapper interface {
	InitializeRuntimeWrapper(format uint32, width, height int32) (uint8, error)
	ReleaseRuntimeWrapperZero() error
}

type controlRuntimeSurface interface {
	ControlRuntimeEndpoint
	OffsetRuntimeSurface(x, y int32) error
}

func selectControlRuntimeDescriptor(value controlRuntimeVariantView) (controlRuntimeDescriptorView, error) {
	if value == nil {
		return nil, nil
	}
	tag, err := value.RuntimeVariantTag()
	if err != nil {
		return nil, err
	}
	if tag&0x80 != 0 {
		value, err = value.RuntimeIndirect04()
		if err != nil {
			return nil, err
		}
		if value == nil {
			return nil, errControlRuntimeProvider
		}
	}
	tag, err = value.RuntimeVariantTag()
	if err != nil {
		return nil, err
	}
	if tag&0x7f != 0x18 {
		return nil, nil
	}
	return value.RuntimeDescriptor04()
}

func createControlRuntimeResource(descriptor controlRuntimeDescriptorView) (controlRuntimeResource, error) {
	if descriptor == nil {
		return nil, nil
	}
	creator, err := descriptor.RuntimeCreator10()
	if err != nil || creator == nil {
		return nil, err
	}
	return creator.CallRuntimeCreatorCdecl(2, 0, 0)
}
