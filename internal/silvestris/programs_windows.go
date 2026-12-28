// SPDX-License-Identifier: MIT
package silvestris

import (
	"bonasusx5/internal/platform"
	"crypto/sha256"
	"io"
	"os"
)

func makeProgramDirectory(path string) error    { return platform.MakePrivateDirectory(path) }
func private(file *os.File, _ os.FileInfo) bool { return platform.PrivateFile(file) }
func hostKey() ([]byte, error) {

	path, err := os.Executable()
	if err != nil {
		return nil, err
	}
	f, err := platform.OpenImage(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	hash := sha256.New()
	if _, err = io.Copy(hash, f); err != nil {
		return nil, err
	}
	return hash.Sum(nil), nil
}

func restrictHistory(file *os.File) error { return platform.RestrictCreatedFile(file) }
