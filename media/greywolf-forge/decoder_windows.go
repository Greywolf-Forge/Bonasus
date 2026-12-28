// SPDX-License-Identifier: MIT
package forge

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"

	"bonasusx5/internal/platform"
)

const decoderSHA = "a97a4db0a5d89ca99fecc87cf19bb534ca9454501697f063db09d1ccf5389535"

func decoderImage(dir string) (*os.File, error) {
	f, err := platform.OpenImage(filepath.Join(dir, "ffmpeg.exe"))
	if err != nil {
		return nil, err
	}
	h := sha256.New()
	if _, err = io.Copy(h, f); err != nil {
		return nil, errors.Join(err, f.Close())
	}
	if fmt.Sprintf("%x", h.Sum(nil)) != decoderSHA {
		return nil, errors.Join(errors.New("unexpected studio decoder image"), f.Close())
	}
	return f, nil
}

func decoderCommand(ctx context.Context, args []string) (*exec.Cmd, *os.File, error) {
	process, err := os.Executable()
	if err != nil {
		return nil, nil, err
	}
	f, err := decoderImage(filepath.Dir(process))
	if err != nil {
		return nil, nil, err
	}
	cmd := exec.CommandContext(ctx, f.Name(), args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return cmd, f, nil
}
