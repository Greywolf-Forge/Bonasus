package gfc

import "errors"

func setControlRuntimeFlags(host controlRuntimeFlagSetterHost, self ActivityRef, requested ControlFlagWords, force uint8) (result controlRuntimeFlagSetterResult, err error) {
	if requested.Secondary&0x80000000 != 0 {
		result.Completed = true
		return result, nil
	}
	if host == nil {
		return result, errControlRuntimeFlagSetter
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
	fields, err := host.RuntimeFlagFields(self)
	if err != nil {
		return result, err
	}
	if fields == nil {
		return result, errControlRuntimeFlagSetter
	}
	oldRequested, old, err := fields.ReadRuntimeFlagWords()
	if err != nil {
		return result, err
	}
	if !controlRequestedFlagsSubset(oldRequested, old) {
		result.Completed = true
		return result, nil
	}
	requested.Secondary &= 0x00ffffff
	if requested.Secondary&0x300 != 0 {
		requested.Primary |= 8
	}
	property, err := host.FlagInvalidatePropertyWORD()
	if err != nil {
		return result, err
	}
	negotiated, err := NegotiateControlFlags(host, self, ControlFlagNegotiationRequest{
		NewRequested: requested, OldRequested: oldRequested, OldEffective: old,
		Force: force, InvalidateProperty: property,
	})
	if err != nil || !negotiated.Completed {
		return result, err
	}
	next, changes := negotiated.Effective, negotiated.Changes
	if next == old {

		result.Completed = true
		return result, nil
	}
	r := controlRuntimeFlagSetterRun{host, self, fields}
	if (old.Primary^next.Primary)&8 != 0 {
		invoked, completed, callErr := r.reattach(requested, next)
		result.Reattached, result.Published = invoked, invoked
		if callErr != nil || !completed {
			return result, callErr
		}
	}

	if (old.Secondary&0x300 != 0) != (next.Secondary&0x300 != 0) {
		allowed, callErr := host.ProbeInvalidationProperty(self)
		live, err = r.after(self, callErr)
		if err != nil || !live {
			return result, err
		}

		if allowed && !result.Reattached {
			invoked, completed, callErr := r.reattach(requested, next)
			result.Reattached, result.Published = invoked, invoked
			if callErr != nil || !completed {
				return result, callErr
			}
		}
	}
	if !result.Reattached {
		r.publishOrdinary(requested, next)
		result.Published = true
		if (old.Primary^next.Primary)&4 != 0 {
			completed, callErr := r.parentBit4(next.Primary)
			if callErr != nil || !completed {
				return result, callErr
			}
		}
		old1000, next1000 := old.Secondary&0x1000 != 0, next.Secondary&0x1000 != 0
		if old1000 && !next1000 {
			field, readErr := host.RuntimeSecondaryStateField(self)
			if readErr != nil {
				return result, readErr
			}
			if field == nil {
				return result, errControlRuntimeFlagSetter
			}
			clearControlSecondaryState(host, host, field)
			follow, callErr := notifyControlRuntimeSecondaryFall(host, self)
			if callErr != nil || !follow.Completed {
				return result, callErr
			}
		} else if !old1000 && next1000 && changes&4 == 0 {
			sent, callErr := SendControlPending800Zero(host, self)
			if callErr != nil || !sent.Completed {
				return result, callErr
			}
		}
		if changes&1 != 0 {
			completed, callErr := host.RuntimeInvalidateZero224(self)
			live, err = r.after(self, callErr)
			if err != nil || !live || !completed {
				return result, err
			}
		}
		if changes&2 != 0 {
			sent, callErr := SendControlPending400(host, self, 7)
			if callErr != nil || !sent.Completed {
				return result, callErr
			}
		}
		if changes&4 != 0 {
			sent, callErr := SendControlPending200(host, self, 14)
			if callErr != nil || !sent.Completed {
				return result, callErr
			}
		}
		allowed, callErr := host.ProbeInvalidationProperty(self)
		live, err = r.after(self, callErr)
		if err != nil || !live {
			return result, err
		}
		if allowed {
			delta := old.Primary ^ next.Primary
			if delta&0x01100000 != 0 {
				children, readErr := host.RuntimeChildren(self)
				if readErr != nil {
					return result, readErr
				}
				setup, callErr := setupControlRuntimeTokens(host, self, runtimeChildrenPresenceWord(children))
				if callErr != nil || !setup.Completed {
					return result, callErr
				}

			}
			if delta&0x05000000 != 0 {
				completed, callErr := r.containerTokens()
				if callErr != nil || !completed {
					return result, callErr
				}
			}
		}
	}
	freshRequested, freshEffective, err := fields.ReadRuntimeFlagWords()
	if err != nil {
		return result, err
	}
	if !controlRequestedFlagsSubset(freshRequested, freshEffective) {
		result.Completed = true
		return result, nil
	}
	notification, err := sendControlFlagBit2Notification(host, self, old.Primary, next.Primary)
	result.Completed = notification.Completed
	return result, err
}
