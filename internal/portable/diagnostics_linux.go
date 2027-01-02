// SPDX-License-Identifier: MIT

package portable

import (
	"bufio"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

func recordedDisplay() (DisplayRecord, bool) {
	p, err := playerPaths()
	if err != nil {
		return DisplayRecord{}, false
	}
	return lastDisplay(p.state, func(file fs.DirEntry) string {
		if file.IsDir() && strings.HasPrefix(file.Name(), "session-") {
			return file.Name() + "/game.log"
		}
		return ""
	})
}

func systemField(path, key, sep string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	s := bufio.NewScanner(f)
	for s.Scan() {
		name, value, ok := strings.Cut(s.Text(), sep)
		if ok && strings.TrimSpace(name) == key {
			value = strings.TrimSpace(value)
			if decoded, err := strconv.Unquote(value); err == nil {
				return decoded
			}
			return value
		}
	}
	return ""
}

func localSystem() systemInfo {
	osName := systemField("/etc/os-release", "PRETTY_NAME", "=")
	if osName == "" {
		osName = systemField("/usr/lib/os-release", "PRETTY_NAME", "=")
	}
	if kernel, err := os.ReadFile("/proc/sys/kernel/osrelease"); err == nil {
		osName += " Linux " + strings.TrimSpace(string(kernel))
	}
	var gpu []string
	devices, _ := filepath.Glob("/sys/class/drm/card[0-9]*/device/uevent")
	for _, path := range devices {
		if strings.Contains(filepath.Base(filepath.Dir(filepath.Dir(path))), "-") {
			continue
		}
		if id := systemField(path, "PCI_ID", "="); id != "" {
			name := systemField(path, "DRIVER", "=")
			if slot := systemField(path, "PCI_SLOT_NAME", "="); name == "nvidia" && filepath.IsLocal(slot) && filepath.Base(slot) == slot {
				if model := systemField(filepath.Join("/proc/driver/nvidia/gpus", slot, "information"), "Model", ":"); model != "" {
					name = model
				}
			}
			gpu = append(gpu, strings.TrimSpace(name+" PCI "+id))
		}
	}
	return systemInfo{osName, systemField("/proc/cpuinfo", "model name", ":"), strings.Join(gpu, ", ")}
}
