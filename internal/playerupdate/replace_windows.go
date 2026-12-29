// SPDX-License-Identifier: MIT

package playerupdate

import (
	"errors"
	"io/fs"
	"syscall"
)

func ownedPlayer(file fs.FileInfo) bool { return file.Mode().IsRegular() }

func move(old, new string) error {
	from, err := syscall.UTF16PtrFromString(old)
	if err != nil {
		return err
	}
	to, err := syscall.UTF16PtrFromString(new)
	if err != nil {
		return err
	}
	return syscall.MoveFile(from, to)
}
func replace(player, next, backup string) error {
	if err := move(player, backup); err != nil {
		return err
	}
	if err := move(next, player); err != nil {
		return errors.Join(err, move(backup, player))
	}
	return nil
}
