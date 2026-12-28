package gfc

import "errors"

var errControlRuntimeCallback = errors.New("runtime callback requires its actual render endpoint and complete physical call result")

type controlRuntimeWordReturn struct {
	Executed, Returned bool
	EAX                uint32
}

type controlRuntimeRenderEndpoint interface {
	ControlRuntimeEndpoint
	controlRuntimeTokenEndpoint
	RuntimeEnd3C() (uint8, error)
	RuntimeBegin40(zeroA, zeroB uint32) (executed bool, err error)
	RuntimeApplyState64(mode uint32, state controlRuntimeCallbackStateView) error
	RuntimeSave68(mode uint32) (controlRuntimeWordReturn, error)
	RuntimeRestore6C(token, one uint32) error
	RuntimeRegion74() (*controlRegion, error)
	RuntimeSubmitRegion78(region *controlRegion, zero uint32) error
	RuntimePoint84(out controlRuntimeCallbackPointView) (controlRuntimeCallbackPointReader, error)
	RuntimeBlit108(x, y int32, other controlRuntimeRenderEndpoint, zero uint32, rect *controlRuntimeCallbackRectView) error
}

type controlRuntimeCallbackHost interface {
	controlRuntimeSurfaceHost
	ControlRuntimeEndpointHost
	controlRegionStorage
	RuntimeContext(ActivityRef) (*controlRuntimeContext, error)
	RuntimeSecondaryState(ActivityRef) (*controlSecondaryState, error)
	BorrowRuntimeCallbackFrame(ActivityRef) (*controlRuntimeCallbackFrame, error)

	RuntimeControlState25C(ActivityRef, uint32, controlRuntimeCallbackStateView) error
}

type controlRuntimeCallbackRun struct {
	host                             controlRuntimeCallbackHost
	self                             ActivityRef
	endpoint                         controlRuntimeRenderEndpoint
	frame                            *controlRuntimeCallbackFrame
	surface                          controlRuntimeSurface
	renderSurface                    controlRuntimeRenderEndpoint
	t1Live, t2Live, e3cOwed, e6cOwed bool
}

func (r *controlRuntimeCallbackRun) after(callErr error) (bool, error) {
	live, err := r.host.Current(r.self)
	err = errors.Join(callErr, err)
	return live && err == nil, err
}
func (r *controlRuntimeCallbackRun) state(offset int32) controlRuntimeCallbackStateView {
	return controlRuntimeCallbackStateView{r.frame, offset}
}
func (r *controlRuntimeCallbackRun) consumeT1() error {
	if !r.t1Live {
		return nil
	}
	r.t1Live = false
	return disposeControlRuntimeCallbackState(r.state(0x08))
}
func (r *controlRuntimeCallbackRun) consumeT2() error {
	if !r.t2Live {
		return nil
	}
	r.t2Live = false
	return disposeControlRuntimeCallbackState(r.state(-0x30))
}
func (r *controlRuntimeCallbackRun) consumeEnd3C() error {
	if !r.e3cOwed {
		return nil
	}
	r.e3cOwed = false
	_, err := r.endpoint.RuntimeEnd3C()
	return err
}
func (r *controlRuntimeCallbackRun) consumeRestore() error {
	if !r.e6cOwed {
		return nil
	}
	r.e6cOwed = false

	token, err := r.frame.readRaw32(0x5c)
	if err != nil {
		return err
	}
	return r.endpoint.RuntimeRestore6C(token, 1)
}
func (r *controlRuntimeCallbackRun) consumeSurface(readManager bool) error {
	if r.surface == nil {
		return nil
	}
	surface := r.surface
	r.surface = nil
	var err error
	if readManager {
		_, err = r.host.RuntimeControlManager(r.self)
	}

	return errors.Join(err, surface.ReleaseEndpointZero())
}
func (r *controlRuntimeCallbackRun) cleanup() error {
	err := errors.Join(r.consumeT1(), r.consumeEnd3C())
	if r.frame != nil {
		for _, base := range [...]int32{0x24, -0x68, -0x4c} {
			slot, _ := controlRuntimeFrameRegionSlot(base)
			if r.frame.regionAlive[slot] {
				err = errors.Join(err, r.frame.disposeRegion(base, r.host))
			}
		}
	}
	err = errors.Join(err, r.consumeRestore())
	err = errors.Join(err, r.consumeSurface(r.t2Live))
	return errors.Join(err, r.consumeT2())
}
func (r *controlRuntimeCallbackRun) submit(endpoint controlRuntimeTokenEndpoint) (bool, error) {
	ctx, err := r.host.RuntimeContext(r.self)
	if err != nil {
		return false, err
	}

	return r.after(ctx.submitEndpointTokens(endpoint))
}

