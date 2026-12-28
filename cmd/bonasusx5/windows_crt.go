//go:build bts319 && libgodot && linux && amd64 && cgo

package main

import (
	"bonasusx5/internal/assets"
	"bonasusx5/internal/session"
)

func loadApplicationCRTInput(catalog *assets.Catalog, directory string) (*session.CRTProcessInput, error) {
	if directory == "" {

		return nil, nil
	}
	profile, err := session.NewWindowsCRTProfile(0x0409, session.WindowsActiveCodePageAbsent)
	if err != nil {
		return nil, err
	}
	image, err := catalog.ApplicationCRTImage()
	if err != nil {
		return nil, err
	}
	return session.LoadCRTProcessInput(profile, session.CRTProcessFiles{
		OriginalImage: image,
		NLSDirectory:  directory,
		Image: session.CRTFilePin{
			Bytes:  348160,
			SHA256: "8094af5ee310714caebccaeee7769ffb08048503ba478b879edfef5f1a24fefe",
		},
		Locale: session.CRTFilePin{
			Bytes:  794914,
			SHA256: "868e5d3a3f115c2649706f566f9741aa3e2c6927c10b3f07d5e4c76b0e403115",
		},
		ANSI: session.CRTFilePin{
			Bytes:  66082,
			SHA256: "e2634ee32da7977d762d2d45be2053309ee718572a7d8bb0034180dc1b0b6b76",
		},
		Sort: session.CRTFilePin{
			Bytes:  3380468,
			SHA256: "2e58e6165d423c8764af40ebd30a9567e4ca710e230f93817e36df7bed3fd433",
		},
	})
}
