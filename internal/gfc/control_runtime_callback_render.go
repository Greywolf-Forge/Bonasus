package gfc

import "errors"

func (r *controlRuntimeCallbackRun) precopy() (bool, error) {
	executed, callErr := r.endpoint.RuntimeBegin40(0, 0)
	r.e3cOwed = executed
	if !executed {
		callErr = errors.Join(callErr, errControlRuntimeCallback)
	}
	live, err := r.after(callErr)
	if err != nil || !live {
		return false, err
	}
	r.t1Live, callErr = constructControlRuntimeCallbackState(r.state(0x08))
	if !r.t1Live {
		callErr = errors.Join(callErr, errControlRuntimeCallbackState)
	}
	live, err = r.after(callErr)
	if err != nil || !live {
		return false, err
	}
	if err := initializeControlRuntimeCallbackStateFields(r.state(0x08)); err != nil {
		return false, err
	}
	callErr = r.renderSurface.RuntimeApplyState64(3, r.state(0x08))
	callErr = errors.Join(callErr, r.consumeT1())
	live, err = r.after(callErr)
	if err != nil || !live {
		return false, err
	}

	point2 := controlRuntimeCallbackPointView{r.frame, 0x58}
	x, err := point2.ReadRuntimePointX()
	if err != nil {
		return false, err
	}
	clipped, err := (controlRuntimeCallbackRectView{r.frame, 0x60}).ReadRuntimeBounds()
	if err != nil {
		return false, err
	}
	left, right := clipped.Left+x, clipped.Right+x
	y, err := point2.ReadRuntimePointY()
	if err != nil {
		return false, err
	}
	err = storeControlRuntimeCallbackWords(r.frame, [2]int32{0x40, left}, [2]int32{-0x38, right})
	if err != nil {
		return false, err
	}
	spill, err := r.frame.readRaw32(-0x38)
	if err != nil {
		return false, err
	}
	err = storeControlRuntimeCallbackWords(r.frame, [2]int32{0x48, int32(spill)},
		[2]int32{0x4c, clipped.Bottom + y}, [2]int32{0x44, clipped.Top + y})
	if err != nil {
		return false, err
	}
	translated := controlRuntimeCallbackRectView{r.frame, 0x40}
	callErr = r.renderSurface.RuntimeBlit108(clipped.Left, clipped.Top, r.endpoint, 0, &translated)
	callErr = errors.Join(callErr, r.consumeEnd3C())
	return r.after(callErr)
}

func (r *controlRuntimeCallbackRun) regions() (bool, error) {

	_, callErr := r.endpoint.RuntimePoint84(controlRuntimeCallbackPointView{r.frame, 0x48})
	live, err := r.after(callErr)
	if err != nil || !live {
		return false, err
	}
	source, callErr := r.endpoint.RuntimeRegion74()
	live, err = r.after(callErr)
	if err != nil || !live {
		return false, err
	}
	main, err := r.frame.constructRegionCopy(-0x4c, r.host, source)
	if err != nil {
		return false, err
	}
	secondary, err := r.host.RuntimeSecondaryState(r.self)
	if err != nil {
		return false, err
	}
	if secondary == nil {
		return false, errControlRuntimeCallback
	}
	work, err := r.frame.constructRegionCopy(0x24, r.host, &secondary.region1C)
	if err != nil {
		return false, err
	}
	point3 := controlRuntimeCallbackPointView{r.frame, 0x48}
	y, err := point3.ReadRuntimePointY()
	if err != nil {
		return false, err
	}
	x, err := point3.ReadRuntimePointX()
	if err != nil {
		return false, err
	}
	if err := r.frame.storeRegionReference(0x5c, 0x24); err != nil {
		return false, err
	}
	work.offset(x, y)
	word, err := r.frame.readWord(0x5c)
	if err != nil {
		return false, err
	}
	workArgument, err := word.regionReference()
	if err != nil {
		return false, err
	}
	shift, err := r.frame.constructRegionCopy(-0x68, r.host, workArgument)
	if err != nil {
		return false, err
	}
	if err := r.frame.disposeRegion(0x24, r.host); err != nil {
		return false, err
	}
	main.subtractRegion(r.host, shift)
	if err := r.frame.disposeRegion(-0x68, r.host); err != nil {
		return false, err
	}
	callErr = r.endpoint.RuntimeSubmitRegion78(main, 0)

	callErr = errors.Join(callErr, r.frame.disposeRegion(-0x4c, r.host))
	return r.after(callErr)
}

func (r *controlRuntimeCallbackRun) render() (bool, error) {
	var callErr error
	r.t2Live, callErr = constructControlRuntimeCallbackState(r.state(-0x30))
	if !r.t2Live {
		callErr = errors.Join(callErr, errControlRuntimeCallbackState)
	}
	live, err := r.after(callErr)
	if err != nil || !live {
		return false, err
	}
	if err := initializeControlRuntimeCallbackStateFields(r.state(-0x30)); err != nil {
		return false, err
	}
	saved, callErr := r.endpoint.RuntimeSave68(3)
	switch {
	case saved.Executed && saved.Returned:

		storeErr := r.frame.storeRaw32(0x5c, saved.EAX)
		callErr = errors.Join(callErr, storeErr)
		r.e6cOwed = storeErr == nil
	case !saved.Executed && !saved.Returned:
		callErr = errors.Join(callErr, errControlRuntimeCallback)
	default:

		callErr = errors.Join(callErr, errControlRuntimeCallback)
	}
	live, err = r.after(callErr)
	if err != nil || !live {
		return false, err
	}
	callErr = r.host.RuntimeControlState25C(r.self, 0, r.state(-0x30))
	live, err = r.after(callErr)
	if err != nil || !live {
		return false, err
	}
	callErr = r.endpoint.RuntimeApplyState64(3, r.state(-0x30))
	live, err = r.after(callErr)
	if err != nil || !live {
		return false, err
	}
	y, err := r.frame.readRaw32(0x64)
	if err != nil {
		return false, err
	}
	x, err := r.frame.readRaw32(0x60)
	if err != nil {
		return false, err
	}
	callErr = r.endpoint.RuntimeBlit108(int32(x), int32(y), r.renderSurface, 0, nil)

	return r.after(callErr)
}
