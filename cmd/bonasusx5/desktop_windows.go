// SPDX-License-Identifier: MIT
package main

import "syscall"

func polishDesktop() bool {
	lang, _, _ := syscall.NewLazyDLL("kernel32.dll").NewProc("GetUserDefaultUILanguage").Call()
	const polish = 0x15
	return lang&0x3ff == polish
}
