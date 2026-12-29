// SPDX-License-Identifier: MIT

package playerupdate

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"bonasusx5/internal/releasehttp"
)

func Directory(runtimeDir string) string { return filepath.Join(runtimeDir, "player-update") }

func CanRequest(runtimeDir, current string) bool {
	if _, ok := parse(current); !ok {
		return false
	}
	info, err := os.Lstat(Directory(runtimeDir))
	return err == nil && info.IsDir()
}

func (a asset) matches(sum []byte, n int64) bool {
	return a.Size == n && a.Digest == "sha256:"+hex.EncodeToString(sum)
}
func (r Release) checkSums(b []byte) error {
	h := sha256.Sum256(b)
	if !r.sums.matches(h[:], int64(len(b))) {
		return ErrIntegrity
	}
	hits := 0
	for _, line := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		fields := strings.Fields(line)
		if len(fields) != 2 {
			return ErrIntegrity
		}
		if fields[1] == r.archive.Name {
			if "sha256:"+fields[0] != r.archive.Digest {
				return ErrIntegrity
			}
			hits++
		}
	}
	if hits != 1 {
		return ErrIntegrity
	}
	return nil
}

type Progress struct {
	received atomic.Int64
}

func (p *Progress) Write(data []byte) (int, error) {
	p.received.Add(int64(len(data)))
	return len(data), nil
}

func (p *Progress) Percent(r Release) int {
	if r.Size <= 0 {
		return 0
	}
	return int(min(100, p.received.Load()*100/r.Size))
}

func (r Release) Download(ctx context.Context, runtimeDir string, progress *Progress) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	sums, err := releasehttp.Read(ctx, r.sums.URL, r.sums.Size)
	if err != nil {
		return err
	}
	if err = r.checkSums(sums); err != nil {
		return err
	}
	dir := Directory(runtimeDir)
	f, err := os.CreateTemp(dir, ".download-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	h := sha256.New()
	if progress == nil {
		progress = new(Progress)
	}
	progress.received.Store(0)
	err = releasehttp.Download(ctx, r.archive.URL, r.archive.Size, io.MultiWriter(f, h, progress))
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	info, err := os.Stat(f.Name())
	if err != nil {
		return err
	}
	if !r.archive.matches(h.Sum(nil), info.Size()) {
		return ErrIntegrity
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	return os.Rename(f.Name(), filepath.Join(dir, "archive"))
}

func (r Release) Request(runtimeDir string) error {
	dir := Directory(runtimeDir)
	f, err := os.CreateTemp(dir, ".request-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = fmt.Fprintln(f, r.Version, r.archive.Digest)
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), filepath.Join(dir, "ready"))
}

func readRegular(root *os.Root, name string, limit int64) ([]byte, error) {
	info, err := root.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > limit {
		return nil, ErrIntegrity
	}
	f, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !os.SameFile(info, opened) {
		return nil, ErrIntegrity
	}
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) != info.Size() {
		return nil, ErrIntegrity
	}
	return data, nil
}
