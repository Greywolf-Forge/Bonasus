package gfc

import "errors"

func (r controlRuntimeNotificationRun) count(descriptor uint32) (uint32, error) {
	if descriptor == 0 {
		return 0, errControlRuntimeNotification
	}
	begin, err := r.word(descriptor + 4)
	if err != nil || begin == 0 {
		return 0, err
	}
	end, err := r.word(descriptor + 8)
	if err != nil {
		return 0, err
	}
	return uint32(int32(end-begin) >> 3), nil
}

func (r controlRuntimeNotificationRun) less(left, right uint32) (bool, error) {
	a, err := r.word(left)
	if err != nil {
		return false, err
	}
	b, err := r.word(right)
	if err != nil {
		return false, err
	}
	if a != b {
		return a < b, nil
	}
	a, err = r.word(left + 4)
	if err != nil {
		return false, err
	}
	b, err = r.word(right + 4)
	return a < b, err
}

func (r controlRuntimeNotificationRun) lowerBound(out *uint32, begin, end, candidate uint32) (*uint32, error) {
	if out == nil {
		return nil, errControlRuntimeNotification
	}
	count := int32(end-begin) >> 3
	for count > 0 {
		half := count >> 1
		middle := begin + uint32(half)*8
		less, err := r.less(middle, candidate)
		if err != nil {
			return out, err
		}
		if less {
			begin = middle + 8
			count -= half + 1
		} else {
			count = half
		}
	}
	*out = begin
	return out, nil
}

func (r controlRuntimeNotificationRun) contains(begin, end, candidate uint32) (bool, error) {
	out, err := r.lowerBound(&begin, begin, end, candidate)
	if err != nil {
		return false, err
	}
	if *out == end {
		return false, nil
	}
	less, err := r.less(candidate, *out)
	return !less, err
}

func dispatchControlRuntimeNotification(link controlRuntimeCallbackStateLink, memory controlRuntimeNotificationMemory, mask uint32, second, first *controlRuntimeNotificationTemporary) (err error) {
	if link == nil || memory == nil || second == nil || first == nil {
		return errControlRuntimeNotification
	}
	descriptor := link.CallbackLinkWord28()
	if descriptor == 0 {
		return nil
	}
	r := controlRuntimeNotificationRun{memory}
	var scratch controlRuntimeNotificationScratch
	scratch.initialize()
	defer func() { err = errors.Join(err, scratch.dispose(r)) }()
	count, err := r.count(descriptor)
	if err != nil {
		return err
	}
	if err := scratch.resizeEmpty(r, count, descriptor); err != nil {
		return err
	}
	descriptor = link.CallbackLinkWord28()
	if descriptor == 0 {
		return errControlRuntimeNotification
	}
	destination, err := scratch.words[1].raw32()
	if err != nil {
		return err
	}
	source, err := r.word(descriptor + 4)
	if err != nil {
		return err
	}
	selectedEnd := destination
	for {
		if descriptor == 0 {
			return errControlRuntimeNotification
		}
		end, readErr := r.word(descriptor + 8)
		if readErr != nil {
			return readErr
		}
		if source == end {
			break
		}
		listener, readErr := r.word(source)
		if readErr != nil {
			return readErr
		}
		if listener == 0 {
			return errControlRuntimeNotification
		}
		flags, readErr := r.word(listener + 4)
		if readErr != nil {
			return readErr
		}
		if flags&mask != 0 {
			if err := r.store(selectedEnd, listener); err != nil {
				return err
			}
			payload, readErr := r.word(source + 4)
			if readErr != nil {
				return readErr
			}
			if err := r.store(selectedEnd+4, payload); err != nil {
				return err
			}
			selectedEnd += 8
		}
		descriptor = link.CallbackLinkWord28()
		source += 8
	}
	for candidate := destination; candidate != selectedEnd; candidate += 8 {
		if link.CallbackLinkWord28() == 0 {
			continue
		}
		descriptor = link.CallbackLinkWord28()
		if descriptor == 0 {
			return errControlRuntimeNotification
		}
		end, readErr := r.word(descriptor + 8)
		if readErr != nil {
			return readErr
		}
		begin, readErr := r.word(descriptor + 4)
		if readErr != nil {
			return readErr
		}
		present, readErr := r.contains(begin, end, candidate)
		if readErr != nil {
			return readErr
		}
		if !present {
			continue
		}
		payload, readErr := r.word(candidate + 4)
		if readErr != nil {
			return readErr
		}
		address, readErr := r.word(candidate)
		if readErr != nil {
			return readErr
		}
		listener, readErr := memory.RuntimeNotificationListener(address)
		if readErr != nil {
			return readErr
		}
		if listener == nil {
			return errControlRuntimeNotification
		}
		if err := listener.RuntimeNotification(mask, second, first, payload); err != nil {
			return err
		}
	}
	return nil
}
