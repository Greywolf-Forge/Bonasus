//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "replay.h"
*/
import "C"
import (
	"bonasusx5/internal/assets"
	"bonasusx5/internal/gamecore"
	"errors"
	"io"
	"io/fs"
	"os"
	"strings"
	"syscall"
	"unsafe"
)

func WithReplayArchive(p gamecore.Provider, directory string, save func(ReplayIdentity) error, run func() error) error {
	if e := Check(p); e != nil {
		return e
	}
	h := activeClient.Load().host
	if h.replayDirectory != nil || run == nil {
		return errors.New("replay archive already bound")
	}
	h.replayDirectory = &directory
	defer func() { h.replayDirectory = nil }()
	if save == nil {
		return run()
	}
	return WithReplayWriter(p, save, run)
}

//export x5_hof_collect
func x5_hof_collect(token C.uintptr_t, scan unsafe.Pointer) C.int {
	h := mapOwner(token)
	if h == nil {
		return 0
	}
	if h.replayDirectory == nil || *h.replayDirectory == "" {
		h.fail(errors.New("Hall of Fame requires the selected BTS personal replay directory"))
		return 0
	}
	if e := h.readHallOfFame(activeClient.Load().provider, *h.replayDirectory, scan); e != nil {
		h.fail(e)
		return 0
	}
	return 1
}
func (h *services) readHallOfFame(p gamecore.Provider, directory string, scan unsafe.Pointer) error {
	root, err := os.OpenRoot(directory)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer root.Close()
	entries, err := assets.WindowsEntries(root)
	if err != nil {
		return err
	}
	var size C.int
	var f C.x5_failure
	if C.x5_replay_size(p.Handle, p.Base, &size, &f) == 0 {
		return errors.New(C.GoString(&f.text[0]))
	}
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasPrefix(name, ".") || !strings.HasSuffix(strings.ToLower(name), ".civbeyondswordreplay") || entry.IsDir() {
			continue
		}
		file, e := root.OpenFile(name, os.O_RDONLY|syscall.O_NONBLOCK, 0)
		if errors.Is(e, fs.ErrNotExist) {
			continue
		}
		if e != nil {
			return e
		}
		info, e := file.Stat()
		if e != nil {
			return errors.Join(e, file.Close())
		}
		if !info.Mode().IsRegular() {
			if e = file.Close(); e != nil {
				return e
			}
			continue
		}
		raw, e := io.ReadAll(file)
		if e = errors.Join(e, file.Close()); e != nil {
			return e
		}
		if _, e = readReplay(p, raw, int(size), scan); e != nil {
			return e
		}
	}
	return nil
}
