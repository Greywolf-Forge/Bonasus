// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/cvrandom"
	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
)

type cityLSystemLibrary struct {
	definition *lsystem.Definition
	members    map[*cityLSystemRuntime]byte
}

func (l *cityLSystemLibrary) register(c *cityLSystemRuntime) error {
	_, err := l.registerBeforeMark(c, nil)
	return err
}

func (l *cityLSystemLibrary) registerBeforeMark(c *cityLSystemRuntime, beforeMark func() (uint8, error)) (uint8, error) {
	if l == nil || c == nil || c.library != l || c.instances == nil {
		return 0, errors.New("City LSystem registration lacks its bound library/definition")
	}
	if l.members == nil {
		l.members = make(map[*cityLSystemRuntime]byte)
	}
	if _, found := l.members[c]; !found {
		l.members[c] = 0
	}
	var captured uint8
	if beforeMark != nil {
		var err error
		captured, err = beforeMark()
		if err != nil {
			return 0, err
		}
	}
	l.members[c] = 1
	return captured, nil
}

type cityLSystemRuntime struct {
	sdkCity                              uintptr
	graph                                cityLSystemGraph
	instances                            *lsystem.InstanceOwner
	library                              *cityLSystemLibrary
	random                               cvrandom.Random
	region                               lsystem.Region
	nodeWateriness, productionWateriness float32
	pose                                 lsystem.CityRootPose
	points                               [3][][2]float32
	wrappers                             []*presentation.CurrentAnimationWrapper
	members                              cityLSystemMemberList
	genericRemaining                     int32
	genericInitialized                   bool
	preparationCut                       *lsystem.Circle
	groundCall                           *cityGroundCall
	groundEntered                        bool
	regenerationActive                   bool
	generationCount                      uint32
	shadowGeometry                       uint8
	layoutScale                          float32
	terminalPhase                        uint8
	terminalFailure                      error
	terminalStarted, terminalDone        bool
	entered, ready                       bool
	failure                              error
	baseClearEntered                     bool
	baseCleared                          bool
}

func (c *cityLSystemRuntime) fail(err error) error {
	if c.failure == nil {
		c.failure = err
	}
	return c.failure
}

func (c *cityLSystemRuntime) initializeGraphLibrary(
	city uintptr, tree *nap.CurrentTree, library *cityLSystemLibrary,
	pool *lsystem.InstancePool, lookup func() (*lsystem.Definition, error),
	attachSun func(*nap.CurrentTree, int) error,
) error {
	_, err := c.initializeGraphLibraryAt(city, tree, library, pool, lookup, attachSun, nil)
	return err
}

func (c *cityLSystemRuntime) constructGraphLibrary(
	city uintptr, tree *nap.CurrentTree, library *cityLSystemLibrary,
	pool *lsystem.InstancePool, lookup func() (*lsystem.Definition, error),
	attachSun func(*nap.CurrentTree, int) error,
	debug func() (uint8, error), prepare func() error,
) error {
	captured, err := c.initializeGraphLibraryAt(city, tree, library, pool, lookup, attachSun, func() (uint8, error) {
		if debug == nil {
			return 0, errors.New("City constructor reached unavailable process debug byte")
		}
		return debug()
	})
	if err != nil {
		return err
	}
	if captured != 0 {
		if prepare == nil {
			return c.fail(errors.New("City constructor reached unavailable layout preparation"))
		}
		if err := prepare(); err != nil {
			return c.fail(err)
		}
	}
	return nil
}

func (c *cityLSystemRuntime) initializeGraphLibraryAt(
	city uintptr, tree *nap.CurrentTree, library *cityLSystemLibrary,
	pool *lsystem.InstancePool, lookup func() (*lsystem.Definition, error),
	attachSun func(*nap.CurrentTree, int) error, beforeMark func() (uint8, error),
) (uint8, error) {
	if c == nil {
		return 0, errors.New("City LSystem prefix lacks its retained allocation")
	}
	if c.failure != nil {
		return 0, c.failure
	}
	if c.entered || c.baseClearEntered || c.terminalStarted {
		return 0, errors.New("City LSystem graph/library prefix already entered")
	}
	c.entered, c.sdkCity = true, city
	if city == 0 {
		return 0, c.fail(errors.New("City LSystem prefix lacks its borrowed SDK City"))
	}

	c.random = 0
	c.generationCount = 0
	c.shadowGeometry = 1
	c.layoutScale = 1
	c.members.initialize()
	if err := c.graph.initialize(tree, attachSun); err != nil {
		return 0, c.fail(err)
	}

	if lookup == nil {
		return 0, c.fail(errors.New("City LSystem reached unavailable CITY_ROOT lookup"))
	}
	definition, err := lookup()
	if err != nil {
		return 0, c.fail(err)
	}
	if library == nil || definition == nil || library.definition != definition {
		return 0, c.fail(errors.New("City LSystem lookup did not borrow the actual library definition"))
	}
	owner, err := lsystem.NewInstanceOwner(definition, pool)
	if err != nil {
		return 0, c.fail(err)
	}

	c.instances = owner
	c.library = library
	captured, err := library.registerBeforeMark(c, beforeMark)
	if err != nil {
		return 0, c.fail(err)
	}
	c.ready = true
	return captured, nil
}

func (c *cityLSystemRuntime) eraseAndClearInstances() error {
	if c == nil || c.baseCleared {
		return nil
	}
	c.baseClearEntered = true
	if c.library != nil {
		delete(c.library.members, c)
	}
	if c.instances != nil {
		if err := c.instances.ClearInstances(); err != nil {
			return err
		}
	}
	c.baseCleared = true
	return nil
}
