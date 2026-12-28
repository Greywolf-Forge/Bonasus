//go:build !windows

// SPDX-License-Identifier: MIT
package forge

import (
	"context"
	"os"
	"os/exec"
)

func decoderCommand(ctx context.Context, args []string) (*exec.Cmd, *os.File, error) {
	return exec.CommandContext(ctx, "ffmpeg", args...), nil, nil
}
