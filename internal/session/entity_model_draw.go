// SPDX-License-Identifier: MIT
package session

type entityModelDrawCalls[T any] interface {
	visible() (bool, error)
	flags() uint32
	rootPresent() bool
	beforeDraw() error
	priority() (int32, error)
	class() int32
	root() T
	drawFlag() (bool, error)
	emit(T, int32, int32, bool) error
	debugEnabled() bool
	debug() error
}

func entityModelDrawAdmitted[T any](c entityModelDrawCalls[T]) (bool, error) {
	visible, err := c.visible()
	if err != nil || !visible {
		return false, err
	}
	flags := c.flags()
	return flags&0x20 != 0 && flags&0x40 == 0 && c.rootPresent(), nil
}

func drawEntityModel[T any](c entityModelDrawCalls[T]) error {
	admitted, err := entityModelDrawAdmitted(c)
	if err != nil || !admitted {
		return err
	}
	if err := c.beforeDraw(); err != nil {
		return err
	}
	priority, err := c.priority()
	if err != nil {
		return err
	}
	class := c.class()
	root := c.root()
	flag, err := c.drawFlag()
	if err != nil {
		return err
	}
	if err := c.emit(root, class, entitySpatialDrawKey(class, priority), flag); err != nil {
		return err
	}
	if c.debugEnabled() {
		return c.debug()
	}
	return nil
}

type unitSubDrawCalls[T any] interface {
	entityModelDrawCalls[T]
	setClass(int32)
	shadowPresent() bool
	shadowRoot() T
	shadowCull() float32
	emitShadow(T, int32, int32, bool) error
	special(uint32) error
}

func drawUnitSubModel[T any](c unitSubDrawCalls[T]) error {
	admitted, err := entityModelDrawAdmitted[T](c)
	if err != nil {
		return err
	}
	if admitted {
		saved := c.class()
		c.setClass(22)
		if c.shadowPresent() && c.shadowCull() > 0 {
			priority, err := c.priority()
			if err != nil {
				return err
			}
			root := c.shadowRoot()
			class := c.class()
			if err := c.emitShadow(root, class, entitySpatialDrawKey(class, priority), true); err != nil {
				return err
			}
		}
		if err := c.special(0xb8); err != nil {
			return err
		}
		if err := c.special(0xbc); err != nil {
			return err
		}
		c.setClass(saved)
	}
	if err := drawEntityModel[T](c); err != nil {
		return err
	}

	if c.shadowPresent() && c.shadowCull() <= 0 {
		priority, err := c.priority()
		if err != nil {
			return err
		}
		root := c.shadowRoot()
		class := c.class()
		return c.emitShadow(root, class, entitySpatialDrawKey(class, priority), true)
	}
	return nil
}
