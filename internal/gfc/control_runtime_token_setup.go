package gfc

import "errors"

var errControlRuntimeTokenSetup = errors.New("runtime token setup requires actual returned tokens and held context storage")

type controlRuntimeTokenPair struct {
	words [2]uint32
	known [2]bool
}
type controlRuntimeTokenPairReader interface {
	ReadRuntimeTokenPairWord(offset uint32) (uint32, error)
}

func (p *controlRuntimeTokenPair) ReadRuntimeTokenPairWord(offset uint32) (uint32, error) {
	if p == nil || (offset != 0 && offset != 4) || !p.known[offset/4] {
		return 0, errControlRuntimeTokenSetup
	}
	return p.words[offset/4], nil
}
func (p *controlRuntimeTokenPair) StoreRuntimeTokenPairWord(offset, word uint32) error {
	if p == nil || (offset != 0 && offset != 4) {
		return errControlRuntimeTokenSetup
	}
	p.words[offset/4], p.known[offset/4] = word, true
	return nil
}

type controlRuntimeCallbackRegistration struct {
	host controlRuntimeCallbackHost
	self ActivityRef
}

func (b controlRuntimeCallbackRegistration) Invoke(endpoint controlRuntimeRenderEndpoint) (bool, error) {
	return executeControlRuntimeCallback(b.host, b.self, endpoint)
}

type controlRuntimeRegistrationEndpoint interface {
	ControlRuntimeEndpoint
	controlRuntimeTokenEndpoint
	RuntimeTokenModeBC(token uint32) (uint8, error)
	RuntimeTokenPairA4(out *controlRuntimeTokenPair, token uint32) (controlRuntimeTokenPairReader, error)
	RuntimeDeleteTokenA0(token uint32) (executed bool, err error)
	RuntimeCreateToken98(pair [2]uint32, zero uint32) (controlRuntimeWordReturn, error)
	RuntimeRegisterCallback9C(controlRuntimeCallbackRegistration, [2]uint32, uint32) (controlRuntimeWordReturn, error)
	RuntimeTokenC0(token uint32) error
	RuntimeCommitC8() error
}

type controlRuntimeTokenSetupHost interface {
	controlRuntimeCallbackHost
	AllocateRuntimeContext24() (*controlRuntimeContext, error)
	StoreRuntimeContext(ActivityRef, *controlRuntimeContext)
}

type controlRuntimeContextResult struct {
	AL        uint8
	Completed bool
}
type controlRuntimeTokenSetupRun struct {
	host     controlRuntimeTokenSetupHost
	self     ActivityRef
	endpoint controlRuntimeRegistrationEndpoint
}

func (r controlRuntimeTokenSetupRun) after(callErr error) (bool, error) {
	live, err := r.host.Current(r.self)
	err = errors.Join(callErr, err)
	return live && err == nil, err
}
func (r controlRuntimeTokenSetupRun) context() (*controlRuntimeContext, error) {
	c, err := r.host.RuntimeContext(r.self)
	if err != nil {
		return nil, err
	}
	if c == nil {
		return nil, errControlRuntimeContext
	}
	return c, nil
}
func runtimeContextToken(c *controlRuntimeContext, offset uint32) *uint32 {
	switch offset {
	case 0:
		return &c.token00
	case 4:
		return &c.token04
	case 8:
		return &c.token08
	case 12:
		return &c.token0C
	default:
		panic("invalid source context token offset")
	}
}

func (r controlRuntimeTokenSetupRun) publish(offset uint32, value controlRuntimeWordReturn, callErr error) (checked *controlRuntimeContext, completed bool, err error) {
	if !value.Executed || !value.Returned {
		_, err = r.after(errors.Join(callErr, errControlRuntimeTokenSetup))
		return nil, false, err
	}
	c, readErr := r.context()
	if readErr == nil {
		*runtimeContextToken(c, offset) = value.EAX
	}
	if readErr == nil {
		checked, readErr = r.context()
	}
	completed, err = r.after(errors.Join(callErr, readErr))
	return checked, completed, err
}
func (r controlRuntimeTokenSetupRun) drop(offset, token uint32) (bool, error) {
	executed, callErr := r.endpoint.RuntimeDeleteTokenA0(token)
	if executed {
		c, err := r.context()
		if err == nil {
			*runtimeContextToken(c, offset) = 0
		}
		return r.after(errors.Join(callErr, err))
	}
	return r.after(errors.Join(callErr, errControlRuntimeTokenSetup))
}

func (r controlRuntimeTokenSetupRun) dropPrimary(token uint32, out *controlRuntimeTokenPair) (x uint32, completed bool, err error) {
	executed, callErr := r.endpoint.RuntimeDeleteTokenA0(token)
	if !executed {
		completed, err = r.after(errors.Join(callErr, errControlRuntimeTokenSetup))
		return 0, completed, err
	}
	c, readErr := r.context()
	if readErr == nil {
		x, readErr = out.ReadRuntimeTokenPairWord(0)
		c.token00 = 0
	}
	completed, err = r.after(errors.Join(callErr, readErr))
	return x, completed, err
}

func (r controlRuntimeTokenSetupRun) create(offset uint32, pair [2]uint32) (*controlRuntimeContext, bool, error) {
	value, err := r.endpoint.RuntimeCreateToken98(pair, 0)
	return r.publish(offset, value, err)
}

