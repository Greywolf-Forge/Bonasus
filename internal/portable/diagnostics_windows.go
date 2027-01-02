// SPDX-License-Identifier: MIT

package portable

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

func recordedDisplay() (DisplayRecord, bool) {
	local, err := os.UserCacheDir()
	if err != nil || !filepath.IsAbs(local) {
		return DisplayRecord{}, false
	}
	return lastDisplay(filepath.Join(local, "BonasusX5", "Logs"), func(file fs.DirEntry) string {
		if !file.IsDir() && strings.HasPrefix(file.Name(), "Bonasus-") && strings.HasSuffix(file.Name(), ".log") {
			return file.Name()
		}
		return ""
	})
}

func machineValue(path, value string) string {
	subkey, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return ""
	}
	name, err := syscall.UTF16PtrFromString(value)
	if err != nil {
		return ""
	}
	var key syscall.Handle
	if syscall.RegOpenKeyEx(syscall.HKEY_LOCAL_MACHINE, subkey, 0, syscall.KEY_QUERY_VALUE, &key) != nil {
		return ""
	}
	defer syscall.RegCloseKey(key)
	var buffer [256]uint16
	var kind uint32
	size := uint32(unsafe.Sizeof(buffer))
	if err := syscall.RegQueryValueEx(key, name, nil, &kind, (*byte)(unsafe.Pointer(&buffer[0])), &size); err != nil || kind != syscall.REG_SZ {
		return ""
	}
	return syscall.UTF16ToString(buffer[:])
}

func displayHardware() string {
	type displayDevice struct {
		size        uint32
		name        [32]uint16
		description [128]uint16
		flags       uint32
		id, key     [128]uint16
	}
	enum := syscall.NewLazyDLL("user32.dll").NewProc("EnumDisplayDevicesW")
	if enum.Find() != nil {
		return ""
	}
	var devices []string
	for i := uintptr(0); ; i++ {
		var d displayDevice
		d.size = uint32(unsafe.Sizeof(d))
		ok, _, _ := enum.Call(0, i, uintptr(unsafe.Pointer(&d)), 0)
		if ok == 0 {
			break
		}
		if d.flags&1 != 0 {
			devices = append(devices, label(syscall.UTF16ToString(d.description[:])))
		}
	}
	return strings.Join(devices, ", ")
}

func localSystem() systemInfo {
	osName := "Windows"
	if build := machineValue("SOFTWARE\\Microsoft\\Windows NT\\CurrentVersion", "CurrentBuildNumber"); build != "" {
		osName += " build " + build
	}
	cpu := machineValue("HARDWARE\\DESCRIPTION\\System\\CentralProcessor\\0", "ProcessorNameString")
	return systemInfo{osName, cpu, displayHardware()}
}
