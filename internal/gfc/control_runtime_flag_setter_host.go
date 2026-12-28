package gfc

import "errors"

var errControlRuntimeFlagSetter = errors.New("Control flag setter requires the held physical words and actual current-vtable calls")

type controlRuntimeFlagFields interface {
	ReadRuntimeFlagWords() (requested, effective ControlFlagWords, err error)
	StoreRuntimeRequestedPrimary(uint32)
	StoreRuntimeRequestedSecondary(uint32)
	StoreRuntimeEffectivePrimary(uint32)
	StoreRuntimeEffectiveSecondary(uint32)
}

type controlRuntimeReattachProperty interface {
	RuntimeDetachControl44(ActivityRef) (executed bool, err error)
	RuntimeAttachControl3C(ActivityRef) (completed bool, err error)
}

type controlRuntimeFlagParentProperty interface {
	RuntimeControlFlag4Changed84(bit4 bool, self ActivityRef) (completed bool, err error)
}

type controlRuntimeFlagSetterHost interface {
	controlRuntimeSecondaryFollowHost
	ControlFlagNegotiationHost
	ControlPendingProducerHost
	controlFlagBit2Host
	controlSecondaryStateStorage
	RuntimeFlagFields(ActivityRef) (controlRuntimeFlagFields, error)
	FlagInvalidatePropertyWORD() (uint16, error)
	RuntimeSecondaryStateField(ActivityRef) (**controlSecondaryState, error)
	RetainLayoutControl(ActivityRef) (ManagerLayoutControl, error)
	ProbeInvalidationProperty(ActivityRef) (bool, error)
	RuntimeInvalidateZero224(ActivityRef) (completed bool, err error)
}

type controlRuntimeFlagSetterResult struct {
	Published  bool
	Reattached bool
	Completed  bool
}

type controlRuntimeFlagSetterRun struct {
	host   controlRuntimeFlagSetterHost
	self   ActivityRef
	fields controlRuntimeFlagFields
}

func (r controlRuntimeFlagSetterRun) after(ref ActivityRef, callErr error) (bool, error) {
	return (controlContextRun{host: r.host, self: r.self}).after(ref, callErr)
}

func controlRequestedFlagsSubset(requested, effective ControlFlagWords) bool {
	return requested.Primary&effective.Primary == requested.Primary &&
		requested.Secondary&effective.Secondary == requested.Secondary
}

func (r controlRuntimeFlagSetterRun) publishOrdinary(requested, next ControlFlagWords) {
	r.fields.StoreRuntimeRequestedSecondary(requested.Secondary)
	r.fields.StoreRuntimeRequestedPrimary(requested.Primary)
	r.fields.StoreRuntimeEffectivePrimary(next.Primary)
	r.fields.StoreRuntimeEffectiveSecondary(next.Secondary)
}

func (r controlRuntimeFlagSetterRun) publishReattach(requested, next ControlFlagWords) {
	r.fields.StoreRuntimeRequestedSecondary(requested.Secondary)
	r.fields.StoreRuntimeEffectivePrimary(next.Primary)
	r.fields.StoreRuntimeRequestedPrimary(requested.Primary)
	r.fields.StoreRuntimeEffectiveSecondary(next.Secondary&0x00ffffff | 0x80000000)
}