func setupControlRuntimeTokens(host controlRuntimeTokenSetupHost, self ActivityRef, childrenWord uint32) (result controlRuntimeContextResult, err error) {
	if host == nil {
		return result, errControlRuntimeTokenSetup
	}
	defer func() {
		live, after := host.Current(self)
		err = errors.Join(err, after)
		result.Completed = result.Completed && live && err == nil
	}()
	resolved, err := ResolveControlRuntimeEndpoint(host, self)
	if err != nil || !resolved.Completed {
		return result, err
	}
	if resolved.Endpoint == nil {
		result.Completed = true
		return result, nil
	}
	endpoint, ok := resolved.Endpoint.(controlRuntimeRegistrationEndpoint)
	if !ok {
		return result, errControlRuntimeTokenSetup
	}
	r := controlRuntimeTokenSetupRun{host, self, endpoint}
	c, err := host.RuntimeContext(self)
	if err != nil {
		return result, err
	}
	if c == nil {
		allocated, callErr := host.AllocateRuntimeContext24()
		if allocated != nil {
			allocated.initZero()
			host.StoreRuntimeContext(self, allocated)
		} else if callErr == nil {
			host.StoreRuntimeContext(self, nil)
		}
		live, after := r.after(callErr)
		if after != nil || !live {
			return result, after
		}
		if allocated == nil {
			result.Completed = true
			return result, nil
		}
	}
	c, err = r.context()
	if err != nil {
		return result, err
	}
	changed, mode := false, uint8(0)
	var out controlRuntimeTokenPair
	var pairX uint32
	register := c.token00 == 0
	if register {
		if err = out.StoreRuntimeTokenPairWord(4, 0); err != nil {
			return result, err
		}

	} else {
		var callErr error
		mode, callErr = endpoint.RuntimeTokenModeBC(c.token00)
		live, after := r.after(callErr)
		if after != nil || !live {
			return result, after
		}
		flags, readErr := host.ReadFocusWords(self)
		if readErr != nil {
			return result, readErr
		}
		expected := uint8(0)
		if flags.Primary&0x01000000 != 0 {
			expected = 1
		}
		register = mode != expected
		if register {
			c, err = r.context()
			if err != nil {
				return result, err
			}
			returned, callErr := endpoint.RuntimeTokenPairA4(&out, c.token00)
			live, after := r.after(callErr)
			if after != nil || !live {
				return result, after
			}
			if returned == nil {
				return result, errControlRuntimeTokenSetup
			}
			y, readErr := returned.ReadRuntimeTokenPairWord(4)
			if readErr != nil {
				return result, readErr
			}
			x, readErr := returned.ReadRuntimeTokenPairWord(0)
			if readErr != nil {
				return result, readErr
			}
			if err = out.StoreRuntimeTokenPairWord(4, y); err != nil {
				return result, err
			}
			c, err = r.context()
			if err != nil {
				return result, err
			}
			token := c.token00
			if err = out.StoreRuntimeTokenPairWord(0, x); err != nil {
				return result, err
			}
			pairX, live, err = r.dropPrimary(token, &out)
			if err != nil || !live {
				return result, err
			}

		}
	}
	if register {
		flags, readErr := host.ReadFocusWords(self)
		if readErr != nil {
			return result, readErr
		}
		pairY, readErr := out.ReadRuntimeTokenPairWord(4)
		if readErr != nil {
			return result, readErr
		}
		pair := [2]uint32{pairX, pairY}
		var live bool
		if flags.Primary&0x01000000 != 0 {
			value, callErr := endpoint.RuntimeRegisterCallback9C(controlRuntimeCallbackRegistration{host, self}, pair, 0)
			c, live, err = r.publish(0, value, callErr)
			mode = 1
		} else {
			c, live, err = r.create(0, pair)
			changed, mode = true, 0
		}
		if err != nil || !live {
			return result, err
		}
		if c.token00 == 0 {
			result.Completed = true
			return result, nil
		}
	}
	c, err = r.context()
	if err != nil {
		return result, err
	}
	if c.token08 == 0 {
		var live bool
		c, live, err = r.create(8, [2]uint32{})
		if err != nil || !live {
			return result, err
		}
		if c.token08 == 0 {
			result.Completed = true
			return result, nil
		}
	}

	flags, err := host.ReadFocusWords(self)
	if err != nil {
		return result, err
	}
	if flags.Primary&0x00100000 != 0 {
		if c.token0C == 0 {
			created, live, after := r.create(12, [2]uint32{})
			if after != nil || !live {
				return result, after
			}
			if created.token0C == 0 {
				result.Completed = true
				return result, nil
			}
			changed = true
		}
	} else if c.token0C != 0 {
		live, after := r.drop(12, c.token0C)
		if after != nil || !live {
			return result, after
		}
		changed = true
	}
	c, err = r.context()
	if err != nil {
		return result, err
	}
	if uint8(childrenWord) != 0 {
		if c.token04 == 0 {
			created, live, after := r.create(4, [2]uint32{})
			if after != nil || !live {
				return result, after
			}
			if created.token04 == 0 {
				result.Completed = true
				return result, nil
			}
			changed = true
		}
	} else if c.token04 != 0 {
		live, after := r.drop(4, c.token04)
		if after != nil || !live {
			return result, after
		}
		changed = true
	}
	if changed && mode == 0 {
		c, err = r.context()
		if err != nil {
			return result, err
		}
		live, after := r.after(endpoint.RuntimeTokenC0(c.token00))
		if after != nil || !live {
			return result, after
		}
		c, err = r.context()
		if err != nil {
			return result, err
		}
		live, after = r.after(c.submitEndpointTokens(endpoint))
		if after != nil || !live {
			return result, after
		}
		live, after = r.after(endpoint.RuntimeCommitC8())
		if after != nil || !live {
			return result, after
		}
	}
	result.AL, result.Completed = 1, true
	return result, nil
}
