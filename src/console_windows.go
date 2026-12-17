//go:build windows

package main

import (
	"os/exec"
	"syscall"
)

/* show ä, õ, ü, ö, ž, š correctly in cmd.exe and old PowerShell windows */
func init() {
	k := syscall.NewLazyDLL("kernel32.dll")
	k.NewProc("SetConsoleOutputCP").Call(65001)
	k.NewProc("SetConsoleCP").Call(65001)
}

/* no black window for helper processes (also when run from Task Scheduler) */
func hideWindow(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
}

/* cvguruw.exe (GUI build) has no console */
func isGUI() bool {
	r, _, _ := syscall.NewLazyDLL("kernel32.dll").NewProc("GetConsoleWindow").Call()
	return r == 0
}

func detach(c *exec.Cmd) {}
