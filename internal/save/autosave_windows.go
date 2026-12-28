// SPDX-License-Identifier: MIT
package save

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"strings"
	"syscall"

	"bonasusx5/internal/platform"
)

func privateAutoDirectory(dir *os.File, info fs.FileInfo) bool {
	return info.IsDir() && platform.OwnedByUser(dir)
}

func autoInfo(root *os.Root, name string) (fs.FileInfo, error) {
	file, err := platform.OpenNoFollow(root, name)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return file.Stat()
}

func ownedAuto(root *os.Root, f autoFile) bool {
	if f.info == nil || !f.info.Mode().IsRegular() || f.info.Mode().Perm()&0200 == 0 {
		return false
	}
	file, err := platform.OpenNoFollow(root, f.name)
	if err != nil {
		return false
	}
	defer file.Close()
	info, err := file.Stat()
	return err == nil && f.same(autoFile{name: f.name, info: info}) && platform.OwnedByUser(file)
}

func autoRecord(file *os.File, name string) (string, string, error) {
	var info syscall.ByHandleFileInformation
	if err := syscall.GetFileInformationByHandle(syscall.Handle(file.Fd()), &info); err != nil {
		return "", "", err
	}
	if info.FileIndexHigh == 0 && info.FileIndexLow == 0 {
		return "", "", errors.New("missing AutoSave file ID")
	}
	h := sha256.New()
	if _, err := io.Copy(h, file); err != nil {
		return "", "", err
	}
	id := fmt.Sprintf("%08x-%08x%08x-%016x", info.VolumeSerialNumber, info.FileIndexHigh, info.FileIndexLow, info.CreationTime.Nanoseconds())
	return ".x5-auto-" + id, fmt.Sprintf("X5-AUTO-1 %s %d %x %s", id, info.LastWriteTime.Nanoseconds(), h.Sum(nil), strings.ToLower(name)), nil
}

func markAuto(parent *os.Root, file *os.File, name string) error {
	key, record, err := autoRecord(file, name)
	if err != nil {
		return err
	}
	m, err := parent.OpenFile(key, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	if _, err = io.WriteString(m, record); err == nil {
		err = m.Sync()
	}
	return errors.Join(err, m.Close())
}

func (f *autoFile) managed(parent, root *os.Root) bool {
	if !ownedAuto(root, *f) {
		return false
	}
	file, err := platform.OpenNoFollow(root, f.name)
	if err != nil {
		return false
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !f.same(autoFile{name: f.name, info: info}) {
		return false
	}
	key, record, err := autoRecord(file, f.name)
	if err != nil {
		return false
	}
	m, err := platform.OpenNoFollow(parent, key)
	if err != nil {
		return false
	}
	defer m.Close()
	data, err := io.ReadAll(io.LimitReader(m, int64(len(record)+1)))
	if err != nil || string(data) != record || !platform.OwnedByUser(m) {
		return false
	}
	pinned, err := m.Stat()
	if err != nil {
		return false
	}
	f.retire = func() error {
		latest, e := parent.Lstat(key)
		if e != nil {
			return e
		}
		if !os.SameFile(pinned, latest) || pinned.Size() != latest.Size() || !pinned.ModTime().Equal(latest.ModTime()) {
			return errors.New("AutoSave marker changed during rotation")
		}
		return parent.Remove(key)
	}
	return true
}
