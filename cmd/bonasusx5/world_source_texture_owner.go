//go:build bts319 && libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package main

import (
	"errors"
	"reflect"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/platform"
	"bonasusx5/internal/window"
)

type worldSourceTextureOwner struct {
	threadID int
	backend  nap.GeometryResidencyBackend
}

func (b *worldLink) bindSourceTextureTransport(pool *window.GeometryResidency) (func(), error) {
	if b == nil || pool == nil || b.sourceTextureOwner.Load() != nil {
		return nil, errors.New("source texture transport lacks an unbound Window owner")
	}

	detachRelease, err := pool.BindSourceTextureReleaseTransport(b)
	if err != nil {
		return nil, err
	}
	detachOwner, err := b.bindSourceTextureOwner(pool)
	if err != nil {
		detachRelease()
		return nil, err
	}
	return func() {
		detachOwner()
		detachRelease()
	}, nil
}

func (b *worldLink) bindSourceTextureOwner(backend nap.GeometryResidencyBackend) (func(), error) {
	if b == nil || backend == nil || (reflect.ValueOf(backend).Kind() == reflect.Pointer && reflect.ValueOf(backend).IsNil()) {
		return nil, errors.New("source texture owner route lacks its backend")
	}
	binding := &worldSourceTextureOwner{threadID: platform.ThreadID(), backend: backend}
	if !b.sourceTextureOwner.CompareAndSwap(nil, binding) {
		return nil, errors.New("source texture owner route is already bound")
	}
	return func() {

		b.sourceTextureOwner.CompareAndSwap(binding, nil)
	}, nil
}

func (b *worldLink) sourceTextureOwnerBackend() nap.GeometryResidencyBackend {
	if b == nil {
		return nil
	}
	binding := b.sourceTextureOwner.Load()
	if binding == nil || binding.threadID != platform.ThreadID() {
		return nil
	}
	return binding.backend
}
