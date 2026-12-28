//go:build bts319 && linux && amd64 && cgo

package script

import (
	"bonasusx5/internal/gfc"
	"bonasusx5/internal/session"
)

func (r *Runtime) BindFFontRendererSource(source gfc.FFontRendererSource) error {
	if err := r.ready(); err != nil {
		return err
	}
	return session.BindApplicationFFontRendererSource(r.provider, source)
}
