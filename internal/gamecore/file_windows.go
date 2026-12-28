package gamecore

import (
	"os"

	"bonasusx5/internal/platform"
)

func imagePath(f *os.File) (string, error) { return platform.FinalPath(f) }

func adapterFile(name string) string { return "x5_" + name + ".dll" }
func openAdapterFile(path string) (*os.File, error) {
	return platform.OpenImage(path)
}
