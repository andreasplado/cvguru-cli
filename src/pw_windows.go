//go:build windows

package main

import (
	"fmt"
	"os"
	"strings"
	"syscall"
	"unsafe"
)

var (
	k32            = syscall.NewLazyDLL("kernel32.dll")
	getConsoleMode = k32.NewProc("GetConsoleMode")
	setConsoleMode = k32.NewProc("SetConsoleMode")
)

func readPassword(label string) string {
	fmt.Fprint(os.Stderr, label)
	h := syscall.Handle(os.Stdin.Fd())
	var mode uint32
	ok, _, _ := getConsoleMode.Call(uintptr(h), uintptr(unsafe.Pointer(&mode)))
	if ok != 0 {
		setConsoleMode.Call(uintptr(h), uintptr(mode&^0x0004)) // no ENABLE_ECHO_INPUT
		defer func() { setConsoleMode.Call(uintptr(h), uintptr(mode)); fmt.Fprintln(os.Stderr) }()
	}
	s, _ := stdin.ReadString('\n')
	return strings.TrimRight(s, "\r\n")
}
