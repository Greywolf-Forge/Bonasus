package gfc

import "errors"

var errControlRuntimeContext = errors.New("control runtime context requires its captured physical endpoint")

type controlRuntimeContext struct {
	token00, token04, token08, token0C uint32
	region10                           *controlRegion
	word14                             uint32
}

func (c *controlRuntimeContext) initZero() {
	*c = controlRuntimeContext{}
}

type controlRuntimeTokenEndpoint interface {
	RuntimeTokenD0(token uint32) error
}

func (c *controlRuntimeContext) submitEndpointTokens(endpoint controlRuntimeTokenEndpoint) error {
	if c == nil || endpoint == nil {
		return errControlRuntimeContext
	}
	err := endpoint.RuntimeTokenD0(c.token08)
	if token := c.token04; token != 0 {
		err = errors.Join(err, endpoint.RuntimeTokenD0(token))
	}
	if token := c.token0C; token != 0 {
		err = errors.Join(err, endpoint.RuntimeTokenD0(token))
	}
	return err
}
