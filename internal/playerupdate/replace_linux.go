// SPDX-License-Identifier: MIT

package playerupdate

import (
	"errors"
	"io/fs"
	"os"
	"syscall"
)

func ownedPlayer(file fs.FileInfo) bool {
	st, ok := file.Sys().(*syscall.Stat_t)
	return ok && st.Uid == uint32(os.Geteuid()) && file.Mode()&(fs.ModeSetuid|fs.ModeSetgid) == 0 && file.Mode().Perm()&0100 != 0
}
func replace(player, next, backup string) error {
	if err := os.Link(player, backup); err != nil {
		return err
	}
	if err := os.Rename(next, player); err != nil {
		return errors.Join(err, os.Remove(backup))
	}
	return nil
}
