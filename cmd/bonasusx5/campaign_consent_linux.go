//go:build bts319 && x5modules && libgodot && amd64 && cgo

// SPDX-License-Identifier: MIT
package main

import (
	"os"

	"bonasusx5/internal/window"
)

func confirmUnisolatedMod(mod string) (bool, error) {
	page := window.ChoicePage{
		Startup: &window.StartupAction{Product: "Bonasus", Target: "Linux · bubblewrap", ConfirmOnly: true,
			Detail: "Only continue if you trust this mod. This applies to this launch only."},
		Title:   "Run without sandboxing?",
		Message: mod + "\nThe system blocked isolation. Native code can access your files.",
		Accept:  "Run without sandbox", Back: "Cancel",
	}
	if polishDesktop() {
		page.Title = "Uruchomić bez izolacji?"
		page.Message = mod + "\nSystem zablokował izolację. Kod moda ma dostęp do Twoich plików."
		page.Startup.Detail = "Kontynuuj tylko, jeśli ufasz modowi. Zgoda dotyczy jednego uruchomienia."
		page.Accept, page.Back = "Uruchom bez izolacji", "Anuluj"
	}
	cfg := window.Config{Backend: window.RendererCompatibility, FailurePolicy: window.Strict,
		Library: os.Getenv("X5_LIBGODOT"), Width: 600, Height: 300, ViewportWidth: 600, ViewportHeight: 300}
	var accepted bool
	err := withPresentationScene(cfg, func(w *window.Window) error {
		choice, err := w.Choose(page)
		if err == window.ErrClosed {
			return nil
		}
		accepted = err == nil && choice == 0
		return err
	})
	return accepted, err
}
