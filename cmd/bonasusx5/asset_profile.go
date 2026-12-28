package main

import "bonasusx5/internal/assets"

func mountPlayCatalog(civ, mod, ini, personal, documents string) (*assets.Catalog, error) {
	return assets.MountSinglePlayer(civ, mod, ini, assets.UserAssets{PersonalDirectory: personal, DocumentsDirectory: documents})
}
