// SPDX-License-Identifier: MIT
package platform

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"unsafe"
)

var (
	advapi           = syscall.NewLazyDLL("advapi32.dll")
	getSecurityInfo  = advapi.NewProc("GetSecurityInfo")
	getAce           = advapi.NewProc("GetAce")
	sddlToDescriptor = advapi.NewProc("ConvertStringSecurityDescriptorToSecurityDescriptorW")
)

func currentUserSID() (string, error) {
	token, err := syscall.OpenCurrentProcessToken()
	if err != nil {
		return "", err
	}
	defer token.Close()
	user, err := token.GetTokenUser()
	if err != nil {
		return "", err
	}
	return user.User.Sid.String()
}

func OwnedByUser(file *os.File) bool { return checkFileSecurity(file, false) }
func PrivateFile(file *os.File) bool { return checkFileSecurity(file, true) }

func checkFileSecurity(file *os.File, restricted bool) bool {
	var owner *syscall.SID
	var desc syscall.Handle
	var acl *struct {
		Revision, Reserved  byte
		Size, Count, Unused uint16
	}
	flags := uintptr(1)
	if restricted {
		flags |= 4
	}
	status, _, _ := getSecurityInfo.Call(file.Fd(), 1, flags, uintptr(unsafe.Pointer(&owner)), 0,
		uintptr(unsafe.Pointer(&acl)), 0, uintptr(unsafe.Pointer(&desc)))
	if status != 0 || desc == 0 {
		return false
	}
	defer syscall.LocalFree(desc)
	if owner == nil {
		return false
	}
	actual, err := owner.String()
	if err != nil {
		return false
	}
	sid, err := currentUserSID()
	if err != nil || sid != actual {
		return false
	}
	if !restricted {
		return true
	}
	if acl == nil {
		return false
	}

	for i := uint16(0); i < acl.Count; i++ {
		var entry *struct {
			Kind, Flags byte
			Size        uint16
			Mask        uint32
			Principal   syscall.SID
		}
		ok, _, _ := getAce.Call(uintptr(unsafe.Pointer(acl)), uintptr(i), uintptr(unsafe.Pointer(&entry)))
		if ok == 0 || entry == nil {
			return false
		}
		if entry.Kind == 1 || entry.Flags&8 != 0 {
			continue
		}
		if entry.Kind != 0 || entry.Size < 16 {
			return false
		}
		recipient, err := entry.Principal.String()
		if err != nil || (recipient != sid && recipient != "S-1-5-18" && recipient != "S-1-5-32-544") {
			return false
		}
	}
	return true
}

func MakePrivateDirectory(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	security, err := privateSecurity()
	if err != nil {
		return err
	}
	defer syscall.LocalFree(syscall.Handle(security.SecurityDescriptor))
	name, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	if err = syscall.CreateDirectory(name, security); errors.Is(err, syscall.ERROR_ALREADY_EXISTS) {
		return nil
	}
	return err
}

func privateSecurity() (*syscall.SecurityAttributes, error) {
	sid, err := currentUserSID()
	if err != nil {
		return nil, err
	}
	policy, err := syscall.UTF16PtrFromString("D:P(A;OICI;FA;;;" + sid + ")(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)")
	if err != nil {
		return nil, err
	}
	var security syscall.SecurityAttributes
	security.Length = uint32(unsafe.Sizeof(security))
	ok, _, err := sddlToDescriptor.Call(uintptr(unsafe.Pointer(policy)), 1, uintptr(unsafe.Pointer(&security.SecurityDescriptor)), 0)
	if ok == 0 {
		return nil, err
	}
	return &security, nil
}

var (
	reOpenFile              = kernel.NewProc("ReOpenFile")
	setKernelObjectSecurity = advapi.NewProc("SetKernelObjectSecurity")
)

func RestrictCreatedFile(file *os.File) error {
	const writeDAC = 0x40000
	security, err := privateSecurity()
	if err != nil {
		return err
	}
	defer syscall.LocalFree(syscall.Handle(security.SecurityDescriptor))
	h, _, err := reOpenFile.Call(file.Fd(), writeDAC, syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE|syscall.FILE_SHARE_DELETE, 0)
	if h == uintptr(syscall.InvalidHandle) {
		return err
	}
	defer syscall.CloseHandle(syscall.Handle(h))
	ok, _, err := setKernelObjectSecurity.Call(h, 4, uintptr(security.SecurityDescriptor))
	if ok == 0 {
		return err
	}
	if !PrivateFile(file) {
		return errors.New("shared permissions on private file")
	}
	return nil
}
