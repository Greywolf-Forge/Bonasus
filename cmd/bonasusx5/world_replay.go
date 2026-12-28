//go:build bts319 && libgodot && linux && amd64 && cgo

package main

import (
	"bonasusx5/internal/codec/bc1"
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/minimap"
	"bonasusx5/internal/save"
	"bonasusx5/internal/session"
	"errors"
	"fmt"
	"image"
	"io"
	"os"
)

func (b *worldLink) saveReplay(p gamecore.Provider, directory string, id session.ReplayIdentity) error {
	if b.unitFrameRunning {
		return errors.New("replay raster requested inside an incomplete Engine frame")
	}
	if b.overlay == nil {
		return errors.New("replay requires a main minimap screen")
	}
	child, e := b.overlay.controls.ReplayMinimap()
	if e != nil {
		return e
	}
	date, e := session.SaveDate(p, int32(id.Turn))
	if e != nil {
		return e
	}
	path, e := save.PublishReplay(directory, id.Name, date, func(w io.Writer) error {
		src, e := session.CaptureMinimapTerrain(p)
		if e != nil {
			return e
		}

		var img *image.NRGBA
		if e := b.withRendererRetirementDrawing(func() error {
			dst := child.RequestBase()
			reply := make(chan *image.NRGBA, 1)
			b.minimaps.Post(minimapDraw{source: src, targets: []*minimap.BaseRequest{dst}, replay: reply})
			var err error
			img, err = b.waitReplayImage(reply, b.plotCallbackReceivers(p))
			return err
		}); e != nil {
			return e
		}
		blocks, e := bc1.Encode(img)
		if e != nil {
			return e
		}
		summary, e := session.WriteReplay(p, id, blocks, w)
		if e != nil {
			return e
		}
		if summary.Width != child.Grid().X || summary.Height != child.Grid().Y || summary.Last != id.Turn {
			return errors.New("replay metadata does not match the captured SDK world")
		}
		return nil
	})
	if e == nil {
		fmt.Fprintf(os.Stderr, "Saved SDK replay %s\n", path)
	}
	return e
}

func (b *worldLink) waitReplayImage(reply <-chan *image.NRGBA, receive plotCallbackReceivers) (*image.NRGBA, error) {
	for {
		select {
		case img := <-reply:
			return img, nil
		case request := <-b.plotCallbacks:
			request.answer(receive)
		case <-b.stop:
			return nil, errors.New("window closed before the complete replay image")
		}
	}
}
