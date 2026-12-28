//go:build bts319 && libgodot && linux && amd64 && cgo

package main

import (
	"bonasusx5/internal/assets"
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/gametext"
	"bonasusx5/internal/script"
	"bonasusx5/internal/session"
	"bonasusx5/internal/window"
	"errors"
)

func (a *menuApplication) credits(w *window.Window, skin *window.MainStart, civ, back string) (err error) {
	src, e := assets.CreditsSource(civ)
	if e != nil {
		return e
	}
	c := &window.CreditsPage{Source: src}
	if e = a.call(func(_ *script.Runtime, p gamecore.Provider, _ *gametext.Catalog) error {
		var e error
		c.Retired, e = session.EnterCredits(p, &a.creditsMedia)
		return e
	}); e != nil {
		return e
	}
	defer func() {
		err = errors.Join(err, a.call(func(_ *script.Runtime, p gamecore.Provider, _ *gametext.Catalog) error {
			return session.LeaveCredits(p)
		}))
	}()
	c.Font = a.creditsMedia.Font
	c.Slides, c.LastPicture = a.creditsMedia.Slides, a.creditsMedia.LastPicture
	c.Resume = func(old <-chan struct{}) (next <-chan struct{}, err error) {
		err = a.call(func(_ *script.Runtime, p gamecore.Provider, _ *gametext.Catalog) error {
			var e error
			next, e = session.ResumeCredits(p, old)
			return e
		})
		return
	}
	_, err = w.Choose(window.ChoicePage{MainStart: skin, Credits: c, Back: back})
	return err
}
