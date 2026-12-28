package gfc

func storeControlRuntimeCallbackWords(frame *controlRuntimeCallbackFrame, words ...[2]int32) error {
	for _, word := range words {
		if err := frame.storeRaw32(word[0], uint32(word[1])); err != nil {
			return err
		}
	}
	return nil
}

func (r *controlRuntimeCallbackRun) clip() (visible, completed bool, err error) {
	source, callErr := r.endpoint.RuntimeRegion74()
	live, err := r.after(callErr)
	if err != nil || !live {
		return false, false, err
	}
	if source == nil {
		return false, false, errControlRuntimeCallback
	}

	right, bottom := source.box[0].right-1, source.box[0].bottom-1
	err = storeControlRuntimeCallbackWords(r.frame,
		[2]int32{0x50, source.box[0].left}, [2]int32{0x54, source.box[0].top})
	if err != nil {
		return false, false, err
	}
	point, callErr := r.endpoint.RuntimePoint84(controlRuntimeCallbackPointView{r.frame, 0x48})
	live, err = r.after(callErr)
	if err != nil || !live {
		return false, false, err
	}
	if point == nil {
		return false, false, errControlRuntimeCallback
	}
	x, err := point.ReadRuntimePointX()
	if err != nil {
		return false, false, err
	}
	y, err := point.ReadRuntimePointY()
	if err != nil {
		return false, false, err
	}
	leftWord, err := r.frame.readRaw32(0x50)
	if err != nil {
		return false, false, err
	}
	topWord, err := r.frame.readRaw32(0x54)
	if err != nil {
		return false, false, err
	}
	left, top := int32(leftWord)-x, int32(topWord)-y
	right, bottom = right-x, bottom-y
	err = storeControlRuntimeCallbackWords(r.frame, [2]int32{0x64, top}, [2]int32{0x68, right})
	if err != nil {
		return false, false, err
	}
	dimensions, err := r.host.ReadControlRect(r.self)
	if err != nil {
		return false, false, err
	}
	maxX, maxY := dimensions.Width-1, dimensions.Height-1
	if bottom < 0 || maxY < top || maxX < left || right < 0 {
		err = storeControlRuntimeCallbackWords(r.frame, [2]int32{0x60, 0}, [2]int32{0x64, 0}, [2]int32{0x68, -1}, [2]int32{0x6c, -1})
	} else {
		left, top = max(left, 0), max(top, 0)
		right, bottom = min(right, maxX), min(bottom, maxY)
		err = storeControlRuntimeCallbackWords(r.frame, [2]int32{0x64, top}, [2]int32{0x60, left}, [2]int32{0x68, right}, [2]int32{0x6c, bottom})
	}
	if err != nil {
		return false, false, err
	}

	ctx, err := r.host.RuntimeContext(r.self)
	if err != nil {
		return false, false, err
	}
	if ctx == nil {
		return false, false, errControlRuntimeContext
	}
	clipped, err := (controlRuntimeCallbackRectView{r.frame, 0x60}).ReadRuntimeBounds()
	if err != nil {
		return false, false, err
	}
	if ctx.region10 != nil {
		box := ctx.region10.box[0]
		clipRight, clipBottom := box.right-1, box.bottom-1
		if clipped.Bottom < box.top || clipBottom < clipped.Top || clipRight < clipped.Left || clipped.Right < box.left {
			return false, true, nil
		}
		clipped.Left, clipped.Top = max(clipped.Left, box.left), max(clipped.Top, box.top)
		clipped.Right, clipped.Bottom = min(clipped.Right, clipRight), min(clipped.Bottom, clipBottom)
		err = storeControlRuntimeCallbackWords(r.frame,
			[2]int32{0x60, clipped.Left}, [2]int32{0x64, clipped.Top}, [2]int32{0x68, clipped.Right}, [2]int32{0x6c, clipped.Bottom})
		if err != nil {
			return false, false, err
		}
	}
	return clipped.Left <= clipped.Right && clipped.Top <= clipped.Bottom, true, nil
}