func executeControlRuntimeCallback(host controlRuntimeCallbackHost, self ActivityRef, endpoint controlRuntimeRenderEndpoint) (completed bool, err error) {
	if host == nil {
		return false, errControlRuntimeCallback
	}
	r := controlRuntimeCallbackRun{host: host, self: self, endpoint: endpoint}
	defer func() {
		err = errors.Join(err, r.cleanup())
		live, after := host.Current(self)
		err = errors.Join(err, after)
		completed = completed && live && err == nil
	}()
	live, err := host.Current(self)
	if err != nil || !live {
		return false, err
	}
	ctx, err := host.RuntimeContext(self)
	if err != nil {
		return false, err
	}
	if ctx == nil {
		return true, nil
	}
	if endpoint == nil {
		return false, errControlRuntimeCallback
	}
	flags, err := host.ReadFocusWords(self)
	if err != nil {
		return false, err
	}
	if flags.Primary&0x01000000 == 0 {
		return r.submit(endpoint)
	}
	r.frame, err = host.BorrowRuntimeCallbackFrame(self)
	if err != nil {
		return false, err
	}
	if r.frame == nil {
		return false, errControlRuntimeCallbackFrame
	}
	visible, complete, err := r.clip()
	if err != nil || !complete {
		return false, err
	}
	if !visible {
		return true, nil
	}

	clipped, err := (controlRuntimeCallbackRectView{r.frame, 0x60}).ReadRuntimeBounds()
	if err != nil {
		return false, err
	}
	manager, err := host.RuntimeControlManager(self)
	if err != nil {
		return false, err
	}
	physicalManager, ok := manager.(controlRuntimeSurfaceManager)
	if !ok || physicalManager == nil {
		return false, errControlRuntimeCallback
	}
	created, err := createControlRuntimeSurfaceZero(host, self, physicalManager,
		-clipped.Left, -clipped.Top, clipped.Right-clipped.Left+1, clipped.Bottom-clipped.Top+1)
	if err != nil || !created.Completed {
		return false, err
	}
	if created.Surface == nil {
		return r.submit(endpoint)
	}
	r.surface = created.Surface
	r.renderSurface, ok = r.surface.(controlRuntimeRenderEndpoint)
	if !ok || r.renderSurface == nil {
		return false, errControlRuntimeCallback
	}
	al, callErr := r.renderSurface.RuntimeEnd3C()
	live, err = r.after(callErr)
	if err != nil || !live {
		return false, err
	}
	if al == 0 {
		releaseErr := r.consumeSurface(false)

		ctx, readErr := host.RuntimeContext(self)
		return false, errors.Join(releaseErr, readErr, ctx.submitEndpointTokens(nil))
	}
	_, callErr = endpoint.RuntimePoint84(controlRuntimeCallbackPointView{r.frame, 0x58})
	live, err = r.after(callErr)
	if err != nil || !live {
		return false, err
	}
	flags, err = host.ReadFocusWords(self)
	if err != nil {
		return false, err
	}
	precopy := flags.Primary&0x04000000 != 0
	if !precopy {
		secondary, e := host.RuntimeSecondaryState(self)
		if e != nil {
			return false, e
		}
		precopy = secondary != nil && secondary.region38.count != 0
	}
	if precopy {
		live, err = r.precopy()
		if err != nil || !live {
			return false, err
		}
	}
	live, err = r.submit(r.renderSurface)
	if err != nil || !live {
		return false, err
	}
	executed, callErr := r.renderSurface.RuntimeBegin40(0, 0)
	if !executed {
		callErr = errors.Join(callErr, errControlRuntimeCallback)
	}
	live, err = r.after(callErr)
	if err != nil || !live {
		return false, err
	}

	secondary, err := host.RuntimeSecondaryState(self)
	if err != nil {
		return false, err
	}
	if secondary != nil {
		live, err = r.regions()
		if err != nil || !live {
			return false, err
		}
	}
	return r.render()
}
